# Check Ledger Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** One module owns what a Check owes, so a command that changes a charge states its intent and cannot get the equation, the settlement or the audit wrong.

**Architecture:** A new leaf, `internal/checkledger`, takes over the writing half of `internal/discount`. Sales and Preparation open a Check they have already locked, state each change, and ask the ledger to settle. The ledger takes no locks. `discount` keeps the calculation.

**Tech Stack:** Go, sqlc 1.31.1, PostgreSQL; Bun for one small web change.

**Spec:** `docs/superpowers/specs/2026-12-27-check-ledger-design.md`. Read it before any task.

## Global Constraints

- Users must see no change except the three items in spec section 8. If an existing test needs a different *expected value*, stop: that is a behaviour change, not a test to update.
- Never change the order in which a command takes locks (spec section 5).
- `checkledger` imports only `internal/discount` and `internal/platform/database/sqlc` from this repository. Slices do not import each other.
- No migration. No API change, so no swagger or web client regeneration.
- Do not hand-edit `internal/platform/database/sqlc`. After editing `sql/queries/*.sql`, run `sqlc generate` in `apps/server`. If `sqlc` is not on PATH, use `"$(go env GOPATH)/bin/sqlc"`, installed with `go install github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1`.
- One commit per task, with the given message and no attribution trailer. All tasks go in one PR.
- Each task removes the functions it leaves unused, so lint passes at every commit.

**Commands.** Run from `apps/server`. Use a database name of your own.

```bash
export TEST_DATABASE_URL='postgres://cafe_pos:cafe_pos_dev@localhost:5432/cafe_pos_w64_test?sslmode=disable'
go test -count=1 -p 2 -tags=integration ./internal/<pkg>/...
golangci-lint run --build-tags=integration ./internal/<pkg>/...
```

"Verify" in a task means: `go build ./...`, `go vet -tags=integration ./...`, then the two commands above for the listed packages, all clean. Do not stop or reset the shared Postgres container.

**What has been proven.** The code in Task 1 and the ownership test in Task 9 compiled, linted and ran against PostgreSQL at commit `a58cb9f`. The code for callers in Tasks 2 to 8 was written against the source but not compiled. Expect to fix imports and small names there.

## Review Focus

- `SettleIfCovered` is called once per Check, after the last change.
- `Open` comes after the lock and before the command's first write to that Check.
- Audit order inside Comp and Cancellation is unchanged.
- Commit without an open Shift still works when the Check is not free.
- Session merge calls `Reprice` only after live adjustments are repointed.

## File Structure

| File | Responsibility |
|---|---|
| `internal/checkledger/equation.go` | `Terms`, `Financials`, `Compute`, `ErrInvariant` |
| `internal/checkledger/check.go` | `Check`, `Open`, adding lines, rearranging, repricing |
| `internal/checkledger/correction.go` | `CancelUnit`, `CompUnit`, `Withdraw`, `CompSoldUnit` |
| `internal/checkledger/price.go` | What one correction is worth, and its releases |
| `internal/checkledger/discounts.go` | Writing discount rows |
| `internal/checkledger/settlement.go` | Payment, Void, settlement, the `CHECK_SETTLED` audit |
| `internal/checkledger/ownership_test.go` | Fails when another package writes Check money |
| `sql/queries/checkledger.sql` | The queries only the ledger calls |
| `internal/discount/` | Calculation, `LoadPromotions`, `CheckLines` |
| `internal/sales/check_locks.go` | The Check → Session → Shift lock sequence |

---

### Task 1: The ledger module

Nothing calls it yet, and the old code in `discount` stays until Task 9.

**Files:**
- Create: the six `internal/checkledger/*.go` source files above, `sql/queries/checkledger.sql`
- Create: `internal/checkledger/world_integration_test.go`, `check_integration_test.go`, `testmain_integration_test.go`
- Modify: `sql/queries/discount.sql`, `internal/discount/engine.go`, `internal/discount/recalculate.go`, `internal/testdb/config.go`

**Interfaces (produces):** everything in spec section 4.

- [ ] **Step 1: Queries.** Create `sql/queries/checkledger.sql`:

```sql
-- name: GetCheckLedger :one
-- Every term of one Check's money, read in one statement while the caller holds
-- the Check lock. It is evidence, never authority: internal/checkledger derives
-- the charge and the balance from it and compares the charge with charge_vnd.
-- mismatched_voids counts Voids that do not reverse their whole Payment, which
-- no command writes. Post-sale adjustments and Refunds are excluded.
SELECT c.id, c.state, c.charge_vnd,
       (c.discounts_locked_at IS NOT NULL)::BOOLEAN AS discounts_locked,
       COALESCE((SELECT SUM(ca.quantity::BIGINT * ci.unit_price_vnd)
                 FROM charge_allocations AS ca
                 JOIN committed_items AS ci ON ci.id = ca.committed_item_id
                 WHERE ca.check_id = c.id), 0)::BIGINT AS base_charge_vnd,
       COALESCE((SELECT SUM(cda.amount_vnd)
                 FROM check_discounts AS cd
                 JOIN check_discount_allocations AS cda ON cda.check_discount_id = cd.id
                 WHERE cd.check_id = c.id), 0)::BIGINT AS discount_vnd,
       COALESCE((SELECT SUM(adj.amount_vnd)
                 FROM charge_adjustments AS adj
                 WHERE adj.check_id = c.id AND adj.scope = 'LIVE_CHECK'), 0)::BIGINT
           AS live_adjustment_vnd,
       COALESCE((SELECT SUM(p.applied_amount_vnd)
                 FROM payments AS p WHERE p.check_id = c.id), 0)::BIGINT AS original_payment_vnd,
       COALESCE((SELECT SUM(pv.amount_vnd)
                 FROM payments AS p
                 JOIN payment_voids AS pv ON pv.payment_id = p.id
                 WHERE p.check_id = c.id), 0)::BIGINT AS voided_payment_vnd,
       (SELECT count(*)
        FROM payments AS p
        JOIN payment_voids AS pv ON pv.payment_id = p.id
        WHERE p.check_id = c.id AND pv.amount_vnd <> p.applied_amount_vnd)::BIGINT
           AS mismatched_voids,
       COALESCE((SELECT SUM(r.amount_vnd)
                 FROM refunds AS r
                 JOIN refund_completions AS rc ON rc.refund_id = r.id
                 WHERE r.check_id = c.id AND r.completed_sale_id IS NULL), 0)::BIGINT
           AS completed_refund_vnd
FROM checks AS c
WHERE c.id = $1;
```

In `sql/queries/discount.sql`, `GetCorrectionAllocation` must also return the Check. Change `SELECT ca.quantity, ci.unit_price_vnd,` to `SELECT ca.check_id, ca.quantity, ci.unit_price_vnd,`. Run `sqlc generate`.

- [ ] **Step 2: Two small enablers.** In `internal/discount`, rename `subtotalOf` to `Subtotal` in `engine.go` and `recalculate.go`, including its comment. In `internal/testdb/config.go`, add `"checkledger": {},` after `"catalog": {},` in `allowedPackages`; without it the test database helper refuses the package.

- [ ] **Step 3: Tests.** `testmain_integration_test.go` is a copy of `internal/discount/testmain_integration_test.go` with package `checkledger_test`, variable `ledgerTestDB` and name `"checkledger"`. Then create `world_integration_test.go`:

```go
//go:build integration

package checkledger_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/checkledger"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/testdb/fixtures"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// world is one open Session with two categories, on a fresh database.
type world struct {
	t                            *testing.T
	db                           *sql.DB
	q                            *sqlc.Queries
	actor                        command.Actor
	shiftID, sessionID           uuid.UUID
	coffeeCategory, cakeCategory uuid.UUID
	coffee, cake                 uuid.UUID
	sequence                     int
}

func newWorld(t *testing.T) *world {
	t.Helper()
	db := ledgerTestDB
	w := &world{t: t, db: db, q: sqlc.New(db)}
	w.exec(`TRUNCATE promotion_campaigns, menu_categories, service_sessions,
		sales_shifts, staff_identities RESTART IDENTITY CASCADE`)
	w.exec(`INSERT INTO store_profile (id, store_name, transfer_prefix)
		VALUES (1, 'The MAY Coffee', 'MAY') ON CONFLICT (id) DO NOTHING`)
	w.actor = fixtures.Actor(t, w.q, "CASHIER")
	w.shiftID = fixtures.OpenShift(t, w.q, w.actor.StaffID)
	w.sessionID = w.id(`INSERT INTO service_sessions
		(service_number, sequence, service_mode, state, created_by_staff_identity_id, sales_shift_id)
		VALUES ('S00001', 1, 'TAKEAWAY', 'ACTIVE', $1, $2) RETURNING id`, w.actor.StaffID, w.shiftID)
	w.coffeeCategory, w.coffee = w.menuItem("coffee", 50_000)
	w.cakeCategory, w.cake = w.menuItem("cake", 100_000)
	return w
}

func (w *world) exec(query string, args ...any) {
	w.t.Helper()
	_, err := w.db.Exec(query, args...)
	require.NoError(w.t, err)
}

func (w *world) id(query string, args ...any) uuid.UUID {
	w.t.Helper()
	var id uuid.UUID
	require.NoError(w.t, w.db.QueryRow(query, args...).Scan(&id))
	return id
}

func (w *world) int(query string, args ...any) int64 {
	w.t.Helper()
	var n int64
	require.NoError(w.t, w.db.QueryRow(query, args...).Scan(&n))
	return n
}

func (w *world) menuItem(name string, price int64) (category, item uuid.UUID) {
	w.t.Helper()
	category = w.id(`INSERT INTO menu_categories (name, normalized_name) VALUES ($1, $1) RETURNING id`, name)
	item = w.id(`INSERT INTO menu_items (category_id, name, normalized_name, price_vnd, available)
		VALUES ($1, $2, $2, $3, true) RETURNING id`, category, name, price)
	return category, item
}

func (w *world) campaign() uuid.UUID {
	return w.id(`INSERT INTO promotion_campaigns (name, starts_on) VALUES ('Opening', '2020-01-01') RETURNING id`)
}

func (w *world) promotion(campaign uuid.UUID, name, scope, kind string, value int64) uuid.UUID {
	return w.id(`INSERT INTO promotions (campaign_id, name, scope, kind, value, whole_menu)
		VALUES ($1, $2, $3::text, $4, $5, $3::text = 'ITEM') RETURNING id`, campaign, name, scope, kind, value)
}

func (w *world) check() uuid.UUID {
	return w.id(`INSERT INTO checks (service_session_id) VALUES ($1) RETURNING id`, w.sessionID)
}

// line is a Committed Item allocated in full to one Check.
type line struct {
	committedID, allocationID uuid.UUID
}

func (w *world) line(checkID, item, category uuid.UUID, quantity int, price int64) line {
	w.t.Helper()
	w.sequence++
	// Each Committed Item gets its own draft, so a test can submit it alone.
	draft := w.id(`INSERT INTO order_drafts (service_session_id, state) VALUES ($1, 'COMMITTED') RETURNING id`, w.sessionID)
	draftItem := w.id(`INSERT INTO order_draft_items (order_draft_id, menu_item_id, quantity)
		VALUES ($1, $2, $3) RETURNING id`, draft, item, quantity)
	committed := w.id(`INSERT INTO committed_items (order_draft_id, source_draft_item_id,
		menu_item_id, menu_category_id, category_name, item_name, quantity, unit_price_vnd, total_vnd)
		VALUES ($1, $2, $3, $4, 'c', 'i', $5::int, $6::bigint, $5::int * $6::bigint) RETURNING id`,
		draft, draftItem, item, category, quantity, price)
	return line{committed, w.allocate(committed, checkID, quantity)}
}

func (w *world) allocate(committedID, checkID uuid.UUID, quantity int) uuid.UUID {
	w.sequence++
	return w.id(`INSERT INTO charge_allocations (committed_item_id, check_id, quantity, created_at)
		VALUES ($1, $2, $3, $4) RETURNING id`, committedID, checkID, quantity,
		time.Date(2026, 1, 1, 0, 0, w.sequence, 0, time.UTC))
}

// units submits the Committed Item and returns its Preparation Units in order.
func (w *world) units(committedID uuid.UUID, quantity int) []uuid.UUID {
	w.t.Helper()
	orderID := w.id(`INSERT INTO orders (service_session_id, order_draft_id,
		submitted_by_staff_identity_id, submitted_staff_access_session_id)
		SELECT $1, order_draft_id, $2, $3 FROM committed_items WHERE id = $4 RETURNING id`,
		w.sessionID, w.actor.StaffID, w.actor.SessionID, committedID)
	orderItem := w.id(`INSERT INTO order_items (order_id, committed_item_id) VALUES ($1, $2) RETURNING id`,
		orderID, committedID)
	units := make([]uuid.UUID, quantity)
	for i := range units {
		units[i] = w.id(`INSERT INTO preparation_units (order_item_id, unit_number, service_number, category_name, item_name)
			VALUES ($1, $2, 'S00001', 'c', 'i') RETURNING id`, orderItem, i+1)
	}
	return units
}

// discounts maps each allocation of the Check to its total stored discount.
func (w *world) discounts(checkID uuid.UUID) map[uuid.UUID]int64 {
	w.t.Helper()
	rows, err := w.db.Query(`SELECT a.charge_allocation_id, sum(a.amount_vnd)::bigint
		FROM check_discount_allocations a JOIN check_discounts d ON d.id = a.check_discount_id
		WHERE d.check_id = $1 GROUP BY 1`, checkID)
	require.NoError(w.t, err)
	defer rows.Close()
	result := map[uuid.UUID]int64{}
	for rows.Next() {
		var id uuid.UUID
		var amount int64
		require.NoError(w.t, rows.Scan(&id, &amount))
		result[id] = amount
	}
	require.NoError(w.t, rows.Err())
	return result
}

func (w *world) rows(checkID uuid.UUID) []string {
	w.t.Helper()
	rows, err := w.db.Query(`SELECT d.id::text || ' ' || a.id::text || ' ' || a.amount_vnd
		FROM check_discounts d JOIN check_discount_allocations a ON a.check_discount_id = d.id
		WHERE d.check_id = $1 ORDER BY a.id`, checkID)
	require.NoError(w.t, err)
	defer rows.Close()
	var result []string
	for rows.Next() {
		var row string
		require.NoError(w.t, rows.Scan(&row))
		result = append(result, row)
	}
	require.NoError(w.t, rows.Err())
	return result
}

// waste marks a unit Wasted, as the source of a Comp.
func (w *world) waste(unit, allocationID uuid.UUID) checkledger.WastedUnit {
	w.t.Helper()
	return checkledger.WastedUnit{UnitID: unit, AllocationID: allocationID, WasteID: w.id(`
		INSERT INTO preparation_wastes
			(preparation_unit_id, prior_state, reason, actor_staff_identity_id, staff_access_session_id)
		VALUES ($1, 'READY', 'QUALITY_FAILURE', $2, $3) RETURNING id`,
		unit, w.actor.StaffID, w.actor.SessionID)}
}

func (w *world) by() checkledger.Evidence {
	return checkledger.Evidence{
		StaffID: w.actor.StaffID, AccessSessionID: w.actor.SessionID, ShiftID: w.shiftID,
		At: time.Date(2027, 1, 1, 8, 0, 0, 0, time.UTC),
	}
}

func (w *world) open(checkID uuid.UUID) *checkledger.Check {
	w.t.Helper()
	check, err := checkledger.Open(context.Background(), w.q, checkID)
	require.NoError(w.t, err)
	return check
}

// add commits lines to an open Check: they are allocated, then charged.
func (w *world) add(check *checkledger.Check, lines ...line) {
	w.t.Helper()
	ids := make([]uuid.UUID, len(lines))
	for i, l := range lines {
		ids[i] = l.allocationID
	}
	require.NoError(w.t, check.AddLines(context.Background(), ids))
	w.requireStored(check)
}

// pay inserts a Payment and tells the ledger, as Payment does.
func (w *world) pay(check *checkledger.Check, amount int64) uuid.UUID {
	w.t.Helper()
	id := w.id(`INSERT INTO payments (check_id, sales_shift_id, actor_staff_identity_id,
		staff_access_session_id, applied_amount_vnd, method, cash_tendered_vnd, change_due_vnd)
		VALUES ($1, $2, $3, $4, $5, 'CASH', $5, 0) RETURNING id`,
		check.ID(), w.shiftID, w.actor.StaffID, w.actor.SessionID, amount)
	require.NoError(w.t, check.PaymentRecorded(context.Background(), id, w.by().At))
	return id
}

// requireStored proves the row holds the charge the ledger reports.
func (w *world) requireStored(check *checkledger.Check) {
	w.t.Helper()
	require.Equal(w.t, check.Financials().ChargeVND,
		w.int(`SELECT charge_vnd FROM checks WHERE id = $1`, check.ID()))
}

// settledDetails returns every CHECK_SETTLED payload of the Check.
func (w *world) settledDetails(checkID uuid.UUID) []map[string]any {
	w.t.Helper()
	rows, err := w.db.Query(`SELECT details FROM audit_events
		WHERE event_type = $1 AND details->>'check_id' = $2 ORDER BY id`,
		checkledger.EventSettled, checkID.String())
	require.NoError(w.t, err)
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var raw []byte
		require.NoError(w.t, rows.Scan(&raw))
		details := map[string]any{}
		require.NoError(w.t, json.Unmarshal(raw, &details))
		out = append(out, details)
	}
	require.NoError(w.t, rows.Err())
	return out
}

// specCheck is the Promotion spec's regression example: 162.000 after an ITEM
// and a BILL discount on two coffees and a cake.
func (w *world) specCheck() (_ *checkledger.Check, coffee, cake line) {
	w.t.Helper()
	campaign := w.campaign()
	item := w.promotion(campaign, "Coffee -20%", "ITEM", "PERCENT", 20)
	w.exec(`UPDATE promotions SET whole_menu = false WHERE id = $1`, item)
	w.exec(`INSERT INTO promotion_target_categories VALUES ($1, $2)`, item, w.coffeeCategory)
	w.promotion(campaign, "Bill -10%", "BILL", "PERCENT", 10)
	check := w.open(w.check())
	coffee = w.line(check.ID(), w.coffee, w.coffeeCategory, 2, 50_000)
	cake = w.line(check.ID(), w.cake, w.cakeCategory, 1, 100_000)
	w.add(check, coffee, cake)
	require.Equal(w.t, int64(162_000), check.Financials().ChargeVND)
	// Opened again, because a Check lives for one command.
	return w.open(check.ID()), coffee, cake
}
```

and `check_integration_test.go`:

```go
//go:build integration

package checkledger_test

import (
	"context"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/checkledger"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOpen_RefusesDriftAndTerminalStates(t *testing.T) {
	w := newWorld(t)
	check, _, _ := w.specCheck()
	other := w.check()
	w.exec(`UPDATE checks SET charge_vnd = charge_vnd + 1 WHERE id = $1`, check.ID())
	_, err := checkledger.Open(context.Background(), w.q, check.ID())
	require.ErrorIs(t, err, checkledger.ErrInvariant)

	w.exec(`UPDATE checks SET state = 'MERGED', merged_into_check_id = $2 WHERE id = $1`, other, check.ID())
	_, err = checkledger.Open(context.Background(), w.q, other)
	require.ErrorIs(t, err, checkledger.ErrInvariant)
}

func TestAddLines(t *testing.T) {
	for _, tc := range []struct {
		name         string
		locked       bool
		wantCharge   int64
		wantNewShare int64 // of the added coffee
	}{
		// 150.000 coffee -20% + 100.000 cake = 220.000, then -10%.
		{"unlocked recalculates every line", false, 198_000, 14_000},
		// 162.000 stays; the new coffee gets its ITEM discount only.
		{"locked judges only the new line", true, 202_000, 10_000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t)
			check, _, _ := w.specCheck()
			if tc.locked {
				w.pay(check, 1_000)
			}
			before := w.rows(check.ID())
			added := w.line(check.ID(), w.coffee, w.coffeeCategory, 1, 50_000)
			w.add(check, added)

			assert.Equal(t, tc.wantCharge, check.Financials().ChargeVND)
			assert.Equal(t, tc.wantNewShare, w.discounts(check.ID())[added.allocationID])
			if tc.locked {
				assert.Subset(t, w.rows(check.ID()), before, "a locked discount never changes")
			}
		})
	}
}

// TestCorrections runs each correction before and after the discounts lock.
func TestCorrections(t *testing.T) {
	type correction func(w *world, check *checkledger.Check, coffee line) (checkledger.Adjustment, error)
	ctx := context.Background()
	cancel := func(w *world, check *checkledger.Check, coffee line) (checkledger.Adjustment, error) {
		return check.CancelUnit(ctx, w.units(coffee.committedID, 2)[0], coffee.allocationID, w.by())
	}
	comp := func(w *world, check *checkledger.Check, coffee line) (checkledger.Adjustment, error) {
		unit := w.units(coffee.committedID, 2)[0]
		return check.CompUnit(ctx, w.waste(unit, coffee.allocationID), w.by())
	}
	withdraw := func(w *world, check *checkledger.Check, coffee line) (checkledger.Adjustment, error) {
		return check.Withdraw(ctx, coffee.allocationID, w.by())
	}
	for _, tc := range []struct {
		name                                string
		locked                              bool
		correct                             correction
		wantAmount, wantAfter, wantReleased int64
	}{
		// Unlocked: menu price is adjusted and what stays is discounted again.
		{"unlocked cancel", false, cancel, 50_000, 126_000, 0},
		{"unlocked comp", false, comp, 50_000, 126_000, 0},
		{"unlocked withdraw", false, withdraw, 100_000, 90_000, 0},
		// Locked: each coffee nets 50.000 - 10.000 - 4.000.
		{"locked cancel", true, cancel, 36_000, 126_000, 14_000},
		{"locked comp", true, comp, 36_000, 126_000, 14_000},
		{"locked withdraw", true, withdraw, 72_000, 90_000, 28_000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t)
			check, coffee, _ := w.specCheck()
			if tc.locked {
				w.pay(check, 1_000)
			}
			rows := w.rows(check.ID())

			got, err := tc.correct(w, check, coffee)
			require.NoError(t, err)

			assert.Equal(t, checkledger.Adjustment{ID: got.ID, AmountVND: tc.wantAmount,
				ChargeBeforeVND: 162_000, ChargeAfterVND: tc.wantAfter}, got)
			assert.Equal(t, tc.wantReleased, w.int(`SELECT COALESCE(sum(amount_vnd), 0)::bigint
				FROM discount_releases WHERE charge_adjustment_id = $1`, got.ID))
			w.requireStored(check)
			w.open(check.ID()) // the stored charge still satisfies the equation
			if tc.locked {
				assert.Equal(t, rows, w.rows(check.ID()))
			}
		})
	}
}

func TestCancelUnit_CanRaiseAnUnlockedCharge(t *testing.T) {
	w := newWorld(t)
	w.promotion(w.campaign(), "-50000 from 150000", "BILL", "FIXED", 50_000)
	w.exec(`UPDATE promotions SET min_bill_vnd = 150000`)
	check := w.open(w.check())
	small := w.line(check.ID(), w.coffee, w.coffeeCategory, 1, 10_000)
	w.add(check, small, w.line(check.ID(), w.cake, w.cakeCategory, 1, 140_000))

	got, err := check.CancelUnit(context.Background(), w.units(small.committedID, 1)[0], small.allocationID, w.by())
	require.NoError(t, err)
	assert.Equal(t, int64(100_000), got.ChargeBeforeVND)
	assert.Equal(t, int64(140_000), got.ChargeAfterVND)
}

func TestCancelUnit_LockedReleasesSumToTheDiscount(t *testing.T) {
	w := newWorld(t)
	w.promotion(w.campaign(), "-10000", "BILL", "FIXED", 10_000)
	check := w.open(w.check())
	l := w.line(check.ID(), w.coffee, w.coffeeCategory, 3, 50_000)
	w.add(check, l)
	w.pay(check, 1_000)
	units := w.units(l.committedID, 3)

	for i, released := range []int64{3_333, 3_333, 3_334} {
		got, err := check.CancelUnit(context.Background(), units[i], l.allocationID, w.by())
		require.NoError(t, err)
		assert.Equal(t, 50_000-released, got.AmountVND)
	}
	assert.Zero(t, check.Financials().ChargeVND)
	_, err := check.CancelUnit(context.Background(), units[0], l.allocationID, w.by())
	require.ErrorIs(t, err, checkledger.ErrInvariant, "no unit is left to correct")
}

func TestCorrection_Refusals(t *testing.T) {
	ctx := context.Background()
	t.Run("the same unit twice", func(t *testing.T) {
		w := newWorld(t)
		check, coffee, _ := w.specCheck()
		unit := w.units(coffee.committedID, 2)[0]
		_, err := check.CancelUnit(ctx, unit, coffee.allocationID, w.by())
		require.NoError(t, err)
		_, err = check.CancelUnit(ctx, unit, coffee.allocationID, w.by())
		require.ErrorIs(t, err, checkledger.ErrAlreadyCorrected)
	})
	t.Run("an allocation of another Check", func(t *testing.T) {
		w := newWorld(t)
		_, coffee, _ := w.specCheck()
		_, err := w.open(w.check()).Withdraw(ctx, coffee.allocationID, w.by())
		require.ErrorIs(t, err, checkledger.ErrInvariant)
	})
}

func TestSettleIfCovered(t *testing.T) {
	ctx := context.Background()
	id := func(v uuid.UUID) string { return v.String() }

	t.Run("by payment", func(t *testing.T) {
		w := newWorld(t)
		check, _, _ := w.specCheck()
		payment := w.pay(check, 162_000)
		require.NoError(t, check.SettleIfCovered(ctx, w.by()))
		require.NoError(t, check.SettleIfCovered(ctx, w.by()), "a settled Check is left alone")
		assert.Equal(t, []map[string]any{{
			"check_id": id(check.ID()), "sales_shift_id": id(w.shiftID), "payment_id": id(payment),
			"charge_before_vnd": 162_000.0, "charge_after_vnd": 162_000.0,
		}}, w.settledDetails(check.ID()))
		assert.Equal(t, int64(1), w.int(`SELECT count(*) FROM checks WHERE id = $1 AND state = 'SETTLED'
			AND settled_by_staff_identity_id = $2 AND settled_staff_access_session_id = $3
			AND settled_during_sales_shift_id = $4 AND settled_at = $5 AND discounts_locked_at = $5`,
			check.ID(), w.actor.StaffID, w.actor.SessionID, w.shiftID, w.by().At))
		assert.Equal(t, w.sessionID, w.id(`SELECT service_session_id FROM audit_events
			WHERE event_type = $1`, checkledger.EventSettled), "the event links to its Session")
	})
	t.Run("by corrections", func(t *testing.T) {
		w := newWorld(t)
		check, coffee, _ := w.specCheck()
		w.pay(check, 90_000)
		check = w.open(check.ID())
		got, err := check.Withdraw(ctx, coffee.allocationID, w.by())
		require.NoError(t, err)
		require.NoError(t, check.SettleIfCovered(ctx, w.by()))
		assert.Equal(t, []map[string]any{{
			"check_id": id(check.ID()), "sales_shift_id": id(w.shiftID),
			"charge_before_vnd": 162_000.0, "charge_after_vnd": 90_000.0,
			"charge_adjustment_ids": []any{id(got.ID)},
		}}, w.settledDetails(check.ID()))
	})
	t.Run("not while a balance remains", func(t *testing.T) {
		w := newWorld(t)
		check, _, _ := w.specCheck()
		w.pay(check, 161_999)
		require.False(t, check.Covered())
		require.NoError(t, check.SettleIfCovered(ctx, w.by()))
		assert.Empty(t, w.settledDetails(check.ID()))
	})
	t.Run("a free Check needs a shift", func(t *testing.T) {
		w := newWorld(t)
		w.promotion(w.campaign(), "free", "ITEM", "PERCENT", 100)
		check := w.open(w.check())
		w.add(check, w.line(check.ID(), w.coffee, w.coffeeCategory, 1, 50_000))
		require.True(t, check.Covered())
		by := w.by()
		by.ShiftID = uuid.Nil
		require.Error(t, check.SettleIfCovered(ctx, by))
		require.NoError(t, check.SettleIfCovered(ctx, w.by()))
		require.True(t, check.DiscountsLocked())
	})
}

func TestPaymentVoided(t *testing.T) {
	w := newWorld(t)
	check, _, _ := w.specCheck()
	payment := w.pay(check, 162_000)
	require.NoError(t, check.SettleIfCovered(context.Background(), w.by()))

	reopened, err := check.PaymentVoided(context.Background())
	require.NoError(t, err)
	assert.False(t, reopened, "nothing was voided")

	w.exec(`INSERT INTO payment_voids (payment_id, sales_shift_id, amount_vnd, reason,
		actor_staff_identity_id, staff_access_session_id, approved_by_staff_identity_id)
		VALUES ($1, $2, 162000, 'WRONG_AMOUNT', $3, $4, $3)`,
		payment, w.shiftID, w.actor.StaffID, w.actor.SessionID)
	reopened, err = check.PaymentVoided(context.Background())
	require.NoError(t, err)
	assert.True(t, reopened)
	assert.Equal(t, int64(162_000), check.Financials().BalanceVND)
	assert.True(t, w.open(check.ID()).DiscountsLocked(), "a void never unlocks")

	w.exec(`UPDATE payment_voids SET amount_vnd = 1`)
	_, err = checkledger.Open(context.Background(), w.q, check.ID())
	require.ErrorIs(t, err, checkledger.ErrInvariant, "a partial void is a defect")
}

func TestRearrange(t *testing.T) {
	ctx := context.Background()
	move := func(w *world, l line, to *checkledger.Check) {
		w.exec(`UPDATE charge_allocations SET check_id = $2 WHERE id = $1`, l.allocationID, to.ID())
	}
	t.Run("unlocked Checks are priced again", func(t *testing.T) {
		w := newWorld(t)
		check, coffee, _ := w.specCheck()
		other := w.open(w.check())
		require.NoError(t, check.Unprice(ctx))
		require.ErrorIs(t, check.SettleIfCovered(ctx, w.by()), checkledger.ErrInvariant)
		move(w, coffee, other)
		require.NoError(t, check.Reprice(ctx))
		require.NoError(t, other.Reprice(ctx))
		assert.Equal(t, int64(90_000), check.Financials().ChargeVND)
		assert.Equal(t, int64(72_000), other.Financials().ChargeVND)
	})
	t.Run("a locked Check refuses", func(t *testing.T) {
		w := newWorld(t)
		check, _, _ := w.specCheck()
		w.pay(check, 1_000)
		rows := w.rows(check.ID())
		require.ErrorIs(t, check.Unprice(ctx), checkledger.ErrDiscountsLocked)
		assert.Equal(t, rows, w.rows(check.ID()))
	})
	t.Run("locked discounts move unchanged", func(t *testing.T) {
		w := newWorld(t)
		from, coffee, cake := w.specCheck()
		target := w.open(w.check())
		w.add(target, w.line(target.ID(), w.cake, w.cakeCategory, 1, 100_000))
		require.Equal(t, int64(90_000), target.Financials().ChargeVND)
		rows := append(w.rows(target.ID()), w.rows(from.ID())...)
		move(w, coffee, target)
		move(w, cake, target)
		require.NoError(t, target.TakeDiscounts(ctx, from, w.by().At))
		require.NoError(t, target.Reprice(ctx))
		assert.True(t, target.DiscountsLocked())
		assert.Equal(t, int64(252_000), target.Financials().ChargeVND)
		assert.ElementsMatch(t, rows, w.rows(target.ID()))
	})
}
```

- [ ] **Step 4: See them fail.** `go vet -tags=integration ./internal/checkledger` reports undefined names.

- [ ] **Step 5: Implement.** `equation.go`:

```go
package checkledger

import (
	"errors"
	"fmt"
)

// ErrInvariant reports stored facts that cannot satisfy the Check equation, or
// a stored charge that disagrees with it. That is a defect, never a business
// state: callers do not map it, so it surfaces as a logged 500.
var ErrInvariant = errors.New("check financials do not satisfy their invariant")

// Terms are the stored sums the Check equation is derived from.
type Terms struct {
	BaseChargeVND      int64
	DiscountVND        int64
	LiveAdjustmentVND  int64
	OriginalPaymentVND int64
	VoidedPaymentVND   int64
	CompletedRefundVND int64
}

// Financials is the live financial truth of one Check.
type Financials struct {
	// DiscountVND is the discount term, unchanged.
	DiscountVND int64
	// ChargeVND is the base charge less discounts and live adjustments.
	ChargeVND int64
	// ValidPaymentVND is the original Payment sum less voided Payments.
	ValidPaymentVND int64
	// EffectiveReceivedVND is valid receipt less completed live Refunds. Money
	// that has not moved, a pending Manual QR Refund, is not subtracted.
	EffectiveReceivedVND int64
	// BalanceVND is what the customer still owes.
	BalanceVND int64
	// PendingRefundVND is valid receipt in excess of the charge.
	PendingRefundVND int64
}

// Covered reports whether nothing is left to pay. It holds for a zero charge and
// for a Check that carries a pending Refund: money owed back is a separate
// obligation that closure enforces (ADR-017, ADR-044).
func (f Financials) Covered() bool { return f.BalanceVND == 0 }

// Compute derives the Check equation:
//
//	charge             = base charge - discounts - live adjustments
//	valid payment      = original payments - voided payments
//	effective received = valid payment - completed live refunds
//	balance            = max(charge - effective received, 0)
//	pending refund     = max(effective received - charge, 0)
//
// A negative term or an underflow returns ErrInvariant.
func Compute(in Terms) (Financials, error) {
	for _, term := range []struct {
		name string
		vnd  int64
	}{
		{"base charge", in.BaseChargeVND},
		{"discounts", in.DiscountVND},
		{"live adjustments", in.LiveAdjustmentVND},
		{"original payments", in.OriginalPaymentVND},
		{"voided payments", in.VoidedPaymentVND},
		{"completed refunds", in.CompletedRefundVND},
	} {
		if term.vnd < 0 {
			return Financials{}, fmt.Errorf("%w: %s %d is negative", ErrInvariant, term.name, term.vnd)
		}
	}
	// Each subtraction starts from a non-negative value, so none can overflow.
	charge := in.BaseChargeVND - in.DiscountVND
	if charge >= 0 {
		charge -= in.LiveAdjustmentVND
	}
	if charge < 0 {
		return Financials{}, fmt.Errorf("%w: discounts %d and live adjustments %d exceed base charge %d",
			ErrInvariant, in.DiscountVND, in.LiveAdjustmentVND, in.BaseChargeVND)
	}
	valid := in.OriginalPaymentVND - in.VoidedPaymentVND
	if valid < 0 {
		return Financials{}, fmt.Errorf("%w: voided payments %d exceed original payments %d",
			ErrInvariant, in.VoidedPaymentVND, in.OriginalPaymentVND)
	}
	received := valid - in.CompletedRefundVND
	if received < 0 {
		return Financials{}, fmt.Errorf("%w: completed refunds %d exceed valid receipt %d",
			ErrInvariant, in.CompletedRefundVND, valid)
	}
	return Financials{
		DiscountVND:          in.DiscountVND,
		ChargeVND:            charge,
		ValidPaymentVND:      valid,
		EffectiveReceivedVND: received,
		BalanceVND:           max(charge-received, 0),
		PendingRefundVND:     max(received-charge, 0),
	}, nil
}
```

`check.go`:

```go
// Package checkledger owns what a live Check owes. It is the only code that
// writes its charge, its discounts, its Charge Adjustments and its settlement,
// and the only Go implementation of the Check equation. Sales still marks a Check
// MERGED or ABANDONED, which ends its ledger.
//
// It is a leaf: it imports internal/discount for the calculation and the sqlc
// adapter, and no slice. It takes no lock. Every function here requires the
// caller to hold the Check's row lock, taken by an earlier statement of the same
// transaction, so lock order stays the caller's (ADR-030, ADR-031).
package checkledger

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
)

// The Check states money can move in. A MERGED or ABANDONED Check has none.
const (
	StateOpen    = "OPEN"
	StateSettled = "SETTLED"
)

// ErrDiscountsLocked refuses to rearrange a Check whose discounts are fixed.
var ErrDiscountsLocked = errors.New("check discounts are locked")

// Evidence is who changes a Check, in which open Sales Shift, and when.
type Evidence struct {
	StaffID         uuid.UUID
	AccessSessionID uuid.UUID
	ShiftID         uuid.UUID
	At              time.Time
}

// Check is one locked Check, for the length of one command.
type Check struct {
	q          *sqlc.Queries
	id         uuid.UUID
	state      string
	locked     bool
	unpriced   bool
	financials Financials

	// What a settlement audit reports.
	openedChargeVND int64
	paymentID       *uuid.UUID
	adjustmentIDs   []uuid.UUID
}

// Open reads a locked Check's money and verifies its stored charge, so that no
// command builds on a drifted one.
func Open(ctx context.Context, q *sqlc.Queries, checkID uuid.UUID) (*Check, error) {
	c := &Check{q: q, id: checkID}
	storedVND, err := c.read(ctx)
	if err != nil {
		return nil, err
	}
	if c.state != StateOpen && c.state != StateSettled {
		return nil, fmt.Errorf("%w: check %s is %s", ErrInvariant, checkID, c.state)
	}
	if storedVND != c.financials.ChargeVND {
		slog.Error("check charge does not match its allocations, discounts and adjustments",
			"check_id", checkID, "stored_charge_vnd", storedVND,
			"computed_charge_vnd", c.financials.ChargeVND)
		return nil, fmt.Errorf("%w: check %s stored %d, computed %d",
			ErrInvariant, checkID, storedVND, c.financials.ChargeVND)
	}
	c.openedChargeVND = storedVND
	return c, nil
}

// ID returns the Check's id.
func (c *Check) ID() uuid.UUID { return c.id }

// Financials returns the Check's money after the last change.
func (c *Check) Financials() Financials { return c.financials }

// DiscountsLocked reports whether the Check's discounts are fixed.
func (c *Check) DiscountsLocked() bool { return c.locked }

// Covered reports whether SettleIfCovered would settle the Check.
func (c *Check) Covered() bool { return c.state == StateOpen && c.financials.Covered() }

// AddLines charges the Check for Charge Allocations the caller just inserted. A
// locked Check keeps its discounts and only the new lines are judged; any other
// is recalculated whole.
func (c *Check) AddLines(ctx context.Context, allocationIDs []uuid.UUID) error {
	if c.locked {
		if err := discountNewLines(ctx, c.q, c.id, allocationIDs); err != nil {
			return err
		}
	}
	return c.Reprice(ctx)
}

// Unprice removes the discounts of an unlocked Check so that the caller can
// rewrite its Charge Allocations. Reprice it afterwards, or mark it MERGED.
func (c *Check) Unprice(ctx context.Context) error {
	if c.locked {
		return fmt.Errorf("%w: check %s", ErrDiscountsLocked, c.id)
	}
	if err := c.q.DeleteCheckDiscounts(ctx, c.id); err != nil {
		return fmt.Errorf("delete discounts of check %s: %w", c.id, err)
	}
	c.unpriced = true
	return nil
}

// TakeDiscounts hands every discount of from to this Check unchanged, and locks
// this Check. The caller moves the Charge Allocations and live Charge Adjustments
// they fall on, then calls Reprice.
func (c *Check) TakeDiscounts(ctx context.Context, from *Check, at time.Time) error {
	if err := c.q.MoveCheckDiscounts(ctx, sqlc.MoveCheckDiscountsParams{
		FromCheckID: from.id, ToCheckID: c.id,
	}); err != nil {
		return fmt.Errorf("move discounts of check %s: %w", from.id, err)
	}
	if err := c.lockDiscounts(ctx, at); err != nil {
		return err
	}
	c.unpriced = true
	return nil
}

// Reprice recalculates the discounts of an unlocked Check, then derives and
// stores the charge from the Check's facts. The charge may rise.
func (c *Check) Reprice(ctx context.Context) error {
	if !c.locked {
		if err := replaceDiscounts(ctx, c.q, c.id); err != nil {
			return err
		}
	}
	if _, err := c.read(ctx); err != nil {
		return err
	}
	if err := c.q.SetCheckCharge(ctx, sqlc.SetCheckChargeParams{
		ID: c.id, ChargeVnd: c.financials.ChargeVND,
	}); err != nil {
		return fmt.Errorf("store charge of check %s: %w", c.id, err)
	}
	c.unpriced = false
	return nil
}

func (c *Check) lockDiscounts(ctx context.Context, at time.Time) error {
	if err := c.q.LockCheckDiscounts(ctx, sqlc.LockCheckDiscountsParams{ID: c.id, LockedAt: at}); err != nil {
		return fmt.Errorf("lock discounts of check %s: %w", c.id, err)
	}
	c.locked = true
	return nil
}

// read refreshes the Check from its facts and returns the stored charge.
func (c *Check) read(ctx context.Context) (int64, error) {
	row, err := c.q.GetCheckLedger(ctx, c.id)
	if err != nil {
		return 0, fmt.Errorf("read ledger of check %s: %w", c.id, err)
	}
	if row.MismatchedVoids != 0 {
		return 0, fmt.Errorf("%w: check %s has %d void(s) that differ from their payment",
			ErrInvariant, c.id, row.MismatchedVoids)
	}
	financials, err := Compute(Terms{
		BaseChargeVND:      row.BaseChargeVnd,
		DiscountVND:        row.DiscountVnd,
		LiveAdjustmentVND:  row.LiveAdjustmentVnd,
		OriginalPaymentVND: row.OriginalPaymentVnd,
		VoidedPaymentVND:   row.VoidedPaymentVnd,
		CompletedRefundVND: row.CompletedRefundVnd,
	})
	if err != nil {
		return 0, fmt.Errorf("check %s: %w", c.id, err)
	}
	c.state, c.locked, c.financials = row.State, row.DiscountsLocked, financials
	return row.ChargeVnd, nil
}
```

`discounts.go`:

```go
package checkledger

import (
	"context"
	"database/sql"
	"fmt"
	"slices"

	"github.com/Mirai3103/open-pos/apps/server/internal/discount"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
)

// replaceDiscounts evaluates an unlocked Check whole, at its stored moments,
// against the Promotions of now.
func replaceDiscounts(ctx context.Context, q *sqlc.Queries, checkID uuid.UUID) error {
	state, err := q.GetCheckDiscountState(ctx, checkID)
	if err != nil {
		return fmt.Errorf("read discount state of check %s: %w", checkID, err)
	}
	if state.DiscountsLockedAt.Valid {
		return ErrDiscountsLocked
	}
	lines, err := discount.CheckLines(ctx, q, checkID)
	if err != nil {
		return err
	}
	promotions, err := discount.LoadPromotions(ctx, q)
	if err != nil {
		return err
	}
	result, err := discount.Evaluate(lines, promotions, state.DiscountEvaluatedAt)
	if err != nil {
		return fmt.Errorf("evaluate discounts of check %s: %w", checkID, err)
	}
	if err := q.DeleteCheckDiscounts(ctx, checkID); err != nil {
		return fmt.Errorf("delete discounts of check %s: %w", checkID, err)
	}
	return insertDiscounts(ctx, q, checkID, result.Applied)
}

// discountNewLines gives ITEM discounts to lines just added to a locked Check
// and leaves its other discounts alone. Bill bounds are tested on the Subtotal
// including the new lines, which must have no discounts yet.
func discountNewLines(ctx context.Context, q *sqlc.Queries, checkID uuid.UUID,
	allocationIDs []uuid.UUID,
) error {
	lines, err := discount.CheckLines(ctx, q, checkID)
	if err != nil {
		return err
	}
	promotions, err := discount.LoadPromotions(ctx, q)
	if err != nil {
		return err
	}
	subtotal, err := discount.Subtotal(lines)
	if err != nil {
		return fmt.Errorf("subtotal of check %s: %w", checkID, err)
	}
	var added []discount.Line
	for _, line := range lines {
		if slices.Contains(allocationIDs, line.AllocationID) {
			added = append(added, line)
		}
	}
	applied, err := discount.EvaluateItems(added, promotions, subtotal)
	if err != nil {
		return fmt.Errorf("evaluate added lines of check %s: %w", checkID, err)
	}
	return insertDiscounts(ctx, q, checkID, applied)
}

func insertDiscounts(ctx context.Context, q *sqlc.Queries, checkID uuid.UUID, applied []discount.Applied) error {
	for _, a := range applied {
		p := a.Promotion
		maxDiscount := sql.NullInt64{}
		if p.MaxDiscountVND != nil {
			maxDiscount = sql.NullInt64{Int64: *p.MaxDiscountVND, Valid: true}
		}
		id, err := q.InsertCheckDiscount(ctx, sqlc.InsertCheckDiscountParams{
			CheckID: checkID, PromotionID: p.ID, CampaignID: p.CampaignID,
			CampaignName: p.CampaignName, PromotionName: p.Name,
			Scope: string(p.Scope), Kind: string(p.Kind), Value: p.Value,
			MaxDiscountVnd: maxDiscount,
		})
		if err != nil {
			return fmt.Errorf("insert discount of check %s: %w", checkID, err)
		}
		allocationIDs := make([]uuid.UUID, len(a.Shares))
		amounts := make([]int64, len(a.Shares))
		for i, share := range a.Shares {
			allocationIDs[i], amounts[i] = share.AllocationID, share.AmountVND
		}
		if err := q.InsertCheckDiscountAllocations(ctx, sqlc.InsertCheckDiscountAllocationsParams{
			CheckDiscountID: id, ChargeAllocationIds: allocationIDs, Amounts: amounts,
		}); err != nil {
			return fmt.Errorf("insert discount allocations of check %s: %w", checkID, err)
		}
	}
	return nil
}
```

`price.go`:

```go
package checkledger

import (
	"context"
	"fmt"

	"github.com/Mirai3103/open-pos/apps/server/internal/discount"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
)

// release is what one correction hands back of one discount allocation.
type release struct {
	checkDiscountAllocationID uuid.UUID
	amountVND                 int64
}

// price is what a correction takes off a Check: menu price while its discounts
// are unlocked, net price and the releases that explain it afterwards.
type price struct {
	checkID  uuid.UUID
	netVND   int64
	releases []release
}

// priceCorrection prices the removal of one unit of the allocation, or of every
// unit left on it. Record each correction before pricing the next: a price
// derives from what is left.
func priceCorrection(ctx context.Context, q *sqlc.Queries, allocationID uuid.UUID, all bool) (price, error) {
	allocation, err := q.GetCorrectionAllocation(ctx, allocationID)
	if err != nil {
		return price{}, fmt.Errorf("read allocation %s: %w", allocationID, err)
	}
	remaining := allocation.Quantity - allocation.CorrectedUnits
	if allocation.Withdrawn || remaining <= 0 {
		return price{}, fmt.Errorf("%w: allocation %s has no unit left to correct", ErrInvariant, allocationID)
	}
	units := int32(1)
	if all {
		units = remaining
	}
	// An unlocked Check has no releases to make: its discounts are recalculated
	// on what stays, so these rows are only read once they are fixed.
	correction := price{checkID: allocation.CheckID, netVND: allocation.UnitPriceVnd * int64(units)}
	if !allocation.Locked {
		return correction, nil
	}
	discounts, err := q.ListRemainingAllocationDiscounts(ctx, allocationID)
	if err != nil {
		return price{}, fmt.Errorf("list discounts of allocation %s: %w", allocationID, err)
	}
	for _, d := range discounts {
		share := d.RemainingVnd
		if !all {
			share = discount.SplitUnitShare(d.RemainingVnd, remaining)
		}
		if share <= 0 {
			continue
		}
		correction.netVND -= share
		correction.releases = append(correction.releases, release{d.ID, share})
	}
	return correction, nil
}
```

`correction.go`:

```go
package checkledger

import (
	"context"
	"errors"
	"fmt"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

// The stored Charge Adjustment kinds and scopes.
const (
	KindCancellation = "CANCELLATION"
	KindComp         = "COMP"
	KindWithdrawal   = "WITHDRAWAL"

	ScopeLiveCheck = "LIVE_CHECK"
	ScopePostSale  = "POST_SALE"
)

// ErrAlreadyCorrected reports a unit that already carries an adjustment of the
// same kind. Each command maps it to its own conflict.
var ErrAlreadyCorrected = errors.New("the unit already carries this correction")

// Adjustment is one recorded correction. A post-sale one changes no stored
// charge and leaves both charges zero.
type Adjustment struct {
	ID              uuid.UUID
	AmountVND       int64
	ChargeBeforeVND int64
	ChargeAfterVND  int64
}

// WastedUnit is a charged unit whose Waste a Comp waives.
type WastedUnit struct {
	UnitID, WasteID, AllocationID uuid.UUID
}

// CancelUnit takes one cancelled unit off the Check.
func (c *Check) CancelUnit(ctx context.Context, unitID, allocationID uuid.UUID, by Evidence) (Adjustment, error) {
	return c.correct(ctx, false, sqlc.InsertChargeAdjustmentParams{
		Kind:               KindCancellation,
		PreparationUnitID:  uuid.NullUUID{UUID: unitID, Valid: true},
		ChargeAllocationID: allocationID,
	}, by)
}

// CompUnit waives one Wasted unit's charge.
func (c *Check) CompUnit(ctx context.Context, unit WastedUnit, by Evidence) (Adjustment, error) {
	return c.correct(ctx, false, unit.adjustment(), by)
}

// Withdraw takes every unit left on an unsubmitted Charge Allocation off the
// Check.
func (c *Check) Withdraw(ctx context.Context, allocationID uuid.UUID, by Evidence) (Adjustment, error) {
	return c.correct(ctx, true, sqlc.InsertChargeAdjustmentParams{
		Kind: KindWithdrawal, ChargeAllocationID: allocationID,
	}, by)
}

// CompSoldUnit records a Comp against a Completed Sale. The closed sale's Check
// is not rewritten.
func CompSoldUnit(ctx context.Context, q *sqlc.Queries, saleID uuid.UUID, unit WastedUnit, by Evidence) (Adjustment, error) {
	params := unit.adjustment()
	params.Scope = ScopePostSale
	params.CompletedSaleID = uuid.NullUUID{UUID: saleID, Valid: true}
	correction, err := priceCorrection(ctx, q, unit.AllocationID, false)
	if err != nil {
		return Adjustment{}, err
	}
	return record(ctx, q, correction, params, by)
}

func (u WastedUnit) adjustment() sqlc.InsertChargeAdjustmentParams {
	return sqlc.InsertChargeAdjustmentParams{
		Kind:               KindComp,
		PreparationUnitID:  uuid.NullUUID{UUID: u.UnitID, Valid: true},
		PreparationWasteID: uuid.NullUUID{UUID: u.WasteID, Valid: true},
		ChargeAllocationID: u.AllocationID,
	}
}

// correct records one live adjustment and reprices the Check.
func (c *Check) correct(ctx context.Context, all bool, params sqlc.InsertChargeAdjustmentParams,
	by Evidence,
) (Adjustment, error) {
	correction, err := priceCorrection(ctx, c.q, params.ChargeAllocationID, all)
	if err != nil {
		return Adjustment{}, err
	}
	if correction.checkID != c.id {
		return Adjustment{}, fmt.Errorf("%w: allocation %s belongs to check %s, not %s",
			ErrInvariant, params.ChargeAllocationID, correction.checkID, c.id)
	}
	params.Scope = ScopeLiveCheck
	adjustment, err := record(ctx, c.q, correction, params, by)
	if err != nil {
		return Adjustment{}, err
	}
	adjustment.ChargeBeforeVND = c.financials.ChargeVND
	if err := c.Reprice(ctx); err != nil {
		return Adjustment{}, err
	}
	adjustment.ChargeAfterVND = c.financials.ChargeVND
	c.adjustmentIDs = append(c.adjustmentIDs, adjustment.ID)
	return adjustment, nil
}

// record appends the adjustment and what it releases.
func record(ctx context.Context, q *sqlc.Queries, correction price,
	params sqlc.InsertChargeAdjustmentParams, by Evidence,
) (Adjustment, error) {
	params.CheckID = correction.checkID
	params.SalesShiftID = by.ShiftID
	params.AmountVnd = correction.netVND
	params.CreatedAt = by.At
	row, err := q.InsertChargeAdjustment(ctx, params)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" &&
			pgErr.ConstraintName == "charge_adjustment_kind_unit_unique" {
			return Adjustment{}, fmt.Errorf("%w: unit %s, %s",
				ErrAlreadyCorrected, params.PreparationUnitID.UUID, params.Kind)
		}
		return Adjustment{}, fmt.Errorf("insert charge adjustment: %w", err)
	}
	for _, r := range correction.releases {
		if err := q.InsertDiscountRelease(ctx, sqlc.InsertDiscountReleaseParams{
			ChargeAdjustmentID:        row.ID,
			CheckDiscountAllocationID: r.checkDiscountAllocationID,
			AmountVnd:                 r.amountVND,
		}); err != nil {
			return Adjustment{}, fmt.Errorf("record discount release of adjustment %s: %w", row.ID, err)
		}
	}
	return Adjustment{ID: row.ID, AmountVND: row.AmountVnd}, nil
}
```

`settlement.go`:

```go
package checkledger

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
)

// EventSettled is the audit event every settlement writes.
const EventSettled = "CHECK_SETTLED"

// settledAudit is the one CHECK_SETTLED payload. check_id is what links the
// event to its Service Session (ADR-073). The charge before is the one the
// command found; a Payment changes no charge, so both are then equal.
type settledAudit struct {
	CheckID             uuid.UUID   `json:"check_id"`
	SalesShiftID        uuid.UUID   `json:"sales_shift_id"`
	ChargeBeforeVND     int64       `json:"charge_before_vnd"`
	ChargeAfterVND      int64       `json:"charge_after_vnd"`
	PaymentID           *uuid.UUID  `json:"payment_id,omitempty"`
	ChargeAdjustmentIDs []uuid.UUID `json:"charge_adjustment_ids,omitempty"`
}

// PaymentRecorded tells the ledger the caller inserted a Payment. It fixes the
// Check's discounts and never recalculates them: the amount shown is the amount
// collected.
func (c *Check) PaymentRecorded(ctx context.Context, paymentID uuid.UUID, at time.Time) error {
	if err := c.lockDiscounts(ctx, at); err != nil {
		return err
	}
	if _, err := c.read(ctx); err != nil {
		return err
	}
	c.paymentID = &paymentID
	return nil
}

// PaymentVoided tells the ledger the caller inserted a Payment Void. A SETTLED
// Check left with a balance reopens, and PaymentVoided reports it. Its discounts
// stay locked.
func (c *Check) PaymentVoided(ctx context.Context) (reopened bool, err error) {
	if _, err := c.read(ctx); err != nil {
		return false, err
	}
	if c.state != StateSettled || c.financials.Covered() {
		return false, nil
	}
	if err := c.q.ReopenCheckAfterPaymentVoid(ctx, c.id); err != nil {
		return false, fmt.Errorf("reopen check %s: %w", c.id, err)
	}
	c.state = StateOpen
	return true, nil
}

// SettleIfCovered settles an OPEN Check with nothing left to pay, which locks
// its discounts, and writes CHECK_SETTLED. Any other Check is left alone: a
// SETTLED one keeps its first evidence. Call it once, after the command's last
// change to the Check.
func (c *Check) SettleIfCovered(ctx context.Context, by Evidence) error {
	if c.unpriced {
		return fmt.Errorf("%w: check %s was not repriced", ErrInvariant, c.id)
	}
	if !c.Covered() {
		return nil
	}
	if by.ShiftID == uuid.Nil {
		return fmt.Errorf("settle check %s: no sales shift given", c.id)
	}
	valid := func(id uuid.UUID) uuid.NullUUID { return uuid.NullUUID{UUID: id, Valid: true} }
	if err := c.q.SettleCheck(ctx, sqlc.SettleCheckParams{
		ID:                          c.id,
		SettledAt:                   sql.NullTime{Time: by.At, Valid: true},
		SettledByStaffIdentityID:    valid(by.StaffID),
		SettledDuringSalesShiftID:   valid(by.ShiftID),
		SettledStaffAccessSessionID: valid(by.AccessSessionID),
	}); err != nil {
		return fmt.Errorf("settle check %s: %w", c.id, err)
	}
	c.state, c.locked = StateSettled, true

	details, err := json.Marshal(settledAudit{
		CheckID:             c.id,
		SalesShiftID:        by.ShiftID,
		ChargeBeforeVND:     c.openedChargeVND,
		ChargeAfterVND:      c.financials.ChargeVND,
		PaymentID:           c.paymentID,
		ChargeAdjustmentIDs: c.adjustmentIDs,
	})
	if err != nil {
		return fmt.Errorf("marshal %s audit details: %w", EventSettled, err)
	}
	if _, err := c.q.InsertAuditEvent(ctx, sqlc.InsertAuditEventParams{
		EventType:  EventSettled,
		ActorID:    valid(by.StaffID),
		SessionID:  valid(by.AccessSessionID),
		Details:    details,
		OccurredAt: by.At,
	}); err != nil {
		return fmt.Errorf("insert %s audit event: %w", EventSettled, err)
	}
	return nil
}
```

- [ ] **Step 6: Verify** `checkledger` and `discount`. One logged "check charge does not match" error is expected, from the drift test.
- [ ] **Step 7: Commit** `feat(checkledger): add the Check ledger module (#64)`

---

### Task 2: One equation, for the projection and Refunds

**Files:**
- Create: `internal/checkledger/equation_test.go`
- Modify: `internal/sales/financials.go`, `financials_test.go`, `projection.go`, `payments.go`, `refund.go`, `errors.go`, `domain.go`; `internal/preparation/errors.go`

**Interfaces (consumes):** `Compute`, `Terms`, `Financials`, `Open`, the constants, `ErrInvariant`.

- [ ] **Step 1: Move the equation tests.** Move every `TestComputeCheckFinancials*` from `sales/financials_test.go` to `checkledger/equation_test.go` (package `checkledger`, no build tag). Rename `ComputeCheckFinancials` to `Compute`, `CheckFinancialInputs` to `Terms`, `ErrFinancialInvariantViolated` to `ErrInvariant`, and the tests to `TestCompute*`. Values do not change. `TestRemainingRefundableVND` stays in Sales. Run `go test ./internal/checkledger/`; it passes.

- [ ] **Step 2: Aliases.** In `sales/errors.go` and `preparation/errors.go`, keeping each comment:

```go
ErrChargeInvariantViolated = checkledger.ErrInvariant
```

In `sales/domain.go`, point the shared literals at the ledger:

```go
CheckStateOpen               = checkledger.StateOpen
CheckStateSettled            = checkledger.StateSettled
ChargeAdjustmentKindWithdrawal = checkledger.KindWithdrawal
ChargeAdjustmentKindComp       = checkledger.KindComp
CompScopeLiveCheck           = checkledger.ScopeLiveCheck
CompScopePostSale            = checkledger.ScopePostSale
EventCheckSettled            = checkledger.EventSettled
```

- [ ] **Step 3: Projection.** Delete `CheckFinancialInputs`, `CheckFinancials` and `ComputeCheckFinancials` from `financials.go`. In `projection.go` `checkFacts.check`, call `checkledger.Compute(checkledger.Terms{…})` with the same fields, and wrap its error like this:

```go
if err != nil {
	// %v, not %w: the open-tabs list leaves out a Session whose charge has
	// drifted, but impossible facts must still fail it.
	return CheckResponse{}, fmt.Errorf("%w: check %s: %v", ErrFinancialInvariantViolated, row.ID, err)
}
```

The comparison with `row.ChargeVnd` and the settlement-state guard stay as they are. Replace `SettlesCheck(financials.BalanceVND)` with `financials.Covered()`.

- [ ] **Step 4: `checkBalance`.** Until Task 7 removes it, reduce it to the ledger:

```go
func checkBalance(ctx context.Context, q *sqlc.Queries, checkID uuid.UUID) (int64, error) {
	check, err := checkledger.Open(ctx, q, checkID)
	if err != nil {
		return 0, err
	}
	return check.Financials().BalanceVND, nil
}
```

Drop the charge argument at its callers. **Check each caller stores the new charge before calling it.** Comp, both withdrawals, Commit and the restructurings do today.

- [ ] **Step 5: Refund.** Delete `loadCheckPendingRefundVND`. In `loadPendingRefundHeadroom` and `assertRefundConfirmationHeadroom`, the live branch becomes:

```go
check, err := checkledger.Open(ctx, q, checkID) // refund.CheckID when confirming
if err != nil {
	return 0, "", err
}
pendingVND := check.Financials().PendingRefundVND
```

`loadPendingRefundHeadroom` still needs `ListCheckRefunds` for `loadPendingLiveRefundVND`. Remove the parameters this leaves unused: the stored charge in both functions, and `checkPayments` through `assertRefundHeadroom`. `revalidateRefundPaymentSources` then returns only an error. Do not call `Open` on the post-sale branch.

- [ ] **Step 6: Verify** `checkledger`, `sales`, `preparation`. `TestListActiveSessionsExcludesChargeViolatingSession` proves the error split in Step 3.
- [ ] **Step 7: Commit** `refactor(sales): derive Check financials from the ledger (#64)`

---

### Task 3: Payment and Void

**Files:**
- Modify: `internal/sales/payments.go`, `payment_void.go`, `discounts.go`
- Modify: `apps/web/src/features/history/lib/audit-details.ts`, `audit-details.test.ts`
- Test: `internal/sales/payments_integration_test.go`

**Interfaces (consumes):** `Open`, `PaymentRecorded`, `PaymentVoided`, `SettleIfCovered`.
**Interfaces (produces):** `ledgerEvidence(actor Actor, shiftID uuid.UUID, at time.Time) checkledger.Evidence` in `sales/discounts.go`, used by Tasks 4, 5 and 7.

- [ ] **Step 1: Failing web test.** Add to `audit-details.test.ts`:

```ts
  it("labels what a settlement did to the charge", () => {
    expect(
      detailEntries({ charge_before_vnd: 162000, charge_after_vnd: 90000, charge_adjustment_ids: [UUID] }).map(
        (entry) => entry.label,
      ),
    ).toEqual(["Tiền hóa đơn trước", "Tiền hóa đơn sau", "Mã điều chỉnh"]);
  });
```

Run `bun test src/features/history/lib/audit-details.test.ts` in `apps/web`; it fails. Add to `DETAIL_LABELS` and rerun:

```ts
  charge_before_vnd: "Tiền hóa đơn trước",
  charge_after_vnd: "Tiền hóa đơn sau",
  charge_adjustment_ids: "Mã điều chỉnh",
```

- [ ] **Step 2: Failing server test.** In the test that pays a Check in full, read the `CHECK_SETTLED` details and assert `charge_before_vnd` and `charge_after_vnd` both equal the charge and `payment_id` is the Payment. It fails: the keys are missing.

- [ ] **Step 3: Payment.** In `discounts.go`:

```go
// ledgerEvidence is who changes a Check, in the open Shift the caller locked.
func ledgerEvidence(actor Actor, shiftID uuid.UUID, at time.Time) checkledger.Evidence {
	return checkledger.Evidence{
		StaffID: actor.StaffID, AccessSessionID: actor.SessionID, ShiftID: shiftID, At: at,
	}
}
```

In `recordPayment`, after `lockCheckForMutation`:

```go
ledger, err := checkledger.Open(ctx, q, check.ID)
if err != nil {
	return zero, AuditRecord{}, err
}
if balanceVND := ledger.Financials().BalanceVND; in.AppliedAmountVND > balanceVND {
	return zero, AuditRecord{}, fmt.Errorf("%w: applying %d to a balance of %d",
		ErrPaymentExceedsBalance, in.AppliedAmountVND, balanceVND)
}
```

`InsertPayment` stays. Everything from `discount.Lock` to the settlement becomes:

```go
if err := ledger.PaymentRecorded(ctx, paymentID, receivedAt); err != nil {
	return zero, AuditRecord{}, err
}
if err := ledger.SettleIfCovered(ctx,
	ledgerEvidence(actor, check.SalesShiftID, receivedAt)); err != nil {
	return zero, AuditRecord{}, err
}
```

Delete `settleCheckByPayment`. Keep `checkSettledAudit` until Task 7, without its `PaymentID` field.

- [ ] **Step 4: Void.** In `applyVoidPayment`, open the ledger after `assertPaymentVoidable` and before `InsertPaymentVoid`. Pass it to `reopenCheckAfterPaymentVoid`, whose body becomes:

```go
reopened, err := ledger.PaymentVoided(ctx)
if err != nil || !reopened {
	return err
}
financials := ledger.Financials()
return writeSalesAudit(ctx, q, actor, occurredAt, EventCheckReopenedAfterPaymentVoid,
	checkReopenedAfterPaymentVoidAudit{
		CheckID:          checkRow.ID,
		PaymentVoidID:    voidID,
		PaymentID:        paymentRow.ID,
		ServiceSessionID: checkRow.ServiceSessionID,
		SalesShiftID:     paymentRow.SalesShiftID,
		PriorState:       CheckStateSettled,
		ResultingState:   CheckStateOpen,
		ChargeVND:        financials.ChargeVND,
		BalanceVND:       financials.BalanceVND,
		VoidedAmountVND:  paymentRow.AppliedAmountVnd,
	})
```

- [ ] **Step 5: Verify** `sales`, then `bun test src/features/history` in `apps/web`.
- [ ] **Step 6: Commit** `refactor(sales): record Payments and Voids through the Check ledger (#64)`

---

### Task 4: Comp

**Files:**
- Modify: `internal/sales/comp.go`
- Test: `internal/sales/comp_integration_test.go`

**Interfaces (consumes):** `CompUnit`, `CompSoldUnit`, `WastedUnit`, `Adjustment`, `ErrAlreadyCorrected`, `ledgerEvidence`.

- [ ] **Step 1: Failing test.** Beside the settlement audit assertions (near line 699), assert that `charge_adjustment_ids` is a one-item list holding the Comp's adjustment id. It fails.

- [ ] **Step 2: Price through the ledger.** `correctCompedUnit` keeps its `PreparationUnitHasComp` test first, because a unit already comped may leave nothing to price. The rest becomes:

```go
// correctCompedUnit records the Comp's adjustment: on the opened live Check, or
// against the Completed Sale when check is nil. The returned source carries the
// corrected amount.
func correctCompedUnit(ctx context.Context, q *sqlc.Queries, req compRequest,
	source compWasteSource, check *checkledger.Check,
) (compWasteSource, checkledger.Adjustment, error) {
	comped, err := q.PreparationUnitHasComp(ctx, source.PreparationUnitID)
	if err != nil {
		return source, checkledger.Adjustment{}, fmt.Errorf("check existing comp: %w", err)
	}
	if comped {
		return source, checkledger.Adjustment{}, fmt.Errorf(
			"%w: unit %s already carries a comp", ErrWasteAlreadyComped, source.PreparationUnitID)
	}
	unit := checkledger.WastedUnit{
		UnitID:       source.PreparationUnitID,
		WasteID:      source.WasteID,
		AllocationID: source.ChargeAllocationID.UUID,
	}
	by := ledgerEvidence(req.actor, req.shiftID, req.occurredAt)
	var adjustment checkledger.Adjustment
	if check != nil {
		adjustment, err = check.CompUnit(ctx, unit, by)
	} else {
		adjustment, err = checkledger.CompSoldUnit(ctx, q, source.CompletedSaleID.UUID, unit, by)
	}
	if errors.Is(err, checkledger.ErrAlreadyCorrected) {
		return source, adjustment, fmt.Errorf("%w: %v", ErrWasteAlreadyComped, err)
	}
	if err != nil {
		return source, adjustment, fmt.Errorf("comp unit %s: %w", source.PreparationUnitID, err)
	}
	source.AmountVND = adjustment.AmountVND
	return source, adjustment, nil
}
```

- [ ] **Step 3: Live Comp.** In `applyLiveCompWaste`, drop the `lockedCheck` parameter. In order: `Open` the Check; `correctCompedUnit(…, check)`; `insertSalesComp`; write `CHECK_CHARGE_ADJUSTED` with `&adjustment.ChargeBeforeVND` and `&adjustment.ChargeAfterVND`; then

```go
if err := check.SettleIfCovered(ctx,
	ledgerEvidence(req.actor, req.shiftID, req.occurredAt)); err != nil {
	return CompResult{}, AuditRecord{}, err
}
```

then load the Session. The post-sale path passes a nil Check.

- [ ] **Step 4: Remove** `assertLiveCompAdmissible`, `compedCheckCharge`, `applyLiveCompCharge`, `compSettledAudit`, and the `constraintChargeAdjustmentKindUnitUnique` constant with its case in `mapCompDBError`. The other two constraints there still matter.
- [ ] **Step 5: Verify** `sales`.
- [ ] **Step 6: Commit** `refactor(sales): comp through the Check ledger (#64)`

---

### Task 5: Withdrawals, and the drift Withdraw Round hid

**Files:**
- Modify: `internal/sales/checkout_recovery.go`
- Test: `internal/sales/round_withdrawal_integration_test.go`

**Interfaces (consumes):** `Open`, `Withdraw`, `SettleIfCovered`, `ledgerEvidence`.

- [ ] **Step 1: Failing test.**

```go
// A stored charge that disagrees with its facts is a defect: Withdraw Round
// must report it, not recalculate over it.
func TestWithdrawRound_RefusesDriftedCharge(t *testing.T) {
	env := newRecoveryEnv(t)
	session, checkID := env.stuckRound(t)
	_, err := env.DB.Exec(`UPDATE checks SET charge_vnd = charge_vnd + 1000 WHERE id = $1`, checkID)
	require.NoError(t, err)

	_, status, err := env.withdrawRound(t, session.ID, uuid.New())

	require.Equal(t, http.StatusInternalServerError, status)
	require.ErrorIs(t, err, sales.ErrChargeInvariantViolated)
	var chargeVND int64
	require.NoError(t, env.DB.QueryRow(
		`SELECT charge_vnd FROM checks WHERE id = $1`, checkID).Scan(&chargeVND))
	require.Equal(t, int64(71_000), chargeVND, "the drift is left for someone to look at")
}
```

It fails today: the command succeeds and stores 50.000.

- [ ] **Step 2: Implement.** Replace `withdrawDraftCharges`:

```go
func withdrawDraftCharges(ctx context.Context, q *sqlc.Queries, actor Actor,
	target awaitingSubmissionTarget, occurredAt time.Time,
) (chargeWithdrawal, error) {
	allocations, err := q.ListWithdrawableAllocations(ctx, target.draftID)
	if err != nil {
		return chargeWithdrawal{}, fmt.Errorf("list withdrawable allocations: %w", err)
	}

	// The affected Checks, in lock order, verified before anything is written.
	var checks []*checkledger.Check
	byID := make(map[uuid.UUID]*checkledger.Check)
	for _, locked := range target.checks {
		if !slices.ContainsFunc(allocations, func(a sqlc.ListWithdrawableAllocationsRow) bool {
			return a.CheckID == locked.ID
		}) {
			continue
		}
		check, err := checkledger.Open(ctx, q, locked.ID)
		if err != nil {
			return chargeWithdrawal{}, err
		}
		checks, byID[locked.ID] = append(checks, check), check
	}

	by := ledgerEvidence(actor, target.shiftID, occurredAt)
	out := chargeWithdrawal{adjustmentIDs: make([]uuid.UUID, 0, len(allocations))}
	for _, allocation := range allocations {
		check, ok := byID[allocation.CheckID]
		if !ok {
			return chargeWithdrawal{}, fmt.Errorf("%w: allocation %s is on check %s, which is not locked",
				ErrChargeInvariantViolated, allocation.ID, allocation.CheckID)
		}
		adjustment, err := check.Withdraw(ctx, allocation.ID, by)
		if err != nil {
			return chargeWithdrawal{}, fmt.Errorf("withdraw allocation %s: %w", allocation.ID, err)
		}
		out.adjustmentIDs = append(out.adjustmentIDs, adjustment.ID)
		if out.withdrawnVND, err = AddCharge(out.withdrawnVND, adjustment.AmountVND); err != nil {
			return chargeWithdrawal{}, err
		}
	}
	for _, check := range checks {
		if err := check.SettleIfCovered(ctx, by); err != nil {
			return chargeWithdrawal{}, err
		}
	}
	if err := q.MarkOrderDraftCancelled(ctx, target.draftID); err != nil {
		return chargeWithdrawal{}, fmt.Errorf("mark draft cancelled: %w", err)
	}
	return out, nil
}
```

Remove `insertWithdrawalAdjustments`, `lowerWithdrawnCheckCharge`, `settleWithdrawnCheck` and `chargeWithdrawal.removedByCheck`. Keep the function's existing doc comment, and fix the `chargeWithdrawal` one.

- [ ] **Step 3: Verify** `sales`.
- [ ] **Step 4: Commit** `fix(sales): refuse to withdraw a round from a drifted Check (#64)`

---

### Task 6: Cancellation

**Files:**
- Modify: `internal/preparation/cancel_charges.go`, `cancel.go`, `domain.go`, `cancel_test.go`, `cancel_integration_test.go`

**Interfaces (consumes):** `Open`, `CancelUnit`, `SettleIfCovered`, `Adjustment`, `ErrAlreadyCorrected`.

- [ ] **Step 1: Failing test.** In the test near `cancel_integration_test.go:450`, assert the settlement details also hold `charge_adjustment_ids`, one per charged unit in request order.

- [ ] **Step 2: Implement.** `cancel_charges.go` becomes `mapCancelDBError`, with only its `preparation_cancellation_unit_unique` case, and:

```go
// openCancelledChecks opens every affected Check, in lock order, before the
// batch writes anything.
func openCancelledChecks(ctx context.Context, q *sqlc.Queries, checkIDs []uuid.UUID) (
	[]*checkledger.Check, error,
) {
	checks := make([]*checkledger.Check, len(checkIDs))
	for i, id := range checkIDs {
		check, err := checkledger.Open(ctx, q, id)
		if err != nil {
			return nil, err
		}
		checks[i] = check
	}
	return checks, nil
}

// cancelCharges takes each charged unit off its Check, in request order, then
// settles every Check left with nothing to pay. Remakes carry no charge and are
// absent from the result.
func cancelCharges(ctx context.Context, cmd CancelUnitsCommand,
	resolved map[uuid.UUID]cancelResolvedUnit, checks []*checkledger.Check, by checkledger.Evidence,
) (map[uuid.UUID]checkledger.Adjustment, error) {
	byID := make(map[uuid.UUID]*checkledger.Check, len(checks))
	for _, check := range checks {
		byID[check.ID()] = check
	}
	corrected := make(map[uuid.UUID]checkledger.Adjustment, len(cmd.PreparationUnitIDs))
	for _, id := range cmd.PreparationUnitIDs {
		unit := resolved[id]
		if !unit.charged() {
			continue
		}
		adjustment, err := byID[unit.CheckID].CancelUnit(ctx, id, unit.ChargeAllocationID, by)
		if errors.Is(err, checkledger.ErrAlreadyCorrected) {
			return nil, fmt.Errorf("%w: %v", ErrChargeAdjustmentConflict, err)
		}
		if err != nil {
			return nil, fmt.Errorf("cancel charge of unit %s: %w", id, err)
		}
		corrected[id] = adjustment
	}
	for _, check := range checks {
		if err := check.SettleIfCovered(ctx, by); err != nil {
			return nil, err
		}
	}
	return corrected, nil
}
```

`cancelCheckIDs` builds `checkIDs` from the same charged units, so `byID` always has the Check.

- [ ] **Step 3: Call them.** In `applyCancelUnits`, steps 5 and 6 become:

```go
checks, err := openCancelledChecks(ctx, q, checkIDs)
if err != nil {
	return CancelUnitsResponse{}, err
}

// 6. The ledger corrects each charge and settles, writing CHECK_SETTLED
// before the per-unit audits.
corrected, err := cancelCharges(ctx, cmd, resolved, checks, checkledger.Evidence{
	StaffID: actor.StaffID, AccessSessionID: actor.SessionID, ShiftID: shiftID, At: occurredAt,
})
if err != nil {
	return CancelUnitsResponse{}, err
}
```

Remove `appendSettledCheckAudits` and size `audits` as `len(ids)*3`. `cancelUnitWrites.corrected` becomes `map[uuid.UUID]checkledger.Adjustment`; read `charge.ID` where it read `charge.AdjustmentID`. Do not touch `lockCancellationScope`. The old test that each Check belongs to the Session is dropped: `revalidateCancelMapping` already proves it under the locks.

- [ ] **Step 4: Remove** `EventCheckSettled` from `domain.go` (its tests use `checkledger.EventSettled`), the three restated literals, and `TestCancelChargeArithmetic`, whose cases `TestCompute*` covers.
- [ ] **Step 5: Verify** `preparation`, `sales`. `TestCancelUnits*` includes injected audit and adjustment failures: each must still roll back everything.
- [ ] **Step 6: Commit** `refactor(preparation): cancel charges through the Check ledger (#64)`

---

### Task 7: Commit, Split and both merges

**Files:**
- Modify: `internal/sales/commit.go`, `check_restructuring.go`, `session_merge.go`, `discounts.go`, `payments.go`, `domain.go`, `domain_test.go`

**Interfaces (consumes):** `AddLines`, `Unprice`, `TakeDiscounts`, `Reprice`, `Covered`, `SettleIfCovered`, `ledgerEvidence`.

- [ ] **Step 1: Pin two behaviours first.** Run `sales` tests matching `Commit.*Shift|Shift.*Commit|Free|Zero` and confirm two cases exist: a commit with no open Shift succeeds, and a commit that makes the Check free with no open Shift returns `ErrOpenShiftRequired`. Write whichever is missing now, against the old code, and see it pass.

- [ ] **Step 2: Commit.** `resolveTargetCheck` returns only the id. In `commitOrderDraftCore`, from there to `MarkOrderDraftCommitted`:

```go
check, err := checkledger.Open(ctx, q, checkID)
if err != nil {
	return zero, err
}
// Refuses a total that would overflow before anything is written.
if _, err := AddCharge(check.Financials().ChargeVND, committedAmountVND); err != nil {
	return zero, err
}
allocationIDs, err := persistSnapshots(ctx, q, draft.OrderDraftID, checkID,
	snapshots, committedAt, eligible)
if err != nil {
	return zero, err
}
if err := check.AddLines(ctx, allocationIDs); err != nil {
	return zero, err
}
if err := settleCommittedCheck(ctx, q, actor, check, committedAt); err != nil {
	return zero, err
}
```

The audit reads `DiscountVND` and `CheckChargeVND` from `check.Financials()`. In `discounts.go`:

```go
// settleCommittedCheck settles a Check the Commit left free. Only then does a
// Commit need an open Shift, so only then does it lock one.
func settleCommittedCheck(ctx context.Context, q *sqlc.Queries, actor Actor,
	check *checkledger.Check, at time.Time,
) error {
	if !check.Covered() {
		return nil
	}
	shiftID, err := lockOpenSalesShift(ctx, q)
	if err != nil {
		return err
	}
	if shiftID == uuid.Nil {
		return fmt.Errorf("%w: check %s", ErrOpenShiftRequired, check.ID())
	}
	return check.SettleIfCovered(ctx, ledgerEvidence(actor, shiftID, at))
}
```

- [ ] **Step 3: Open for restructuring.** `lockChecksForRestructuring` also returns `map[uuid.UUID]*checkledger.Check`. Keep `assertNoLiveChargeAdjustments` and `assertNoPayments` first, in that order. Then, for each id in order:

```go
check, err := checkledger.Open(ctx, q, id)
if err != nil {
	return nil, nil, err
}
// A Session merge can move a voided Payment's locked discounts onto a Check
// that never took money. It stays paid-on for restructuring.
if check.DiscountsLocked() {
	return nil, nil, fmt.Errorf("%w: discounts are locked", ErrCheckHasPayment)
}
checks[id] = check
```

- [ ] **Step 4: Split.** Before `validateSplitCharges`, raise both charges to menu price with a helper that replaces `clearDiscounts`:

```go
// menuPriceCharge is what the Check would charge without its discounts.
func menuPriceCharge(check *checkledger.Check) (int64, error) {
	financials := check.Financials()
	return AddCharge(financials.ChargeVND, financials.DiscountVND)
}
```

After `splitDestinationID`, open the destination if it is new, then:

```go
sides := []*checkledger.Check{checks[source.ID], checks[destinationID]}
for _, side := range sides {
	if err := side.Unprice(ctx); err != nil {
		return ServiceSessionResponse{}, AuditRecord{}, err
	}
}
```

Plan and apply the allocations as today. Then, for each side in the same order, `Reprice` and `SettleIfCovered(ctx, ledgerEvidence(actor, source.SalesShiftID, occurredAt))`.

- [ ] **Step 5: Merge Checks.** `Unprice` both; move allocations, take the earliest opening time and `MarkCheckMerged` as today; then `Reprice` and settle the survivor only. `MergedChargeVND` is `surviving.Financials().ChargeVND`. The absorbed `*Check` is finished once marked MERGED.

- [ ] **Step 6: Session merge.** In `foldOpenChecks`, choose the target and return early when nothing folds, as today. Then open the target and each absorbed OPEN Check (`target`, `sources`), and:

```go
locked := target.DiscountsLocked() ||
	slices.ContainsFunc(sources, (*checkledger.Check).DiscountsLocked)
if !locked {
	for _, check := range append([]*checkledger.Check{target}, sources...) {
		if err := check.Unprice(ctx); err != nil {
			return checkFold{}, err
		}
	}
}
```

Take the earliest opening time as today. For each source, run `foldCheck`, then `target.TakeDiscounts(ctx, source, at)` if `locked`, and append its id to `foldedIDs`. `foldCheck` takes the source id instead of the row; it moves the allocations and repoints live adjustments. After the loop:

```go
if err := target.Reprice(ctx); err != nil {
	return checkFold{}, err
}
if err := target.SettleIfCovered(ctx, ledgerEvidence(actor, plan.shiftID, at)); err != nil {
	return checkFold{}, err
}
fold.targetChargeVND = target.Financials().ChargeVND
```

- [ ] **Step 7: Remove** `discountCommittedLines`, `settleIfCovered`, `clearDiscounts`, `recalculateAndSettle`, `checkSettledAudit`, `checkBalance`, `assertChargeMatchesAllocations`, `assertChargesMatchAllocations`, `assertDiscountsNotLocked`, `anyDiscountsLocked`, `SettlesCheck` and `TestSettlesCheck`.
- [ ] **Step 8: Verify** `sales`, `guestorder`.
- [ ] **Step 9: Commit** `refactor(sales): commit and rearrange Checks through the ledger (#64)`

---

### Task 8: One Check → Session → Shift lock in Sales

**Files:**
- Create: `internal/sales/check_locks.go`
- Modify: `internal/sales/payments.go`, `payment_void.go`, `refund.go`, `comp.go`, `check_restructuring.go`

- [ ] **Step 1: Baseline.** Run and keep the result of:

```bash
go test -count=1 -tags=integration -run 'Race|Concurrent|Racing|AgainstConcurrent' ./internal/sales/ ./internal/preparation/
```

- [ ] **Step 2: Implement** `check_locks.go`:

```go
package sales

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
)

// checkLocks are the rows every single-Check money command holds. shiftID is
// uuid.Nil when no Sales Shift is open; each command decides what that means.
type checkLocks struct {
	check   sqlc.LockCheckForPaymentRow
	session sqlc.LockServiceSessionForUpdateRow
	shiftID uuid.UUID
}

// lockCheckSessionShift locks one Check, then its Service Session, then the
// open Sales Shift, in separate statements (ADR-030). It evaluates no
// precondition.
func lockCheckSessionShift(ctx context.Context, q *sqlc.Queries, checkID uuid.UUID) (
	checkLocks, error,
) {
	check, err := q.LockCheckForPayment(ctx, checkID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return checkLocks{}, fmt.Errorf("%w: check %s", ErrCheckNotFound, checkID)
		}
		return checkLocks{}, fmt.Errorf("lock check: %w", err)
	}
	session, shiftID, err := lockSessionThenShift(ctx, q, check.ServiceSessionID)
	if err != nil {
		return checkLocks{}, err
	}
	return checkLocks{check: check, session: session, shiftID: shiftID}, nil
}

// lockSessionThenShift finishes the sequence for a caller that already holds
// its Check locks.
func lockSessionThenShift(ctx context.Context, q *sqlc.Queries, sessionID uuid.UUID) (
	sqlc.LockServiceSessionForUpdateRow, uuid.UUID, error,
) {
	session, err := q.LockServiceSessionForUpdate(ctx, sessionID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return session, uuid.Nil, fmt.Errorf("%w: session %s", ErrServiceSessionNotFound, sessionID)
		}
		return session, uuid.Nil, fmt.Errorf("lock service session: %w", err)
	}
	shiftID, err := lockOpenSalesShift(ctx, q)
	return session, shiftID, err
}
```

- [ ] **Step 3: Use it.** Move the ADR-030 explanation from `lockCheckForMutation` to `lockCheckSessionShift`.
  - `lockCheckForMutation`: build `lockedCheck`, then `checkPreconditions`.
  - `lockVoidTarget`: then lock the Payment, then `revalidateVoidTarget`.
  - `lockRefundScope`: then its Shift test, then the Session switch.
  - `lockRefundForConfirmation`: `ErrCheckNotFound` becomes `ErrFinancialInvariantViolated`, as today. Then its Shift test and the Refund lock.
  - `lockCompSource`: `ErrCheckNotFound` and `ErrServiceSessionNotFound` become `ErrChargeInvariantViolated`, as today. Then its Shift test and the Waste lock.
  - `lockChecks`: use `lockSessionThenShift`, after its different-Session refusal.

  When translating a sentinel, format the original error with `%v`, not `%w`. Otherwise the HTTP mapping finds the old sentinel and answers 404 instead of 500.

- [ ] **Step 4: Verify** `sales`, then repeat Step 1 for both packages. Compare with the baseline.
- [ ] **Step 5: Commit** `refactor(sales): share the Check, Session, Shift lock sequence (#64)`

---

### Task 9: Close the old paths

**Files:**
- Create: `internal/checkledger/ownership_test.go`
- Delete: `internal/discount/recalculate.go`, `internal/discount/release.go`
- Modify: `internal/discount/discount_integration_test.go`, `internal/checkledger/check_integration_test.go`, `internal/sales/discount_commit_integration_test.go`, `internal/sales/discount_restructuring_integration_test.go`
- Modify: `sql/queries/{sales,preparation,discount,checkledger}.sql`
- Modify: `spec/decisions.md`

- [ ] **Step 1: Failing ownership test.** Create `ownership_test.go`:

```go
package checkledger

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestOnlyTheLedgerWritesCheckMoney keeps ADR-093: no other package calls the
// queries that write a live Check's money, and the ledger imports no slice.
func TestOnlyTheLedgerWritesCheckMoney(t *testing.T) {
	writes := regexp.MustCompile(`\.(SettleCheck|SetCheckCharge|ReopenCheckAfterPaymentVoid|` +
		`InsertChargeAdjustment|InsertDiscountRelease|InsertCheckDiscount|` +
		`InsertCheckDiscountAllocations|DeleteCheckDiscounts|MoveCheckDiscounts|LockCheckDiscounts)\(`)
	imports := regexp.MustCompile(`"github\.com/Mirai3103/open-pos/apps/server/internal/([^"]+)"`)
	allowed := map[string]bool{"discount": true, "platform/database/sqlc": true}

	err := filepath.WalkDir("..", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") ||
			strings.HasSuffix(path, "_test.go") {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		switch dir := filepath.ToSlash(filepath.Dir(path)); dir {
		case "../checkledger":
			for _, match := range imports.FindAllStringSubmatch(string(raw), -1) {
				if !allowed[match[1]] {
					t.Errorf("%s imports %s: the ledger is a leaf", path, match[1])
				}
			}
		case "../platform/database/sqlc":
		default:
			for _, call := range writes.FindAllString(string(raw), -1) {
				t.Errorf("%s calls %s...): only internal/checkledger may", path, call)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
```

It should name only `internal/discount/recalculate.go` and `release.go`. Any other file is a caller an earlier task missed: fix that first.

- [ ] **Step 2: Move the view tests.** These protect SQL views that reports use, so they must survive. Move `TestUnitDiscountView_SumsToAllocations`, `TestUnitDiscountView_MatchesSuccessivePlanUnit`, `TestEffectiveDiscountView_KeepsCompReleases` and `unitDiscountSQL` to `checkledger/check_integration_test.go`. Expected values do not change. Translate the setup:

| In `discount` | In `checkledger` |
|---|---|
| `w.recalculate(id)` after adding lines | `check := w.open(id)`, then `check.Reprice(ctx)`. Open before inserting lines, because `Open` refuses a Check whose charge is not stored yet |
| `w.lock(id)` | `w.pay(check, 1_000)` |
| `w.correct("CANCELLATION", unit, allocation)` | `check.CancelUnit(ctx, unit, allocation, w.by())` |
| `w.correct("COMP", unit, allocation)` | `check.CompUnit(ctx, w.waste(unit, allocation), w.by())` |
| `w.adjust("CANCELLATION", …)` then `w.recalculate` | `check.CancelUnit(…)` |
| `correction.Releases[0].AmountVND` | `SELECT sum(amount_vnd)::bigint FROM discount_releases WHERE charge_adjustment_id = $1` |

- [ ] **Step 3: Delete the old code.** Remove the two `discount` files and, from its integration test, every `TestRecalculate_*`, `TestAddToLocked_*`, `TestPlanUnit_*` and `TestPlanAllocation` with the helpers only they use. Task 1's tests replace them; check this table before deleting:

| Deleted | Covered by |
|---|---|
| `TestRecalculate_StoresSpecExample`, `_ReplacesEarlierDiscounts` | `specCheck`, `TestAddLines` |
| `TestRecalculate_CountsCancellationsAndComps` | `TestCorrections`, unlocked |
| `TestRecalculate_LockedReturnsErrLocked` | `TestRearrange`, "a locked Check refuses" |
| `TestAddToLocked_*` | `TestAddLines`, locked. The unlocked error cannot happen: the ledger chooses |
| `TestPlanUnit_*`, `TestPlanAllocation` | `TestCorrections`, `TestCancelUnit_LockedReleasesSumToTheDiscount` |

`TestLoadPromotions_*` stay in `discount`. In the two Sales tests, `discount.IsLocked` becomes `checkledger.Open(…).DiscountsLocked()`, and `discount.Lock` becomes `Queries.LockCheckDiscounts`. Update the `discount` package comment: it calculates and loads, and writes nothing.

- [ ] **Step 4: SQL.** Delete `SettleAdjustedCheck`, `UpdateAdjustedCheckCharge` and `GetPreparationCheckFinancials` (`preparation.sql`); `SumCheckAllocatedCharge` and `ListCheckChargeAdjustments` (`sales.sql`); `SumCheckDiscounts` and `SumCheckLiveAdjustments` (`discount.sql`). Keep `ListCheckChargeAdjustmentsByCheckIDs`, and reword its comment, which refers to the deleted query. Move the ten queries named in `ownership_test.go`, with their comments, to `checkledger.sql`. Run `sqlc generate`; `go build ./...` proves nothing else used the deleted ones.

- [ ] **Step 5: ADR.** Append ADR-093 from spec section 7 to `spec/decisions.md`, in the file's format. Set ADR-040's Status to `Accepted. Amended by ADR-093`.

- [ ] **Step 6: Verify** `checkledger`, `discount`, `sales`, `preparation`, `promotions`, `reports`, `guestorder`, `shift`. Then `go test ./...` without the integration tag. CI runs the full integration suite.
- [ ] **Step 7: Commit** `refactor: make the Check ledger the only writer of Check money (#64)`
