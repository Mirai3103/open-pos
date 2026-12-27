package catalog

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/features"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/httpx"
	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/jackc/pgx/v5/pgconn"
)

var (
	ErrNotFound                     = errors.New("catalog entity not found")
	ErrNameConflict                 = errors.New("catalog name conflict")
	ErrCodeConflict                 = errors.New("catalog code conflict")
	ErrInvalidPricingConfiguration  = errors.New("invalid pricing configuration")
	ErrInvalidModifierConfiguration = errors.New("invalid modifier configuration")
	ErrInvalidCategoryConfiguration = errors.New("invalid category configuration")
	ErrInvalidRetirement            = errors.New("invalid retirement configuration")
	ErrInvalidInheritance           = errors.New("invalid inheritance")
	ErrEntityRetired                = errors.New("entity retired")

	ErrInvalidManagerPin   = command.ErrInvalidManagerPIN
	ErrRequestConflict     = command.ErrRequestConflict
	ErrForbidden           = command.ErrForbidden
	ErrUnauthorized        = command.ErrUnauthorized
	ErrInvalidStoredResult = command.ErrInvalidStoredResult
)

// MapDBError maps PostgreSQL driver and database errors to domain sentinels.
func MapDBError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%w: %s", ErrNotFound, err.Error())
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505": // unique_violation
			if pgErr.ConstraintName == "menu_items_active_code_key" {
				return fmt.Errorf("%w: %s", ErrCodeConflict, pgErr.Detail)
			}
			msg := pgErr.Detail
			if msg == "" {
				msg = pgErr.Message
			}
			return fmt.Errorf("%w: %s", ErrNameConflict, msg)
		case "23503": // foreign_key_violation
			msg := pgErr.Detail
			if msg == "" {
				msg = pgErr.Message
			}
			return fmt.Errorf("%w: %s", ErrNotFound, msg)
		}
	}
	return err
}

// httpErrors is the Catalog-specific HTTP error mapping; the command pipeline's
// shared sentinels are httpx.PipelineErrors. Every rule answers with the error's
// own text except a wrong Manager PIN, whose shared sentinel carries an
// audit-oriented reason clients have never seen.
var httpErrors = response.ErrorMapper{
	{Target: ErrNotFound, Spec: response.ErrorSpec{Status: http.StatusNotFound, Code: "CATALOG_NOT_FOUND"}},
	{Target: ErrCodeConflict, Spec: response.ErrorSpec{Status: http.StatusConflict, Code: "CATALOG_CODE_CONFLICT"}},
	{Target: ErrNameConflict, Spec: response.ErrorSpec{Status: http.StatusConflict, Code: "CATALOG_NAME_CONFLICT"}},
	{Target: ErrInvalidPricingConfiguration, Spec: response.ErrorSpec{Status: http.StatusBadRequest, Code: "INVALID_PRICING_CONFIGURATION"}},
	{Target: ErrInvalidModifierConfiguration, Spec: response.ErrorSpec{Status: http.StatusBadRequest, Code: "INVALID_MODIFIER_CONFIGURATION"}},
	{Target: ErrInvalidCategoryConfiguration, Spec: response.ErrorSpec{Status: http.StatusBadRequest, Code: "INVALID_CATEGORY_CONFIGURATION"}},
	{Target: ErrInvalidRetirement, Spec: response.ErrorSpec{Status: http.StatusBadRequest, Code: "INVALID_RETIREMENT"}},
	{Target: ErrInvalidInheritance, Spec: response.ErrorSpec{Status: http.StatusConflict, Code: "INVALID_INHERITANCE"}},
	{Target: ErrEntityRetired, Spec: response.ErrorSpec{Status: http.StatusConflict, Code: "ENTITY_RETIRED"}},
	{Target: ErrInvalidManagerPin, Spec: response.ErrorSpec{
		Status: http.StatusForbidden, Code: "INVALID_MANAGER_PIN", Message: "invalid manager pin: manager PIN verification failed",
	}},
	{Target: ErrInvalidImage, Spec: response.ErrorSpec{Status: http.StatusBadRequest, Code: "INVALID_IMAGE"}},
	{Target: ErrImageTooLarge, Spec: response.ErrorSpec{Status: http.StatusRequestEntityTooLarge, Code: "IMAGE_TOO_LARGE"}},
	{Target: features.ErrFeatureDisabled, Spec: response.ErrorSpec{Status: http.StatusConflict, Code: "FEATURE_DISABLED"}},
	{Target: response.ErrInvalid, Spec: response.ErrorSpec{Status: http.StatusBadRequest, Code: "INVALID_INPUT"}},
}

// MapHTTPError maps catalog domain errors, input validation errors and the
// command pipeline's shared sentinels to *response.CodedError. A Catalog row
// wins over a shared one.
func MapHTTPError(err error) error {
	return httpx.PipelineErrors.Map(httpErrors.Map(err))
}
