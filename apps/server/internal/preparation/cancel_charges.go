package preparation

import (
	"context"
	"errors"
	"fmt"

	"github.com/Mirai3103/open-pos/apps/server/internal/checkledger"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

// constraintPreparationCancellationUnitUnique is the one-Cancellation-per-unit
// constraint, the only documented concurrent race this command maps itself.
const constraintPreparationCancellationUnitUnique = "preparation_cancellation_unit_unique"

// mapCancelDBError maps exactly the named unique constraint to the typed
// condition it represents: a unit that already carries a Cancellation fact is
// no longer a queued source. Every other PostgreSQL error is returned
// untouched.
func mapCancelDBError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" &&
		pgErr.ConstraintName == constraintPreparationCancellationUnitUnique {
		return fmt.Errorf("%w: the unit already carries a cancellation",
			ErrCancellationSourceNotQueued)
	}
	return err
}

// openCancelledChecks opens every affected Check, in lock order, before the
// batch writes anything.
func openCancelledChecks(ctx context.Context, q *sqlc.Queries, checkIDs []uuid.UUID) (
	[]*checkledger.Check, error,
) {
	checks := make([]*checkledger.Check, len(checkIDs))
	for i, id := range checkIDs {
		check, err := checkledger.Open(ctx, q, id)
		if err != nil {
			return nil, err
		}
		checks[i] = check
	}
	return checks, nil
}

// cancelCharges takes each charged unit off its Check, in request order, then
// settles every Check left with nothing to pay. Remakes carry no charge and are
// absent from the result.
func cancelCharges(ctx context.Context, cmd CancelUnitsCommand,
	resolved map[uuid.UUID]cancelResolvedUnit, checks []*checkledger.Check, by checkledger.Evidence,
) (map[uuid.UUID]checkledger.Adjustment, error) {
	byID := make(map[uuid.UUID]*checkledger.Check, len(checks))
	for _, check := range checks {
		byID[check.ID()] = check
	}
	corrected := make(map[uuid.UUID]checkledger.Adjustment, len(cmd.PreparationUnitIDs))
	for _, id := range cmd.PreparationUnitIDs {
		unit := resolved[id]
		if !unit.charged() {
			continue
		}
		adjustment, err := byID[unit.CheckID].CancelUnit(ctx, id, unit.ChargeAllocationID, by)
		if errors.Is(err, checkledger.ErrAlreadyCorrected) {
			return nil, fmt.Errorf("%w: %v", ErrChargeAdjustmentConflict, err)
		}
		if err != nil {
			return nil, fmt.Errorf("cancel charge of unit %s: %w", id, err)
		}
		corrected[id] = adjustment
	}
	for _, check := range checks {
		if err := check.SettleIfCovered(ctx, by); err != nil {
			return nil, err
		}
	}
	return corrected, nil
}
