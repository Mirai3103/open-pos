//go:build integration

package inventory_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/inventory"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func findStockRow(t *testing.T, res inventory.StockResponse, id uuid.UUID) inventory.StockRow {
	t.Helper()
	for _, r := range res.Rows {
		if r.IngredientID == id {
			return r
		}
	}
	require.Failf(t, "row not found", "ingredient %s", id)
	return inventory.StockRow{}
}

func TestStockReadValueAndNegative(t *testing.T) {
	ctx := context.Background()
	env := newInvEnv(t)
	condensed, pearls := env.Ing.Condensed, env.Ing.Pearls

	adjust(t, env.Commands, env.Manager, condensed.ID, inventory.ModeSet, 380, "g", inventory.ReasonOpening)
	adjust(t, env.Commands, env.Manager, pearls.ID, inventory.ModeSet, 0, "g", inventory.ReasonOpening)
	adjust(t, env.Commands, env.Manager, pearls.ID, inventory.ModeDelta, -50, "g", inventory.ReasonDamaged)

	res, err := newReads().Stock(ctx, env.Manager)
	require.NoError(t, err)

	c := findStockRow(t, res, condensed.ID)
	require.NotNil(t, c.Quantity)
	assert.Equal(t, 380.0, *c.Quantity)
	assert.False(t, c.Negative)
	require.NotNil(t, c.ValueVND)
	// Cost per Stock Unit is Round4(25000/380) = 65.7895; 380 x that is 25000.01.
	assert.InDelta(t, 25000, *c.ValueVND, 0.01)
	require.NotNil(t, c.LastMovementAt)
	require.Len(t, c.Units, 1)
	assert.Equal(t, 380.0, c.Units[0].StockQuantity)

	p := findStockRow(t, res, pearls.ID)
	require.NotNil(t, p.Quantity)
	assert.Equal(t, -50.0, *p.Quantity)
	assert.True(t, p.Negative)
	assert.Nil(t, p.ValueVND)

	// The test database is shared, so the total also holds other tests'
	// Ingredients: it must equal the sum of the rows' values.
	require.NotNil(t, res.TotalValueVND)
	sum := 0.0
	for _, r := range res.Rows {
		if r.ValueVND != nil {
			sum += *r.ValueVND
		}
	}
	assert.InDelta(t, sum, *res.TotalValueVND, 0.01)
	assert.GreaterOrEqual(t, *res.TotalValueVND+0.01, *c.ValueVND)

	// Active Ingredients come before retired ones.
	seenRetired := false
	for _, r := range res.Rows {
		if r.Retired {
			seenRetired = true
		} else {
			assert.False(t, seenRetired, "an active row after a retired one")
		}
	}

	// An untouched Ingredient has no stock, which is not zero.
	untouched := findStockRow(t, res, env.Ing.Sugar.ID)
	assert.Nil(t, untouched.Quantity)
	assert.False(t, untouched.Negative)
	assert.Nil(t, untouched.LastMovementAt)

	cashier := seedActor(t, auth.RoleCashier)
	_, err = newReads().Stock(ctx, cashier)
	require.ErrorIs(t, err, command.ErrForbidden)
}

func TestStockFeatureGap(t *testing.T) {
	ctx := context.Background()
	env := newInvEnv(t)
	defer env.SetFeature(t, false)
	sugar := env.Ing.Sugar

	env.SetFeature(t, true)
	adjust(t, env.Commands, env.Manager, sugar.ID, inventory.ModeSet, 500, "g", inventory.ReasonOpening)

	env.SetFeature(t, false)
	env.SetFeature(t, true)
	res, err := newReads().Stock(ctx, env.Manager)
	require.NoError(t, err)
	assert.True(t, findStockRow(t, res, sugar.ID).FeatureGap)

	adjust(t, env.Commands, env.Manager, sugar.ID, inventory.ModeSet, 450, "g", inventory.ReasonOpening)
	res, err = newReads().Stock(ctx, env.Manager)
	require.NoError(t, err)
	assert.False(t, findStockRow(t, res, sugar.ID).FeatureGap)

	// An Ingredient with no stock has no baseline, so no gap.
	assert.False(t, findStockRow(t, res, env.Ing.Tea.ID).FeatureGap)
}

// localDay returns the instants of local midnight today and the window
// yesterday 00:00 to tomorrow 00:00 at the given UTC offset.
func localDay(tz int) (todayMidnight, from, to time.Time) {
	nowLocal := time.Now().UTC().Add(time.Duration(tz) * time.Minute)
	todayMidnight = time.Date(nowLocal.Year(), nowLocal.Month(), nowLocal.Day(), 0, 0, 0, 0, time.UTC).
		Add(-time.Duration(tz) * time.Minute)
	return todayMidnight, todayMidnight.Add(-24 * time.Hour), todayMidnight.Add(24 * time.Hour)
}

func salesPieces(card inventory.StockCardResponse) []inventory.StockCardEntry {
	var out []inventory.StockCardEntry
	for _, e := range card.Entries {
		if e.Kind == inventory.EntrySalesDay {
			out = append(out, e)
		}
	}
	return out
}

// requireClosingMatches asserts the last entry's running balance is Closing,
// which is Current Stock at the end of the period.
func requireClosingMatches(t *testing.T, card inventory.StockCardResponse, id uuid.UUID, to time.Time, want float64) {
	t.Helper()
	require.NotNil(t, card.Closing)
	assert.Equal(t, want, *card.Closing)
	loaded, err := inventory.LoadStock(context.Background(), queries(), []uuid.UUID{id}, to)
	require.NoError(t, err)
	require.NotNil(t, loaded[id].Quantity)
	assert.Equal(t, *loaded[id].Quantity, *card.Closing)
	require.NotEmpty(t, card.Entries)
	last := card.Entries[len(card.Entries)-1]
	require.NotNil(t, last.Balance)
	assert.Equal(t, *card.Closing, *last.Balance, "the last running balance is Closing")
}

func TestStockCard(t *testing.T) {
	ctx := context.Background()
	env := newInvEnv(t)
	env.SetFeature(t, true)
	defer env.SetFeature(t, false)
	milk := env.Ing.Condensed
	const tz = 420
	_, from, to := localDay(tz)

	// The plan's scenario: a receipt, two coffees sold, then an adjustment.
	receipt := recordReceipt(t, env.Commands, env.Manager,
		receiptLine(milk.ID, 1, inventory.UnitRef{IngredientUnitID: &env.Ing.Can}, 25000))
	env.Submit(t, env.Menu.CoffeeID, nil, nil, 2)
	delta := adjust(t, env.Commands, env.Manager, milk.ID, inventory.ModeDelta, -10, "g", inventory.ReasonDamaged)

	card, err := newReads().StockCard(ctx, env.Manager, milk.ID, inventory.StockCardQuery{From: from, To: to, TZOffsetMinutes: tz})
	require.NoError(t, err)
	assert.Equal(t, milk.ID, card.IngredientID)
	assert.Equal(t, milk.Name, card.Name)
	assert.Equal(t, "g", card.StockUnit)
	require.Len(t, card.Units, 1)
	assert.Nil(t, card.Opening)

	require.Len(t, card.Entries, 3)
	kinds := []string{card.Entries[0].Kind, card.Entries[1].Kind, card.Entries[2].Kind}
	assert.Equal(t, []string{"RECEIPT", "ADJUSTMENT_DELTA", "SALES_DAY"}, kinds)
	for i := 1; i < len(card.Entries); i++ {
		assert.False(t, card.Entries[i].At.Before(card.Entries[i-1].At), "entries in time order")
	}

	rec, adj, sales := card.Entries[0], card.Entries[1], card.Entries[2]
	assert.Equal(t, receipt.ID, rec.RefID)
	assert.Equal(t, 380.0, rec.Quantity)
	require.NotNil(t, rec.ActorName)
	require.NotNil(t, rec.Balance)
	assert.Equal(t, 380.0, *rec.Balance)

	assert.Equal(t, delta.ID, adj.RefID)
	assert.Equal(t, -10.0, adj.Quantity)
	require.NotNil(t, adj.Note)
	assert.Equal(t, inventory.ReasonDamaged, *adj.Note)
	require.NotNil(t, adj.Balance)
	assert.Equal(t, 370.0, *adj.Balance)

	assert.Equal(t, -60.0, sales.Quantity)
	assert.Nil(t, sales.ActorName)
	assert.Nil(t, sales.Note)
	require.NotNil(t, sales.Balance)
	assert.Equal(t, 310.0, *sales.Balance)
	requireClosingMatches(t, card, milk.ID, to, 310)

	// A window starting after the receipt opens with the stock then.
	later, err := newReads().StockCard(ctx, env.Manager, milk.ID,
		inventory.StockCardQuery{From: receipt.OccurredAt.Add(time.Microsecond), To: to, TZOffsetMinutes: tz})
	require.NoError(t, err)
	require.NotNil(t, later.Opening)
	assert.Equal(t, 380.0, *later.Opening)
	require.Len(t, later.Entries, 2)
	requireClosingMatches(t, later, milk.ID, to, 310)

	// Period rules and unknown Ingredient.
	_, err = newReads().StockCard(ctx, env.Manager, milk.ID, inventory.StockCardQuery{From: to, To: from})
	require.ErrorIs(t, err, inventory.ErrInvalidPeriod)
	_, err = newReads().StockCard(ctx, env.Manager, milk.ID, inventory.StockCardQuery{From: from, To: from.Add(400 * 24 * time.Hour)})
	require.ErrorIs(t, err, inventory.ErrInvalidPeriod)
	_, err = newReads().StockCard(ctx, env.Manager, uuid.New(), inventory.StockCardQuery{From: from, To: to})
	require.ErrorIs(t, err, inventory.ErrIngredientNotFound)
}

func TestStockCardStocktakeDaySplitsSales(t *testing.T) {
	ctx := context.Background()
	env := newInvEnv(t)
	env.SetFeature(t, true)
	defer env.SetFeature(t, false)
	milk := env.Ing.Condensed
	const tz = 420
	_, from, to := localDay(tz)

	adjust(t, env.Commands, env.Manager, milk.ID, inventory.ModeSet, 400, "g", inventory.ReasonOpening)
	env.Submit(t, env.Menu.CoffeeID, nil, nil, 1)
	stocktake := adjust(t, env.Commands, env.Manager, milk.ID, inventory.ModeSet, 200, "g", inventory.ReasonOpening)
	env.Submit(t, env.Menu.CoffeeID, nil, nil, 2)

	card, err := newReads().StockCard(ctx, env.Manager, milk.ID, inventory.StockCardQuery{From: from, To: to, TZOffsetMinutes: tz})
	require.NoError(t, err)
	kinds := make([]string, len(card.Entries))
	for i, e := range card.Entries {
		kinds[i] = e.Kind
	}
	require.Equal(t, []string{"ADJUSTMENT_SET", "SALES_DAY", "ADJUSTMENT_SET", "SALES_DAY"}, kinds)
	assert.Equal(t, -30.0, card.Entries[1].Quantity)
	assert.Equal(t, 370.0, *card.Entries[1].Balance)
	assert.True(t, card.Entries[1].At.Before(stocktake.RecordedAt), "the first piece ends just before the SET")
	assert.Equal(t, 200.0, *card.Entries[2].Balance)
	assert.Equal(t, -60.0, card.Entries[3].Quantity)
	assert.True(t, card.Entries[3].At.After(stocktake.RecordedAt))
	requireClosingMatches(t, card, milk.ID, to, 140)
}

func TestStockCardSaleBeforeFirstEntryIsListedNotCounted(t *testing.T) {
	ctx := context.Background()
	env := newInvEnv(t)
	env.SetFeature(t, true)
	defer env.SetFeature(t, false)
	milk := env.Ing.Condensed
	const tz = 420
	_, from, to := localDay(tz)

	env.Submit(t, env.Menu.CoffeeID, nil, nil, 1) // before any stock: not counted
	receipt := recordReceipt(t, env.Commands, env.Manager,
		receiptLine(milk.ID, 1, inventory.UnitRef{IngredientUnitID: &env.Ing.Can}, 25000))
	env.Submit(t, env.Menu.CoffeeID, nil, nil, 1)

	card, err := newReads().StockCard(ctx, env.Manager, milk.ID, inventory.StockCardQuery{From: from, To: to, TZOffsetMinutes: tz})
	require.NoError(t, err)
	require.Len(t, card.Entries, 3)
	assert.Equal(t, "SALES_DAY", card.Entries[0].Kind)
	assert.Equal(t, -30.0, card.Entries[0].Quantity)
	assert.Nil(t, card.Entries[0].Balance)
	assert.True(t, card.Entries[0].At.Before(receipt.OccurredAt))
	assert.Equal(t, "RECEIPT", card.Entries[1].Kind)
	assert.Equal(t, 380.0, *card.Entries[1].Balance)
	assert.Equal(t, "SALES_DAY", card.Entries[2].Kind)
	assert.Equal(t, -30.0, card.Entries[2].Quantity)
	assert.Equal(t, 350.0, *card.Entries[2].Balance)
	requireClosingMatches(t, card, milk.ID, to, 350)
}

func TestStockCardFromMidDay(t *testing.T) {
	ctx := context.Background()
	env := newInvEnv(t)
	env.SetFeature(t, true)
	defer env.SetFeature(t, false)
	milk := env.Ing.Condensed
	const tz = 420
	_, _, to := localDay(tz)
	from := time.Now().Add(-90 * time.Minute) // not a local midnight

	recordReceipt(t, env.Commands, env.Manager,
		receiptLine(milk.ID, 1, inventory.UnitRef{IngredientUnitID: &env.Ing.Can}, 25000))
	env.Submit(t, env.Menu.CoffeeID, nil, nil, 2)

	card, err := newReads().StockCard(ctx, env.Manager, milk.ID, inventory.StockCardQuery{From: from, To: to, TZOffsetMinutes: tz})
	require.NoError(t, err)
	for _, e := range card.Entries {
		assert.False(t, e.At.Before(from), "no entry before from: %s %s", e.Kind, e.At)
	}
	pieces := salesPieces(card)
	require.NotEmpty(t, pieces)
	total := 0.0
	for _, p := range pieces {
		total += p.Quantity
	}
	assert.Equal(t, -60.0, total, "the sales count")
	requireClosingMatches(t, card, milk.ID, to, 320)
}

func TestStockCardVoidedAndProduction(t *testing.T) {
	ctx := context.Background()
	f := newProductionFixture(t)
	now := time.Now()
	from, to := now.Add(-time.Hour), now.Add(time.Hour)

	adjust(t, f.C, f.Manager, f.Powder.ID, inventory.ModeSet, 1000, "g", inventory.ReasonOpening)
	prod := f.record(t, f.Barista, f.Base.ID, 1)
	voidedReceipt := recordReceipt(t, f.C, f.Manager, receiptLine(f.Powder.ID, 1, code("kg"), 60000))
	_, _, err := f.C.VoidReceipt(ctx, f.Manager, inventory.VoidCommand{RequestID: uuid.New(), ID: voidedReceipt.ID, Reason: "Nhập nhầm"})
	require.NoError(t, err)

	card, err := newReads().StockCard(ctx, f.Manager, f.Powder.ID, inventory.StockCardQuery{From: from, To: to})
	require.NoError(t, err)
	byKind := map[string]inventory.StockCardEntry{}
	for _, e := range card.Entries {
		byKind[e.Kind] = e
	}
	require.Contains(t, byKind, "ADJUSTMENT_SET")
	assert.Equal(t, 1000.0, byKind["ADJUSTMENT_SET"].Quantity)
	out := byKind["PRODUCTION_OUT"]
	assert.Equal(t, prod.ID, out.RefID)
	assert.Equal(t, -250.0, out.Quantity)
	require.NotNil(t, out.Balance)
	assert.Equal(t, 750.0, *out.Balance)
	require.NotNil(t, out.ActorName)
	assert.Equal(t, prod.ActorName, *out.ActorName)
	rec := byKind["RECEIPT"]
	assert.True(t, rec.Voided)
	require.NotNil(t, rec.Balance)
	assert.Equal(t, 750.0, *rec.Balance, "a voided entry carries the balance unchanged")
	require.NotNil(t, card.Closing)
	assert.Equal(t, 750.0, *card.Closing)

	baseCard, err := newReads().StockCard(ctx, f.Manager, f.Base.ID, inventory.StockCardQuery{From: from, To: to})
	require.NoError(t, err)
	require.Len(t, baseCard.Entries, 1)
	assert.Equal(t, "PRODUCTION_IN", baseCard.Entries[0].Kind)
	assert.Equal(t, 1000.0, baseCard.Entries[0].Quantity)
}

func TestListReceiptsAndProductions(t *testing.T) {
	ctx := context.Background()
	f := newProductionFixture(t)
	now := time.Now()
	q := inventory.ListQuery{From: now.Add(-time.Hour), To: now.Add(time.Hour)}

	voided := recordReceipt(t, f.C, f.Manager, receiptLine(f.Powder.ID, 1, code("kg"), 60000))
	_, _, err := f.C.VoidReceipt(ctx, f.Manager, inventory.VoidCommand{RequestID: uuid.New(), ID: voided.ID, Reason: "Nhập nhầm"})
	require.NoError(t, err)
	kept := recordReceipt(t, f.C, f.Manager, receiptLine(f.Powder.ID, 2, code("kg"), 100000))

	receipts, err := newReads().ListReceipts(ctx, f.Manager, q)
	require.NoError(t, err)
	byID := map[uuid.UUID]inventory.ReceiptResponse{}
	for _, r := range receipts {
		byID[r.ID] = r
	}
	require.Contains(t, byID, voided.ID)
	require.Contains(t, byID, kept.ID)
	assert.True(t, byID[voided.ID].Voided)
	assert.False(t, byID[kept.ID].Voided)
	require.NotNil(t, byID[kept.ID].TotalVND)
	assert.Equal(t, int64(100000), *byID[kept.ID].TotalVND)
	require.Len(t, byID[kept.ID].Lines, 1)
	require.NotNil(t, byID[kept.ID].Lines[0].AmountVND)

	live := f.record(t, f.Barista, f.Base.ID, 1)
	gone := f.record(t, f.Barista, f.Base.ID, 2)
	_, _, err = f.C.VoidProduction(ctx, f.Manager, inventory.VoidCommand{RequestID: uuid.New(), ID: gone.ID, Reason: "Làm hỏng"})
	require.NoError(t, err)

	prods, err := newReads().ListProductions(ctx, f.Manager, q)
	require.NoError(t, err)
	prodByID := map[uuid.UUID]inventory.ProductionResponse{}
	for _, p := range prods {
		prodByID[p.ID] = p
	}
	require.Contains(t, prodByID, live.ID)
	require.Contains(t, prodByID, gone.ID)
	assert.False(t, prodByID[live.ID].Voided)
	assert.True(t, prodByID[gone.ID].Voided)
	names, err := queries().InventoryListStaffNames(ctx, []uuid.UUID{f.Barista.StaffID})
	require.NoError(t, err)
	require.Len(t, names, 1)
	assert.Equal(t, names[0].DisplayName, prodByID[live.ID].ActorName)
	assert.Equal(t, f.Base.Name, prodByID[live.ID].IngredientName)
	require.Len(t, prodByID[live.ID].Lines, 1)
	assert.Equal(t, "g", prodByID[live.ID].Lines[0].StockUnit)

	_, err = newReads().ListReceipts(ctx, f.Barista, q)
	require.ErrorIs(t, err, command.ErrForbidden)
	_, err = newReads().ListProductions(ctx, f.Barista, q)
	require.ErrorIs(t, err, command.ErrForbidden)
	_, err = newReads().ListReceipts(ctx, f.Manager, inventory.ListQuery{From: q.To, To: q.From})
	require.ErrorIs(t, err, inventory.ErrInvalidPeriod)
}

func TestBatchOptionsHaveNoCosts(t *testing.T) {
	ctx := context.Background()
	f := newProductionFixture(t)
	retired := createIngredient(t, f.C, f.Manager, uniqueName("Cũ"), inventory.KindPrepared, "ml")
	setBatchRecipe(t, f.C, f.Manager, retired.ID, 500, 100, f.Powder.ID)
	_, _, err := f.C.RetireIngredient(ctx, f.Manager, inventory.RetireIngredientCommand{RequestID: uuid.New(), IngredientID: retired.ID})
	require.NoError(t, err)
	noRecipe := createIngredient(t, f.C, f.Manager, uniqueName("Chưa công thức"), inventory.KindPrepared, "ml")
	recordReceipt(t, f.C, f.Manager, receiptLine(f.Powder.ID, 1, code("kg"), 60000))
	adjust(t, f.C, f.Manager, f.Base.ID, inventory.ModeSet, 300, "ml", inventory.ReasonOpening)

	opts, err := newReads().BatchOptions(ctx, f.Barista)
	require.NoError(t, err)
	var got *inventory.BatchOption
	for i, o := range opts {
		assert.NotEqual(t, retired.ID, o.IngredientID, "retired Ingredients are not offered")
		assert.NotEqual(t, noRecipe.ID, o.IngredientID, "Ingredients without a Batch Recipe are not offered")
		if o.IngredientID == f.Base.ID {
			got = &opts[i]
		}
	}
	require.NotNil(t, got)
	assert.Equal(t, f.Base.Name, got.Name)
	assert.Equal(t, "ml", got.StockUnit)
	assert.Equal(t, 1000.0, got.YieldStockQuantity)
	require.Len(t, got.Lines, 1)
	assert.Equal(t, f.Powder.ID, got.Lines[0].IngredientID)
	assert.Equal(t, 250.0, got.Lines[0].StockQuantity)
	assert.Equal(t, "g", got.Lines[0].StockUnit)
	require.NotNil(t, got.Stock)
	assert.Equal(t, 300.0, *got.Stock)

	raw, err := json.Marshal(opts)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), `"cost`)
	assert.NotContains(t, string(raw), `"amount`)

	cashier := seedActor(t, auth.RoleCashier)
	_, err = newReads().BatchOptions(ctx, cashier)
	require.ErrorIs(t, err, command.ErrForbidden)
}

// A receipt at exactly the instant of a SET is absorbed by it: the card must
// list the SET last at that instant and agree with Current Stock.
func TestStockCardSetAtTheSameInstantAsReceipt(t *testing.T) {
	ctx := context.Background()
	c := newCommands()
	manager := seedActor(t, auth.RoleManager)
	ing := createIngredient(t, c, manager, uniqueName("Hạt"), inventory.KindRaw, "g")

	at := time.Now().Add(-time.Hour).Truncate(time.Microsecond)
	_, _, err := c.RecordReceipt(ctx, manager, inventory.RecordReceiptCommand{
		RequestID: uuid.New(), OccurredAt: &at,
		Lines: []inventory.ReceiptLineInput{receiptLine(ing.ID, 1, code("kg"), 60000)},
	})
	require.NoError(t, err)
	_, err = queries().InventoryInsertAdjustment(ctx, sqlc.InventoryInsertAdjustmentParams{
		IngredientID: ing.ID, Mode: inventory.ModeSet, Quantity: 300, UnitCode: sql.NullString{String: "g", Valid: true},
		TargetStockQuantity: sql.NullFloat64{Float64: 300, Valid: true},
		Reason:              inventory.ReasonOpening, ActorStaffIdentityID: manager.StaffID, RecordedAt: at,
	})
	require.NoError(t, err)

	card, err := newReads().StockCard(ctx, manager, ing.ID,
		inventory.StockCardQuery{From: at.Add(-time.Hour), To: at.Add(time.Hour), TZOffsetMinutes: 420})
	require.NoError(t, err)
	require.Len(t, card.Entries, 2)
	assert.Equal(t, "RECEIPT", card.Entries[0].Kind)
	assert.Equal(t, "ADJUSTMENT_SET", card.Entries[1].Kind)
	require.NotNil(t, card.Closing)
	assert.Equal(t, 300.0, *card.Closing)
	requireStock(t, ing.ID, 300)
}
