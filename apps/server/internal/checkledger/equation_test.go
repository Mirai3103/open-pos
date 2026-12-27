package checkledger

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The live Check equation, design section 6.1:
//
//	charge             = base charge - discounts - live adjustments
//	valid payment      = original payments - voided payments
//	effective received = valid payment - completed live refunds
//	balance            = max(charge - effective received, 0)
//	pending refund     = max(effective received - charge, 0)
//
// Its inputs are persisted sums, so every rejection is a defect rather than a
// business state: ErrInvariant surfaces as a logged 500.
func TestComputeBaseCharge(t *testing.T) {
	got, err := Compute(Terms{BaseChargeVND: 85_000})
	require.NoError(t, err)
	assert.Equal(t, Financials{
		ChargeVND:            85_000,
		ValidPaymentVND:      0,
		EffectiveReceivedVND: 0,
		BalanceVND:           85_000,
		PendingRefundVND:     0,
	}, got)
}

func TestComputeAdjustedCharge(t *testing.T) {
	got, err := Compute(Terms{
		BaseChargeVND:     85_000,
		LiveAdjustmentVND: 25_000,
	})
	require.NoError(t, err)
	assert.Equal(t, int64(60_000), got.ChargeVND,
		"a live adjustment reduces the charge without touching the base")
	assert.Equal(t, int64(60_000), got.BalanceVND)
}

func TestComputeValidPaymentSubtractsVoids(t *testing.T) {
	got, err := Compute(Terms{
		BaseChargeVND:      85_000,
		OriginalPaymentVND: 60_000,
		VoidedPaymentVND:   10_000,
	})
	require.NoError(t, err)
	assert.Equal(t, int64(50_000), got.ValidPaymentVND)
	assert.Equal(t, int64(50_000), got.EffectiveReceivedVND)
	assert.Equal(t, int64(35_000), got.BalanceVND)
	assert.Equal(t, int64(0), got.PendingRefundVND)
}

func TestComputeCompletedRefundReducesEffectiveReceipt(t *testing.T) {
	got, err := Compute(Terms{
		BaseChargeVND:      85_000,
		OriginalPaymentVND: 85_000,
		CompletedRefundVND: 25_000,
	})
	require.NoError(t, err)
	assert.Equal(t, int64(85_000), got.ValidPaymentVND)
	assert.Equal(t, int64(60_000), got.EffectiveReceivedVND)
	assert.Equal(t, int64(25_000), got.BalanceVND)
	assert.Equal(t, int64(0), got.PendingRefundVND)
}

// A pending Manual QR Refund is not completed money movement, so it is not an
// input: effective receipt still exceeds the charge and the excess stays owed
// back until staff confirm the outbound transfer.
func TestComputePendingRefundDoesNotReduceReceipt(t *testing.T) {
	got, err := Compute(Terms{
		BaseChargeVND:      85_000,
		LiveAdjustmentVND:  35_000,
		OriginalPaymentVND: 85_000,
		CompletedRefundVND: 0,
	})
	require.NoError(t, err)
	assert.Equal(t, int64(50_000), got.ChargeVND)
	assert.Equal(t, int64(85_000), got.EffectiveReceivedVND)
	assert.Equal(t, int64(0), got.BalanceVND)
	assert.Equal(t, int64(35_000), got.PendingRefundVND)
}

// A completed Refund that resolves the excess clears the pending obligation
// and leaves the Check settled with a zero balance.
func TestComputeCompletedRefundResolvesPendingRefund(t *testing.T) {
	got, err := Compute(Terms{
		BaseChargeVND:      85_000,
		LiveAdjustmentVND:  35_000,
		OriginalPaymentVND: 85_000,
		CompletedRefundVND: 35_000,
	})
	require.NoError(t, err)
	assert.Equal(t, int64(0), got.BalanceVND)
	assert.Equal(t, int64(0), got.PendingRefundVND)
}

// A zero-charge Check whose money has not left yet owes the whole receipt.
func TestComputeZeroChargeOwesWholeReceipt(t *testing.T) {
	got, err := Compute(Terms{
		BaseChargeVND:      25_000,
		LiveAdjustmentVND:  25_000,
		OriginalPaymentVND: 25_000,
	})
	require.NoError(t, err)
	assert.Equal(t, int64(0), got.ChargeVND)
	assert.Equal(t, int64(25_000), got.EffectiveReceivedVND)
	assert.Equal(t, int64(0), got.BalanceVND)
	assert.Equal(t, int64(25_000), got.PendingRefundVND)
}

func TestComputeRejectsNegativeEffectiveReceipt(t *testing.T) {
	_, err := Compute(Terms{
		BaseChargeVND:      85_000,
		OriginalPaymentVND: 10_000,
		CompletedRefundVND: 20_000,
	})
	require.ErrorIs(t, err, ErrInvariant,
		"more money cannot have been refunded than was validly received")
}

func TestComputeRejectsUnderflowingInputs(t *testing.T) {
	cases := map[string]Terms{
		"live adjustments above the base charge": {
			BaseChargeVND:     25_000,
			LiveAdjustmentVND: 30_000,
		},
		"voids above the original payments": {
			BaseChargeVND:      25_000,
			OriginalPaymentVND: 10_000,
			VoidedPaymentVND:   15_000,
		},
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := Compute(in)
			require.ErrorIs(t, err, ErrInvariant)
		})
	}
}

func TestComputeRejectsNegativeInputs(t *testing.T) {
	cases := map[string]Terms{
		"negative base charge":      {BaseChargeVND: -1},
		"negative live adjustment":  {BaseChargeVND: 1, LiveAdjustmentVND: -1},
		"negative original payment": {BaseChargeVND: 1, OriginalPaymentVND: -1},
		"negative voided payment":   {BaseChargeVND: 1, OriginalPaymentVND: 1, VoidedPaymentVND: -1},
		"negative completed refund": {BaseChargeVND: 1, OriginalPaymentVND: 1, CompletedRefundVND: -1},
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := Compute(in)
			require.ErrorIs(t, err, ErrInvariant)
		})
	}
}

// int64's own bounds are not a business ceiling, but the guarded subtractions
// must not wrap at them either.
func TestComputeBoundaryAmounts(t *testing.T) {
	t.Run("the maximum amount survives both subtractions", func(t *testing.T) {
		got, err := Compute(Terms{
			BaseChargeVND:      math.MaxInt64,
			OriginalPaymentVND: math.MaxInt64,
		})
		require.NoError(t, err)
		assert.Equal(t, int64(math.MaxInt64), got.ChargeVND)
		assert.Equal(t, int64(math.MaxInt64), got.EffectiveReceivedVND)
		assert.Equal(t, int64(0), got.BalanceVND)
		assert.Equal(t, int64(0), got.PendingRefundVND)
	})

	t.Run("a zero charge keeps the maximum receipt owed", func(t *testing.T) {
		got, err := Compute(Terms{
			BaseChargeVND:      0,
			OriginalPaymentVND: math.MaxInt64,
		})
		require.NoError(t, err)
		assert.Equal(t, int64(math.MaxInt64), got.PendingRefundVND)
	})
}

func TestComputeSubtractsDiscounts(t *testing.T) {
	got, err := Compute(Terms{
		BaseChargeVND:      200_000,
		DiscountVND:        38_000,
		LiveAdjustmentVND:  90_000,
		OriginalPaymentVND: 162_000,
	})
	require.NoError(t, err)
	assert.Equal(t, int64(72_000), got.ChargeVND)
	assert.Equal(t, int64(90_000), got.PendingRefundVND)
}

func TestComputeRejectsImpossibleDiscounts(t *testing.T) {
	for name, in := range map[string]Terms{
		"negative":                  {BaseChargeVND: 10, DiscountVND: -1},
		"above base":                {BaseChargeVND: 10, DiscountVND: 11},
		"above base with adjusting": {BaseChargeVND: 10, DiscountVND: 6, LiveAdjustmentVND: 5},
		"overflowing": {BaseChargeVND: 10, DiscountVND: math.MaxInt64,
			LiveAdjustmentVND: 5},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Compute(in)
			require.ErrorIs(t, err, ErrInvariant)
		})
	}
}
