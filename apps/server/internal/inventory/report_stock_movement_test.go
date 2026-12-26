package inventory

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/features"
	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildStockMovementValuationAndTotals(t *testing.T) {
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC)

	coffeeID := uuid.New()
	milkID := uuid.New()
	syrupID := uuid.New()
	sugarID := uuid.New()
	uncostedID := uuid.New()
	resetOnlyID := uuid.New()
	retiredID := uuid.New()

	ings := []sqlc.InventoryIngredient{
		{ID: coffeeID, Name: "Cà phê hạt", Kind: KindRaw, StockUnitCode: "g"},
		{ID: milkID, Name: "Sữa tươi", Kind: KindRaw, StockUnitCode: "ml"},
		{ID: syrupID, Name: "Siro đường", Kind: KindPrepared, StockUnitCode: "ml"},
		{ID: sugarID, Name: "Đường cát", Kind: KindRaw, StockUnitCode: "g"},
		{ID: uncostedID, Name: "Trà mới", Kind: KindRaw, StockUnitCode: "g"},
		{ID: resetOnlyID, Name: "Đá viên", Kind: KindRaw, StockUnitCode: "g"},
		{ID: retiredID, Name: "Bột cũ", Kind: KindRaw, StockUnitCode: "g", RetiredAt: sql.NullTime{Time: from.Add(-24 * time.Hour), Valid: true}},
	}

	book := NewBook()
	for _, ing := range ings {
		book.Ingredients[ing.ID] = Ingredient{
			ID: ing.ID, Name: ing.Name, Kind: ing.Kind, StockUnit: ing.StockUnitCode, Retired: ing.RetiredAt.Valid,
		}
	}
	book.RawCosts[coffeeID] = 320.0
	book.RawCosts[milkID] = 35.0
	book.RawCosts[sugarID] = 20.0
	book.RawCosts[resetOnlyID] = 5.0
	// Prepared syrup: 1000g sugar (20 VND/g = 20,000 VND) yields 1000ml -> 20 VND/ml
	book.Batches[syrupID] = Batch{
		Yield: 1000,
		Lines: []Line{{IngredientID: sugarID, StockQty: 1000}},
	}

	opening := map[uuid.UUID]StockLevel{
		coffeeID:    {IngredientID: coffeeID, Quantity: ptr(5000)},
		milkID:      {IngredientID: milkID, Quantity: ptr(-100)},  // negative opening -> nil value, not subtracted
		syrupID:     {IngredientID: syrupID, Quantity: ptr(500)},  // 500 * 20 = 10,000
		sugarID:     {IngredientID: sugarID, Quantity: ptr(2000)}, // 2000 * 20 = 40,000
		uncostedID:  {IngredientID: uncostedID, Quantity: ptr(100)},
		resetOnlyID: {IngredientID: resetOnlyID, Quantity: ptr(0)},
		retiredID:   {IngredientID: retiredID}, // untracked, no activity -> excluded from tracked & uncosted
	}
	closing := map[uuid.UUID]StockLevel{
		coffeeID:    {IngredientID: coffeeID, Quantity: ptr(6480)},  // 6480 * 320 = 2,073,600
		milkID:      {IngredientID: milkID, Quantity: ptr(-250)},    // negative closing -> nil value, not subtracted
		syrupID:     {IngredientID: syrupID, Quantity: ptr(1200)},   // 1200 * 20 = 24,000
		sugarID:     {IngredientID: sugarID, Quantity: ptr(1000)},   // 1000 * 20 = 20,000
		uncostedID:  {IngredientID: uncostedID, Quantity: ptr(100)}, // uncosted with positive stock
		resetOnlyID: {IngredientID: resetOnlyID, Quantity: ptr(0)},
		retiredID:   {IngredientID: retiredID},
	}

	got := buildStockMovement(stockMovementInput{
		From:          from,
		To:            to,
		Ingredients:   ings,
		OpeningLevels: opening,
		ClosingLevels: closing,
		Gaps:          map[uuid.UUID]bool{milkID: true},
		Book:          book,
		Receipts: []sqlc.InventoryReportReceiptMovementsRow{
			{IngredientID: coffeeID, StockQty: 10000, AmountVnd: 3200000},
		},
		ProdIn: []sqlc.InventoryReportProductionInMovementsRow{
			{IngredientID: syrupID, StockQty: 1000},
		},
		ProdOut: []sqlc.InventoryReportProductionOutMovementsRow{
			{IngredientID: sugarID, StockQty: 1000},
		},
		Sales: []sqlc.InventoryReportSaleMovementsRow{
			{IngredientID: coffeeID, StockQty: 8400, CostVnd: 2688000, UncostedLines: 0},
			{IngredientID: milkID, StockQty: 150, CostVnd: 5250.5, UncostedLines: 2},
			{IngredientID: syrupID, StockQty: 300, CostVnd: 6000, UncostedLines: 1},
		},
		Adjustments: []sqlc.InventoryReportAdjustmentMovementsRow{
			{IngredientID: coffeeID, NetQty: -120, SetCount: 0},
			{IngredientID: resetOnlyID, NetQty: 0, SetCount: 1},
		},
		DisabledIntervals: []features.Interval{{From: from, To: from.Add(time.Hour)}},
	})

	assert.True(t, got.From.Equal(from))
	assert.True(t, got.To.Equal(to))
	require.Len(t, got.DisabledIntervals, 1)
	require.Len(t, got.Rows, 7)

	// Coffee row
	coffee := got.Rows[0]
	assert.Equal(t, coffeeID, coffee.IngredientID)
	require.NotNil(t, coffee.OpeningQty)
	assert.Equal(t, 5000.0, *coffee.OpeningQty)
	assert.Equal(t, 10000.0, coffee.ReceiptInQty)
	assert.Equal(t, int64(3200000), coffee.ReceiptInValueVND)
	assert.Equal(t, 8400.0, coffee.SaleOutQty)
	assert.Equal(t, 2688000.0, coffee.SaleOutValueVND)
	assert.Equal(t, -120.0, coffee.AdjustmentNetQty)
	assert.Equal(t, int64(0), coffee.BaselineResetCount)
	require.NotNil(t, coffee.ClosingQty)
	assert.Equal(t, 6480.0, *coffee.ClosingQty)
	assert.False(t, coffee.ClosingNegative)
	require.NotNil(t, coffee.UnitCostVND)
	assert.Equal(t, 320.0, *coffee.UnitCostVND)
	require.NotNil(t, coffee.OpeningValueVND)
	assert.Equal(t, 1600000.0, *coffee.OpeningValueVND)
	require.NotNil(t, coffee.ClosingValueVND)
	assert.Equal(t, 2073600.0, *coffee.ClosingValueVND)
	assert.True(t, coffee.HasActivity)
	assert.False(t, coffee.FeatureGap)

	// Milk row: negative opening and negative closing -> nil valuation, not subtracted from totals
	milk := got.Rows[1]
	assert.True(t, milk.ClosingNegative)
	assert.Nil(t, milk.OpeningValueVND, "negative opening stock must not be valued")
	assert.Nil(t, milk.ClosingValueVND, "negative closing stock must not be valued")
	assert.True(t, milk.FeatureGap)
	assert.True(t, milk.HasActivity)

	// Syrup row: prepared ingredient derived unit cost
	syrup := got.Rows[2]
	assert.Equal(t, 1000.0, syrup.ProductionInQty)
	require.NotNil(t, syrup.UnitCostVND)
	assert.Equal(t, 20.0, *syrup.UnitCostVND)
	require.NotNil(t, syrup.OpeningValueVND)
	assert.Equal(t, 10000.0, *syrup.OpeningValueVND)
	require.NotNil(t, syrup.ClosingValueVND)
	assert.Equal(t, 24000.0, *syrup.ClosingValueVND)

	// Sugar row: production_out_qty
	sugar := got.Rows[3]
	assert.Equal(t, 1000.0, sugar.ProductionOutQty)
	assert.True(t, sugar.HasActivity)

	// Uncosted row: positive stock, no unit cost
	uncosted := got.Rows[4]
	assert.Nil(t, uncosted.UnitCostVND)
	assert.Nil(t, uncosted.OpeningValueVND)
	assert.Nil(t, uncosted.ClosingValueVND)
	assert.False(t, uncosted.HasActivity)

	// Reset-only row: zero delta, 1 SET baseline -> HasActivity true, zero stock -> nil values
	resetOnly := got.Rows[5]
	assert.Equal(t, int64(1), resetOnly.BaselineResetCount)
	assert.True(t, resetOnly.HasActivity)
	assert.Nil(t, resetOnly.OpeningValueVND, "zero stock has nil valuation")
	assert.Nil(t, resetOnly.ClosingValueVND, "zero stock has nil valuation")

	// Retired untracked row
	retired := got.Rows[6]
	assert.True(t, retired.Retired)
	assert.Nil(t, retired.OpeningQty)
	assert.Nil(t, retired.ClosingQty)
	assert.False(t, retired.HasActivity)

	// Totals: only positive valued rows summed
	// Opening: 1,600,000 (coffee) + 10,000 (syrup) + 40,000 (sugar) = 1,650,000
	// Closing: 2,073,600 (coffee) + 24,000 (syrup) + 20,000 (sugar) = 2,117,600
	assert.Equal(t, 1650000.0, got.Totals.OpeningValueVND)
	assert.Equal(t, int64(3200000), got.Totals.ReceiptInValueVND)
	assert.Equal(t, 2699250.5, got.Totals.SaleOutValueVND)
	assert.Equal(t, 2117600.0, got.Totals.ClosingValueVND)
	assert.Equal(t, int64(6), got.Totals.TrackedIngredientCount)
	assert.Equal(t, int64(1), got.Totals.NegativeStockCount)
	assert.Equal(t, int64(1), got.Totals.UncostedIngredientCount, "only uncostedID has positive stock/activity; retiredID is untracked & inactive")
	assert.Equal(t, int64(3), got.Totals.UncostedSaleLines)
}

func TestBuildStockMovementEmptyAndNonNilSlices(t *testing.T) {
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)

	got := buildStockMovement(stockMovementInput{From: from, To: to})
	require.NotNil(t, got.Rows)
	assert.Empty(t, got.Rows)
	require.NotNil(t, got.DisabledIntervals)
	assert.Empty(t, got.DisabledIntervals)

	raw, err := json.Marshal(got)
	require.NoError(t, err)
	assert.Contains(t, string(raw), `"rows":[]`)
	assert.Contains(t, string(raw), `"disabled_intervals":[]`)
}

func TestMapHTTPErrorInvalidSection(t *testing.T) {
	mapped := MapHTTPError(ErrInvalidSection)
	var coded *response.CodedError
	require.ErrorAs(t, mapped, &coded)
	assert.Equal(t, http.StatusBadRequest, coded.Status)
	assert.Equal(t, "INVALID_SECTION", coded.Code)
}

func TestBuildStockMovementReconciliationDelta(t *testing.T) {
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)

	stocktakeID := uuid.New()
	preReceiptID := uuid.New()
	balancedID := uuid.New()

	ings := []sqlc.InventoryIngredient{
		{ID: stocktakeID, Name: "Đường", Kind: KindRaw, StockUnitCode: "g"},
		{ID: preReceiptID, Name: "Sữa đặc", Kind: KindRaw, StockUnitCode: "ml"},
		{ID: balancedID, Name: "Cà phê", Kind: KindRaw, StockUnitCode: "g"},
	}

	got := buildStockMovement(stockMovementInput{
		From:        from,
		To:          to,
		Ingredients: ings,
		OpeningLevels: map[uuid.UUID]StockLevel{
			stocktakeID:  {IngredientID: stocktakeID},
			preReceiptID: {IngredientID: preReceiptID},
			balancedID:   {IngredientID: balancedID, Quantity: ptr(1000)},
		},
		ClosingLevels: map[uuid.UUID]StockLevel{
			// Sold 100g before SET 500 -> LoadStock returns 500, while movements add to 400 -> delta +100
			stocktakeID: {IngredientID: stocktakeID, Quantity: ptr(500)},
			// Sold 100ml before first receipt 500 -> LoadStock starts at first receipt (500) -> delta +100
			preReceiptID: {IngredientID: preReceiptID, Quantity: ptr(500)},
			balancedID:   {IngredientID: balancedID, Quantity: ptr(800)},
		},
		Receipts: []sqlc.InventoryReportReceiptMovementsRow{
			{IngredientID: preReceiptID, StockQty: 500, AmountVnd: 25000},
		},
		Sales: []sqlc.InventoryReportSaleMovementsRow{
			{IngredientID: stocktakeID, StockQty: 100},
			{IngredientID: preReceiptID, StockQty: 100},
			{IngredientID: balancedID, StockQty: 200},
		},
		Adjustments: []sqlc.InventoryReportAdjustmentMovementsRow{
			{IngredientID: stocktakeID, NetQty: 500, SetCount: 1},
		},
	})

	assert.Equal(t, int64(2), got.Totals.ReconciliationDeltaCount)
	assert.Equal(t, 100.0, got.Rows[0].ReconciliationDeltaQty)
	assert.Equal(t, 100.0, got.Rows[1].ReconciliationDeltaQty)
	assert.Equal(t, 0.0, got.Rows[2].ReconciliationDeltaQty)
}
