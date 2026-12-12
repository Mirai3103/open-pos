package audit

import (
	"context"
	"database/sql"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
)

// Actor identifies the authenticated staff member executing an operation.
type Actor = command.Actor

// Runner executes Audit reads under the Audit policy.
type Runner = command.Runner

// ErrForbidden and ErrUnauthorized are the pipeline's denial sentinels,
// aliased so callers can assert them without importing the platform package.
var (
	ErrForbidden    = command.ErrForbidden
	ErrUnauthorized = command.ErrUnauthorized
)

const (
	// CapAuditInspect is the only capability this read requires. Only
	// Managers hold it (spec 09a §3.4, §6.1), so the audit projection has
	// exactly one caller role.
	CapAuditInspect = "audit.inspect"

	// OpListAuditEvents and OpListAuditActors name the reads in their denial
	// audit rows.
	OpListAuditEvents = "audit.list_events"
	OpListAuditActors = "audit.list_actors"
)

// policy is how the Audit pipeline audits denials.
//
// The denial type is the literal the policy requires: the slice is itself the
// audit log, and the area registry has no "audit" business area, so a refused
// audit read is listed as area "other" (Khác). The actor is always
// attributed: the actor comes from an HTTP session validated moments earlier,
// so a denial whose own audit insert fails still returns the original refusal.
// Read denials are audited in a short separate transaction, since the read's
// own is read-only.
var policy = command.Policy{
	DenialEventType:      "audit.authorization_denied",
	LogScope:             "audit",
	Attribution:          command.AttributeActorAlways,
	OnDenialAuditFailure: command.ReturnDenial,
	AuditReadDenials:     true,
}

// NewRunner creates a Runner bound to the Audit policy.
func NewRunner(db *sql.DB, queries *sqlc.Queries) *Runner {
	return command.NewRunner(db, queries, policy)
}

// ExecuteRead runs an Audit read in a read-only repeatable-read transaction
// after verifying requiredCapability, so the capability check and every query
// observe one snapshot (ADR-048). A denial is audited under operation.
func ExecuteRead[T any](ctx context.Context, r *Runner, actor Actor,
	operation string, requiredCapability string,
	fn func(*sqlc.Queries) (T, error),
) (T, error) {
	return command.ExecuteRead(ctx, r, actor,
		command.ReadSpec{Operation: operation, Required: []string{requiredCapability}},
		func(rc command.ReadContext) (T, error) {
			return fn(rc.Queries)
		})
}
