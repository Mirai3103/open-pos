package reports

import (
	"database/sql"
	"encoding/json"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildProductsResponse(t *testing.T) {
	period := PeriodQuery{
		From:            time.Date(2026, 12, 25, 17, 0, 0, 0, time.UTC),
		To:              time.Date(2026, 12, 26, 17, 0, 0, 0, time.UTC),
		TZOffsetMinutes: 420,
	}

	latteID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	espressoID := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	croissantID := uuid.MustParse("33333333-3333-3333-3333-333333333333")
	matchaID := uuid.MustParse("44444444-4444-4444-4444-444444444444")

	unitRows := []sqlc.ReportsGetProductUnitsBySizeRow{
		{
			MenuItemID:      latteID,
			CategoryName:    "Coffee",
			ItemName:        "Iced Latte",
			SizeName:        sql.NullString{String: "M", Valid: true},
			UnitsSold:       2,
			GrossRevenueVnd: 90_000,
			CompVnd:         0,
			NetRevenueVnd:   90_000,
		},
		{
			MenuItemID:      latteID,
			CategoryName:    "Coffee",
			ItemName:        "Iced Latte",
			SizeName:        sql.NullString{String: "L", Valid: true},
			UnitsSold:       3,
			GrossRevenueVnd: 165_000,
			CompVnd:         15_000,
			NetRevenueVnd:   150_000,
		},
		{
			MenuItemID:      espressoID,
			CategoryName:    "Coffee",
			ItemName:        "Espresso",
			SizeName:        sql.NullString{Valid: false},
			UnitsSold:       2,
			GrossRevenueVnd: 70_000,
			CompVnd:         10_000,
			NetRevenueVnd:   60_000,
		},
		{
			MenuItemID:      croissantID,
			CategoryName:    "Pastry",
			ItemName:        "Butter Croissant",
			SizeName:        sql.NullString{Valid: false},
			UnitsSold:       2,
			GrossRevenueVnd: 100_000,
			CompVnd:         0,
			NetRevenueVnd:   100_000,
		},
	}

	activeItems := []sqlc.ReportsListActiveMenuItemsRow{
		{MenuItemID: latteID, ItemName: "Iced Latte (Renamed)", CategoryName: "Coffee"},
		{MenuItemID: matchaID, ItemName: "Matcha Latte", CategoryName: "Tea"},
	}

	modifierRows := []sqlc.ReportsGetModifierSalesRow{
		{GroupName: "Ice", OptionName: "Less Ice", SelectionCount: 4, SurchargeTotalVnd: 0},
		{GroupName: "Topping", OptionName: "Oat Milk", SelectionCount: 2, SurchargeTotalVnd: 20_000},
		{GroupName: "Topping", OptionName: "Extra Shot", SelectionCount: 2, SurchargeTotalVnd: 30_000},
	}

	resp := buildProductsResponse(period, unitRows, activeItems, modifierRows)

	assert.Equal(t, period.From, resp.From)
	assert.Equal(t, period.To, resp.To)
	assert.Equal(t, 420, resp.TZOffsetMinutes)
	assert.Equal(t, int64(9), resp.TotalUnitsSold)
	assert.Equal(t, int64(400_000), resp.TotalNetRevenueVND)

	// Categories sorted by NetRevenueVND DESC, UnitsSold DESC, CategoryName ASC.
	require.Len(t, resp.Categories, 2)
	assert.Equal(t, "Coffee", resp.Categories[0].CategoryName)
	assert.Equal(t, int64(7), resp.Categories[0].UnitsSold)
	assert.Equal(t, int64(325_000), resp.Categories[0].GrossRevenueVND)
	assert.Equal(t, int64(25_000), resp.Categories[0].CompVND)
	assert.Equal(t, int64(300_000), resp.Categories[0].NetRevenueVND)
	require.NotNil(t, resp.Categories[0].SharePct)
	assert.Equal(t, 75.0, *resp.Categories[0].SharePct)

	assert.Equal(t, "Pastry", resp.Categories[1].CategoryName)
	assert.Equal(t, int64(2), resp.Categories[1].UnitsSold)
	assert.Equal(t, int64(100_000), resp.Categories[1].NetRevenueVND)
	require.NotNil(t, resp.Categories[1].SharePct)
	assert.Equal(t, 25.0, *resp.Categories[1].SharePct)

	// Items: Latte (240k), Croissant (100k), Espresso (60k), Matcha zero-mover (0k).
	// Renamed Latte is NOT appended as a zero-mover because latteID already sold.
	require.Len(t, resp.Items, 4)

	assert.Equal(t, latteID, resp.Items[0].MenuItemID)
	assert.Equal(t, int64(5), resp.Items[0].UnitsSold)
	assert.Equal(t, int64(255_000), resp.Items[0].GrossRevenueVND)
	assert.Equal(t, int64(15_000), resp.Items[0].CompVND)
	assert.Equal(t, int64(240_000), resp.Items[0].NetRevenueVND)
	require.NotNil(t, resp.Items[0].SharePct)
	assert.Equal(t, 60.0, *resp.Items[0].SharePct)
	require.Len(t, resp.Items[0].Sizes, 2)
	require.NotNil(t, resp.Items[0].Sizes[0].SizeName)
	assert.Equal(t, "L", *resp.Items[0].Sizes[0].SizeName)
	assert.Equal(t, int64(150_000), resp.Items[0].Sizes[0].NetRevenueVND)
	require.NotNil(t, resp.Items[0].Sizes[1].SizeName)
	assert.Equal(t, "M", *resp.Items[0].Sizes[1].SizeName)
	assert.Equal(t, int64(90_000), resp.Items[0].Sizes[1].NetRevenueVND)

	assert.Equal(t, croissantID, resp.Items[1].MenuItemID)
	assert.Equal(t, int64(100_000), resp.Items[1].NetRevenueVND)
	require.Len(t, resp.Items[1].Sizes, 1)
	assert.Nil(t, resp.Items[1].Sizes[0].SizeName)
	assert.Equal(t, int64(2), resp.Items[1].Sizes[0].UnitsSold)
	assert.Equal(t, int64(100_000), resp.Items[1].Sizes[0].NetRevenueVND)

	assert.Equal(t, espressoID, resp.Items[2].MenuItemID)
	assert.Equal(t, int64(60_000), resp.Items[2].NetRevenueVND)
	require.Len(t, resp.Items[2].Sizes, 1)
	assert.Nil(t, resp.Items[2].Sizes[0].SizeName)

	assert.Equal(t, matchaID, resp.Items[3].MenuItemID)
	assert.Equal(t, "Matcha Latte", resp.Items[3].ItemName)
	assert.Equal(t, "Tea", resp.Items[3].CategoryName)
	assert.Equal(t, int64(0), resp.Items[3].UnitsSold)
	assert.Equal(t, int64(0), resp.Items[3].NetRevenueVND)
	require.NotNil(t, resp.Items[3].SharePct)
	assert.Equal(t, 0.0, *resp.Items[3].SharePct)
	require.NotNil(t, resp.Items[3].Sizes)
	assert.Empty(t, resp.Items[3].Sizes)

	// Modifiers sorted by SelectionCount DESC, SurchargeTotalVND DESC.
	require.Len(t, resp.Modifiers, 3)
	assert.Equal(t, ModifierSalesRow{GroupName: "Ice", OptionName: "Less Ice", SelectionCount: 4, SurchargeTotalVND: 0}, resp.Modifiers[0])
	assert.Equal(t, ModifierSalesRow{GroupName: "Topping", OptionName: "Extra Shot", SelectionCount: 2, SurchargeTotalVND: 30_000}, resp.Modifiers[1])
	assert.Equal(t, ModifierSalesRow{GroupName: "Topping", OptionName: "Oat Milk", SelectionCount: 2, SurchargeTotalVND: 20_000}, resp.Modifiers[2])
}

func TestBuildProductsResponseZeroDenominatorAndEmptySlices(t *testing.T) {
	period := PeriodQuery{
		From:            time.Date(2026, 12, 25, 17, 0, 0, 0, time.UTC),
		To:              time.Date(2026, 12, 26, 17, 0, 0, 0, time.UTC),
		TZOffsetMinutes: 420,
	}

	t.Run("empty dataset produces non-nil slices", func(t *testing.T) {
		resp := buildProductsResponse(period, nil, nil, nil)
		require.NotNil(t, resp.Categories)
		require.NotNil(t, resp.Items)
		require.NotNil(t, resp.Modifiers)
		assert.Empty(t, resp.Categories)
		assert.Empty(t, resp.Items)
		assert.Empty(t, resp.Modifiers)

		raw, err := json.Marshal(resp)
		require.NoError(t, err)
		var decoded map[string]any
		require.NoError(t, json.Unmarshal(raw, &decoded))
		for _, key := range []string{"categories", "items", "modifiers"} {
			_, isSlice := decoded[key].([]any)
			assert.True(t, isSlice, "expected %s to serialize as JSON array", key)
		}
	})

	t.Run("fully comped sales yield nil share percentages", func(t *testing.T) {
		itemID := uuid.MustParse("55555555-5555-5555-5555-555555555555")
		resp := buildProductsResponse(period, []sqlc.ReportsGetProductUnitsBySizeRow{
			{
				MenuItemID:      itemID,
				CategoryName:    "Coffee",
				ItemName:        "Americano",
				UnitsSold:       1,
				GrossRevenueVnd: 40_000,
				CompVnd:         40_000,
				NetRevenueVnd:   0,
			},
		}, nil, nil)

		require.Len(t, resp.Categories, 1)
		assert.Nil(t, resp.Categories[0].SharePct)
		require.Len(t, resp.Items, 1)
		assert.Nil(t, resp.Items[0].SharePct)
	})
}
