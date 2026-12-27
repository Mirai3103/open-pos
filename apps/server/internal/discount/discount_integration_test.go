//go:build integration

package discount_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/discount"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/testdb/fixtures"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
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
	db := discountTestDB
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

// adjust records a live Cancellation or Comp of one unit.
func (w *world) adjust(kind string, unit, allocationID uuid.UUID, amount int64) uuid.UUID {
	w.t.Helper()
	var waste uuid.NullUUID
	if kind == "COMP" {
		waste = uuid.NullUUID{Valid: true, UUID: w.id(`INSERT INTO preparation_wastes
			(preparation_unit_id, prior_state, reason, actor_staff_identity_id, staff_access_session_id)
			VALUES ($1, 'READY', 'QUALITY_FAILURE', $2, $3) RETURNING id`, unit, w.actor.StaffID, w.actor.SessionID)}
	}
	return w.id(`INSERT INTO charge_adjustments (kind, scope, preparation_unit_id, preparation_waste_id,
		charge_allocation_id, check_id, sales_shift_id, amount_vnd)
		SELECT $1, 'LIVE_CHECK', $2, $3, ca.id, ca.check_id, $4, $5
		FROM charge_allocations AS ca WHERE ca.id = $6 RETURNING id`,
		kind, unit, waste, w.shiftID, amount, allocationID)
}

// correct plans and records one unit correction, as a command would.
func (w *world) correct(kind string, unit, allocationID uuid.UUID) discount.Correction {
	w.t.Helper()
	ctx := context.Background()
	correction, err := discount.PlanUnit(ctx, w.q, allocationID)
	require.NoError(w.t, err)
	adjustment := w.adjust(kind, unit, allocationID, correction.NetVND)
	require.NoError(w.t, discount.RecordReleases(ctx, w.q, adjustment, correction.Releases))
	return correction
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

func (w *world) recalculate(checkID uuid.UUID) int64 {
	w.t.Helper()
	charge, err := discount.Recalculate(context.Background(), w.q, checkID)
	require.NoError(w.t, err)
	assert.Equal(w.t, charge, w.int(`SELECT charge_vnd FROM checks WHERE id = $1`, checkID))
	return charge
}

func (w *world) lock(checkID uuid.UUID) {
	w.t.Helper()
	require.NoError(w.t, discount.Lock(context.Background(), w.q, checkID, time.Now()))
}

// specCheck is the spec's regression example, recalculated.
func (w *world) specCheck() (checkID uuid.UUID, coffee, cake line) {
	w.t.Helper()
	campaign := w.campaign()
	item := w.promotion(campaign, "Coffee -20%", "ITEM", "PERCENT", 20)
	w.exec(`UPDATE promotions SET whole_menu = false WHERE id = $1`, item)
	w.exec(`INSERT INTO promotion_target_categories VALUES ($1, $2)`, item, w.coffeeCategory)
	w.promotion(campaign, "Bill -10%", "BILL", "PERCENT", 10)
	checkID = w.check()
	coffee = w.line(checkID, w.coffee, w.coffeeCategory, 2, 50_000)
	cake = w.line(checkID, w.cake, w.cakeCategory, 1, 100_000)
	assert.Equal(w.t, int64(162_000), w.recalculate(checkID))
	return checkID, coffee, cake
}

func TestLoadPromotions_SkipsDisabledAndArchivedAtBothLevels(t *testing.T) {
	w := newWorld(t)
	kept := w.promotion(w.campaign(), "kept", "BILL", "FIXED", 1)
	w.exec(`UPDATE promotions SET enabled = false WHERE id = $1`,
		w.promotion(w.campaign(), "disabled", "BILL", "FIXED", 1))
	w.exec(`UPDATE promotions SET archived_at = now() WHERE id = $1`,
		w.promotion(w.campaign(), "archived", "BILL", "FIXED", 1))
	disabled, archived := w.campaign(), w.campaign()
	w.promotion(disabled, "disabled campaign", "BILL", "FIXED", 1)
	w.promotion(archived, "archived campaign", "BILL", "FIXED", 1)
	w.exec(`UPDATE promotion_campaigns SET enabled = false WHERE id = $1`, disabled)
	w.exec(`UPDATE promotion_campaigns SET archived_at = now() WHERE id = $1`, archived)

	promotions, err := discount.LoadPromotions(context.Background(), w.q)
	require.NoError(t, err)
	require.Len(t, promotions, 1)
	assert.Equal(t, kept, promotions[0].ID)
	assert.Equal(t, "Opening", promotions[0].CampaignName)
}

func TestLoadPromotions_NarrowsDatesToCampaign(t *testing.T) {
	w := newWorld(t)
	campaign := w.campaign()
	w.exec(`UPDATE promotion_campaigns SET starts_on = '2027-01-05', ends_on = '2027-01-31'`)
	inherits := w.promotion(campaign, "inherits", "ITEM", "PERCENT", 10)
	narrower := w.promotion(campaign, "narrower", "BILL", "PERCENT", 10)
	wider := w.promotion(campaign, "wider", "BILL", "FIXED", 5)
	w.exec(`UPDATE promotions SET starts_on = '2027-01-10', ends_on = '2027-01-20',
		max_discount_vnd = 7, min_bill_vnd = 1, max_bill_vnd = 9 WHERE id = $1`, narrower)
	w.exec(`UPDATE promotions SET starts_on = '2027-01-01', ends_on = '2027-02-20' WHERE id = $1`, wider)
	w.exec(`UPDATE promotions SET whole_menu = false WHERE id = $1`, inherits)
	w.exec(`INSERT INTO promotion_target_items VALUES ($1, $2)`, inherits, w.cake)
	w.exec(`INSERT INTO promotion_windows VALUES ($1, 3, 660, 900)`, inherits)

	promotions, err := discount.LoadPromotions(context.Background(), w.q)
	require.NoError(t, err)
	byID := map[uuid.UUID]discount.Promotion{}
	for _, p := range promotions {
		byID[p.ID] = p
	}
	date := func(day int) discount.Date { return discount.Date{Year: 2027, Month: 1, Day: day} }
	for id, want := range map[uuid.UUID][2]discount.Date{
		inherits: {date(5), date(31)},
		narrower: {date(10), date(20)},
		wider:    {date(5), date(31)},
	} {
		require.NotNil(t, byID[id].To, byID[id].Name)
		assert.Equal(t, want, [2]discount.Date{byID[id].From, *byID[id].To}, byID[id].Name)
	}
	assert.Contains(t, byID[inherits].MenuItemIDs, w.cake)
	assert.Equal(t, []discount.Window{{Weekday: 3, StartMinute: 660, EndMinute: 900}}, byID[inherits].Windows)
	assert.Equal(t, int64(7), *byID[narrower].MaxDiscountVND)
	assert.Equal(t, int64(1), *byID[narrower].MinBillVND)
	assert.Equal(t, int64(9), *byID[narrower].MaxBillVND)
}

func TestRecalculate_StoresSpecExample(t *testing.T) {
	w := newWorld(t)
	checkID, coffee, cake := w.specCheck()

	assert.Equal(t, map[uuid.UUID]int64{
		coffee.allocationID: 20_000 + 8_000,
		cake.allocationID:   10_000,
	}, w.discounts(checkID))
	sum, err := discount.SumForCheck(context.Background(), w.q, checkID)
	require.NoError(t, err)
	assert.Equal(t, int64(38_000), sum)
	assert.Equal(t, int64(2), w.int(`SELECT count(*) FROM check_discounts WHERE check_id = $1`, checkID))
}

func TestRecalculate_ReplacesEarlierDiscounts(t *testing.T) {
	w := newWorld(t)
	checkID, coffee, _ := w.specCheck()
	w.exec(`UPDATE promotions SET enabled = false WHERE scope = 'BILL'`)

	assert.Equal(t, int64(180_000), w.recalculate(checkID))
	assert.Equal(t, map[uuid.UUID]int64{coffee.allocationID: 20_000}, w.discounts(checkID))
}

func TestRecalculate_CountsCancellationsAndComps(t *testing.T) {
	w := newWorld(t)
	w.promotion(w.campaign(), "all -10%", "ITEM", "PERCENT", 10)
	checkID := w.check()
	l := w.line(checkID, w.coffee, w.coffeeCategory, 3, 50_000)
	units := w.units(l.committedID, 3)
	w.recalculate(checkID)

	w.adjust("CANCELLATION", units[0], l.allocationID, 50_000)
	w.adjust("COMP", units[1], l.allocationID, 50_000)

	lines, err := discount.CheckLines(context.Background(), w.q, checkID)
	require.NoError(t, err)
	require.Len(t, lines, 1)
	assert.Equal(t, int32(1), lines[0].Quantity)
	assert.Equal(t, int32(1), lines[0].CompedQuantity)
	assert.Equal(t, int64(45_000), w.recalculate(checkID))
}

func TestRecalculate_LockedReturnsErrLocked(t *testing.T) {
	w := newWorld(t)
	checkID, _, _ := w.specCheck()
	ctx := context.Background()
	locked, err := discount.IsLocked(ctx, w.q, checkID)
	require.NoError(t, err)
	assert.False(t, locked)

	first := time.Date(2027, 1, 1, 8, 0, 0, 0, time.UTC)
	require.NoError(t, discount.Lock(ctx, w.q, checkID, first))
	require.NoError(t, discount.Lock(ctx, w.q, checkID, first.Add(time.Hour)))

	locked, err = discount.IsLocked(ctx, w.q, checkID)
	require.NoError(t, err)
	assert.True(t, locked)
	var at time.Time
	require.NoError(t, w.db.QueryRow(`SELECT discounts_locked_at FROM checks WHERE id = $1`, checkID).Scan(&at))
	assert.True(t, first.Equal(at), "locking again keeps the first moment")

	before := w.rows(checkID)
	_, err = discount.Recalculate(ctx, w.q, checkID)
	require.ErrorIs(t, err, discount.ErrLocked)
	assert.Equal(t, before, w.rows(checkID))
}

func TestAddToLocked_LeavesExistingRowsUntouched(t *testing.T) {
	w := newWorld(t)
	checkID, _, _ := w.specCheck()
	w.lock(checkID)
	before := w.rows(checkID)
	added := w.line(checkID, w.coffee, w.coffeeCategory, 1, 50_000)

	charge, err := discount.AddToLocked(context.Background(), w.q, checkID, []uuid.UUID{added.allocationID})
	require.NoError(t, err)

	assert.Equal(t, int64(202_000), charge)
	assert.Equal(t, charge, w.int(`SELECT charge_vnd FROM checks WHERE id = $1`, checkID))
	assert.Subset(t, w.rows(checkID), before)
	assert.Len(t, w.rows(checkID), len(before)+1)
	assert.Equal(t, int64(10_000), w.discounts(checkID)[added.allocationID])
}

func TestPlanUnit_LockedReleasesSumToAllocation(t *testing.T) {
	w := newWorld(t)
	w.promotion(w.campaign(), "-10000", "BILL", "FIXED", 10_000)
	checkID := w.check()
	l := w.line(checkID, w.coffee, w.coffeeCategory, 3, 50_000)
	units := w.units(l.committedID, 3)
	w.recalculate(checkID)
	w.lock(checkID)

	for i, want := range []int64{3_333, 3_333, 3_334} {
		correction := w.correct("CANCELLATION", units[i], l.allocationID)
		require.Len(t, correction.Releases, 1)
		assert.Equal(t, want, correction.Releases[0].AmountVND)
		assert.Equal(t, 50_000-want, correction.NetVND)
	}
	_, err := discount.PlanUnit(context.Background(), w.q, l.allocationID)
	require.Error(t, err, "no unit is left to correct")
}

func TestPlanUnit_UnlockedUsesMenuPrice(t *testing.T) {
	w := newWorld(t)
	_, coffee, _ := w.specCheck()

	correction, err := discount.PlanUnit(context.Background(), w.q, coffee.allocationID)
	require.NoError(t, err)
	assert.Equal(t, discount.Correction{NetVND: 50_000}, correction)
}

func TestPlanAllocation(t *testing.T) {
	w := newWorld(t)
	checkID, coffee, _ := w.specCheck()
	ctx := context.Background()

	correction, err := discount.PlanAllocation(ctx, w.q, coffee.allocationID)
	require.NoError(t, err)
	assert.Equal(t, discount.Correction{NetVND: 100_000}, correction)

	w.lock(checkID)
	correction, err = discount.PlanAllocation(ctx, w.q, coffee.allocationID)
	require.NoError(t, err)
	assert.Equal(t, int64(72_000), correction.NetVND)
	require.Len(t, correction.Releases, 2)
	assert.Equal(t, int64(28_000), correction.Releases[0].AmountVND+correction.Releases[1].AmountVND)
}

// unitDiscountSQL reads one unit's share through preparation_unit_discounts.
const unitDiscountSQL = `SELECT d.amount_vnd
	FROM preparation_units AS pu
	JOIN order_items AS oi ON oi.id = pu.order_item_id
	CROSS JOIN LATERAL preparation_unit_discounts(ARRAY[oi.committed_item_id]) AS d
	WHERE pu.id = $1 AND d.preparation_unit_id = pu.id`

func TestUnitDiscountView_SumsToAllocations(t *testing.T) {
	w := newWorld(t)
	w.promotion(w.campaign(), "-10000", "BILL", "FIXED", 10_000)
	first, second := w.check(), w.check()
	l := w.line(first, w.coffee, w.coffeeCategory, 5, 50_000)
	w.exec(`UPDATE charge_allocations SET quantity = 3 WHERE id = $1`, l.allocationID)
	moved := w.allocate(l.committedID, second, 2)
	units := w.units(l.committedID, 5)
	w.recalculate(first)
	w.recalculate(second)

	unitDiscounts := func() []int64 {
		result := make([]int64, len(units))
		for i, unit := range units {
			result[i] = w.int(unitDiscountSQL, unit)
		}
		return result
	}
	assert.Equal(t, []int64{3_333, 3_333, 3_334, 5_000, 5_000}, unitDiscounts())

	// A corrected unit keeps what it released; the rest share what remains.
	w.lock(first)
	w.correct("CANCELLATION", units[1], l.allocationID)
	assert.Equal(t, []int64{3_333, 3_333, 3_334, 5_000, 5_000}, unitDiscounts())
	assert.Equal(t, int64(10_000), w.discounts(second)[moved])

	// A unit corrected before locking released nothing.
	w.adjust("CANCELLATION", units[3], moved, 50_000)
	w.recalculate(second)
	assert.Equal(t, []int64{3_333, 3_333, 3_334, 0, 10_000}, unitDiscounts())
}

func TestUnitDiscountView_MatchesSuccessivePlanUnit(t *testing.T) {
	w := newWorld(t)
	w.promotion(w.campaign(), "-11", "BILL", "FIXED", 11)
	checkID := w.check()
	l := w.line(checkID, w.coffee, w.coffeeCategory, 4, 50_000)
	units := w.units(l.committedID, 4)
	w.recalculate(checkID)
	w.lock(checkID)

	unitDiscount := func(unit uuid.UUID) int64 {
		return w.int(unitDiscountSQL, unit)
	}
	var before []int64
	for _, unit := range units {
		before = append(before, unitDiscount(unit))
	}
	assert.Equal(t, []int64{2, 3, 3, 3}, before)

	for i, unit := range units {
		correction := w.correct("CANCELLATION", unit, l.allocationID)
		require.Len(t, correction.Releases, 1)
		assert.Equal(t, before[i], correction.Releases[0].AmountVND, "unit %d", i+1)
		for j, other := range units {
			assert.Equal(t, before[j], unitDiscount(other), "unit %d after correcting %d", j+1, i+1)
		}
	}
}

func TestAddToLocked_UnlockedReturnsErrNotLocked(t *testing.T) {
	w := newWorld(t)
	checkID, _, _ := w.specCheck()
	added := w.line(checkID, w.coffee, w.coffeeCategory, 1, 50_000)
	before := w.rows(checkID)

	_, err := discount.AddToLocked(context.Background(), w.q, checkID, []uuid.UUID{added.allocationID})

	require.ErrorIs(t, err, discount.ErrNotLocked)
	assert.Equal(t, before, w.rows(checkID))
}

func TestEffectiveDiscountView_KeepsCompReleases(t *testing.T) {
	w := newWorld(t)
	w.promotion(w.campaign(), "-10000", "BILL", "FIXED", 10_000)
	checkID := w.check()
	l := w.line(checkID, w.coffee, w.coffeeCategory, 3, 50_000)
	units := w.units(l.committedID, 3)
	w.recalculate(checkID)
	w.lock(checkID)

	effective := func() int64 {
		return w.int(`SELECT amount_vnd FROM effective_check_discounts
			WHERE check_id = $1 AND charge_allocation_id = $2 AND committed_item_id = $3`,
			checkID, l.allocationID, l.committedID)
	}
	w.correct("COMP", units[0], l.allocationID)
	assert.Equal(t, int64(10_000), effective(), "comped units stay counted as discount")
	w.correct("CANCELLATION", units[1], l.allocationID)
	assert.Equal(t, int64(6_667), effective(), "a cancellation gives its share back")
}
