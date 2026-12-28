package sales

import (
	"context"
	"fmt"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/checkledger"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
)

// ledgerEvidence is who changes a Check, in the open Shift the caller locked.
func ledgerEvidence(actor Actor, shiftID uuid.UUID, at time.Time) checkledger.Evidence {
	return checkledger.Evidence{
		StaffID: actor.StaffID, AccessSessionID: actor.SessionID, ShiftID: shiftID, At: at,
	}
}

// settleCommittedCheck settles a Check the Commit left free. Only then does a
// Commit need an open Shift, so only then does it lock one.
func settleCommittedCheck(ctx context.Context, q *sqlc.Queries, actor Actor,
	check *checkledger.Check, at time.Time,
) error {
	if !check.Covered() {
		return nil
	}
	shiftID, err := lockOpenSalesShift(ctx, q)
	if err != nil {
		return err
	}
	if shiftID == uuid.Nil {
		return fmt.Errorf("%w: check %s", ErrOpenShiftRequired, check.ID())
	}
	return check.SettleIfCovered(ctx, ledgerEvidence(actor, shiftID, at))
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
			var promotionID *uuid.UUID
			if row.PromotionID.Valid {
				id := row.PromotionID.UUID
				promotionID = &id
			}
			out = append(out, CheckDiscountResponse{
				ID:            row.ID,
				Source:        row.Source,
				PromotionID:   promotionID,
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
