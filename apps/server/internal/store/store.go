package store

import (
	"database/sql"
	"errors"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
)

// Capability, operation and audit names.
const (
	CapAdminister            = "store.administer"
	OpUpdateProfile          = "store.update_profile"
	EventProfileUpdated      = "STORE_PROFILE_UPDATED"
	EventAuthorizationDenied = "store.authorization_denied"
)

// Validation sentinels, one per field so the client can mark the input.
var (
	ErrStoreNameInvalid      = errors.New("store name must be 1 to 80 characters")
	ErrAddressInvalid        = errors.New("address must be at most 200 characters")
	ErrHotlineInvalid        = errors.New("hotline must be at most 20 digits, spaces, dots, plus or minus signs")
	ErrTransferPrefixInvalid = errors.New("transfer prefix must be 2 to 5 letters A to Z")
	ErrBankUnknown           = errors.New("bank BIN is not in the VietQR bank list")
	ErrAccountNumberInvalid  = errors.New("account number must be 6 to 19 letters or digits")
	ErrAccountNameInvalid    = errors.New("account holder name must be 2 to 50 letters and spaces")
	ErrWifiInfoInvalid       = errors.New("wifi info must be a single line of at most 120 characters")
	ErrReceiptFooterInvalid  = errors.New("receipt footer must be at most 200 characters and 3 lines")
)

var policy = command.Policy{
	DenialEventType:      EventAuthorizationDenied,
	LogScope:             "store",
	Attribution:          command.AttributeActorIfConfirmed,
	OnDenialAuditFailure: command.ReturnAuditError,
}

// NewRunner creates a Runner bound to the store policy.
func NewRunner(db *sql.DB, queries *sqlc.Queries) *command.Runner {
	return command.NewRunner(db, queries, policy)
}
