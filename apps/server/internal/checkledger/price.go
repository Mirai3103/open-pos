package checkledger

import (
	"context"
	"fmt"

	"github.com/Mirai3103/open-pos/apps/server/internal/discount"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
)

// release is what one correction hands back of one discount allocation.
type release struct {
	checkDiscountAllocationID uuid.UUID
	amountVND                 int64
}

// price is what a correction takes off a Check: menu price while its discounts
// are unlocked, net price and the releases that explain it afterwards.
type price struct {
	checkID  uuid.UUID
	netVND   int64
	releases []release
}

// priceCorrection prices the removal of one unit of the allocation, or of every
// unit left on it. Record each correction before pricing the next: a price
// derives from what is left.
func priceCorrection(ctx context.Context, q *sqlc.Queries, allocationID uuid.UUID, all bool) (price, error) {
	allocation, err := q.GetCorrectionAllocation(ctx, allocationID)
	if err != nil {
		return price{}, fmt.Errorf("read allocation %s: %w", allocationID, err)
	}
	remaining := allocation.Quantity - allocation.CorrectedUnits
	if allocation.Withdrawn || remaining <= 0 {
		return price{}, fmt.Errorf("%w: allocation %s has no unit left to correct", ErrInvariant, allocationID)
	}
	units := int32(1)
	if all {
		units = remaining
	}
	// An unlocked Check has no releases to make: its discounts are recalculated
	// on what stays, so these rows are only read once they are fixed.
	correction := price{checkID: allocation.CheckID, netVND: allocation.UnitPriceVnd * int64(units)}
	if !allocation.Locked {
		return correction, nil
	}
	discounts, err := q.ListRemainingAllocationDiscounts(ctx, allocationID)
	if err != nil {
		return price{}, fmt.Errorf("list discounts of allocation %s: %w", allocationID, err)
	}
	for _, d := range discounts {
		share := d.RemainingVnd
		if !all {
			share = discount.SplitUnitShare(d.RemainingVnd, remaining)
		}
		if share <= 0 {
			continue
		}
		correction.netVND -= share
		correction.releases = append(correction.releases, release{d.ID, share})
	}
	return correction, nil
}
