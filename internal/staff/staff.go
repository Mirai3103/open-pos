package staff

import (
	"database/sql"
	"errors"

	"github.com/Mirai3103/open-pos/internal/platform/command"
	"github.com/Mirai3103/open-pos/internal/platform/database/sqlc"
)

// CapAdminister is the capability every staff command and read requires.
const CapAdminister = "staff.administer"

// Operation names. They are also the idempotency_keys.action values, which stay
// as they were before the commands moved onto the pipeline.
const (
	OpCreate       = "staff.create"
	OpUpdate       = "staff.update"
	OpSetEnabled   = "staff.set_enabled"
	OpReplaceRoles = "staff.replace_roles"
	OpResetPin     = "staff.reset_pin"
)

// Audit event types.
const (
	EventCreated             = "STAFF_CREATED"
	EventUpdated             = "STAFF_UPDATED"
	EventRolesReplaced       = "STAFF_ROLES_REPLACED"
	EventEnabled             = "STAFF_ENABLED"
	EventDisabled            = "STAFF_DISABLED"
	EventPinReset            = "STAFF_PIN_RESET"
	EventAuthorizationDenied = "staff.authorization_denied"
)

// EnabledManagerInvariantLockID is the advisory lock that serializes every
// change that could remove the last enabled Manager.
const EnabledManagerInvariantLockID = 1247091103

// ErrInvalidManagerPIN is returned when the acting Manager's own PIN is wrong.
// It is a security denial: the pipeline commits it as denial evidence.
var ErrInvalidManagerPIN = errors.New("invalid manager pin")

// policy is how the staff pipeline audits denials: the actor is attributed only
// when the reloaded authority confirmed it, a denial whose own audit insert
// fails surfaces as that failure (a lost record for the most sensitive
// commands must not hide behind a 403), read denials are not audited, and a
// wrong Manager PIN is a security denial. Requests are kept in
// idempotency_keys, the table the staff commands already used.
var policy = command.Policy{
	DenialEventType:      EventAuthorizationDenied,
	LogScope:             "staff",
	Attribution:          command.AttributeActorIfConfirmed,
	OnDenialAuditFailure: command.ReturnAuditError,
	SecurityDenials:      []error{ErrInvalidManagerPIN},
}

// NewRunner creates a Runner bound to the staff policy.
func NewRunner(db *sql.DB, queries *sqlc.Queries) *command.Runner {
	return command.NewRunner(db, queries, policy)
}
