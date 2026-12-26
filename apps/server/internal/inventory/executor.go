package inventory

import (
	"context"
	"database/sql"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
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
	return executeReadOp(ctx, r, actor, "", required, fn)
}

// executeReadOp runs an Inventory read requiring one capability and records
// operation on any authorization denial audit row.
func executeReadOp[T any](ctx context.Context, r *Runner, actor Actor, operation, required string,
	fn func(ReadContext) (T, error),
) (T, error) {
	return command.ExecuteRead(ctx, r, actor, command.ReadSpec{
		Operation: operation,
		Required:  []string{required},
	}, fn)
}

// CheckReportAccess verifies CapViewCosts inside a read snapshot so malformed
// query parameters from unauthorized callers are still audited as 403 denials.
func (r *Reads) CheckReportAccess(ctx context.Context, actor Actor, operation string) error {
	_, err := executeReadOp(ctx, r.runner, actor, operation, CapViewCosts, func(ReadContext) (struct{}, error) {
		return struct{}{}, nil
	})
	return err
}
