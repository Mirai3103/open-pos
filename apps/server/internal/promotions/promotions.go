// Package promotions manages Promotion Campaign definitions. Applying them to
// Checks belongs to internal/discount.
package promotions

import (
	"database/sql"
	"errors"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
)

// Capability, operation and audit names.
const (
	CapAdminister = "promotions.administer"

	OpCreateCampaign      = "promotions.create_campaign"
	OpUpdateCampaign      = "promotions.update_campaign"
	OpArchiveCampaign     = "promotions.archive_campaign"
	OpCreatePromotion     = "promotions.create_promotion"
	OpUpdatePromotion     = "promotions.update_promotion"
	OpArchivePromotion    = "promotions.archive_promotion"
	OpSetCampaignEnabled  = "promotions.set_campaign_enabled"
	OpSetPromotionEnabled = "promotions.set_promotion_enabled"
	OpList                = "promotions.list"

	EventCampaignCreated     = "PROMOTION_CAMPAIGN_CREATED"
	EventCampaignUpdated     = "PROMOTION_CAMPAIGN_UPDATED"
	EventCampaignArchived    = "PROMOTION_CAMPAIGN_ARCHIVED"
	EventPromotionCreated    = "PROMOTION_CREATED"
	EventPromotionUpdated    = "PROMOTION_UPDATED"
	EventPromotionArchived   = "PROMOTION_ARCHIVED"
	EventAuthorizationDenied = "promotions.authorization_denied"
)

// Sentinel errors, one per HTTP error code.
var (
	ErrCampaignNotFound     = errors.New("promotion campaign not found")
	ErrPromotionNotFound    = errors.New("promotion not found")
	ErrCampaignArchived     = errors.New("promotion campaign is archived")
	ErrPromotionArchived    = errors.New("promotion is archived")
	ErrNameInvalid          = errors.New("name must be 1 to 80 characters")
	ErrValueInvalid         = errors.New("scope, kind, value or maximum discount is invalid")
	ErrTargetRequired       = errors.New("an item promotion needs the whole menu, a category or a menu item")
	ErrTargetUnknown        = errors.New("a target category or menu item does not exist")
	ErrBillRangeInvalid     = errors.New("bill totals must not be negative and the minimum must not exceed the maximum")
	ErrDatesInvalid         = errors.New("dates must be YYYY-MM-DD and the end must not precede the start")
	ErrDatesOutsideCampaign = errors.New("promotion dates must lie within the campaign's dates")
	ErrWindowInvalid        = errors.New("weekly windows must be within one day and must not overlap")
)

var policy = command.Policy{
	DenialEventType:      EventAuthorizationDenied,
	LogScope:             "promotions",
	Attribution:          command.AttributeActorIfConfirmed,
	OnDenialAuditFailure: command.ReturnAuditError,
	AuditReadDenials:     true,
}

// Slices holds the Campaign management handlers.
type Slices struct {
	runner *command.Runner
}

// NewSlices wires the handlers onto one Runner bound to the promotions policy.
func NewSlices(db *sql.DB, queries *sqlc.Queries) *Slices {
	return &Slices{runner: command.NewRunner(db, queries, policy)}
}
