package reports

import (
	"context"
	"database/sql"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/period"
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
	OpShiftDetail   = "reports.shift_detail"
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

// executePeriodRead runs a report requiring reports.view over the requested
// period. The capability check, the period parse, and every query happen in
// that order inside one snapshot (ADR-048, ADR-097).
func executePeriodRead[T any](ctx context.Context, r *Runner, actor Actor,
	operation string, raw period.Raw,
	fn func(*sqlc.Queries, PeriodQuery) (T, error),
) (T, error) {
	return period.ExecuteRead(ctx, r, actor,
		command.ReadSpec{Operation: operation, Required: []string{CapReportsView}}, raw,
		func(rc command.ReadContext, q PeriodQuery) (T, error) {
			return fn(rc.Queries, q)
		})
}
