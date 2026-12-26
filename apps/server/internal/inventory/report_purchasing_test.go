package inventory

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildPurchasingSummaryDailyAndPriceChanges(t *testing.T) {
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC)

	milkID := uuid.New()
	coffeeID := uuid.New()
	teaID := uuid.New()
	zeroPriorID := uuid.New()

	got := buildPurchasing(purchasingInput{
		From: from,
		To:   to,
		Summary: sqlc.InventoryReportPurchasingSummaryRow{
			ReceiptCount:      6,
			LineCount:         18,
			UniqueIngredients: 4,
			TotalSpendVnd:     8900000,
		},
		Voided: sqlc.InventoryReportPurchasingVoidedRow{
			VoidedReceiptCount: 2,
			VoidedAmountVnd:    450000,
		},
		Daily: []sqlc.InventoryReportPurchasingDailyRow{
			{Day: time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC), ReceiptCount: 2, SpendVnd: 3400000},
			{Day: time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC), ReceiptCount: 4, SpendVnd: 5500000},
		},
		Ingredients: []sqlc.InventoryReportPurchasingByIngredientRow{
			{
				IngredientID:   milkID,
				IngredientName: "Sữa tươi không đường",
				StockUnitCode:  "ml",
				Retired:        false,
				ReceiptCount:   4,
				TotalStockQty:  48000,
				TotalSpendVnd:  1680000,
				MinUnitCost:    34,
				MaxUnitCost:    36,
				LatestUnitCost: 36,
			},
			{
				IngredientID:   coffeeID,
				IngredientName: "Cà phê hạt",
				StockUnitCode:  "g",
				Retired:        false,
				ReceiptCount:   2,
				TotalStockQty:  20000,
				TotalSpendVnd:  6000000,
				MinUnitCost:    290,
				MaxUnitCost:    310,
				LatestUnitCost: 290,
			},
			{
				IngredientID:   teaID,
				IngredientName: "Trà ô long",
				StockUnitCode:  "g",
				Retired:        true,
				ReceiptCount:   1,
				TotalStockQty:  3000,
				TotalSpendVnd:  1200000,
				MinUnitCost:    400,
				MaxUnitCost:    400,
				LatestUnitCost: 400,
			},
			{
				IngredientID:   zeroPriorID,
				IngredientName: "Muối",
				StockUnitCode:  "g",
				Retired:        false,
				ReceiptCount:   1,
				TotalStockQty:  1000,
				TotalSpendVnd:  20000,
				MinUnitCost:    20,
				MaxUnitCost:    20,
				LatestUnitCost: 20,
			},
		},
		PriorCosts: []sqlc.InventoryReportPurchasingPriorCostsRow{
			{IngredientID: milkID, PriorUnitCost: 34},      // (36-34)/34*100 = +5.882 -> 5.9
			{IngredientID: coffeeID, PriorUnitCost: 320},   // (290-320)/320*100 = -9.375 -> -9.4
			{IngredientID: zeroPriorID, PriorUnitCost: 0},  // prior <= 0 -> price_change_pct nil
			// teaID absent -> prev_unit_cost_vnd nil, price_change_pct nil
		},
	})

	// Summary: 8900000 / 6 = 1483333.333... -> 1483333
	assert.Equal(t, int64(8900000), got.Summary.TotalSpendVND)
	assert.Equal(t, int64(6), got.Summary.ReceiptCount)
	assert.Equal(t, int64(18), got.Summary.LineCount)
	assert.Equal(t, int64(4), got.Summary.UniqueIngredients)
	assert.Equal(t, int64(1483333), got.Summary.AvgReceiptVND)
	assert.Equal(t, int64(2), got.Summary.VoidedReceiptCount)
	assert.Equal(t, int64(450000), got.Summary.VoidedAmountVND)

	// Daily
	require.Len(t, got.Daily, 2)
	assert.Equal(t, "2026-12-20", got.Daily[0].Date)
	assert.Equal(t, int64(2), got.Daily[0].ReceiptCount)
	assert.Equal(t, int64(3400000), got.Daily[0].SpendVND)
	assert.Equal(t, "2026-12-22", got.Daily[1].Date)

	// Ingredients
	require.Len(t, got.Ingredients, 4)

	milk := got.Ingredients[0]
	assert.Equal(t, 35.0, milk.AvgUnitCostVND)
	require.NotNil(t, milk.SpendSharePct)
	assert.Equal(t, 18.9, *milk.SpendSharePct) // 1680000 / 8900000 * 100 = 18.876 -> 18.9
	require.NotNil(t, milk.PrevUnitCostVND)
	assert.Equal(t, 34.0, *milk.PrevUnitCostVND)
	require.NotNil(t, milk.PriceChangePct)
	assert.Equal(t, 5.9, *milk.PriceChangePct)

	coffee := got.Ingredients[1]
	assert.Equal(t, 300.0, coffee.AvgUnitCostVND)
	require.NotNil(t, coffee.PrevUnitCostVND)
	assert.Equal(t, 320.0, *coffee.PrevUnitCostVND)
	require.NotNil(t, coffee.PriceChangePct)
	assert.Equal(t, -9.4, *coffee.PriceChangePct)

	tea := got.Ingredients[2]
	assert.True(t, tea.Retired)
	assert.Nil(t, tea.PrevUnitCostVND)
	assert.Nil(t, tea.PriceChangePct)

	zeroPrior := got.Ingredients[3]
	require.NotNil(t, zeroPrior.PrevUnitCostVND)
	assert.Equal(t, 0.0, *zeroPrior.PrevUnitCostVND)
	assert.Nil(t, zeroPrior.PriceChangePct, "zero prior cost cannot divide")
}

func TestBuildPurchasingZeroReceiptsAndEmptySlices(t *testing.T) {
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)

	got := buildPurchasing(purchasingInput{
		From: from,
		To:   to,
		Summary: sqlc.InventoryReportPurchasingSummaryRow{
			ReceiptCount:  0,
			TotalSpendVnd: 0,
		},
		Voided: sqlc.InventoryReportPurchasingVoidedRow{
			VoidedReceiptCount: 1,
			VoidedAmountVnd:    100000,
		},
	})

	assert.Equal(t, int64(0), got.Summary.AvgReceiptVND)
	assert.Equal(t, int64(1), got.Summary.VoidedReceiptCount)
	assert.Equal(t, int64(100000), got.Summary.VoidedAmountVND)
	require.NotNil(t, got.Daily)
	assert.Empty(t, got.Daily)
	require.NotNil(t, got.Ingredients)
	assert.Empty(t, got.Ingredients)
	require.NotNil(t, got.DisabledIntervals)
	assert.Empty(t, got.DisabledIntervals)

	raw, err := json.Marshal(got)
	require.NoError(t, err)
	assert.Contains(t, string(raw), `"daily":[]`)
	assert.Contains(t, string(raw), `"ingredients":[]`)
	assert.Contains(t, string(raw), `"disabled_intervals":[]`)
	assert.NotContains(t, string(raw), ":-0")
}

func TestBuildPurchasingZeroTotalSpendHasNilSpendShare(t *testing.T) {
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)

	id := uuid.New()
	got := buildPurchasing(purchasingInput{
		From:    from,
		To:      to,
		Summary: sqlc.InventoryReportPurchasingSummaryRow{ReceiptCount: 1, LineCount: 1, UniqueIngredients: 1, TotalSpendVnd: 0},
		Ingredients: []sqlc.InventoryReportPurchasingByIngredientRow{
			{IngredientID: id, IngredientName: "Mẫu thử", StockUnitCode: "g", ReceiptCount: 1, TotalStockQty: 100, TotalSpendVnd: 0},
		},
	})
	require.Len(t, got.Ingredients, 1)
	assert.Nil(t, got.Ingredients[0].SpendSharePct)
	assert.Equal(t, 0.0, got.Ingredients[0].AvgUnitCostVND)
}
