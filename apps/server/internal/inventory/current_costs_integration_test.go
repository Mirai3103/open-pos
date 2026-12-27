//go:build integration

package inventory_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/inventory"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

const oldCurrentCostsSQL = `
SELECT DISTINCT ON (c.ingredient_id) c.ingredient_id, c.cost_per_stock_unit
FROM inventory_ingredient_costs c
LEFT JOIN inventory_stock_receipt_lines l ON l.id = c.receipt_line_id
LEFT JOIN inventory_stock_receipts r ON r.id = l.receipt_id
WHERE r.voided_at IS NULL
ORDER BY c.ingredient_id, c.recorded_at DESC, c.id DESC`

func TestListCurrentCostsMatchesDistinctOn(t *testing.T) {
	ctx := context.Background()
	c, actor := newCommands(), seedActor(t, "MANAGER")
	base := time.Date(2026, time.June, 1, 9, 0, 0, 0, pinLoc)

	// Ingredient with several costs, the newest from a voided receipt.
	voidedLatest := createIngredient(t, c, actor, uniqueName("Cost void"), inventory.KindRaw, "g").ID
	// Ingredient with equal recorded_at values (tie broken by id DESC).
	tied := createIngredient(t, c, actor, uniqueName("Cost tie"), inventory.KindRaw, "g").ID
	// Ingredient with a standalone cost (no receipt_line_id).
	standalone := createIngredient(t, c, actor, uniqueName("Cost standalone"), inventory.KindRaw, "g").ID
	// Ingredient with no cost at all.
	uncosted := createIngredient(t, c, actor, uniqueName("Cost none"), inventory.KindRaw, "g").ID

	insertReceiptCost := func(ing uuid.UUID, at time.Time, cost float64, voided bool) {
		t.Helper()
		var receiptID, lineID uuid.UUID
		require.NoError(t, invTestDB.QueryRow(`INSERT INTO inventory_stock_receipts (occurred_at, actor_staff_identity_id)
			VALUES ($1, $2) RETURNING id`, at, actor.StaffID).Scan(&receiptID))
		require.NoError(t, invTestDB.QueryRow(`INSERT INTO inventory_stock_receipt_lines
			(receipt_id, ingredient_id, quantity, unit_code, stock_quantity, amount_vnd, position)
			VALUES ($1, $2, 100, 'g', 100, 10000, 0) RETURNING id`, receiptID, ing).Scan(&lineID))
		if voided {
			_, err := invTestDB.Exec(`UPDATE inventory_stock_receipts
				SET voided_at = now(), voided_by_staff_identity_id = $2, void_reason = 'mistake' WHERE id = $1`,
				receiptID, actor.StaffID)
			require.NoError(t, err)
		}
		_, err := queries().InventoryInsertIngredientCost(ctx, sqlc.InventoryInsertIngredientCostParams{
			IngredientID: ing, AmountVnd: int64(cost * 100), Quantity: 100,
			UnitCode: sql.NullString{String: "g", Valid: true}, CostPerStockUnit: cost,
			ActorStaffIdentityID: actor.StaffID, ReceiptLineID: uuid.NullUUID{UUID: lineID, Valid: true},
			RecordedAt: at,
		})
		require.NoError(t, err)
	}

	insertStandaloneCost := func(ing uuid.UUID, at time.Time, cost float64) {
		t.Helper()
		_, err := queries().InventoryInsertIngredientCost(ctx, sqlc.InventoryInsertIngredientCostParams{
			IngredientID: ing, AmountVnd: int64(cost * 100), Quantity: 100,
			UnitCode: sql.NullString{String: "g", Valid: true}, CostPerStockUnit: cost,
			ActorStaffIdentityID: actor.StaffID, RecordedAt: at,
		})
		require.NoError(t, err)
	}

	insertReceiptCost(voidedLatest, base, 11, false)
	insertReceiptCost(voidedLatest, base.Add(time.Hour), 22, false)
	insertReceiptCost(voidedLatest, base.Add(2*time.Hour), 99, true)

	// Insert two costs with identical recorded_at; insert a fixed higher/lower id to be explicit.
	tieLowID := uuid.MustParse("01900000-0000-7000-8000-000000000001")
	tieHighID := uuid.MustParse("01900000-0000-7000-8000-000000000002")
	_, err := invTestDB.Exec(`INSERT INTO inventory_ingredient_costs
		(id, ingredient_id, amount_vnd, quantity, unit_code, cost_per_stock_unit, actor_staff_identity_id, recorded_at)
		VALUES ($1, $3, 3000, 100, 'g', 30, $4, $5),
		       ($2, $3, 4500, 100, 'g', 45, $4, $5)`,
		tieLowID, tieHighID, tied, actor.StaffID, base)
	require.NoError(t, err)

	insertStandaloneCost(standalone, base, 17.5)

	rows, err := invTestDB.QueryContext(ctx, oldCurrentCostsSQL)
	require.NoError(t, err)
	defer rows.Close()
	want := make(map[uuid.UUID]float64)
	for rows.Next() {
		var id uuid.UUID
		var cost float64
		require.NoError(t, rows.Scan(&id, &cost))
		want[id] = cost
	}
	require.NoError(t, rows.Err())

	gotRows, err := queries().InventoryListCurrentCosts(ctx)
	require.NoError(t, err)
	got := make(map[uuid.UUID]float64, len(gotRows))
	for _, r := range gotRows {
		got[r.IngredientID] = r.CostPerStockUnit
	}

	require.Equal(t, want, got)
	require.Equal(t, 22.0, got[voidedLatest])
	require.Equal(t, 45.0, got[tied])
	require.Equal(t, 17.5, got[standalone])
	_, hasUncosted := got[uncosted]
	require.False(t, hasUncosted)
}
