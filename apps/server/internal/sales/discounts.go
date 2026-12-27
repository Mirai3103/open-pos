package sales

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/checkledger"
	"github.com/Mirai3103/open-pos/apps/server/internal/discount"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
)

// ledgerEvidence is who changes a Check, in the open Shift the caller locked.
func ledgerEvidence(actor Actor, shiftID uuid.UUID, at time.Time) checkledger.Evidence {
	return checkledger.Evidence{
		StaffID: actor.StaffID, AccessSessionID: actor.SessionID, ShiftID: shiftID, At: at,
	}
}

// discountCommittedLines gives the lines just allocated to a Check their
// Promotions and returns its new charge: a locked Check keeps what it has and
// only the new lines are judged, any other is recalculated whole. The caller
// holds the Check lock.
func discountCommittedLines(ctx context.Context, q *sqlc.Queries, checkID uuid.UUID,
	allocationIDs []uuid.UUID,
) (int64, error) {
	locked, err := discount.IsLocked(ctx, q, checkID)
	if err != nil {
		return 0, err
	}
	if locked {
		return discount.AddToLocked(ctx, q, checkID, allocationIDs)
	}
	return discount.Recalculate(ctx, q, checkID)
}

// settleIfCovered settles an OPEN Check that has nothing left to pay, with the
// acting staff and the current Shift as evidence, and audits it. Settlement
// locks the discounts. The caller holds the Check lock.
func settleIfCovered(ctx context.Context, q *sqlc.Queries, actor Actor, checkID uuid.UUID,
	at time.Time,
) (bool, error) {
	balanceVND, err := checkBalance(ctx, q, checkID)
	if err != nil {
		return false, err
	}
	if !SettlesCheck(balanceVND) {
		return false, nil
	}
	shiftID, err := lockOpenSalesShift(ctx, q)
	if err != nil {
		return false, err
	}
	if shiftID == uuid.Nil {
		return false, fmt.Errorf("%w: check %s", ErrOpenShiftRequired, checkID)
	}
	if err := q.SettleCheck(ctx, sqlc.SettleCheckParams{
		ID:                          checkID,
		SettledAt:                   sql.NullTime{Time: at, Valid: true},
		SettledByStaffIdentityID:    uuid.NullUUID{UUID: actor.StaffID, Valid: true},
		SettledDuringSalesShiftID:   uuid.NullUUID{UUID: shiftID, Valid: true},
		SettledStaffAccessSessionID: uuid.NullUUID{UUID: actor.SessionID, Valid: true},
	}); err != nil {
		return false, fmt.Errorf("settle check: %w", err)
	}
	if err := writeSalesAudit(ctx, q, actor, at, EventCheckSettled, checkSettledAudit{
		CheckID: checkID, SalesShiftID: shiftID,
	}); err != nil {
		return false, err
	}
	return true, nil
}

// clearDiscounts removes an unlocked Check's discounts before its allocations
// are rewritten, and returns its charge without them. The caller holds the Check
// lock and must recalculate or retire the Check.
func clearDiscounts(ctx context.Context, q *sqlc.Queries, checkID uuid.UUID,
	chargeVND int64,
) (int64, error) {
	discountVND, err := discount.SumForCheck(ctx, q, checkID)
	if err != nil {
		return 0, err
	}
	if err := discount.Clear(ctx, q, checkID); err != nil {
		return 0, err
	}
	return AddCharge(chargeVND, discountVND)
}

// recalculateAndSettle recalculates an unlocked OPEN Check after a
// restructuring, settles it when nothing is left to pay, and returns its charge.
func recalculateAndSettle(ctx context.Context, q *sqlc.Queries, actor Actor, checkID uuid.UUID,
	at time.Time,
) (int64, error) {
	chargeVND, err := discount.Recalculate(ctx, q, checkID)
	if err != nil {
		return 0, err
	}
	if _, err := settleIfCovered(ctx, q, actor, checkID, at); err != nil {
		return 0, err
	}
	return chargeVND, nil
}

// checkDiscountResponses groups one Check's discount rows, one per allocation,
// into its discounts and their total. The slice is never nil.
func checkDiscountResponses(rows []sqlc.ListCheckDiscountsByCheckIDsRow) (
	[]CheckDiscountResponse, int64, error,
) {
	out := make([]CheckDiscountResponse, 0)
	var totalVND int64
	for _, row := range rows {
		if len(out) == 0 || out[len(out)-1].ID != row.ID {
			out = append(out, CheckDiscountResponse{
				ID:            row.ID,
				PromotionID:   row.PromotionID,
				CampaignName:  row.CampaignName,
				PromotionName: row.PromotionName,
				Scope:         row.Scope,
				Allocations:   make([]CheckDiscountShareResponse, 0, 1),
			})
		}
		current := &out[len(out)-1]
		var err error
		if totalVND, err = AddCharge(totalVND, row.AmountVnd); err != nil {
			return nil, 0, fmt.Errorf("%w: discount sum: %v", ErrChargeInvariantViolated, err)
		}
		current.AmountVND += row.AmountVnd
		current.Allocations = append(current.Allocations, CheckDiscountShareResponse{
			ChargeAllocationID: row.ChargeAllocationID,
			AmountVND:          row.AmountVnd,
		})
	}
	return out, totalVND, nil
}
