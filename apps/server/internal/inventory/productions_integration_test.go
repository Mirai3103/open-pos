//go:build integration

package inventory_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/inventory"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// productionFixture is a prepared Base (250 g Powder -> 1000 ml) with fresh
// ingredients, so a test owns every row it touches.
type productionFixture struct {
	C       *inventory.Commands
	Manager command.Actor
	Barista command.Actor
	Powder  inventory.IngredientResponse
	Base    inventory.IngredientResponse
}

func newProductionFixture(t *testing.T) productionFixture {
	t.Helper()
	c := newCommands()
	manager := seedActor(t, auth.RoleManager)
	f := productionFixture{C: c, Manager: manager, Barista: seedActor(t, auth.RoleBarista)}
	f.Powder = createIngredient(t, c, manager, uniqueName("Bột"), inventory.KindRaw, "g")
	f.Base = createIngredient(t, c, manager, uniqueName("Cốt"), inventory.KindPrepared, "ml")
	setBatchRecipe(t, c, manager, f.Base.ID, 1000, 250, f.Powder.ID)
	return f
}

func setBatchRecipe(t *testing.T, c *inventory.Commands, manager command.Actor, base uuid.UUID, yield, grams float64, powder uuid.UUID) {
	t.Helper()
	_, _, err := c.SetBatchRecipe(context.Background(), manager, inventory.SetBatchRecipeCommand{
		RequestID: uuid.New(), IngredientID: base, YieldQuantity: yield,
		Lines: []inventory.RecipeLineInput{line(powder, grams, "g")},
	})
	require.NoError(t, err)
}

func (f productionFixture) record(t *testing.T, actor command.Actor, ing uuid.UUID, batches float64) inventory.ProductionResponse {
	t.Helper()
	status, res, err := f.C.RecordProduction(context.Background(), actor, inventory.RecordProductionCommand{
		RequestID: uuid.New(), IngredientID: ing, Batches: batches,
	})
	require.NoError(t, err)
	require.Equal(t, http.StatusCreated, status)
	return res
}

func TestRecordProductionSnapshots(t *testing.T) {
	f := newProductionFixture(t)

	res := f.record(t, f.Barista, f.Base.ID, 1.5)
	assert.Equal(t, f.Base.ID, res.IngredientID)
	assert.Equal(t, f.Base.Name, res.IngredientName)
	assert.Equal(t, "ml", res.StockUnit)
	assert.Equal(t, 1.5, res.Batches)
	assert.Equal(t, 1500.0, res.YieldStockQuantity)
	assert.NotEmpty(t, res.ActorName)
	assert.False(t, res.Voided)
	require.Len(t, res.Lines, 1)
	assert.Equal(t, f.Powder.ID, res.Lines[0].IngredientID)
	assert.Equal(t, f.Powder.Name, res.Lines[0].IngredientName)
	assert.Equal(t, "g", res.Lines[0].StockUnit)
	assert.Equal(t, 375.0, res.Lines[0].StockQuantity)

	managerRes := f.record(t, f.Manager, f.Base.ID, 1)
	assert.Equal(t, 1000.0, managerRes.YieldStockQuantity)

	setBatchRecipe(t, f.C, f.Manager, f.Base.ID, 1000, 300, f.Powder.ID)

	var qty, yield float64
	require.NoError(t, invTestDB.QueryRow(`SELECT l.stock_quantity, p.yield_stock_quantity
		FROM inventory_batch_production_lines l JOIN inventory_batch_productions p ON p.id = l.production_id
		WHERE p.id = $1`, res.ID).Scan(&qty, &yield))
	assert.Equal(t, 375.0, qty)
	assert.Equal(t, 1500.0, yield)
}

func TestRecordProductionRejects(t *testing.T) {
	f := newProductionFixture(t)
	ctx := context.Background()
	record := func(id uuid.UUID, batches float64) error {
		_, _, err := f.C.RecordProduction(ctx, f.Barista, inventory.RecordProductionCommand{
			RequestID: uuid.New(), IngredientID: id, Batches: batches,
		})
		return err
	}

	require.ErrorIs(t, record(f.Powder.ID, 1), inventory.ErrBatchRecipeOnRaw)

	bare := createIngredient(t, f.C, f.Manager, uniqueName("Chưa công thức"), inventory.KindPrepared, "ml")
	require.ErrorIs(t, record(bare.ID, 1), inventory.ErrNoBatchRecipe)

	require.ErrorIs(t, record(uuid.New(), 1), inventory.ErrIngredientNotFound)

	require.ErrorIs(t, record(f.Base.ID, 0), inventory.ErrInvalidBatches)
	require.ErrorIs(t, record(f.Base.ID, 101), inventory.ErrInvalidBatches)

	retired := createIngredient(t, f.C, f.Manager, uniqueName("Đã nghỉ"), inventory.KindPrepared, "ml")
	setBatchRecipe(t, f.C, f.Manager, retired.ID, 500, 100, f.Powder.ID)
	_, _, err := f.C.RetireIngredient(ctx, f.Manager, inventory.RetireIngredientCommand{RequestID: uuid.New(), IngredientID: retired.ID})
	require.NoError(t, err)
	require.ErrorIs(t, record(retired.ID, 1), inventory.ErrIngredientRetired)
}

func TestRecordProductionRetiredInputStillDeducts(t *testing.T) {
	f := newProductionFixture(t)
	_, _, err := f.C.RetireIngredient(context.Background(), f.Manager, inventory.RetireIngredientCommand{
		RequestID: uuid.New(), IngredientID: f.Powder.ID,
	})
	require.NoError(t, err)

	res := f.record(t, f.Barista, f.Base.ID, 1)
	require.Len(t, res.Lines, 1)
	assert.Equal(t, f.Powder.ID, res.Lines[0].IngredientID)
	assert.Equal(t, 250.0, res.Lines[0].StockQuantity)
}

func TestCashierCannotRecordProduction(t *testing.T) {
	f := newProductionFixture(t)
	cashier := seedActor(t, auth.RoleCashier)
	_, _, err := f.C.RecordProduction(context.Background(), cashier, inventory.RecordProductionCommand{
		RequestID: uuid.New(), IngredientID: f.Base.ID, Batches: 1,
	})
	require.ErrorIs(t, err, command.ErrForbidden)
}

func TestVoidProduction(t *testing.T) {
	f := newProductionFixture(t)
	ctx := context.Background()
	res := f.record(t, f.Barista, f.Base.ID, 2)

	_, _, err := f.C.VoidProduction(ctx, f.Barista, inventory.VoidCommand{
		RequestID: uuid.New(), ID: res.ID, Reason: "bấm nhầm",
	})
	require.ErrorIs(t, err, command.ErrForbidden)

	status, voided, err := f.C.VoidProduction(ctx, f.Manager, inventory.VoidCommand{
		RequestID: uuid.New(), ID: res.ID, Reason: "  bấm nhầm ",
	})
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, status)
	assert.True(t, voided.Voided)
	require.NotNil(t, voided.VoidedAt)
	require.NotNil(t, voided.VoidReason)
	assert.Equal(t, "bấm nhầm", *voided.VoidReason)
	assert.Equal(t, 500.0, voided.Lines[0].StockQuantity)

	_, _, err = f.C.VoidProduction(ctx, f.Manager, inventory.VoidCommand{
		RequestID: uuid.New(), ID: res.ID, Reason: "lần hai",
	})
	require.ErrorIs(t, err, inventory.ErrAlreadyVoided)

	_, _, err = f.C.VoidProduction(ctx, f.Manager, inventory.VoidCommand{
		RequestID: uuid.New(), ID: uuid.New(), Reason: "không có",
	})
	require.ErrorIs(t, err, inventory.ErrProductionNotFound)

	_, _, err = f.C.VoidProduction(ctx, f.Manager, inventory.VoidCommand{
		RequestID: uuid.New(), ID: res.ID, Reason: "  ",
	})
	require.ErrorIs(t, err, inventory.ErrInvalidNote)
}

func TestRecordProductionSkipsLinesThatRoundToZero(t *testing.T) {
	f := newProductionFixture(t)
	ctx := context.Background()
	salt := createIngredient(t, f.C, f.Manager, uniqueName("Muối"), inventory.KindRaw, "g")
	_, _, err := f.C.SetBatchRecipe(ctx, f.Manager, inventory.SetBatchRecipeCommand{
		RequestID: uuid.New(), IngredientID: f.Base.ID, YieldQuantity: 1000,
		Lines: []inventory.RecipeLineInput{line(f.Powder.ID, 250, "g"), line(salt.ID, 0.001, "g")},
	})
	require.NoError(t, err)

	res := f.record(t, f.Barista, f.Base.ID, 0.002)
	assert.Equal(t, 2.0, res.YieldStockQuantity)
	require.Len(t, res.Lines, 1)
	assert.Equal(t, f.Powder.ID, res.Lines[0].IngredientID)
	assert.Equal(t, 0.5, res.Lines[0].StockQuantity)
}

func TestRecordProductionRejectsYieldThatRoundsToZero(t *testing.T) {
	f := newProductionFixture(t)
	tiny := createIngredient(t, f.C, f.Manager, uniqueName("Cốt nhỏ"), inventory.KindPrepared, "ml")
	setBatchRecipe(t, f.C, f.Manager, tiny.ID, 0.001, 1, f.Powder.ID)

	_, _, err := f.C.RecordProduction(context.Background(), f.Barista, inventory.RecordProductionCommand{
		RequestID: uuid.New(), IngredientID: tiny.ID, Batches: 0.001,
	})
	require.ErrorIs(t, err, inventory.ErrInvalidBatches)

	var n int
	require.NoError(t, invTestDB.QueryRow(
		`SELECT count(*) FROM inventory_batch_productions WHERE ingredient_id = $1`, tiny.ID).Scan(&n))
	assert.Zero(t, n)
}
