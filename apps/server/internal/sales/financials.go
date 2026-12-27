package sales

import (
	"fmt"

	"github.com/google/uuid"
)

// SnapshotMode selects which structural boundary a Check projection belongs
// to. Membership is decided by completed_sale_id, never by a clock: a
// correction that observed a closed Service Session carries its Completed Sale
// id, and one that observed an active Session does not, so the two never mix
// regardless of application or database time.
type SnapshotMode uint8

const (
	// SnapshotLive is the live Check projection: the current facts and every
	// Refund allocation that has consumed refundable capacity, post-sale
	// included, because that capacity is spent.
	SnapshotLive SnapshotMode = iota
	// SnapshotCompletedSaleCore is the immutable Completed Sale projection:
	// LIVE_CHECK adjustments and live Refunds only, and post-sale Refund
	// allocations never reduce historical refundable capacity.
	SnapshotCompletedSaleCore
)

// sourceAllocation is one Refund allocation against a Payment or a Charge
// Adjustment. A completed-sale allocation carries its Completed Sale id,
// which is what the structural snapshot rule filters on; a pending or live
// allocation leaves it null.
type sourceAllocation struct {
	AmountVND             int64
	RefundCompletedSaleID uuid.NullUUID
}

// remainingRefundableVND is one source's unallocated capacity: its amount less
// every Refund allocation against it. Pending Manual QR intents reserve
// capacity exactly as completed Refunds do. In the Completed Sale core
// snapshot, allocations belonging to post-sale Refunds are additive history
// and never consume the historical source.
func remainingRefundableVND(amountVND int64, allocations []sourceAllocation,
	mode SnapshotMode,
) (int64, error) {
	if amountVND < 0 {
		return 0, fmt.Errorf("%w: source amount %d is negative",
			ErrFinancialInvariantViolated, amountVND)
	}

	var consumedVND int64
	for _, allocation := range allocations {
		if mode == SnapshotCompletedSaleCore && allocation.RefundCompletedSaleID.Valid {
			continue
		}
		next, err := AddCharge(consumedVND, allocation.AmountVND)
		if err != nil {
			return 0, fmt.Errorf("%w: refund allocation sum: %v",
				ErrFinancialInvariantViolated, err)
		}
		consumedVND = next
	}
	if consumedVND > amountVND {
		return 0, fmt.Errorf("%w: refund allocations %d exceed source amount %d",
			ErrFinancialInvariantViolated, consumedVND, amountVND)
	}
	return amountVND - consumedVND, nil
}
