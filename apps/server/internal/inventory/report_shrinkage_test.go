package inventory

import (
	"database/sql"
	"encoding/json"
	"math"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildShrinkageUnifiedWasteAndAdjustments(t *testing.T) {
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC)

	milkID := uuid.New()
	coffeeID := uuid.New()
	cakeID := uuid.New()
	uncostedID := uuid.New()
	alphaTieID := uuid.New()
	betaTieID := uuid.New()

	book := NewBook()
	book.Ingredients[milkID] = Ingredient{ID: milkID, Name: "Sữa tươi", Kind: KindRaw, StockUnit: "ml"}
	book.Ingredients[coffeeID] = Ingredient{ID: coffeeID, Name: "Cà phê hạt", Kind: KindRaw, StockUnit: "g"}
	book.Ingredients[cakeID] = Ingredient{ID: cakeID, Name: "Bánh croissant", Kind: KindRaw, StockUnit: "piece"}
	book.Ingredients[uncostedID] = Ingredient{ID: uncostedID, Name: "Trà chưa giá", Kind: KindRaw, StockUnit: "g"}
	book.Ingredients[alphaTieID] = Ingredient{ID: alphaTieID, Name: "alpha", Kind: KindRaw, StockUnit: "g"}
	book.Ingredients[betaTieID] = Ingredient{ID: betaTieID, Name: "Beta", Kind: KindRaw, StockUnit: "g"}
	book.RawCosts[milkID] = 35
	book.RawCosts[coffeeID] = 300
	book.RawCosts[cakeID] = 15000
	book.RawCosts[alphaTieID] = 100
	book.RawCosts[betaTieID] = 100

	got := buildShrinkage(shrinkageInput{
		From:            from,
		To:              to,
		Book:            book,
		WastedUnitCount: 3,
		BrewWasteRows: []sqlc.InventoryReportBrewWasteByIngredientRow{
			{IngredientID: milkID, IngredientName: "Sữa tươi", StockUnitCode: "ml", WastedQty: 400, WasteCostVnd: 14000, UncostedLines: 0},
			{IngredientID: uncostedID, IngredientName: "Trà chưa giá", StockUnitCode: "g", WastedQty: 20, WasteCostVnd: 0, UncostedLines: 1},
		},
		Adjustments: []sqlc.InventoryReportShrinkageAdjustmentsRow{
			// Milk damaged: -200ml * 35 = -7,000 VND (merges with brew waste 14,000 -> total loss 21,000)
			{
				ID: uuid.New(), RecordedAt: from.Add(5 * time.Hour),
				IngredientID: milkID, IngredientName: "Sữa tươi", StockUnitCode: "ml",
				Mode: ModeDelta, Reason: ReasonDamaged, Note: sql.NullString{String: "Đổ bình", Valid: true},
				StockDelta: -200, ActorName: "Quản lý A",
			},
			// Cake expired: -2 piece * 15,000 = -30,000 VND
			{
				ID: uuid.New(), RecordedAt: from.Add(4 * time.Hour),
				IngredientID: cakeID, IngredientName: "Bánh croissant", StockUnitCode: "piece",
				Mode: ModeDelta, Reason: ReasonExpired, Note: sql.NullString{},
				StockDelta: -2, ActorName: "Quản lý A",
			},
			// Coffee correction negative: -50g * 300 = -15,000 VND
			{
				ID: uuid.New(), RecordedAt: from.Add(3 * time.Hour),
				IngredientID: coffeeID, IngredientName: "Cà phê hạt", StockUnitCode: "g",
				Mode: ModeSet, Reason: ReasonCorrection, Note: sql.NullString{String: "Kiểm kê cuối ngày", Valid: true},
				StockDelta: -50, ActorName: "Quản lý B",
			},
			// Milk correction positive (surplus): +100ml * 35 = +3,500 VND
			{
				ID: uuid.New(), RecordedAt: from.Add(2 * time.Hour),
				IngredientID: milkID, IngredientName: "Sữa tươi", StockUnitCode: "ml",
				Mode: ModeDelta, Reason: ReasonCorrection, Note: sql.NullString{String: "Thừa kiểm kê", Valid: true},
				StockDelta: 100, ActorName: "Quản lý B",
			},
			// Uncosted OTHER negative: -30g, no cost -> uncosted_count++
			{
				ID: uuid.New(), RecordedAt: from.Add(1 * time.Hour),
				IngredientID: uncostedID, IngredientName: "Trà chưa giá", StockUnitCode: "g",
				Mode: ModeDelta, Reason: ReasonOther, Note: sql.NullString{String: "Khác", Valid: true},
				StockDelta: -30, ActorName: "Quản lý A",
			},
			// Tie-breaker test: alpha and Beta both lose 1,000 VND -> alpha before Beta (case-insensitive)
			{
				ID: uuid.New(), RecordedAt: from.Add(30 * time.Minute),
				IngredientID: betaTieID, IngredientName: "Beta", StockUnitCode: "g",
				Mode: ModeDelta, Reason: ReasonOther, Note: sql.NullString{String: "Tie B", Valid: true},
				StockDelta: -10, ActorName: "Quản lý A",
			},
			{
				ID: uuid.New(), RecordedAt: from.Add(20 * time.Minute),
				IngredientID: alphaTieID, IngredientName: "alpha", StockUnitCode: "g",
				Mode: ModeDelta, Reason: ReasonOther, Note: sql.NullString{String: "Tie A", Valid: true},
				StockDelta: -10, ActorName: "Quản lý A",
			},
			// Defensive guard: OPENING and 0 delta must be ignored even if passed in
			{
				ID: uuid.New(), RecordedAt: from.Add(10 * time.Minute),
				IngredientID: coffeeID, IngredientName: "Cà phê hạt", StockUnitCode: "g",
				Mode: ModeSet, Reason: ReasonOpening, StockDelta: 5000, ActorName: "Quản lý A",
			},
			{
				ID: uuid.New(), RecordedAt: from.Add(5 * time.Minute),
				IngredientID: coffeeID, IngredientName: "Cà phê hạt", StockUnitCode: "g",
				Mode: ModeSet, Reason: ReasonCorrection, StockDelta: 0, ActorName: "Quản lý A",
			},
		},
	})

	// Summary checks
	assert.Equal(t, 14000.0, got.Summary.BrewWasteCostVND)
	assert.Equal(t, int64(3), got.Summary.WastedUnitCount)
	assert.Equal(t, 7000.0, got.Summary.DamagedLossValueVND)
	assert.Equal(t, 30000.0, got.Summary.ExpiredLossValueVND)
	assert.Equal(t, 17000.0, got.Summary.OtherLossValueVND) // 15000 (coffee CORRECTION) + 1000 (beta OTHER) + 1000 (alpha OTHER)
	assert.Equal(t, 3500.0, got.Summary.AdjustmentGainValueVND)
	assert.Equal(t, 68000.0, got.Summary.TotalLossValueVND) // 14000 + 7000 + 30000 + 17000 (gain NOT subtracted)
	assert.Equal(t, int64(7), got.Summary.AdjustmentEntryCount)
	assert.Equal(t, int64(2), got.Summary.UncostedEntriesCount) // 1 brew waste + 1 uncosted adjustment
	assert.False(t, got.AdjustmentsTruncated)

	// ByReason fixed order: WASTED, DAMAGED, EXPIRED, CORRECTION, OTHER
	require.Len(t, got.ByReason, 5)
	assert.Equal(t, []string{"WASTED", "DAMAGED", "EXPIRED", "CORRECTION", "OTHER"}, []string{
		got.ByReason[0].Reason, got.ByReason[1].Reason, got.ByReason[2].Reason, got.ByReason[3].Reason, got.ByReason[4].Reason,
	})
	// WASTED
	assert.Equal(t, int64(3), got.ByReason[0].EntryCount)
	assert.Equal(t, int64(3), got.ByReason[0].NegativeCount)
	assert.Equal(t, int64(0), got.ByReason[0].PositiveCount)
	assert.Equal(t, 14000.0, got.ByReason[0].LossValueVND)
	assert.Equal(t, 0.0, got.ByReason[0].GainValueVND)
	assert.Equal(t, -14000.0, got.ByReason[0].NetValueVND)
	assert.Equal(t, int64(1), got.ByReason[0].UncostedCount)
	// DAMAGED
	assert.Equal(t, int64(1), got.ByReason[1].EntryCount)
	assert.Equal(t, 7000.0, got.ByReason[1].LossValueVND)
	assert.Equal(t, -7000.0, got.ByReason[1].NetValueVND)
	// EXPIRED
	assert.Equal(t, int64(1), got.ByReason[2].EntryCount)
	assert.Equal(t, 30000.0, got.ByReason[2].LossValueVND)
	assert.Equal(t, -30000.0, got.ByReason[2].NetValueVND)
	// CORRECTION: 1 negative (-15000) + 1 positive (+3500) -> net -11500
	assert.Equal(t, int64(2), got.ByReason[3].EntryCount)
	assert.Equal(t, int64(1), got.ByReason[3].NegativeCount)
	assert.Equal(t, int64(1), got.ByReason[3].PositiveCount)
	assert.Equal(t, 15000.0, got.ByReason[3].LossValueVND)
	assert.Equal(t, 3500.0, got.ByReason[3].GainValueVND)
	assert.Equal(t, -11500.0, got.ByReason[3].NetValueVND)
	// OTHER: 3 negative (2 costed totaling 2000 + 1 uncosted)
	assert.Equal(t, int64(3), got.ByReason[4].EntryCount)
	assert.Equal(t, int64(3), got.ByReason[4].NegativeCount)
	assert.Equal(t, 2000.0, got.ByReason[4].LossValueVND)
	assert.Equal(t, int64(1), got.ByReason[4].UncostedCount)

	// ByIngredient sorted by TotalLossValueVND DESC, then strings.ToLower(IngredientName) ASC:
	// 1. Bánh croissant (30,000)
	// 2. Sữa tươi (21,000 = 14,000 waste + 7,000 damaged; gain 3,500)
	// 3. Cà phê hạt (15,000)
	// 4. alpha (1,000)
	// 5. Beta (1,000)
	// 6. Trà chưa giá (0)
	require.Len(t, got.ByIngredient, 6)
	assert.Equal(t, "Bánh croissant", got.ByIngredient[0].IngredientName)
	assert.Equal(t, 30000.0, got.ByIngredient[0].TotalLossValueVND)

	milk := got.ByIngredient[1]
	assert.Equal(t, "Sữa tươi", milk.IngredientName)
	require.NotNil(t, milk.UnitCostVND)
	assert.Equal(t, 35.0, *milk.UnitCostVND)
	assert.Equal(t, 400.0, milk.BrewWasteQty)
	assert.Equal(t, 14000.0, milk.BrewWasteCostVND)
	assert.Equal(t, 200.0, milk.DamagedQty)
	assert.Equal(t, 100.0, milk.GainQty)
	assert.Equal(t, 7000.0, milk.AdjustmentLossValueVND)
	assert.Equal(t, 3500.0, milk.AdjustmentGainValueVND)
	assert.Equal(t, 21000.0, milk.TotalLossValueVND)

	assert.Equal(t, "Cà phê hạt", got.ByIngredient[2].IngredientName)
	assert.Equal(t, "alpha", got.ByIngredient[3].IngredientName)
	assert.Equal(t, "Beta", got.ByIngredient[4].IngredientName)
	assert.Equal(t, "Trà chưa giá", got.ByIngredient[5].IngredientName)
	assert.Nil(t, got.ByIngredient[5].UnitCostVND)

	// Adjustments audit log checks
	require.Len(t, got.Adjustments, 7)
	require.NotNil(t, got.Adjustments[0].Note)
	assert.Equal(t, "Đổ bình", *got.Adjustments[0].Note)
	require.NotNil(t, got.Adjustments[0].EstimatedValueVND)
	assert.Equal(t, -7000.0, *got.Adjustments[0].EstimatedValueVND)

	assert.Nil(t, got.Adjustments[1].Note)
	require.NotNil(t, got.Adjustments[1].EstimatedValueVND)
	assert.Equal(t, -30000.0, *got.Adjustments[1].EstimatedValueVND)

	// Gain row has positive EstimatedValueVND
	require.NotNil(t, got.Adjustments[3].EstimatedValueVND)
	assert.Equal(t, 3500.0, *got.Adjustments[3].EstimatedValueVND)

	// Uncosted adjustment has nil EstimatedValueVND
	assert.Nil(t, got.Adjustments[4].EstimatedValueVND)
}

func TestBuildShrinkageTruncation205To200(t *testing.T) {
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC)

	ingID := uuid.New()
	book := NewBook()
	book.Ingredients[ingID] = Ingredient{ID: ingID, Name: "Cà phê", Kind: KindRaw, StockUnit: "g"}
	book.RawCosts[ingID] = 100

	adjs := make([]sqlc.InventoryReportShrinkageAdjustmentsRow, 205)
	for i := range adjs {
		adjs[i] = sqlc.InventoryReportShrinkageAdjustmentsRow{
			ID:             uuid.New(),
			RecordedAt:     to.Add(-time.Duration(i+1) * time.Minute),
			IngredientID:   ingID,
			IngredientName: "Cà phê",
			StockUnitCode:  "g",
			Mode:           ModeDelta,
			Reason:         ReasonDamaged,
			StockDelta:     -10,
			ActorName:      "Quản lý",
		}
	}

	got := buildShrinkage(shrinkageInput{
		From:        from,
		To:          to,
		Book:        book,
		Adjustments: adjs,
	})

	assert.True(t, got.AdjustmentsTruncated)
	assert.Len(t, got.Adjustments, 200, "log capped at 200 rows")
	assert.Equal(t, int64(205), got.Summary.AdjustmentEntryCount, "totals count all 205 rows")
	assert.Equal(t, 205000.0, got.Summary.DamagedLossValueVND, "loss totals cover all 205 rows")
	assert.Equal(t, 205000.0, got.Summary.TotalLossValueVND)
	require.Len(t, got.ByIngredient, 1)
	assert.Equal(t, 2050.0, got.ByIngredient[0].DamagedQty)
	assert.Equal(t, int64(205), got.ByReason[1].EntryCount)
}

func TestBuildShrinkageEmptyAndNoNegativeZero(t *testing.T) {
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)

	got := buildShrinkage(shrinkageInput{From: from, To: to})
	require.Len(t, got.ByReason, 5)
	for _, r := range got.ByReason {
		assert.False(t, math.Signbit(r.NetValueVND), "reason %s must not emit -0", r.Reason)
	}
	require.NotNil(t, got.ByIngredient)
	assert.Empty(t, got.ByIngredient)
	require.NotNil(t, got.Adjustments)
	assert.Empty(t, got.Adjustments)
	require.NotNil(t, got.DisabledIntervals)
	assert.Empty(t, got.DisabledIntervals)
	assert.False(t, got.AdjustmentsTruncated)

	raw, err := json.Marshal(got)
	require.NoError(t, err)
	assert.Contains(t, string(raw), `"by_ingredient":[]`)
	assert.Contains(t, string(raw), `"adjustments":[]`)
	assert.Contains(t, string(raw), `"disabled_intervals":[]`)
	assert.NotContains(t, string(raw), ":-0")
}
