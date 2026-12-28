package checkledger

import (
	"context"
	"database/sql"
	"fmt"
	"slices"

	"github.com/Mirai3103/open-pos/apps/server/internal/discount"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
)

// replaceDiscounts evaluates an unlocked Check whole, at its stored moments,
// against the Promotions of now.
func replaceDiscounts(ctx context.Context, q *sqlc.Queries, checkID uuid.UUID) error {
	state, err := q.GetCheckDiscountState(ctx, checkID)
	if err != nil {
		return fmt.Errorf("read discount state of check %s: %w", checkID, err)
	}
	if state.DiscountsLockedAt.Valid {
		return ErrDiscountsLocked
	}
	lines, err := discount.CheckLines(ctx, q, checkID)
	if err != nil {
		return err
	}
	promotions, err := discount.LoadPromotions(ctx, q)
	if err != nil {
		return err
	}
	bills, err := discount.CheckManual(ctx, q, checkID)
	if err != nil {
		return err
	}
	result, err := discount.Evaluate(lines, promotions, state.DiscountEvaluatedAt, bills)
	if err != nil {
		return fmt.Errorf("evaluate discounts of check %s: %w", checkID, err)
	}
	if err := q.DeleteCheckDiscounts(ctx, checkID); err != nil {
		return fmt.Errorf("delete discounts of check %s: %w", checkID, err)
	}
	return insertDiscounts(ctx, q, checkID, result.Applied)
}

// discountNewLines gives ITEM discounts to lines just added to a locked Check
// and leaves its other discounts alone. Bill bounds are tested on the Subtotal
// including the new lines, which must have no discounts yet.
func discountNewLines(ctx context.Context, q *sqlc.Queries, checkID uuid.UUID,
	allocationIDs []uuid.UUID,
) error {
	lines, err := discount.CheckLines(ctx, q, checkID)
	if err != nil {
		return err
	}
	promotions, err := discount.LoadPromotions(ctx, q)
	if err != nil {
		return err
	}
	subtotal, err := discount.Subtotal(lines)
	if err != nil {
		return fmt.Errorf("subtotal of check %s: %w", checkID, err)
	}
	var added []discount.Line
	for _, line := range lines {
		if slices.Contains(allocationIDs, line.AllocationID) {
			added = append(added, line)
		}
	}
	applied, err := discount.EvaluateItems(added, promotions, subtotal)
	if err != nil {
		return fmt.Errorf("evaluate added lines of check %s: %w", checkID, err)
	}
	return insertDiscounts(ctx, q, checkID, applied)
}

func insertDiscounts(ctx context.Context, q *sqlc.Queries, checkID uuid.UUID, applied []discount.Applied) error {
	for _, a := range applied {
		p := a.Promotion
		params := sqlc.InsertCheckDiscountParams{
			CheckID:       checkID,
			Source:        "PROMOTION",
			CampaignName:  p.CampaignName,
			PromotionName: p.Name,
			Scope:         string(p.Scope),
			Kind:          string(p.Kind),
			Value:         p.Value,
		}
		if p.MaxDiscountVND != nil {
			params.MaxDiscountVnd = sql.NullInt64{Int64: *p.MaxDiscountVND, Valid: true}
		}
		if a.Manual != nil {
			params.Source = "MANUAL"
			params.CampaignName = ""
			params.Reason = sql.NullString{String: a.Manual.Reason, Valid: true}
			params.StaffIdentityID = uuid.NullUUID{UUID: a.Manual.StaffID, Valid: true}
			params.EnteredAt = sql.NullTime{Time: a.Manual.EnteredAt, Valid: true}
		} else {
			params.PromotionID = uuid.NullUUID{UUID: p.ID, Valid: true}
			params.CampaignID = uuid.NullUUID{UUID: p.CampaignID, Valid: true}
		}
		id, err := q.InsertCheckDiscount(ctx, params)
		if err != nil {
			return fmt.Errorf("insert discount of check %s: %w", checkID, err)
		}
		allocationIDs := make([]uuid.UUID, len(a.Shares))
		amounts := make([]int64, len(a.Shares))
		for i, share := range a.Shares {
			allocationIDs[i], amounts[i] = share.AllocationID, share.AmountVND
		}
		if err := q.InsertCheckDiscountAllocations(ctx, sqlc.InsertCheckDiscountAllocationsParams{
			CheckDiscountID: id, ChargeAllocationIds: allocationIDs, Amounts: amounts,
		}); err != nil {
			return fmt.Errorf("insert discount allocations of check %s: %w", checkID, err)
		}
	}
	return nil
}
