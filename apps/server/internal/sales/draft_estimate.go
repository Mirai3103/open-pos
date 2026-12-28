package sales

import (
	"context"
	"fmt"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/discount"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
)

// estimateDraft calculates what Commit would charge for the draft at now, with
// the engine Commit uses. It only reads.
func estimateDraft(ctx context.Context, q *sqlc.Queries, draft OrderDraftResponse,
	checks []CheckResponse, now time.Time,
) (*DraftEstimateResponse, error) {
	added, subtotalVND, err := draftLines(draft.Items, now)
	if err != nil {
		return nil, err
	}

	// The Check Commit would join; checks are ordered oldest first.
	var target *CheckResponse
	if draft.CheckTarget == CheckTargetCurrentUnpaid {
		for i := range checks {
			if checks[i].State == CheckStateOpen {
				target = &checks[i]
			}
		}
	}

	var lines []discount.Line
	var bills []discount.Manual
	billAt, locked := now, false
	var currentChargeVND, currentDiscountVND int64
	if target != nil {
		state, err := q.GetCheckDiscountState(ctx, target.ID)
		if err != nil {
			return nil, fmt.Errorf("read discount state of check %s: %w", target.ID, err)
		}
		billAt, locked = state.DiscountEvaluatedAt, state.DiscountsLockedAt.Valid
		if lines, err = discount.CheckLines(ctx, q, target.ID); err != nil {
			return nil, err
		}
		if !locked {
			if bills, err = discount.CheckManual(ctx, q, target.ID); err != nil {
				return nil, err
			}
		}
		currentChargeVND, currentDiscountVND = target.ChargeVND, target.DiscountVND
	}
	// A bill that has its own discount refuses the draft's at Commit, so the
	// estimate does not add the two.
	if draft.ManualDiscount != nil && !locked && len(bills) == 0 {
		bills = append(bills, discount.Manual{
			Kind:  discount.Kind(draft.ManualDiscount.Kind),
			Value: draft.ManualDiscount.Value,
		})
	}
	lines = append(lines, added...)

	promotions, err := discount.LoadPromotions(ctx, q)
	if err != nil {
		return nil, err
	}
	result, err := discount.Evaluate(lines, promotions, billAt, bills)
	if err != nil {
		return nil, err
	}

	// A locked Check keeps what it has and only the new lines are judged; any
	// other is recalculated whole.
	out := &DraftEstimateResponse{
		DraftSubtotalVND: subtotalVND,
		Discounts:        make([]DraftEstimateDiscount, 0),
	}
	applied := result.Applied
	chargeVND, err := AddCharge(currentChargeVND, subtotalVND)
	if err != nil {
		return nil, err
	}
	if locked {
		applied, err = discount.EvaluateItems(added, promotions, result.SubtotalVND)
		if err != nil {
			return nil, err
		}
		for _, existing := range target.Discounts {
			out.Discounts = append(out.Discounts, DraftEstimateDiscount{
				Source:        existing.Source,
				PromotionName: existing.PromotionName,
				Scope:         existing.Scope,
				AmountVND:     existing.AmountVND,
			})
		}
	} else if chargeVND, err = AddCharge(chargeVND, currentDiscountVND); err != nil {
		return nil, err
	}
	for _, a := range applied {
		chargeVND -= a.AmountVND
		source := "PROMOTION"
		if a.Manual != nil {
			source = "MANUAL"
		}
		out.Discounts = append(out.Discounts, DraftEstimateDiscount{
			Source:        source,
			PromotionName: a.Promotion.Name,
			Scope:         string(a.Promotion.Scope),
			AmountVND:     a.AmountVND,
		})
	}
	out.Items = discountedItems(added, applied)
	out.CheckChargeVND = chargeVND
	out.AddedChargeVND = chargeVND - currentChargeVND
	return out, nil
}

// discountedItems returns the draft lines that applied gives an ITEM discount
// (Promotion or manual), in draft order.
func discountedItems(added []discount.Line, applied []discount.Applied) []DraftEstimateItem {
	promoShares := make(map[uuid.UUID]int64)
	manualShares := make(map[uuid.UUID]int64)
	for _, a := range applied {
		if a.Promotion.Scope != discount.ScopeItem {
			continue
		}
		for _, share := range a.Shares {
			if a.Manual != nil {
				manualShares[share.AllocationID] += share.AmountVND
			} else {
				promoShares[share.AllocationID] += share.AmountVND
			}
		}
	}
	items := make([]DraftEstimateItem, 0)
	for _, line := range added {
		promoVND := promoShares[line.AllocationID]
		manualVND := manualShares[line.AllocationID]
		if promoVND > 0 || manualVND > 0 {
			items = append(items, DraftEstimateItem{
				DraftItemID:       line.AllocationID,
				DiscountVND:       promoVND,
				ManualDiscountVND: manualVND,
				NetVND:            line.UnitPriceVND*int64(line.Quantity) - promoVND - manualVND,
			})
		}
	}
	return items
}

// draftLines prices the draft items as they stand, each eligible at now, and
// returns their menu-price total. An item still missing its required Size has no
// price yet and is left out.
func draftLines(items []DraftItemResponse, now time.Time) ([]discount.Line, int64, error) {
	lines := make([]discount.Line, 0, len(items))
	var subtotalVND int64
	for _, item := range items {
		if item.PriceVND == nil {
			continue
		}
		unitVND := *item.PriceVND
		var err error
		for _, option := range item.SelectedModifierOptions {
			if unitVND, err = AddCharge(unitVND, option.SurchargeVND); err != nil {
				return nil, 0, err
			}
		}
		totalVND, err := LineTotal(item.Quantity, unitVND)
		if err != nil {
			return nil, 0, err
		}
		if subtotalVND, err = AddCharge(subtotalVND, totalVND); err != nil {
			return nil, 0, err
		}
		line := discount.Line{
			AllocationID: item.ID,
			MenuItemID:   item.MenuItemID,
			CategoryID:   uuid.NullUUID{UUID: item.categoryID, Valid: true},
			UnitPriceVND: unitVND,
			Quantity:     item.Quantity,
			EligibleAt:   now,
		}
		if item.ManualDiscount != nil {
			line.Manual = &discount.Manual{
				Kind:  discount.Kind(item.ManualDiscount.Kind),
				Value: item.ManualDiscount.Value,
			}
		}
		lines = append(lines, line)
	}
	return lines, subtotalVND, nil
}
