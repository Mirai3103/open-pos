package inventory

import (
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/internal/platform/database/sqlc"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStockRowsValueNeedsCosts(t *testing.T) {
	milk, pearls, sugar := uuid.New(), uuid.New(), uuid.New()
	ings := []sqlc.InventoryIngredient{
		{ID: milk, Name: "Sữa", Kind: KindRaw, StockUnitCode: "g"},
		{ID: pearls, Name: "Trân châu", Kind: KindRaw, StockUnitCode: "g"},
		{ID: sugar, Name: "Đường", Kind: KindRaw, StockUnitCode: "g"},
	}
	qty := func(v float64) *float64 { return &v }
	levels := map[uuid.UUID]StockLevel{
		milk:   {IngredientID: milk, Quantity: qty(380)},
		pearls: {IngredientID: pearls, Quantity: qty(-50)},
		sugar:  {IngredientID: sugar},
	}
	book := NewBook()
	for _, i := range ings {
		book.Ingredients[i.ID] = Ingredient{ID: i.ID, Name: i.Name, Kind: i.Kind, StockUnit: i.StockUnitCode}
	}
	book.RawCosts[milk] = 65.7895
	book.RawCosts[pearls] = 60

	in := stockRowInput{Ingredients: ings, Levels: levels, Book: book}

	rows, total := stockRows(in, false)
	require.Len(t, rows, 3)
	assert.Nil(t, total)
	for _, r := range rows {
		assert.Nil(t, r.ValueVND, r.Name)
	}
	assert.True(t, rows[1].Negative)
	assert.False(t, rows[2].Negative)
	assert.Nil(t, rows[2].Quantity)

	rows, total = stockRows(in, true)
	require.NotNil(t, total)
	require.NotNil(t, rows[0].ValueVND)
	assert.InDelta(t, 25000, *rows[0].ValueVND, 0.01)
	assert.Nil(t, rows[1].ValueVND, "no value for a negative quantity")
	assert.Nil(t, rows[2].ValueVND, "no value without stock")
	assert.Equal(t, *rows[0].ValueVND, *total)
}

func TestStockRowsFeatureGapAndZero(t *testing.T) {
	id := uuid.New()
	base := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	zero := 0.0
	in := stockRowInput{
		Ingredients: []sqlc.InventoryIngredient{{ID: id, Name: "Sữa", Kind: KindRaw, StockUnitCode: "g"}},
		Levels:      map[uuid.UUID]StockLevel{id: {IngredientID: id, BaseAt: &base, Quantity: &zero}},
		Gaps:        map[uuid.UUID]bool{id: true},
		Book:        NewBook(),
	}
	rows, total := stockRows(in, true)
	require.Len(t, rows, 1)
	assert.True(t, rows[0].FeatureGap)
	assert.False(t, rows[0].Negative)
	assert.Nil(t, rows[0].ValueVND, "no value for a zero quantity")
	require.NotNil(t, total)
	assert.Equal(t, 0.0, *total)
}

func cardLedger(at time.Time, kind string, qty float64) sqlc.InventoryListStockEntriesRow {
	return sqlc.InventoryListStockEntriesRow{At: at, Kind: kind, RefID: uuid.New(), Quantity: qty, Detail: "x", ActorName: "Quản lý"}
}

func TestBuildStockCardSalesCountOnlyAfterBaseline(t *testing.T) {
	day := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	midnight := day.Add(-7 * time.Hour) // local midnight at UTC+7
	sales := []sqlc.InventoryListDailyConsumptionRow{{Day: day, Quantity: 60}}

	// No stock yet: the sale is listed but moves nothing, and the balance stays unknown.
	entries, closing := buildStockCard(StockLevel{}, nil, sales, 420)
	require.Len(t, entries, 1)
	assert.Equal(t, EntrySalesDay, entries[0].Kind)
	assert.True(t, entries[0].At.Equal(midnight))
	assert.Equal(t, -60.0, entries[0].Quantity)
	assert.Nil(t, entries[0].Balance)
	assert.Nil(t, entries[0].ActorName)
	assert.Nil(t, closing)

	// A receipt after local midnight starts the baseline after the sales day.
	late := midnight.Add(2 * time.Hour)
	entries, closing = buildStockCard(StockLevel{}, []sqlc.InventoryListStockEntriesRow{cardLedger(late, EntryReceipt, 100)}, sales, 420)
	require.Len(t, entries, 2)
	assert.Equal(t, EntrySalesDay, entries[0].Kind)
	assert.Nil(t, entries[0].Balance)
	require.NotNil(t, entries[1].Balance)
	assert.Equal(t, 100.0, *entries[1].Balance)
	require.NotNil(t, closing)
	assert.Equal(t, 100.0, *closing)

	// A baseline before midnight lets the sales day count.
	early := midnight.Add(-2 * time.Hour)
	entries, closing = buildStockCard(StockLevel{}, []sqlc.InventoryListStockEntriesRow{cardLedger(early, EntryReceipt, 100)}, sales, 420)
	require.Len(t, entries, 2)
	require.NotNil(t, entries[1].Balance)
	assert.Equal(t, 40.0, *entries[1].Balance)
	require.NotNil(t, closing)
	assert.Equal(t, 40.0, *closing)

	// A SET after the sales day (same local day) resets the balance.
	set := midnight.Add(5 * time.Hour)
	entries, closing = buildStockCard(
		StockLevel{BaseAt: &early, Quantity: ptr(100)},
		[]sqlc.InventoryListStockEntriesRow{cardLedger(set, EntryAdjustmentSet, 90)}, sales, 420)
	require.Len(t, entries, 2)
	assert.Equal(t, EntrySalesDay, entries[0].Kind)
	assert.Equal(t, 40.0, *entries[0].Balance)
	assert.Equal(t, 90.0, *entries[1].Balance)
	assert.Equal(t, 90.0, *closing)

	// An opening SET baseline at or after the day's midnight keeps the sale out.
	entries, _ = buildStockCard(StockLevel{BaseAt: &late, BaseIsSet: true, Quantity: ptr(50)}, nil, sales, 420)
	require.Len(t, entries, 1)
	require.NotNil(t, entries[0].Balance)
	assert.Equal(t, 50.0, *entries[0].Balance)
}

func ptr(v float64) *float64 { return &v }
