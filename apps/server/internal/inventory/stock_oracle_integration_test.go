//go:build integration

package inventory_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/inventory"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// fullHistoryStockSQL is InventoryStockAsOf as it was before Stock Snapshots
// (ADR-094): it reads every movement before $2. It is the oracle the snapshot
// computation is compared against. Do not optimize it.
const fullHistoryStockSQL = `
WITH ids AS (SELECT unnest($1::uuid[]) AS ingredient_id),
moves AS (
  SELECT m.ingredient_id, m.at, m.quantity AS qty, m.manual
    FROM inventory_stock_movements m
   WHERE NOT m.voided
     AND m.kind <> 'ADJUSTMENT_SET'
     AND m.ingredient_id = ANY($1::uuid[])
     AND m.at < $2::timestamptz
),
sets AS (
  SELECT DISTINCT ON (m.ingredient_id) m.ingredient_id, m.at, m.quantity AS target_stock_quantity
    FROM inventory_stock_movements m
   WHERE m.kind = 'ADJUSTMENT_SET' AND m.at < $2::timestamptz
   ORDER BY m.ingredient_id, m.at DESC, m.ref_id DESC
),
firsts AS (
  SELECT ingredient_id, min(at)::timestamptz AS at FROM moves
   WHERE manual AND at < $2::timestamptz GROUP BY ingredient_id
),
bases AS (
  SELECT ids.ingredient_id, coalesce(s.at, f.at)::timestamptz AS at
    FROM ids
    LEFT JOIN sets s ON s.ingredient_id = ids.ingredient_id
    LEFT JOIN firsts f ON f.ingredient_id = ids.ingredient_id
)
SELECT ids.ingredient_id::uuid AS ingredient_id,
       b.at AS base_at,
       (s.at IS NOT NULL)::boolean AS base_is_set,
       s.target_stock_quantity AS base_quantity,
       coalesce(sum(m.qty) FILTER (WHERE
           m.at < $2::timestamptz AND
           ((s.at IS NOT NULL AND m.at > s.at) OR (s.at IS NULL AND f.at IS NOT NULL AND m.at >= f.at))), 0)::numeric AS moved
FROM ids
LEFT JOIN sets s ON s.ingredient_id = ids.ingredient_id
LEFT JOIN firsts f ON f.ingredient_id = ids.ingredient_id
LEFT JOIN bases b ON b.ingredient_id = ids.ingredient_id
LEFT JOIN moves m ON m.ingredient_id = ids.ingredient_id
GROUP BY ids.ingredient_id, s.at, s.target_stock_quantity, f.at, b.at`

// fullHistoryLastMovedSQL is the former InventoryLastMovementAt, bounded by the
// same exclusive instant as the stock.
const fullHistoryLastMovedSQL = `
SELECT m.ingredient_id, max(m.at)
FROM inventory_stock_movements m
WHERE NOT m.voided AND m.ingredient_id = ANY($1::uuid[]) AND m.at < $2::timestamptz
GROUP BY m.ingredient_id`

// fullHistoryStock computes stock levels from the whole ledger, rounding
// exactly as LoadStock does.
func fullHistoryStock(t testing.TB, ids []uuid.UUID, until time.Time) map[uuid.UUID]inventory.StockLevel {
	t.Helper()
	ctx := context.Background()
	out := make(map[uuid.UUID]inventory.StockLevel, len(ids))
	rows, err := invTestDB.QueryContext(ctx, fullHistoryStockSQL, ids, until)
	require.NoError(t, err)
	defer rows.Close()
	for rows.Next() {
		var (
			level inventory.StockLevel
			at    sql.NullTime
			base  sql.NullFloat64
			moved float64
		)
		require.NoError(t, rows.Scan(&level.IngredientID, &at, &level.BaseIsSet, &base, &moved))
		if at.Valid {
			level.BaseAt = &at.Time
			// Adding 0 turns a negative zero into 0, as cleanZero does.
			qty := inventory.Round3(base.Float64+moved) + 0
			level.Quantity = &qty
		}
		out[level.IngredientID] = level
	}
	require.NoError(t, rows.Err())

	last, err := invTestDB.QueryContext(ctx, fullHistoryLastMovedSQL, ids, until)
	require.NoError(t, err)
	defer last.Close()
	for last.Next() {
		var id uuid.UUID
		var at time.Time
		require.NoError(t, last.Scan(&id, &at))
		level := out[id]
		level.LastMovedAt = &at
		out[id] = level
	}
	require.NoError(t, last.Err())
	return out
}

// requireStockMatchesFullHistory compares LoadStock with the oracle at until.
func requireStockMatchesFullHistory(t testing.TB, ids []uuid.UUID, until time.Time) {
	t.Helper()
	got, err := inventory.LoadStock(context.Background(), queries(), ids, until)
	require.NoError(t, err)
	want := fullHistoryStock(t, ids, until)
	require.Len(t, got, len(want))
	for id, w := range want {
		g := got[id]
		require.Equal(t, w.BaseIsSet, g.BaseIsSet, "base_is_set of %s at %s", id, until)
		require.Equal(t, w.Quantity, g.Quantity, "quantity of %s at %s", id, until)
		requireSameInstant(t, w.BaseAt, g.BaseAt, "base_at", id, until)
		requireSameInstant(t, w.LastMovedAt, g.LastMovedAt, "last_moved_at", id, until)
	}
}

func requireSameInstant(t testing.TB, want, got *time.Time, field string, id uuid.UUID, until time.Time) {
	t.Helper()
	if want == nil || got == nil {
		require.True(t, want == nil && got == nil, "%s of %s at %s: want %v, got %v", field, id, until, want, got)
		return
	}
	require.True(t, want.Equal(*got), "%s of %s at %s: want %s, got %s", field, id, until, want, got)
}

func TestLoadStockMatchesOracle(t *testing.T) {
	env := newInvEnv(t)
	env.SetFeature(t, true)
	defer env.SetFeature(t, false)
	actor := env.Manager
	ing := env.Ing.Condensed.ID

	setAt := pinAt(2, 10, 0)
	pinReceipt(t, actor, ing, pinAt(1, 9, 0), 10, false)
	pinAdjustment(t, actor, ing, inventory.ModeSet, setAt, 6)
	pinSale(t, env, ing, setAt, 1)
	pinAdjustment(t, actor, ing, inventory.ModeDelta, pinAt(2, 12, 0), 2)

	ids := []uuid.UUID{ing}
	requireStockMatchesFullHistory(t, ids, setAt)
	requireStockMatchesFullHistory(t, ids, setAt.Add(time.Microsecond))
	requireStockMatchesFullHistory(t, ids, pinAt(3, 0, 0))
}
