package inventory_test

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/inventory"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func f64Ptr(v float64) *float64 { return &v }

func TestValidateOccurredAt(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

	got, err := inventory.ValidateOccurredAt(nil, now)
	require.NoError(t, err)
	assert.Equal(t, now, got)

	edge := now.Add(-inventory.MaxReceiptBackdate)
	got, err = inventory.ValidateOccurredAt(&edge, now)
	require.NoError(t, err)
	assert.Equal(t, edge, got)

	tooOld := edge.Add(-time.Second)
	_, err = inventory.ValidateOccurredAt(&tooOld, now)
	assert.ErrorIs(t, err, inventory.ErrInvalidOccurredAt)

	future := now.Add(time.Second)
	_, err = inventory.ValidateOccurredAt(&future, now)
	assert.ErrorIs(t, err, inventory.ErrInvalidOccurredAt)
}

func TestValidateBatches(t *testing.T) {
	got, err := inventory.ValidateBatches(1.5)
	require.NoError(t, err)
	assert.Equal(t, 1.5, got)

	_, err = inventory.ValidateBatches(0.0004)
	assert.ErrorIs(t, err, inventory.ErrInvalidBatches)

	got, err = inventory.ValidateBatches(100)
	require.NoError(t, err)
	assert.Equal(t, 100.0, got)

	_, err = inventory.ValidateBatches(100.001)
	assert.ErrorIs(t, err, inventory.ErrInvalidBatches)

	_, err = inventory.ValidateBatches(-1)
	assert.ErrorIs(t, err, inventory.ErrInvalidBatches)
}

func TestNormalizeNote(t *testing.T) {
	got, err := inventory.NormalizeNote(strPtr("  chợ   Bà Chiểu "), false)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, "chợ Bà Chiểu", *got)

	got, err = inventory.NormalizeNote(strPtr("   "), false)
	require.NoError(t, err)
	assert.Nil(t, got)

	_, err = inventory.NormalizeNote(strPtr("   "), true)
	assert.ErrorIs(t, err, inventory.ErrInvalidNote)

	_, err = inventory.NormalizeNote(nil, true)
	assert.ErrorIs(t, err, inventory.ErrInvalidNote)

	got, err = inventory.NormalizeNote(nil, false)
	require.NoError(t, err)
	assert.Nil(t, got)

	atLimit := strings.Repeat("ế", inventory.MaxNoteLength)
	got, err = inventory.NormalizeNote(&atLimit, true)
	require.NoError(t, err)
	assert.Equal(t, atLimit, *got)

	tooLong := strings.Repeat("ế", inventory.MaxNoteLength+1)
	_, err = inventory.NormalizeNote(&tooLong, false)
	assert.ErrorIs(t, err, inventory.ErrInvalidNote)
}

func TestNoteRequired(t *testing.T) {
	assert.True(t, inventory.NoteRequired(inventory.ReasonCorrection))
	assert.True(t, inventory.NoteRequired(inventory.ReasonOther))
	assert.False(t, inventory.NoteRequired(inventory.ReasonOpening))
	assert.False(t, inventory.NoteRequired(inventory.ReasonDamaged))
	assert.False(t, inventory.NoteRequired(inventory.ReasonExpired))
}

func TestValidateAdjustmentInput(t *testing.T) {
	assert.ErrorIs(t, inventory.ValidateAdjustmentInput(inventory.ModeDelta, inventory.ReasonDamaged, 0), inventory.ErrInvalidQuantity)
	assert.ErrorIs(t, inventory.ValidateAdjustmentInput(inventory.ModeDelta, inventory.ReasonDamaged, 0.0004), inventory.ErrInvalidQuantity)
	assert.NoError(t, inventory.ValidateAdjustmentInput(inventory.ModeDelta, inventory.ReasonDamaged, -5))
	assert.NoError(t, inventory.ValidateAdjustmentInput(inventory.ModeSet, inventory.ReasonOpening, 0))
	assert.ErrorIs(t, inventory.ValidateAdjustmentInput(inventory.ModeSet, inventory.ReasonOpening, -1), inventory.ErrInvalidQuantity)
	assert.ErrorIs(t, inventory.ValidateAdjustmentInput("ADD", inventory.ReasonOpening, 1), inventory.ErrInvalidAdjustment)
	assert.ErrorIs(t, inventory.ValidateAdjustmentInput(inventory.ModeDelta, "LOST", 1), inventory.ErrInvalidAdjustment)
	assert.ErrorIs(t, inventory.ValidateAdjustmentInput(inventory.ModeDelta, inventory.ReasonOther, inventory.MaxStockQuantity+1), inventory.ErrInvalidQuantity)
	assert.ErrorIs(t, inventory.ValidateAdjustmentInput(inventory.ModeDelta, inventory.ReasonOther, -inventory.MaxStockQuantity-1), inventory.ErrInvalidQuantity)
	assert.NoError(t, inventory.ValidateAdjustmentInput(inventory.ModeSet, inventory.ReasonOther, inventory.MaxStockQuantity))
}

func TestRunningBalance(t *testing.T) {
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	entries := []inventory.StockEntry{
		{At: at, Kind: "RECEIPT", RefID: uuid.New(), Quantity: 1000},
		{At: at.Add(time.Hour), Kind: "SALES_DAY", RefID: uuid.New(), Quantity: -40},
		{At: at.Add(2 * time.Hour), Kind: "RECEIPT", RefID: uuid.New(), Quantity: 500, Voided: true},
		{At: at.Add(3 * time.Hour), Kind: "ADJUSTMENT_SET", RefID: uuid.New(), Quantity: 800, IsSet: true},
		{At: at.Add(4 * time.Hour), Kind: "SALES_DAY", RefID: uuid.New(), Quantity: -40},
	}
	balances, closing := inventory.RunningBalance(nil, entries)
	require.Len(t, balances, 5)
	want := []float64{1000, 960, 960, 800, 760}
	for i, w := range want {
		require.NotNil(t, balances[i], "entry %d", i)
		assert.Equal(t, w, *balances[i], "entry %d", i)
	}
	require.NotNil(t, closing)
	assert.Equal(t, 760.0, *closing)
}

func TestRunningBalanceVoidedFirstKeepsNil(t *testing.T) {
	entries := []inventory.StockEntry{
		{Kind: "RECEIPT", Quantity: 500, Voided: true},
		{Kind: "RECEIPT", Quantity: 10},
	}
	balances, closing := inventory.RunningBalance(nil, entries)
	assert.Nil(t, balances[0])
	require.NotNil(t, balances[1])
	assert.Equal(t, 10.0, *balances[1])
	assert.Equal(t, 10.0, *closing)
}

func TestRunningBalanceWithOpeningAndRounding(t *testing.T) {
	entries := []inventory.StockEntry{{Kind: "RECEIPT", Quantity: 0.1}, {Kind: "RECEIPT", Quantity: 0.2}}
	balances, closing := inventory.RunningBalance(f64Ptr(1), entries)
	assert.Equal(t, 1.1, *balances[0])
	assert.Equal(t, 1.3, *balances[1])
	assert.Equal(t, 1.3, *closing)
}

func TestRunningBalanceEmpty(t *testing.T) {
	balances, closing := inventory.RunningBalance(f64Ptr(5), nil)
	assert.Empty(t, balances)
	require.NotNil(t, closing)
	assert.Equal(t, 5.0, *closing)

	_, closing = inventory.RunningBalance(nil, nil)
	assert.Nil(t, closing)
}

func TestRunningBalanceDoesNotMutateOpening(t *testing.T) {
	opening := f64Ptr(5)
	inventory.RunningBalance(opening, []inventory.StockEntry{{Kind: "RECEIPT", Quantity: 3}})
	assert.Equal(t, 5.0, *opening)
}

func TestRunningBalanceNeverReturnsNegativeZero(t *testing.T) {
	entries := []inventory.StockEntry{
		{Kind: "RECEIPT", Quantity: 5},
		{Kind: "ADJUSTMENT_DELTA", Quantity: -5},
		{Kind: "ADJUSTMENT_SET", Quantity: math.Copysign(0, -1), IsSet: true},
		{Kind: "SALES_DAY", Quantity: -0.0004},
	}
	balances, closing := inventory.RunningBalance(f64Ptr(math.Copysign(0, -1)), entries)
	for i, b := range balances {
		require.NotNil(t, b, "entry %d", i)
		assert.False(t, math.Signbit(*b), "entry %d must not be -0", i)
	}
	require.NotNil(t, closing)
	assert.False(t, math.Signbit(*closing))
}
