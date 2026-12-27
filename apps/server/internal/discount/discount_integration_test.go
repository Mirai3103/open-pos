//go:build integration

package discount_test

import (
	"context"
	"database/sql"
	"testing"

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
