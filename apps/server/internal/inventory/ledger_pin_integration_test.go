//go:build integration

package inventory_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/inventory"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// pinTZMinutes is Vietnam time; every day boundary below is a local midnight.
const pinTZMinutes = 420

var pinLoc = time.FixedZone("UTC+7", pinTZMinutes*60)

// pinAt is a local (UTC+7) instant: day 1 is 2 Nov 2026, so day n is the
// (n-1)th day after it. Hour 0 of day n is that day's local midnight.
func pinAt(day, hour, minute int) time.Time {
	return time.Date(2026, time.November, day+1, hour, minute, 0, 0, pinLoc)
}

// pinReceipt inserts a Stock Receipt of one line at an explicit occurred_at,
// optionally voided.
func pinReceipt(t *testing.T, actor command.Actor, ing uuid.UUID, at time.Time, qty float64, voided bool) {
	t.Helper()
	var id uuid.UUID
	require.NoError(t, invTestDB.QueryRow(`INSERT INTO inventory_stock_receipts (occurred_at, actor_staff_identity_id)
		VALUES ($1, $2) RETURNING id`, at, actor.StaffID).Scan(&id))
	_, err := invTestDB.Exec(`INSERT INTO inventory_stock_receipt_lines
		(receipt_id, ingredient_id, quantity, unit_code, stock_quantity, amount_vnd, position)
		VALUES ($1, $2, $3, 'g', $3, 1000, 0)`, id, ing, qty)
	require.NoError(t, err)
	if voided {
		_, err = invTestDB.Exec(`UPDATE inventory_stock_receipts
			SET voided_at = now(), voided_by_staff_identity_id = $2, void_reason = 'Nhập nhầm' WHERE id = $1`, id, actor.StaffID)
		require.NoError(t, err)
	}
}

// pinProduction inserts a Batch Production of produced at an explicit
// recorded_at, optionally voided. A non-nil input adds one line that takes qty
// of that Ingredient out of stock; the production's own yield (also qty) adds to
// produced's stock.
func pinProduction(t *testing.T, actor command.Actor, produced uuid.UUID, input *uuid.UUID, at time.Time, qty float64, voided bool) {
	t.Helper()
	var id uuid.UUID
	require.NoError(t, invTestDB.QueryRow(`INSERT INTO inventory_batch_productions
		(ingredient_id, batches, yield_stock_quantity, actor_staff_identity_id, recorded_at)
		VALUES ($1, 1, $2, $3, $4) RETURNING id`, produced, qty, actor.StaffID, at).Scan(&id))
	if input != nil {
		_, err := invTestDB.Exec(`INSERT INTO inventory_batch_production_lines
			(production_id, ingredient_id, ingredient_name, stock_quantity) VALUES ($1, $2, 'input', $3)`, id, *input, qty)
		require.NoError(t, err)
	}
	if voided {
		_, err := invTestDB.Exec(`UPDATE inventory_batch_productions
			SET voided_at = now(), voided_by_staff_identity_id = $2, void_reason = 'Làm hỏng' WHERE id = $1`, id, actor.StaffID)
		require.NoError(t, err)
	}
}

// pinAdjustment inserts a SET (qty is the target) or DELTA (qty is the change)
// adjustment at an explicit recorded_at.
func pinAdjustment(t *testing.T, actor command.Actor, ing uuid.UUID, mode string, at time.Time, qty float64) {
	t.Helper()
	p := sqlc.InventoryInsertAdjustmentParams{
		IngredientID: ing, Mode: mode, Quantity: qty, UnitCode: sql.NullString{String: "g", Valid: true},
		Reason: inventory.ReasonOpening, ActorStaffIdentityID: actor.StaffID, RecordedAt: at,
	}
	if mode == inventory.ModeSet {
		p.TargetStockQuantity = sql.NullFloat64{Float64: qty, Valid: true}
	} else {
		p.StockDelta = sql.NullFloat64{Float64: qty, Valid: true}
	}
	_, err := queries().InventoryInsertAdjustment(context.Background(), p)
	require.NoError(t, err)
}

// pinSale sells one coffee through the real Submit (so a Consumption Record
// exists), then rewrites the record to consume qty of the Ingredient at an
// explicit instant. It returns the sold unit.
func pinSale(t *testing.T, env *invEnv, ing uuid.UUID, at time.Time, qty float64) uuid.UUID {
	t.Helper()
	unit := env.Submit(t, env.Menu.CoffeeID, nil, nil, 1)[0].ID
	var id uuid.UUID
	require.NoError(t, invTestDB.QueryRow(`UPDATE inventory_consumptions SET recorded_at = $2
		WHERE preparation_unit_id = $1 RETURNING id`, unit, at).Scan(&id))
	res, err := invTestDB.Exec(`UPDATE inventory_consumption_lines SET quantity = $3
		WHERE consumption_id = $1 AND ingredient_id = $2`, id, ing, qty)
	require.NoError(t, err)
	n, err := res.RowsAffected()
	require.NoError(t, err)
	require.EqualValues(t, 1, n, "the coffee consumes the Ingredient on exactly one line")
	return unit
}

// pinCardClosing is the running balance after the last entry of the stock card
// built over [from, to), which is what buildStockCard computes. The card's own
// Closing field is not used: it is LoadStock(to), the value under test.
func pinCardClosing(t *testing.T, id uuid.UUID, actor command.Actor, from, to time.Time) *float64 {
	t.Helper()
	card, err := newReads().StockCard(context.Background(), actor, id,
		rawPeriod(from, to, pinTZMinutes))
	require.NoError(t, err)
	require.NotEmpty(t, card.Entries)
	return card.Entries[len(card.Entries)-1].Balance
}

// TestStockBalanceMatchesStockCard pins the baseline rule that lives twice, in
// the SQL (InventoryStockAsOf over the Stock Ledger view) and in Go
// (buildStockCard's running balance): at every local midnight both give the
// same Current Stock, and the value is the one worked out by hand below.
func TestStockBalanceMatchesStockCard(t *testing.T) {
	env := newInvEnv(t)
	env.SetFeature(t, true)
	defer env.SetFeature(t, false)
	actor := env.Manager
	ing := env.Ing.Condensed.ID
	other := createIngredient(t, env.Commands, actor, uniqueName("Cốt khác"), inventory.KindPrepared, "ml").ID

	// Day 1: a receipt of 10 and a voided receipt of 5 (voided: never counts).
	pinReceipt(t, actor, ing, pinAt(1, 9, 0), 10, false)
	pinReceipt(t, actor, ing, pinAt(1, 10, 0), 5, true)

	// Day 2: a sale of 2, a production taking 1 out, and voided productions
	// (one taking 3 out, one yielding 4 in) that never count.
	pinSale(t, env, ing, pinAt(2, 11, 0), 2)
	pinProduction(t, actor, other, &ing, pinAt(2, 12, 0), 1, false)
	pinProduction(t, actor, other, &ing, pinAt(2, 13, 0), 3, true)
	pinProduction(t, actor, ing, nil, pinAt(2, 14, 0), 4, true)

	// Day 3: a SET to 6 at 10:00, a sale of 1 at exactly that instant (the SET
	// absorbs it), a sale of 1 after it, and a DELTA of +2.
	setAt := pinAt(3, 10, 0)
	pinAdjustment(t, actor, ing, inventory.ModeSet, setAt, 6)
	pinSale(t, env, ing, setAt, 1)
	pinSale(t, env, ing, pinAt(3, 15, 0), 1)
	pinAdjustment(t, actor, ing, inventory.ModeDelta, pinAt(3, 16, 0), 2)

	// Day 4: a production yielding 3 in and a sale of 0.5.
	pinProduction(t, actor, ing, nil, pinAt(4, 9, 0), 3, false)
	pinSale(t, env, ing, pinAt(4, 14, 0), 0.5)

	// Current Stock at each local midnight, by hand:
	//   day 2 start: first manual entry is the receipt; 10 (the voided 5 is out)
	//   day 3 start: 10 - 2 sale - 1 production out = 7
	//   day 4 start: SET 6, the sale at the SET instant is absorbed, 6 - 1 sale + 2 = 7
	//   day 5 start: 7 + 3 production in - 0.5 sale = 9.5
	want := []struct {
		name     string
		midnight time.Time
		balance  float64
	}{
		{"start of day 2", pinAt(2, 0, 0), 10},
		{"start of day 3", pinAt(3, 0, 0), 7},
		{"start of day 4", pinAt(4, 0, 0), 7},
		{"start of day 5", pinAt(5, 0, 0), 9.5},
	}
	dayOneStart := pinAt(1, 0, 0)
	for _, w := range want {
		t.Run(w.name, func(t *testing.T) {
			levels, err := inventory.LoadStock(context.Background(), queries(), []uuid.UUID{ing}, w.midnight)
			require.NoError(t, err)
			require.NotNil(t, levels[ing].Quantity)
			sqlBalance := inventory.Round3(*levels[ing].Quantity)

			closing := pinCardClosing(t, ing, actor, dayOneStart, w.midnight)
			require.NotNil(t, closing)
			cardBalance := inventory.Round3(*closing)

			assert.Equal(t, w.balance, sqlBalance, "SQL balance at %s", w.midnight)
			assert.Equal(t, w.balance, cardBalance, "card running balance at %s", w.midnight)
			assert.Equal(t, sqlBalance, cardBalance, "SQL and card agree at %s", w.midnight)
		})
	}
}

// TestLastMovementIgnoresVoided pins Review Focus 5: the last-movement time
// skips a voided Receipt, a voided Production and a non-ACTIVE Consumption
// Record, and counts a SET adjustment.
func TestLastMovementIgnoresVoided(t *testing.T) {
	ctx := context.Background()
	env := newInvEnv(t)
	env.SetFeature(t, true)
	defer env.SetFeature(t, false)
	actor := env.Manager
	ing := env.Ing.Condensed.ID
	voidedOnly := env.Ing.Pearls.ID
	other := createIngredient(t, env.Commands, actor, uniqueName("Cốt khác"), inventory.KindPrepared, "ml").ID

	lastMovement := func(ids ...uuid.UUID) map[uuid.UUID]time.Time {
		t.Helper()
		levels, err := inventory.LoadStock(ctx, queries(), ids, time.Now().Add(time.Second))
		require.NoError(t, err)
		out := map[uuid.UUID]time.Time{}
		for id, level := range levels {
			if level.LastMovedAt != nil {
				out[id] = *level.LastMovedAt
			}
		}
		return out
	}

	setAt := pinAt(1, 10, 0)
	pinAdjustment(t, actor, ing, inventory.ModeSet, setAt, 6)
	// The newest rows are all voided: a receipt, a production (both sides) and a
	// cancelled Consumption Record.
	pinReceipt(t, actor, ing, pinAt(1, 11, 0), 5, true)
	pinProduction(t, actor, other, &ing, pinAt(1, 12, 0), 1, true)
	pinProduction(t, actor, ing, nil, pinAt(1, 13, 0), 4, true)
	cancelled := pinSale(t, env, ing, pinAt(1, 14, 0), 2)
	env.Cancel(t, cancelled)
	row, ok := Consumption(t, cancelled)
	require.True(t, ok)
	require.Equal(t, "VOIDED", row.Status)
	// An Ingredient whose only rows are voided has no movement at all.
	pinReceipt(t, actor, voidedOnly, pinAt(1, 11, 0), 5, true)

	got := lastMovement(ing, voidedOnly)
	require.Contains(t, got, ing)
	assert.True(t, setAt.Equal(got[ing]), "last movement is the SET at %s, got %s", setAt, got[ing])
	assert.NotContains(t, got, voidedOnly, "voided rows are no movement")

	// A counted movement after the voided rows moves it.
	deltaAt := pinAt(1, 15, 0)
	pinAdjustment(t, actor, ing, inventory.ModeDelta, deltaAt, 2)
	got = lastMovement(ing)
	assert.True(t, deltaAt.Equal(got[ing]), "a DELTA after the voided rows is the last movement, got %s", got[ing])

	// An active sale counts too.
	saleAt := pinAt(1, 16, 0)
	pinSale(t, env, ing, saleAt, 1)
	got = lastMovement(ing)
	assert.True(t, saleAt.Equal(got[ing]), "an active sale is the last movement, got %s", got[ing])
}
