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
