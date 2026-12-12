//go:build integration

package inventory_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSystemUnitsSeeded(t *testing.T) {
	var n int
	require.NoError(t, invTestDB.QueryRow(`SELECT count(*) FROM inventory_units`).Scan(&n))
	assert.Equal(t, 5, n)
}

func TestStockUnitMustBeBase(t *testing.T) {
	_, err := invTestDB.Exec(`INSERT INTO inventory_ingredients (name, kind, stock_unit_code)
		VALUES ('Bad unit', 'RAW', 'kg')`)
	require.Error(t, err)
}

func TestRecipeOwnerExactlyOne(t *testing.T) {
	_, err := invTestDB.Exec(`INSERT INTO inventory_recipes (owner_kind) VALUES ('MENU_ITEM')`)
	require.Error(t, err)
}

// requireConstraint asserts err is a PostgreSQL check violation of the named
// constraint.
func requireConstraint(t *testing.T, err error, name string) {
	t.Helper()
	require.Error(t, err)
	var pgErr *pgconn.PgError
	require.True(t, errors.As(err, &pgErr), "not a PostgreSQL error: %v", err)
	assert.Equal(t, "23514", pgErr.Code)
	assert.Equal(t, name, pgErr.ConstraintName)
}

func seedLedgerIngredient(t *testing.T) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	require.NoError(t, invTestDB.QueryRow(`INSERT INTO inventory_ingredients (name, kind, stock_unit_code)
		VALUES ($1, 'RAW', 'g') RETURNING id`, uniqueName("Ledger")).Scan(&id))
	return id
}

func TestReceiptOccurredNotAfterRecorded(t *testing.T) {
	actor := seedActor(t)
	recorded := time.Now().UTC().Truncate(time.Microsecond)
	_, err := invTestDB.Exec(`INSERT INTO inventory_stock_receipts (occurred_at, actor_staff_identity_id, recorded_at)
		VALUES ($1, $2, $3)`, recorded.Add(time.Second), actor.StaffID, recorded)
	requireConstraint(t, err, "inventory_receipt_occurred_not_after_recorded")

	_, err = invTestDB.Exec(`INSERT INTO inventory_stock_receipts (occurred_at, actor_staff_identity_id, recorded_at)
		VALUES ($1, $2, $3)`, recorded, actor.StaffID, recorded)
	require.NoError(t, err)
}

func TestAdjustmentModeCheck(t *testing.T) {
	actor := seedActor(t)
	ing := seedLedgerIngredient(t)
	insert := func(mode string, quantity float64, delta, target any) error {
		_, err := invTestDB.Exec(`INSERT INTO inventory_stock_adjustments
			(ingredient_id, mode, quantity, unit_code, stock_delta, target_stock_quantity, reason, actor_staff_identity_id)
			VALUES ($1, $2, $3, 'g', $4, $5, 'DAMAGED', $6)`,
			ing, mode, quantity, delta, target, actor.StaffID)
		return err
	}
	requireConstraint(t, insert("SET", 10, nil, nil), "inventory_adjustment_mode_valid")
	requireConstraint(t, insert("DELTA", 5, 0, nil), "inventory_adjustment_mode_valid")
	requireConstraint(t, insert("DELTA", 0, 0, nil), "inventory_adjustment_mode_valid")
	require.NoError(t, insert("DELTA", -5, -5, nil))
	require.NoError(t, insert("SET", 10, nil, 10))
}

func TestAdjustmentNoteRequired(t *testing.T) {
	actor := seedActor(t)
	ing := seedLedgerIngredient(t)
	insert := func(reason string, note any) error {
		_, err := invTestDB.Exec(`INSERT INTO inventory_stock_adjustments
			(ingredient_id, mode, quantity, unit_code, stock_delta, reason, note, actor_staff_identity_id)
			VALUES ($1, 'DELTA', -1, 'g', -1, $2, $3, $4)`, ing, reason, note, actor.StaffID)
		return err
	}
	requireConstraint(t, insert("OTHER", nil), "inventory_adjustment_note_required")
	requireConstraint(t, insert("CORRECTION", "   "), "inventory_adjustment_note_required")
	require.NoError(t, insert("DAMAGED", nil))
	require.NoError(t, insert("OTHER", "spilled"))
}

func TestVoidCheck(t *testing.T) {
	actor := seedActor(t)
	var id uuid.UUID
	require.NoError(t, invTestDB.QueryRow(`INSERT INTO inventory_stock_receipts (occurred_at, actor_staff_identity_id)
		VALUES (now() - interval '1 minute', $1) RETURNING id`, actor.StaffID).Scan(&id))

	_, err := invTestDB.Exec(`UPDATE inventory_stock_receipts SET voided_at = now() WHERE id = $1`, id)
	requireConstraint(t, err, "inventory_receipt_void_valid")
	_, err = invTestDB.Exec(`UPDATE inventory_stock_receipts
		SET voided_at = now(), voided_by_staff_identity_id = $2 WHERE id = $1`, id, actor.StaffID)
	requireConstraint(t, err, "inventory_receipt_void_valid")
	_, err = invTestDB.Exec(`UPDATE inventory_stock_receipts
		SET voided_at = now(), voided_by_staff_identity_id = $2, void_reason = 'nhap nham' WHERE id = $1`, id, actor.StaffID)
	require.NoError(t, err)
}

// TestLedgerQueriesRun exercises every ledger read query against real rows so a
// runtime SQL error (types, grouping) cannot hide behind sqlc's static checks.
func TestLedgerQueriesRun(t *testing.T) {
	ctx := context.Background()
	q := queries()
	actor := seedActor(t)
	ing := seedLedgerIngredient(t)
	base := time.Now().UTC().Truncate(time.Microsecond).Add(-48 * time.Hour)

	receipt, err := q.InventoryInsertReceipt(ctx, sqlc.InventoryInsertReceiptParams{
		OccurredAt: base, ActorStaffIdentityID: actor.StaffID, RecordedAt: base})
	require.NoError(t, err)
	_, err = q.InventoryInsertReceiptLine(ctx, sqlc.InventoryInsertReceiptLineParams{
		ReceiptID: receipt.ID, IngredientID: ing, Quantity: 1, UnitCode: sql.NullString{String: "g", Valid: true},
		StockQuantity: 1000, AmountVnd: 50000, Position: 0})
	require.NoError(t, err)
	_, err = q.InventoryInsertAdjustment(ctx, sqlc.InventoryInsertAdjustmentParams{
		IngredientID: ing, Mode: "DELTA", Quantity: -100, UnitCode: sql.NullString{String: "g", Valid: true},
		StockDelta: sql.NullFloat64{Float64: -100, Valid: true}, Reason: "DAMAGED",
		ActorStaffIdentityID: actor.StaffID, RecordedAt: base.Add(time.Hour)})
	require.NoError(t, err)

	now := time.Now().UTC()
	rows, err := q.InventoryStockAsOf(ctx, sqlc.InventoryStockAsOfParams{
		IngredientIds: []uuid.UUID{ing, uuid.New()}, Until: now})
	require.NoError(t, err)
	require.Len(t, rows, 2)
	for _, r := range rows {
		if r.IngredientID == ing {
			assert.True(t, r.BaseAt.Valid)
			assert.False(t, r.BaseIsSet)
			assert.InDelta(t, 900, r.Moved, 1e-9)
		} else {
			assert.False(t, r.BaseAt.Valid, "no history means a NULL baseline")
			assert.InDelta(t, 0, r.Moved, 1e-9)
		}
	}

	entries, err := q.InventoryListStockEntries(ctx, sqlc.InventoryListStockEntriesParams{
		IngredientID: ing, FromAt: base.Add(-time.Hour), ToAt: now})
	require.NoError(t, err)
	require.Len(t, entries, 2)
	assert.Equal(t, "RECEIPT", entries[0].Kind)
	assert.Equal(t, "ADJUSTMENT_DELTA", entries[1].Kind)
	assert.Equal(t, "DAMAGED", entries[1].Detail)

	_, err = q.InventoryListDailyConsumption(ctx, sqlc.InventoryListDailyConsumptionParams{
		IngredientID: ing, FromAt: base, ToAt: now, TzOffsetMinutes: 420})
	require.NoError(t, err)

	moved, err := q.InventoryLastMovementAt(ctx, []uuid.UUID{ing})
	require.NoError(t, err)
	require.Len(t, moved, 1)
	assert.WithinDuration(t, base.Add(time.Hour), moved[0].At, time.Second)

	_, err = q.InventoryListReceipts(ctx, sqlc.InventoryListReceiptsParams{FromAt: base.Add(-time.Hour), ToAt: now})
	require.NoError(t, err)
	lines, err := q.InventoryListReceiptLines(ctx, []uuid.UUID{receipt.ID})
	require.NoError(t, err)
	require.Len(t, lines, 1)
	_, err = q.InventoryListProductions(ctx, sqlc.InventoryListProductionsParams{FromAt: base, ToAt: now})
	require.NoError(t, err)
	_, err = q.InventoryListProductionLines(ctx, []uuid.UUID{uuid.New()})
	require.NoError(t, err)
	_, err = q.InventoryListIngredientCosts(ctx, ing)
	require.NoError(t, err)
	_, err = q.InventoryListCurrentCosts(ctx)
	require.NoError(t, err)
}
