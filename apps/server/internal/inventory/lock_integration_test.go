//go:build integration

package inventory_test

import (
	"context"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/inventory"
	"github.com/stretchr/testify/require"
)

// An Ingredient lock taken by an inventory command must not block a sale, whose
// consumption lines reference the Ingredient (FK check = FOR KEY SHARE). FOR
// UPDATE conflicts with that; FOR NO KEY UPDATE does not.
func TestIngredientLockDoesNotBlockForeignKeyInserts(t *testing.T) {
	ctx := context.Background()
	c := newCommands()
	manager := seedActor(t, auth.RoleManager)
	ing := createIngredient(t, c, manager, uniqueName("Khóa"), inventory.KindRaw, "g")

	txA, err := invTestDB.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = txA.Rollback() }()
	_, err = queries().WithTx(txA).InventoryLockIngredient(ctx, ing.ID)
	require.NoError(t, err)

	txB, err := invTestDB.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = txB.Rollback() }()
	_, err = txB.ExecContext(ctx, `SET LOCAL lock_timeout = '500ms'`)
	require.NoError(t, err)
	_, err = txB.ExecContext(ctx, `
		INSERT INTO inventory_ingredient_costs (ingredient_id, amount_vnd, quantity, unit_code,
		                                        cost_per_stock_unit, actor_staff_identity_id)
		VALUES ($1, 1000, 1, 'g', 1, $2)`, ing.ID, manager.StaffID)
	require.NoError(t, err, "a row referencing a locked Ingredient must not wait for the lock")
}
