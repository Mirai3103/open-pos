//go:build integration

package inventory_test

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/inventory"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newReads() *inventory.Reads {
	return inventory.NewReads(inventory.NewRunner(invTestDB, queries()))
}

func receiptLine(id uuid.UUID, qty float64, unit inventory.UnitRef, amount int64) inventory.ReceiptLineInput {
	return inventory.ReceiptLineInput{IngredientID: id, Quantity: qty, Unit: unit, AmountVND: amount}
}

func recordReceipt(t *testing.T, c *inventory.Commands, actor command.Actor, lines ...inventory.ReceiptLineInput) inventory.ReceiptResponse {
	t.Helper()
	status, res, err := c.RecordReceipt(context.Background(), actor, inventory.RecordReceiptCommand{
		RequestID: uuid.New(), Lines: lines,
	})
	require.NoError(t, err)
	require.Equal(t, http.StatusCreated, status)
	return res
}

func TestRecordReceiptAddsCost(t *testing.T) {
	c := newCommands()
	manager := seedActor(t, auth.RoleManager)
	milk := createIngredient(t, c, manager, uniqueName("Sữa đặc"), inventory.KindRaw, "g")
	_, withCan, err := c.SetIngredientUnits(context.Background(), manager, inventory.SetIngredientUnitsCommand{
		RequestID: uuid.New(), IngredientID: milk.ID,
		Units: []inventory.IngredientUnitInput{{Name: "hộp", StockQuantity: 380}},
	})
	require.NoError(t, err)
	can := withCan.Units[0].ID
	note := "  chợ Bà Chiểu "

	status, res, err := c.RecordReceipt(context.Background(), manager, inventory.RecordReceiptCommand{
		RequestID: uuid.New(), Note: &note,
		Lines: []inventory.ReceiptLineInput{receiptLine(milk.ID, 2, inventory.UnitRef{IngredientUnitID: &can}, 50000)},
	})
	require.NoError(t, err)
	assert.Equal(t, http.StatusCreated, status)
	require.Len(t, res.Lines, 1)
	assert.Equal(t, 760.0, res.Lines[0].StockQuantity)
	assert.Equal(t, milk.Name, res.Lines[0].IngredientName)
	assert.Equal(t, "g", res.Lines[0].StockUnit)
	require.NotNil(t, res.Lines[0].IngredientUnitName)
	assert.Equal(t, "hộp", *res.Lines[0].IngredientUnitName)
	require.NotNil(t, res.Lines[0].AmountVND)
	assert.Equal(t, int64(50000), *res.Lines[0].AmountVND)
	require.NotNil(t, res.TotalVND)
	assert.Equal(t, int64(50000), *res.TotalVND)
	require.NotNil(t, res.Note)
	assert.Equal(t, "chợ Bà Chiểu", *res.Note)
	assert.False(t, res.Voided)
	assert.NotEmpty(t, res.ActorName)

	got, err := newReads().GetIngredient(context.Background(), manager, milk.ID)
	require.NoError(t, err)
	require.NotNil(t, got.CostPerStockUnit)
	assert.Equal(t, inventory.Round4(50000.0/760), *got.CostPerStockUnit)
	assert.Equal(t, 65.7895, *got.CostPerStockUnit)
	require.NotEmpty(t, got.CostHistory)
	require.NotNil(t, got.CostHistory[0].ReceiptID)
	assert.Equal(t, res.ID, *got.CostHistory[0].ReceiptID)
	assert.False(t, got.CostHistory[0].Voided)
}

func TestRecordReceiptRejects(t *testing.T) {
	ctx := context.Background()
	c := newCommands()
	manager := seedActor(t, auth.RoleManager)
	raw := createIngredient(t, c, manager, uniqueName("Đường"), inventory.KindRaw, "g")
	prepared := createIngredient(t, c, manager, uniqueName("Cốt"), inventory.KindPrepared, "ml")
	retired := createIngredient(t, c, manager, uniqueName("Cũ"), inventory.KindRaw, "g")
	_, _, err := c.RetireIngredient(ctx, manager, inventory.RetireIngredientCommand{RequestID: uuid.New(), IngredientID: retired.ID})
	require.NoError(t, err)

	record := func(occurred *time.Time, lines ...inventory.ReceiptLineInput) error {
		_, _, err := c.RecordReceipt(ctx, manager, inventory.RecordReceiptCommand{
			RequestID: uuid.New(), OccurredAt: occurred, Lines: lines})
		return err
	}
	ok := receiptLine(raw.ID, 1, code("kg"), 20000)

	assert.ErrorIs(t, record(nil, receiptLine(prepared.ID, 1, code("l"), 1000)), inventory.ErrCostOnPrepared)
	assert.ErrorIs(t, record(nil, receiptLine(retired.ID, 1, code("kg"), 1000)), inventory.ErrIngredientRetired)
	assert.ErrorIs(t, record(nil, ok, ok), inventory.ErrDuplicateReceiptIngredient)

	many := make([]inventory.ReceiptLineInput, inventory.MaxReceiptLines+1)
	for i := range many {
		many[i] = receiptLine(uuid.New(), 1, code("kg"), 1000)
	}
	assert.ErrorIs(t, record(nil, many...), inventory.ErrTooManyReceiptLines)
	assert.ErrorIs(t, record(nil), inventory.ErrTooManyReceiptLines)
	assert.ErrorIs(t, record(nil, receiptLine(raw.ID, 1, code("kg"), 0)), inventory.ErrInvalidAmount)

	old := time.Now().Add(-8 * 24 * time.Hour)
	assert.ErrorIs(t, record(&old, ok), inventory.ErrInvalidOccurredAt)
	future := time.Now().Add(time.Hour)
	assert.ErrorIs(t, record(&future, ok), inventory.ErrInvalidOccurredAt)

	long := strings.Repeat("a", inventory.MaxNoteLength+1)
	_, _, err = c.RecordReceipt(ctx, manager, inventory.RecordReceiptCommand{
		RequestID: uuid.New(), Note: &long, Lines: []inventory.ReceiptLineInput{ok}})
	assert.ErrorIs(t, err, inventory.ErrInvalidNote)
}

func TestVoidReceiptFallsBackCost(t *testing.T) {
	ctx := context.Background()
	env := newInvEnv(t)
	env.SetFeature(t, true)
	defer env.SetFeature(t, false)
	pearls := env.Ing.Pearls // manual cost 60,000 per kg = 60 VND/g

	receipt := recordReceipt(t, env.Commands, env.Manager, receiptLine(pearls.ID, 1, code("kg"), 70000))
	got, err := newReads().GetIngredient(ctx, env.Manager, pearls.ID)
	require.NoError(t, err)
	require.NotNil(t, got.CostPerStockUnit)
	assert.Equal(t, 70.0, *got.CostPerStockUnit)

	units := env.Submit(t, env.Menu.MilkTeaID, &env.Menu.SizeL, []uuid.UUID{env.Menu.PearlOptionID}, 1)
	_, ok := Consumption(t, units[0].ID)
	require.True(t, ok)
	pearlCost := func() float64 {
		var v float64
		require.NoError(t, invTestDB.QueryRow(`SELECT l.cost_per_stock_unit::float8
			FROM inventory_consumption_lines l JOIN inventory_consumptions c ON c.id = l.consumption_id
			WHERE c.preparation_unit_id = $1 AND l.ingredient_id = $2`, units[0].ID, pearls.ID).Scan(&v))
		return v
	}
	assert.Equal(t, 70.0, pearlCost())

	status, voided, err := env.Commands.VoidReceipt(ctx, env.Manager, inventory.VoidCommand{
		RequestID: uuid.New(), ID: receipt.ID, Reason: "Nhập nhầm"})
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, status)
	assert.True(t, voided.Voided)
	require.NotNil(t, voided.VoidedAt)
	require.NotNil(t, voided.VoidReason)
	assert.Equal(t, "Nhập nhầm", *voided.VoidReason)

	got, err = newReads().GetIngredient(ctx, env.Manager, pearls.ID)
	require.NoError(t, err)
	require.NotNil(t, got.CostPerStockUnit)
	assert.Equal(t, 60.0, *got.CostPerStockUnit)
	assert.Equal(t, 70.0, pearlCost(), "consumption history is not rewritten")
	var found bool
	for _, h := range got.CostHistory {
		if h.ReceiptID != nil && *h.ReceiptID == receipt.ID {
			found = true
			assert.True(t, h.Voided)
		}
	}
	assert.True(t, found)
}

func TestVoidReceiptTwice(t *testing.T) {
	ctx := context.Background()
	c := newCommands()
	manager := seedActor(t, auth.RoleManager)
	raw := createIngredient(t, c, manager, uniqueName("Đường"), inventory.KindRaw, "g")
	receipt := recordReceipt(t, c, manager, receiptLine(raw.ID, 1, code("kg"), 20000))

	_, _, err := c.VoidReceipt(ctx, manager, inventory.VoidCommand{RequestID: uuid.New(), ID: receipt.ID, Reason: "   "})
	assert.ErrorIs(t, err, inventory.ErrInvalidNote)
	_, _, err = c.VoidReceipt(ctx, manager, inventory.VoidCommand{RequestID: uuid.New(), ID: uuid.New(), Reason: "x"})
	assert.ErrorIs(t, err, inventory.ErrReceiptNotFound)

	_, _, err = c.VoidReceipt(ctx, manager, inventory.VoidCommand{RequestID: uuid.New(), ID: receipt.ID, Reason: "Nhập nhầm"})
	require.NoError(t, err)
	_, _, err = c.VoidReceipt(ctx, manager, inventory.VoidCommand{RequestID: uuid.New(), ID: receipt.ID, Reason: "Lại"})
	assert.ErrorIs(t, err, inventory.ErrAlreadyVoided)
}

func TestRecordReceiptIdempotent(t *testing.T) {
	ctx := context.Background()
	c := newCommands()
	manager := seedActor(t, auth.RoleManager)
	a := createIngredient(t, c, manager, uniqueName("Đường"), inventory.KindRaw, "g")
	b := createIngredient(t, c, manager, uniqueName("Muối"), inventory.KindRaw, "g")
	cmd := inventory.RecordReceiptCommand{RequestID: uuid.New(), Lines: []inventory.ReceiptLineInput{
		receiptLine(a.ID, 1, code("kg"), 20000), receiptLine(b.ID, 500, code("g"), 5000)}}

	_, first, err := c.RecordReceipt(ctx, manager, cmd)
	require.NoError(t, err)
	_, second, err := c.RecordReceipt(ctx, manager, cmd)
	require.NoError(t, err)
	assert.Equal(t, first.ID, second.ID)

	var receipts, costs int
	require.NoError(t, invTestDB.QueryRow(`SELECT count(DISTINCT r.id), count(c.id)
		FROM inventory_stock_receipts r
		JOIN inventory_stock_receipt_lines l ON l.receipt_id = r.id
		JOIN inventory_ingredient_costs c ON c.receipt_line_id = l.id
		WHERE r.id = $1`, first.ID).Scan(&receipts, &costs))
	assert.Equal(t, 1, receipts)
	assert.Equal(t, 2, costs)
}

func TestReceiptUnitInUse(t *testing.T) {
	ctx := context.Background()
	c := newCommands()
	manager := seedActor(t, auth.RoleManager)
	milk := createIngredient(t, c, manager, uniqueName("Sữa đặc"), inventory.KindRaw, "g")
	_, withCan, err := c.SetIngredientUnits(ctx, manager, inventory.SetIngredientUnitsCommand{
		RequestID: uuid.New(), IngredientID: milk.ID,
		Units: []inventory.IngredientUnitInput{{Name: "hộp", StockQuantity: 380}},
	})
	require.NoError(t, err)
	can := withCan.Units[0].ID
	recordReceipt(t, c, manager, receiptLine(milk.ID, 1, inventory.UnitRef{IngredientUnitID: &can}, 25000))

	_, _, err = c.SetIngredientUnits(ctx, manager, inventory.SetIngredientUnitsCommand{
		RequestID: uuid.New(), IngredientID: milk.ID, Units: []inventory.IngredientUnitInput{}})
	assert.ErrorIs(t, err, inventory.ErrIngredientUnitInUse)
}

// TestReceiptAmountsNeedViewCosts pins that a caller holding administer but not
// view_costs gets no amounts back from RecordReceipt or VoidReceipt, while a
// Manager does. No stock role has that pair, so the Barista role is widened for
// the duration of the test.
func TestReceiptAmountsNeedViewCosts(t *testing.T) {
	ctx := context.Background()
	original := auth.RoleCapabilities[auth.RoleBarista]
	auth.RoleCapabilities[auth.RoleBarista] = append(slices.Clone(original), inventory.CapAdminister)
	t.Cleanup(func() { auth.RoleCapabilities[auth.RoleBarista] = original })

	c := newCommands()
	manager := seedActor(t, auth.RoleManager)
	barista := seedActor(t, auth.RoleBarista)
	raw := createIngredient(t, c, manager, uniqueName("Đường"), inventory.KindRaw, "g")

	_, res, err := c.RecordReceipt(ctx, barista, inventory.RecordReceiptCommand{
		RequestID: uuid.New(), Lines: []inventory.ReceiptLineInput{receiptLine(raw.ID, 1, code("kg"), 20000)}})
	require.NoError(t, err)
	require.Len(t, res.Lines, 1)
	assert.Nil(t, res.TotalVND)
	assert.Nil(t, res.Lines[0].AmountVND)
	assert.Equal(t, 1000.0, res.Lines[0].StockQuantity)

	_, voided, err := c.VoidReceipt(ctx, barista, inventory.VoidCommand{
		RequestID: uuid.New(), ID: res.ID, Reason: "Nhập nhầm"})
	require.NoError(t, err)
	assert.True(t, voided.Voided)
	assert.Nil(t, voided.TotalVND)
	require.Len(t, voided.Lines, 1)
	assert.Nil(t, voided.Lines[0].AmountVND)

	managed := recordReceipt(t, c, manager, receiptLine(raw.ID, 1, code("kg"), 20000))
	require.NotNil(t, managed.TotalVND)
	require.NotNil(t, managed.Lines[0].AmountVND)
}
