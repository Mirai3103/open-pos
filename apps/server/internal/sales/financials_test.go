package sales

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Remaining capacity is a source amount less every Refund allocation against
// it: pending Manual QR intents reserve capacity exactly as completed Refunds
// do, and the two snapshot modes differ only in post-sale membership.
func TestRemainingRefundableVND(t *testing.T) {
	t.Run("every allocation reserves capacity", func(t *testing.T) {
		remaining, err := remainingRefundableVND(25_000, []sourceAllocation{
			{AmountVND: 10_000},
			{AmountVND: 5_000},
		}, SnapshotLive)
		require.NoError(t, err)
		assert.Equal(t, int64(10_000), remaining)
	})

	t.Run("no allocations leaves the whole amount", func(t *testing.T) {
		remaining, err := remainingRefundableVND(25_000, nil, SnapshotLive)
		require.NoError(t, err)
		assert.Equal(t, int64(25_000), remaining)
	})

	t.Run("the core snapshot ignores post-sale allocations", func(t *testing.T) {
		postSale := uuid.New()
		allocations := []sourceAllocation{
			{AmountVND: 10_000},
			{AmountVND: 5_000, RefundCompletedSaleID: uuid.NullUUID{UUID: postSale, Valid: true}},
		}

		live, err := remainingRefundableVND(25_000, allocations, SnapshotLive)
		require.NoError(t, err)
		assert.Equal(t, int64(10_000), live,
			"a post-sale Refund consumed the live source's capacity")

		core, err := remainingRefundableVND(25_000, allocations, SnapshotCompletedSaleCore)
		require.NoError(t, err)
		assert.Equal(t, int64(15_000), core,
			"historical capacity excludes additive post-sale Refunds")
	})

	t.Run("allocations above the source amount are an invariant failure", func(t *testing.T) {
		_, err := remainingRefundableVND(25_000, []sourceAllocation{
			{AmountVND: 20_000},
			{AmountVND: 10_000},
		}, SnapshotLive)
		require.ErrorIs(t, err, ErrFinancialInvariantViolated)
	})
}
