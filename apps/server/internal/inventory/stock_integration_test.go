//go:build integration

package inventory_test

import (
	"context"
	"math"
	"net/http"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/inventory"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// stockOf returns Current Stock of one Ingredient a second from now, nil when
// it has no stock.
func stockOf(t *testing.T, id uuid.UUID) *float64 {
	t.Helper()
	got, err := inventory.LoadStock(context.Background(), queries(), []uuid.UUID{id}, time.Now().Add(time.Second))
	require.NoError(t, err)
	level, ok := got[id]
	require.True(t, ok, "an entry for every requested id")
	return level.Quantity
}

func requireStock(t *testing.T, id uuid.UUID, want float64) {
	t.Helper()
	got := stockOf(t, id)
	require.NotNil(t, got)
	assert.Equal(t, want, *got)
}

func adjust(t *testing.T, c *inventory.Commands, actor command.Actor, id uuid.UUID, mode string, qty float64, unit string, reason string) inventory.AdjustmentResponse {
	t.Helper()
	status, res, err := c.RecordAdjustment(context.Background(), actor, inventory.RecordAdjustmentCommand{
		RequestID: uuid.New(), IngredientID: id, Mode: mode, Quantity: qty, Unit: code(unit), Reason: reason,
	})
	require.NoError(t, err)
	require.Equal(t, http.StatusCreated, status)
	return res
}

func TestStockFormula(t *testing.T) {
	env := newInvEnv(t)
	env.SetFeature(t, true)
	defer env.SetFeature(t, false)
	milk := env.Ing.Condensed

	receipt := recordReceipt(t, env.Commands, env.Manager, receiptLine(milk.ID, 2, inventory.UnitRef{IngredientUnitID: &env.Ing.Can}, 50000))
	requireStock(t, milk.ID, 760)

	env.Submit(t, env.Menu.CoffeeID, nil, nil, 1)
	requireStock(t, milk.ID, 730)

	cancelled := env.Submit(t, env.Menu.CoffeeID, nil, nil, 1)
	requireStock(t, milk.ID, 700)
	env.Cancel(t, cancelled[0].ID)
	requireStock(t, milk.ID, 730)

	wasted := env.Submit(t, env.Menu.CoffeeID, nil, nil, 1)
	requireStock(t, milk.ID, 700)
	env.WasteAndRemake(t, wasted[0].ID)
	requireStock(t, milk.ID, 670)

	delta := adjust(t, env.Commands, env.Manager, milk.ID, inventory.ModeDelta, -10, "g", inventory.ReasonDamaged)
	require.NotNil(t, delta.StockDelta)
	assert.Equal(t, -10.0, *delta.StockDelta)
	require.NotNil(t, delta.StockAfter)
	assert.Equal(t, 660.0, *delta.StockAfter)
	assert.Nil(t, delta.StockBefore)
	requireStock(t, milk.ID, 660)

	_, _, err := env.Commands.VoidReceipt(context.Background(), env.Manager, inventory.VoidCommand{
		RequestID: uuid.New(), ID: receipt.ID, Reason: "Nhập nhầm"})
	require.NoError(t, err)
	requireStock(t, milk.ID, -10)
}

func TestProductionMovesBothSides(t *testing.T) {
	env := newInvEnv(t)
	env.SetFeature(t, true)
	defer env.SetFeature(t, false)
	powder, base := env.Ing.Powder, env.Ing.Base

	adjust(t, env.Commands, env.Manager, powder.ID, inventory.ModeSet, 1000, "g", inventory.ReasonOpening)
	adjust(t, env.Commands, env.Manager, base.ID, inventory.ModeSet, 0, "ml", inventory.ReasonOpening)
	_, _, err := env.Commands.RecordProduction(context.Background(), env.Manager, inventory.RecordProductionCommand{
		RequestID: uuid.New(), IngredientID: base.ID, Batches: 2})
	require.NoError(t, err)
	requireStock(t, powder.ID, 500)
	requireStock(t, base.ID, 2000)

	env.Submit(t, env.Menu.CoffeeID, nil, nil, 1)
	requireStock(t, base.ID, 1960)
	requireStock(t, powder.ID, 500)
}

func TestSetIsCheckpoint(t *testing.T) {
	env := newInvEnv(t)
	pearls := env.Ing.Pearls

	receipt := recordReceipt(t, env.Commands, env.Manager, receiptLine(pearls.ID, 1, code("kg"), 60000))
	requireStock(t, pearls.ID, 1000)

	set := adjust(t, env.Commands, env.Manager, pearls.ID, inventory.ModeSet, 900, "g", inventory.ReasonDamaged)
	require.NotNil(t, set.StockBefore)
	assert.Equal(t, 1000.0, *set.StockBefore)
	require.NotNil(t, set.StockDelta)
	assert.Equal(t, -100.0, *set.StockDelta)
	require.NotNil(t, set.TargetStockQuantity)
	assert.Equal(t, 900.0, *set.TargetStockQuantity)
	require.NotNil(t, set.StockAfter)
	assert.Equal(t, 900.0, *set.StockAfter)
	requireStock(t, pearls.ID, 900)

	_, _, err := env.Commands.VoidReceipt(context.Background(), env.Manager, inventory.VoidCommand{
		RequestID: uuid.New(), ID: receipt.ID, Reason: "Nhập nhầm"})
	require.NoError(t, err)
	requireStock(t, pearls.ID, 900)
}

func TestLateReceiptBeforeSetKeepsStock(t *testing.T) {
	ctx := context.Background()
	env := newInvEnv(t)
	pearls := env.Ing.Pearls

	adjust(t, env.Commands, env.Manager, pearls.ID, inventory.ModeSet, 500, "g", inventory.ReasonOpening)
	yesterday := time.Now().Add(-24 * time.Hour)
	_, _, err := env.Commands.RecordReceipt(ctx, env.Manager, inventory.RecordReceiptCommand{
		RequestID: uuid.New(), OccurredAt: &yesterday,
		Lines: []inventory.ReceiptLineInput{receiptLine(pearls.ID, 1, code("kg"), 80000)},
	})
	require.NoError(t, err)
	requireStock(t, pearls.ID, 500)

	got, err := newReads().GetIngredient(ctx, env.Manager, pearls.ID)
	require.NoError(t, err)
	require.NotNil(t, got.CostPerStockUnit)
	assert.Equal(t, 80.0, *got.CostPerStockUnit)
}

func TestConsumptionBeforeFirstEntryIgnored(t *testing.T) {
	env := newInvEnv(t)
	env.SetFeature(t, true)
	defer env.SetFeature(t, false)
	milk := env.Ing.Condensed

	env.Submit(t, env.Menu.CoffeeID, nil, nil, 1)
	assert.Nil(t, stockOf(t, milk.ID))

	recordReceipt(t, env.Commands, env.Manager, receiptLine(milk.ID, 2, inventory.UnitRef{IngredientUnitID: &env.Ing.Can}, 50000))
	requireStock(t, milk.ID, 760)
}

func TestZeroChangeSetAccepted(t *testing.T) {
	env := newInvEnv(t)
	milk := env.Ing.Condensed

	recordReceipt(t, env.Commands, env.Manager, receiptLine(milk.ID, 2, inventory.UnitRef{IngredientUnitID: &env.Ing.Can}, 50000))
	set := adjust(t, env.Commands, env.Manager, milk.ID, inventory.ModeSet, 760, "g", inventory.ReasonOpening)
	require.NotNil(t, set.StockDelta)
	assert.Equal(t, 0.0, *set.StockDelta)
	requireStock(t, milk.ID, 760)
}

func TestSetWithoutPriorStock(t *testing.T) {
	env := newInvEnv(t)
	sugar := env.Ing.Sugar

	set := adjust(t, env.Commands, env.Manager, sugar.ID, inventory.ModeSet, 300, "g", inventory.ReasonOpening)
	assert.Nil(t, set.StockBefore)
	assert.Nil(t, set.StockDelta)
	require.NotNil(t, set.TargetStockQuantity)
	assert.Equal(t, 300.0, *set.TargetStockQuantity)
	requireStock(t, sugar.ID, 300)
}

func TestAdjustmentRejects(t *testing.T) {
	ctx := context.Background()
	env := newInvEnv(t)
	milk := env.Ing.Condensed
	try := func(cmd inventory.RecordAdjustmentCommand) error {
		cmd.RequestID, cmd.IngredientID = uuid.New(), milk.ID
		_, _, err := env.Commands.RecordAdjustment(ctx, env.Manager, cmd)
		return err
	}

	assert.ErrorIs(t, try(inventory.RecordAdjustmentCommand{
		Mode: inventory.ModeDelta, Quantity: -5, Unit: code("g"), Reason: inventory.ReasonOther}), inventory.ErrInvalidNote)
	assert.ErrorIs(t, try(inventory.RecordAdjustmentCommand{
		Mode: inventory.ModeDelta, Quantity: 0, Unit: code("g"), Reason: inventory.ReasonDamaged}), inventory.ErrInvalidQuantity)
	assert.ErrorIs(t, try(inventory.RecordAdjustmentCommand{
		Mode: inventory.ModeDelta, Quantity: -5, Unit: code("ml"), Reason: inventory.ReasonDamaged}), inventory.ErrUnitNotConvertible)
}

func TestRetiredIngredientAdjustable(t *testing.T) {
	env := newInvEnv(t)
	pearls := env.Ing.Pearls

	recordReceipt(t, env.Commands, env.Manager, receiptLine(pearls.ID, 1, code("kg"), 60000))
	_, _, err := env.Commands.RetireIngredient(context.Background(), env.Manager,
		inventory.RetireIngredientCommand{RequestID: uuid.New(), IngredientID: pearls.ID})
	require.NoError(t, err)

	adjust(t, env.Commands, env.Manager, pearls.ID, inventory.ModeSet, 0, "g", inventory.ReasonExpired)
	requireStock(t, pearls.ID, 0)
}

func TestLoadStockDedupesAndCoversEveryId(t *testing.T) {
	env := newInvEnv(t)
	env.SetFeature(t, true)
	defer env.SetFeature(t, false)
	milk, sugar := env.Ing.Condensed, env.Ing.Sugar

	recordReceipt(t, env.Commands, env.Manager, receiptLine(milk.ID, 2, inventory.UnitRef{IngredientUnitID: &env.Ing.Can}, 50000))
	env.Submit(t, env.Menu.CoffeeID, nil, nil, 1)
	adjust(t, env.Commands, env.Manager, milk.ID, inventory.ModeDelta, -730, "g", inventory.ReasonDamaged)

	got, err := inventory.LoadStock(context.Background(), queries(), []uuid.UUID{milk.ID, sugar.ID, milk.ID},
		time.Now().Add(time.Second))
	require.NoError(t, err)
	require.Len(t, got, 2)
	require.NotNil(t, got[milk.ID].Quantity)
	assert.Equal(t, 0.0, *got[milk.ID].Quantity)
	assert.False(t, math.Signbit(*got[milk.ID].Quantity), "stock must never be negative zero")
	level, ok := got[sugar.ID]
	require.True(t, ok)
	assert.Nil(t, level.Quantity)
}

func TestVoidProductionRevertsBothSides(t *testing.T) {
	f := newProductionFixture(t)
	ctx := context.Background()
	powder, base := f.Powder, f.Base

	adjust(t, f.C, f.Manager, powder.ID, inventory.ModeSet, 1000, "g", inventory.ReasonOpening)
	adjust(t, f.C, f.Manager, base.ID, inventory.ModeSet, 0, "ml", inventory.ReasonOpening)
	res := f.record(t, f.Manager, base.ID, 2)
	requireStock(t, powder.ID, 500)
	requireStock(t, base.ID, 2000)

	_, _, err := f.C.VoidProduction(ctx, f.Manager, inventory.VoidCommand{
		RequestID: uuid.New(), ID: res.ID, Reason: "bấm nhầm"})
	require.NoError(t, err)
	requireStock(t, powder.ID, 1000)
	requireStock(t, base.ID, 0)
}

func TestVoidProductionAfterSetKeepsTheCheckpoint(t *testing.T) {
	f := newProductionFixture(t)
	ctx := context.Background()
	powder, base := f.Powder, f.Base

	adjust(t, f.C, f.Manager, powder.ID, inventory.ModeSet, 1000, "g", inventory.ReasonOpening)
	adjust(t, f.C, f.Manager, base.ID, inventory.ModeSet, 0, "ml", inventory.ReasonOpening)
	res := f.record(t, f.Manager, base.ID, 2)
	adjust(t, f.C, f.Manager, base.ID, inventory.ModeSet, 1500, "ml", inventory.ReasonOpening) // counted after the batch
	requireStock(t, base.ID, 1500)

	_, _, err := f.C.VoidProduction(ctx, f.Manager, inventory.VoidCommand{
		RequestID: uuid.New(), ID: res.ID, Reason: "bấm nhầm"})
	require.NoError(t, err)
	requireStock(t, base.ID, 1500)   // the SET is a checkpoint: the void changes nothing here
	requireStock(t, powder.ID, 1000) // the raw input has no SET, so it reverts
}
