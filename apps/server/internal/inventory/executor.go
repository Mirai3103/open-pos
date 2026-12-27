package inventory

import (
	"context"
	"database/sql"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/period"
	"github.com/google/uuid"
)

// Actor identifies the authenticated staff member.
type Actor = command.Actor

// Runner executes Inventory commands and reads.
type Runner = command.Runner

// Shared pipeline types.
type (
	MutationContext = command.MutationContext
	AuditRecord     = command.AuditRecord
	ReadContext     = command.ReadContext
)

var policy = command.Policy{
	DenialEventType:      EventAuthorizationDenied,
	LogScope:             "inventory",
	Attribution:          command.AttributeActorIfConfirmed,
	OnDenialAuditFailure: command.ReturnAuditError,
	AuditReadDenials:     true,
}

// NewRunner creates a Runner bound to the Inventory policy.
func NewRunner(db *sql.DB, queries *sqlc.Queries) *Runner {
	return command.NewRunner(db, queries, policy)
}

// executeMutation runs an Inventory mutation that needs inventory.administer.
func executeMutation[T any](ctx context.Context, r *Runner, actor Actor, requestID uuid.UUID,
	op string, fingerprint any, fn func(MutationContext) (int, T, AuditRecord, error),
) (int, T, error) {
	return executeMutationWith(ctx, r, actor, requestID, CapAdminister, op, fingerprint, fn)
}

// executeMutationWith runs an Inventory mutation that needs one capability.
func executeMutationWith[T any](ctx context.Context, r *Runner, actor Actor, requestID uuid.UUID,
	required, op string, fingerprint any, fn func(MutationContext) (int, T, AuditRecord, error),
) (int, T, error) {
	return command.ExecuteMutation(ctx, r, actor, command.MutationSpec{
		RequestID: requestID, Operation: op, Fingerprint: fingerprint,
		Required: []string{required},
	}, fn)
}

// executeRead runs an Inventory read requiring one capability.
func executeRead[T any](ctx context.Context, r *Runner, actor Actor, required string,
	fn func(ReadContext) (T, error),
) (T, error) {
	return command.ExecuteRead(ctx, r, actor, command.ReadSpec{Required: []string{required}}, fn)
}

// executePeriodRead runs an Inventory read over the requested period,
// requiring one capability. The period is parsed after the capability check
// (ADR-097), and operation is recorded on a denial's audit row.
func executePeriodRead[T any](ctx context.Context, r *Runner, actor Actor, operation, required string,
	raw period.Raw, fn func(ReadContext, ReportPeriodQuery) (T, error),
) (T, error) {
	return period.ExecuteRead(ctx, r, actor, command.ReadSpec{
		Operation: operation,
		Required:  []string{required},
	}, raw, fn)
}
