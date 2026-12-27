package reports

import (
	"context"
	"database/sql"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
)

// Actor identifies the authenticated staff member executing a report read.
type Actor = command.Actor

// Runner executes Reports reads under the Reports policy.
type Runner = command.Runner

// ErrForbidden and ErrUnauthorized are the pipeline's denial sentinels,
// aliased so callers can assert them without importing the platform package.
var (
	ErrForbidden    = command.ErrForbidden
	ErrUnauthorized = command.ErrUnauthorized
)

const (
	// CapReportsView authorizes all Manager business report endpoints and XLSX exports.
	CapReportsView = "reports.view"

	// CapSalesShiftOperate authorizes Cashiers to print handover slips for their own shifts.
	CapSalesShiftOperate = "sales_shift.operate"

	// EventAuthorizationDenied is recorded whenever a report read is refused.
	EventAuthorizationDenied = "reports.authorization_denied"

	// Operation names recorded in denial audit rows.
	OpOverview      = "reports.overview"
	OpProducts      = "reports.products"
	OpShifts        = "reports.shifts"
	OpShiftHandover = "reports.shift_handover"
	OpOperations    = "reports.operations"
	OpExportXLSX    = "reports.export_xlsx"
	OpPromotions    = "reports.promotions"
)

var policy = command.Policy{
	DenialEventType:      EventAuthorizationDenied,
	LogScope:             "reports",
	Attribution:          command.AttributeActorAlways,
	OnDenialAuditFailure: command.ReturnDenial,
	AuditReadDenials:     true,
}

// NewRunner creates a Runner bound to the Reports policy.
func NewRunner(db *sql.DB, queries *sqlc.Queries) *Runner {
	return command.NewRunner(db, queries, policy)
}

// Reads serves read-only business report queries inside repeatable-read snapshots.
type Reads struct {
	runner *Runner
}

// NewReads constructs a Reads instance backed by runner.
func NewReads(r *Runner) *Reads {
	return &Reads{runner: r}
}

// CheckAccess verifies requiredCapability inside a read snapshot so malformed
// query parameters from unauthorized callers are still audited as 403 denials.
func (r *Reads) CheckAccess(ctx context.Context, actor Actor, operation, requiredCapability string) error {
	_, err := ExecuteRead(ctx, r.runner, actor, operation, requiredCapability, func(*sqlc.Queries) (struct{}, error) {
		return struct{}{}, nil
	})
	return err
}

// CheckHandoverAccess verifies that actor holds either reports.view or
// sales_shift.operate before returning a 400 error on malformed shiftId paths.
func (r *Reads) CheckHandoverAccess(ctx context.Context, actor Actor) error {
	_, err := ExecuteReadContext(ctx, r.runner, actor, OpShiftHandover, func(rc command.ReadContext) (struct{}, error) {
		if !hasCapability(rc.Capabilities, CapReportsView) && !hasCapability(rc.Capabilities, CapSalesShiftOperate) {
			return struct{}{}, ErrForbidden
		}
		return struct{}{}, nil
	})
	return err
}

// ExecuteRead runs a Reports read in a read-only repeatable-read transaction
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

// ExecuteReadContext runs a Reports read with no Required capability, so the
// body can authorize against the reloaded capabilities and row ownership. The
// pipeline audits a denial the body returns.
func ExecuteReadContext[T any](ctx context.Context, r *Runner, actor Actor,
	operation string,
	fn func(command.ReadContext) (T, error),
) (T, error) {
	return command.ExecuteRead(ctx, r, actor, command.ReadSpec{Operation: operation}, fn)
}
