package inventory

import (
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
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

func piece(day time.Time, segment int32, qty float64) sqlc.InventoryListDailyConsumptionRow {
	return sqlc.InventoryListDailyConsumptionRow{Day: day, Segment: segment, Quantity: qty}
}

// 2026-12-01 at UTC+7: the local day runs 2026-11-30T17:00Z to 2026-12-01T17:00Z.
var (
	cardDay      = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	cardMidnight = cardDay.Add(-7 * time.Hour)
	cardNextDay  = cardMidnight.Add(24 * time.Hour)
	cardTo       = cardNextDay.Add(24 * time.Hour)
)

func TestBuildStockCardNoStockListsButDoesNotCountSales(t *testing.T) {
	entries, closing := buildStockCard(StockLevel{}, nil, []sqlc.InventoryListDailyConsumptionRow{piece(cardDay, 0, 60)}, 420, cardMidnight, cardTo)
	require.Len(t, entries, 1)
	assert.Equal(t, EntrySalesDay, entries[0].Kind)
	assert.True(t, entries[0].At.Equal(cardNextDay.Add(-time.Microsecond)), "a piece ends with its local day")
	assert.Equal(t, -60.0, entries[0].Quantity)
	assert.Nil(t, entries[0].Balance)
	assert.Nil(t, entries[0].ActorName)
	assert.Nil(t, closing)
}

func TestBuildStockCardSplitsAtFirstEntryBaseline(t *testing.T) {
	receiptAt := cardMidnight.Add(9 * time.Hour)
	ledger := []sqlc.InventoryListStockEntriesRow{cardLedger(receiptAt, EntryReceipt, 100)}
	sales := []sqlc.InventoryListDailyConsumptionRow{piece(cardDay, 0, 20), piece(cardDay, 1, 60)}

	entries, closing := buildStockCard(StockLevel{}, ledger, sales, 420, cardMidnight, cardTo)
	require.Len(t, entries, 3)
	assert.Equal(t, EntrySalesDay, entries[0].Kind)
	assert.True(t, entries[0].At.Equal(receiptAt.Add(-time.Microsecond)), "the piece before the first entry ends just before it")
	assert.Nil(t, entries[0].Balance, "listed, not counted")
	assert.Equal(t, EntryReceipt, entries[1].Kind)
	assert.Equal(t, 100.0, *entries[1].Balance)
	assert.Equal(t, EntrySalesDay, entries[2].Kind)
	assert.Equal(t, -60.0, entries[2].Quantity)
	assert.Equal(t, 40.0, *entries[2].Balance)
	require.NotNil(t, closing)
	assert.Equal(t, 40.0, *closing)
}

func TestBuildStockCardSplitsStocktakeDay(t *testing.T) {
	early := cardMidnight.Add(-48 * time.Hour)
	setAt := cardMidnight.Add(15 * time.Hour)
	ledger := []sqlc.InventoryListStockEntriesRow{cardLedger(setAt, EntryAdjustmentSet, 90)}
	sales := []sqlc.InventoryListDailyConsumptionRow{piece(cardDay, 0, 30), piece(cardDay, 1, 10)}

	entries, closing := buildStockCard(StockLevel{BaseAt: &early, Quantity: ptr(100)}, ledger, sales, 420, cardMidnight, cardTo)
	require.Len(t, entries, 3)
	assert.Equal(t, EntrySalesDay, entries[0].Kind)
	assert.True(t, entries[0].At.Equal(setAt.Add(-time.Microsecond)))
	assert.Equal(t, 70.0, *entries[0].Balance)
	assert.Equal(t, EntryAdjustmentSet, entries[1].Kind)
	assert.Equal(t, 90.0, *entries[1].Balance)
	assert.True(t, entries[2].At.Equal(cardNextDay.Add(-time.Microsecond)))
	assert.Equal(t, 80.0, *entries[2].Balance)
	assert.Equal(t, 80.0, *closing)
}

func TestBuildStockCardFirstEntryIsSet(t *testing.T) {
	setAt := cardMidnight.Add(15 * time.Hour)
	ledger := []sqlc.InventoryListStockEntriesRow{cardLedger(setAt, EntryAdjustmentSet, 90)}
	sales := []sqlc.InventoryListDailyConsumptionRow{piece(cardDay, 0, 30), piece(cardDay, 1, 10)}

	cuts, sets, first, firstEntry := cardCuts(StockLevel{}, ledger)
	require.Len(t, cuts, 1)
	assert.Equal(t, []time.Time{setAt}, sets)
	assert.Nil(t, first, "a SET is its own cut")
	require.NotNil(t, firstEntry)

	entries, closing := buildStockCard(StockLevel{}, ledger, sales, 420, cardMidnight, cardTo)
	require.Len(t, entries, 3)
	assert.Nil(t, entries[0].Balance, "sales before the first-ever SET are not counted")
	assert.Equal(t, 90.0, *entries[1].Balance)
	assert.Equal(t, 80.0, *entries[2].Balance)
	assert.Equal(t, 80.0, *closing)
}

func TestBuildStockCardNeverPlacesAnEntryBeforeFrom(t *testing.T) {
	from := cardMidnight.Add(10 * time.Hour)
	// The day's midnight is before from; the piece still ends with the day.
	entries, _ := buildStockCard(StockLevel{BaseAt: &cardMidnight, Quantity: ptr(100)}, nil,
		[]sqlc.InventoryListDailyConsumptionRow{piece(cardDay, 0, 30)}, 420, from, cardTo)
	require.Len(t, entries, 1)
	assert.False(t, entries[0].At.Before(from))
	assert.Equal(t, 70.0, *entries[0].Balance)

	// A sale exactly at a SET at from belongs before the SET, which replaces it.
	set := cardLedger(from, EntryAdjustmentSet, 50)
	entries, closing := buildStockCard(StockLevel{BaseAt: &cardMidnight, Quantity: ptr(100)}, []sqlc.InventoryListStockEntriesRow{set},
		[]sqlc.InventoryListDailyConsumptionRow{piece(cardDay, 0, 5)}, 420, from, cardTo)
	require.Len(t, entries, 1)
	assert.Equal(t, 50.0, *closing)
}

func TestCardCutsFirstEntryCutOrdersBeforeSetAtTheSameInstant(t *testing.T) {
	at := cardMidnight.Add(time.Hour)
	// A DELTA sorts before a SET at the same instant, so it is the first entry.
	ledger := []sqlc.InventoryListStockEntriesRow{
		cardLedger(at, EntryAdjustmentDelta, 5),
		cardLedger(at, EntryAdjustmentSet, 10),
	}
	cuts, sets, first, _ := cardCuts(StockLevel{}, ledger)
	require.Len(t, cuts, 2)
	assert.True(t, cuts[0].first)
	assert.False(t, cuts[1].first)
	assert.Equal(t, []time.Time{at}, sets)
	require.NotNil(t, first)
}

func ptr(v float64) *float64 { return &v }

func TestBuildStockCardSetAbsorbsEntriesAtItsInstant(t *testing.T) {
	at := cardMidnight.Add(time.Hour)
	// The ledger query orders a SET after the other kinds at one instant, so a
	// receipt at exactly the SET's instant is shown first and then replaced.
	ledger := []sqlc.InventoryListStockEntriesRow{
		cardLedger(at, EntryReceipt, 500),
		cardLedger(at, EntryAdjustmentSet, 300),
	}
	entries, closing := buildStockCard(StockLevel{}, ledger, nil, 420, cardMidnight, cardTo)
	require.Len(t, entries, 2)
	assert.Equal(t, EntryReceipt, entries[0].Kind)
	assert.Equal(t, EntryAdjustmentSet, entries[1].Kind)
	assert.Equal(t, 300.0, *entries[1].Balance)
	require.NotNil(t, closing)
	assert.Equal(t, 300.0, *closing, "an entry at the SET instant is not counted after it")
}

func TestStockRowsLastSetAtOnlyForASetBaseline(t *testing.T) {
	counted, received := uuid.New(), uuid.New()
	setAt := time.Date(2026, 12, 2, 7, 30, 0, 0, time.UTC)
	firstAt := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	qty := 100.0
	in := stockRowInput{
		Ingredients: []sqlc.InventoryIngredient{
			{ID: counted, Name: "Sữa", Kind: KindRaw, StockUnitCode: "g"},
			{ID: received, Name: "Đường", Kind: KindRaw, StockUnitCode: "g"},
		},
		Levels: map[uuid.UUID]StockLevel{
			counted:  {IngredientID: counted, BaseAt: &setAt, BaseIsSet: true, Quantity: &qty},
			received: {IngredientID: received, BaseAt: &firstAt, BaseIsSet: false, Quantity: &qty},
		},
	}
	rows, _ := stockRows(in, false)
	require.Len(t, rows, 2)
	require.NotNil(t, rows[0].LastSetAt)
	assert.True(t, rows[0].LastSetAt.Equal(setAt))
	assert.Nil(t, rows[1].LastSetAt, "a first-entry baseline is not a SET")
}
