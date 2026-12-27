package discount

import (
	"context"
	"errors"
	"fmt"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
)

// Release is what one correction hands back of one discount allocation.
type Release struct {
	CheckDiscountAllocationID uuid.UUID
	AmountVND                 int64
}

// Correction prices the removal of units from a Check.
type Correction struct {
	NetVND   int64
	Releases []Release
}

var errNothingToCorrect = errors.New("discount: allocation has no unit left to correct")

// PlanUnit prices the correction of one unit of the allocation: menu price on
// an unlocked Check, net price and releases on a locked one. Within a batch,
// record each unit before planning the next.
func PlanUnit(ctx context.Context, q *sqlc.Queries, allocationID uuid.UUID) (Correction, error) {
	return plan(ctx, q, allocationID, false)
}

// PlanAllocation prices the correction of every unit left on the allocation.
func PlanAllocation(ctx context.Context, q *sqlc.Queries, allocationID uuid.UUID) (Correction, error) {
	return plan(ctx, q, allocationID, true)
}

// RecordReleases stores what the adjustment handed back.
func RecordReleases(ctx context.Context, q *sqlc.Queries, adjustmentID uuid.UUID, releases []Release) error {
	for _, release := range releases {
		if err := q.InsertDiscountRelease(ctx, sqlc.InsertDiscountReleaseParams{
			ChargeAdjustmentID:        adjustmentID,
			CheckDiscountAllocationID: release.CheckDiscountAllocationID,
			AmountVnd:                 release.AmountVND,
		}); err != nil {
			return fmt.Errorf("record discount release of adjustment %s: %w", adjustmentID, err)
		}
	}
	return nil
}

func plan(ctx context.Context, q *sqlc.Queries, allocationID uuid.UUID, all bool) (Correction, error) {
	allocation, err := q.GetCorrectionAllocation(ctx, allocationID)
	if err != nil {
		return Correction{}, fmt.Errorf("read allocation %s: %w", allocationID, err)
	}
	remaining := allocation.Quantity - allocation.CorrectedUnits
	if allocation.Withdrawn || remaining <= 0 {
		return Correction{}, errNothingToCorrect
	}
	units := int32(1)
	if all {
		units = remaining
	}
	// An unlocked Check has no releases to make: its discounts are recalculated
	// on what stays, so these rows are only read once they are fixed.
	correction := Correction{NetVND: allocation.UnitPriceVnd * int64(units)}
	if !allocation.Locked {
		return correction, nil
	}
	discounts, err := q.ListRemainingAllocationDiscounts(ctx, allocationID)
	if err != nil {
		return Correction{}, fmt.Errorf("list discounts of allocation %s: %w", allocationID, err)
	}
	for _, d := range discounts {
		share := d.RemainingVnd
		if !all {
			share = SplitUnitShare(d.RemainingVnd, remaining)
		}
		if share <= 0 {
			continue
		}
		correction.NetVND -= share
		correction.Releases = append(correction.Releases, Release{d.ID, share})
	}
	return correction, nil
}
