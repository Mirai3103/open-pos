package discount

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
)

// ErrLocked reports an attempt to recalculate a Check whose discounts are fixed.
var ErrLocked = errors.New("check discounts are locked")

// ErrNotLocked reports an attempt to add to a Check that must be recalculated
// instead.
var ErrNotLocked = errors.New("check discounts are not locked")

// Every function here that takes a Check or a Charge Allocation requires the
// caller to hold that Check's lock.

// Recalculate replaces all discounts of an unlocked Check, stores and returns
// its charge.
func Recalculate(ctx context.Context, q *sqlc.Queries, checkID uuid.UUID) (int64, error) {
	state, err := q.GetCheckDiscountState(ctx, checkID)
	if err != nil {
		return 0, fmt.Errorf("read discount state of check %s: %w", checkID, err)
	}
	if state.DiscountsLockedAt.Valid {
		return 0, ErrLocked
	}
	lines, err := CheckLines(ctx, q, checkID)
	if err != nil {
		return 0, err
	}
	promotions, err := LoadPromotions(ctx, q)
	if err != nil {
		return 0, err
	}
	result, err := Evaluate(lines, promotions, state.DiscountEvaluatedAt)
	if err != nil {
		return 0, fmt.Errorf("evaluate discounts of check %s: %w", checkID, err)
	}
	if err := q.DeleteCheckDiscounts(ctx, checkID); err != nil {
		return 0, fmt.Errorf("delete discounts of check %s: %w", checkID, err)
	}
	if err := insert(ctx, q, checkID, result.Applied); err != nil {
		return 0, err
	}
	return storeCharge(ctx, q, checkID)
}

// Clear removes all discounts of an unlocked Check, so that its Charge
// Allocations can be rewritten. The stored charge is left for the Recalculate
// that must follow. A locked Check returns ErrLocked.
func Clear(ctx context.Context, q *sqlc.Queries, checkID uuid.UUID) error {
	locked, err := IsLocked(ctx, q, checkID)
	if err != nil {
		return err
	}
	if locked {
		return ErrLocked
	}
	if err := q.DeleteCheckDiscounts(ctx, checkID); err != nil {
		return fmt.Errorf("delete discounts of check %s: %w", checkID, err)
	}
	return nil
}

// MoveLocked hands one Check's discounts, unchanged, to another and locks the
// target from at onward. The caller moves the Charge Allocations they fall on
// in the same transaction.
func MoveLocked(ctx context.Context, q *sqlc.Queries, fromCheckID, toCheckID uuid.UUID, at time.Time) error {
	if err := q.MoveCheckDiscounts(ctx, sqlc.MoveCheckDiscountsParams{
		FromCheckID: fromCheckID, ToCheckID: toCheckID,
	}); err != nil {
		return fmt.Errorf("move discounts of check %s: %w", fromCheckID, err)
	}
	return Lock(ctx, q, toCheckID, at)
}

// AddToLocked gives ITEM discounts to new allocations of a locked Check, stores
// and returns its charge. Existing discounts do not change. Bill bounds are
// tested on the Subtotal including the new lines. The allocations must have no
// discounts yet. An unlocked Check returns ErrNotLocked.
func AddToLocked(ctx context.Context, q *sqlc.Queries, checkID uuid.UUID, allocationIDs []uuid.UUID) (int64, error) {
	locked, err := IsLocked(ctx, q, checkID)
	if err != nil {
		return 0, err
	}
	if !locked {
		return 0, ErrNotLocked
	}
	lines, err := CheckLines(ctx, q, checkID)
	if err != nil {
		return 0, err
	}
	subtotal, err := subtotalOf(lines)
	if err != nil {
		return 0, fmt.Errorf("subtotal of check %s: %w", checkID, err)
	}
	isNew := make(map[uuid.UUID]bool, len(allocationIDs))
	for _, id := range allocationIDs {
		isNew[id] = true
	}
	var added []Line
	for _, line := range lines {
		if isNew[line.AllocationID] {
			added = append(added, line)
		}
	}
	promotions, err := LoadPromotions(ctx, q)
	if err != nil {
		return 0, err
	}
	applied, err := EvaluateItems(added, promotions, subtotal)
	if err != nil {
		return 0, fmt.Errorf("evaluate added lines of check %s: %w", checkID, err)
	}
	if err := insert(ctx, q, checkID, applied); err != nil {
		return 0, err
	}
	return storeCharge(ctx, q, checkID)
}

// Lock fixes the Check's discounts from at onward. A locked Check keeps its
// first moment.
func Lock(ctx context.Context, q *sqlc.Queries, checkID uuid.UUID, at time.Time) error {
	if err := q.LockCheckDiscounts(ctx, sqlc.LockCheckDiscountsParams{ID: checkID, LockedAt: at}); err != nil {
		return fmt.Errorf("lock discounts of check %s: %w", checkID, err)
	}
	return nil
}

// IsLocked reports whether the Check's discounts are fixed.
func IsLocked(ctx context.Context, q *sqlc.Queries, checkID uuid.UUID) (bool, error) {
	state, err := q.GetCheckDiscountState(ctx, checkID)
	if err != nil {
		return false, fmt.Errorf("read discount state of check %s: %w", checkID, err)
	}
	return state.DiscountsLockedAt.Valid, nil
}

// SumForCheck is the discount term of the Check equation:
// charge = menu-price allocations − discount allocations − live adjustments.
func SumForCheck(ctx context.Context, q *sqlc.Queries, checkID uuid.UUID) (int64, error) {
	total, err := q.SumCheckDiscounts(ctx, checkID)
	if err != nil {
		return 0, fmt.Errorf("sum discounts of check %s: %w", checkID, err)
	}
	return total, nil
}

func insert(ctx context.Context, q *sqlc.Queries, checkID uuid.UUID, applied []Applied) error {
	for _, a := range applied {
		p := a.Promotion
		maxDiscount := sql.NullInt64{}
		if p.MaxDiscountVND != nil {
			maxDiscount = sql.NullInt64{Int64: *p.MaxDiscountVND, Valid: true}
		}
		id, err := q.InsertCheckDiscount(ctx, sqlc.InsertCheckDiscountParams{
			CheckID: checkID, PromotionID: p.ID, CampaignID: p.CampaignID,
			CampaignName: p.CampaignName, PromotionName: p.Name,
			Scope: string(p.Scope), Kind: string(p.Kind), Value: p.Value,
			MaxDiscountVnd: maxDiscount,
		})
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

func storeCharge(ctx context.Context, q *sqlc.Queries, checkID uuid.UUID) (int64, error) {
	allocated, err := q.SumCheckAllocatedCharge(ctx, checkID)
	if err != nil {
		return 0, fmt.Errorf("sum allocations of check %s: %w", checkID, err)
	}
	discounted, err := SumForCheck(ctx, q, checkID)
	if err != nil {
		return 0, err
	}
	adjusted, err := q.SumCheckLiveAdjustments(ctx, checkID)
	if err != nil {
		return 0, fmt.Errorf("sum adjustments of check %s: %w", checkID, err)
	}
	charge := allocated - discounted - adjusted
	if err := q.SetCheckCharge(ctx, sqlc.SetCheckChargeParams{ID: checkID, ChargeVnd: charge}); err != nil {
		return 0, fmt.Errorf("store charge of check %s: %w", checkID, err)
	}
	return charge, nil
}
