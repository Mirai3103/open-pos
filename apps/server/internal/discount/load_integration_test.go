//go:build integration

package discount_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/discount"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// countingDB counts the statements sent through it. Under READ COMMITTED each
// statement takes its own snapshot, so one statement means one snapshot.
type countingDB struct {
	*sql.DB
	statements int
}

func (c *countingDB) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	c.statements++
	return c.DB.QueryContext(ctx, query, args...)
}

func (c *countingDB) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	c.statements++
	return c.DB.QueryRowContext(ctx, query, args...)
}

func TestLoadPromotions(t *testing.T) {
	w := newWorld(t)
	campaign := w.campaign()

	targeted := w.promotion(campaign, "targeted", "ITEM", "PERCENT", 20)
	w.exec(`UPDATE promotions SET whole_menu = false, created_at = '2026-01-01T00:00:00Z',
		starts_on = '2026-02-01', ends_on = '2026-03-31', min_bill_vnd = 10000, max_bill_vnd = 900000
		WHERE id = $1`, targeted)
	w.exec(`INSERT INTO promotion_target_categories (promotion_id, category_id) VALUES ($1, $2), ($1, $3)`,
		targeted, w.coffeeCategory, w.cakeCategory)
	w.exec(`INSERT INTO promotion_target_items (promotion_id, item_id) VALUES ($1, $2), ($1, $3)`,
		targeted, w.coffee, w.cake)
	w.exec(`INSERT INTO promotion_windows (promotion_id, weekday, start_minute, end_minute)
		VALUES ($1, 5, 60, 120), ($1, 3, 840, 900), ($1, 3, 660, 720)`, targeted)

	bare := w.promotion(campaign, "bare", "BILL", "PERCENT", 10)
	w.exec(`UPDATE promotions SET created_at = '2026-01-02T00:00:00Z', max_discount_vnd = NULL WHERE id = $1`, bare)

	db := &countingDB{DB: w.db}
	got, err := discount.LoadPromotions(context.Background(), sqlc.New(db))
	require.NoError(t, err)
	assert.Equal(t, 1, db.statements, "definitions must be read from one snapshot")
	require.Len(t, got, 2)

	for i := range got {
		got[i].CreatedAt = got[i].CreatedAt.UTC()
	}
	minBill, maxBill := int64(10_000), int64(900_000)
	from := discount.Date{Year: 2026, Month: time.February, Day: 1}
	to := discount.Date{Year: 2026, Month: time.March, Day: 31}
	assert.Equal(t, discount.Promotion{
		ID: targeted, CampaignID: campaign, CampaignName: "Opening", Name: "targeted",
		Scope: "ITEM", Kind: "PERCENT", Value: 20,
		MinBillVND: &minBill, MaxBillVND: &maxBill,
		CategoryIDs: map[uuid.UUID]struct{}{w.coffeeCategory: {}, w.cakeCategory: {}},
		MenuItemIDs: map[uuid.UUID]struct{}{w.coffee: {}, w.cake: {}},
		From:        from, To: &to,
		Windows: []discount.Window{
			{Weekday: 3, StartMinute: 660, EndMinute: 720},
			{Weekday: 3, StartMinute: 840, EndMinute: 900},
			{Weekday: 5, StartMinute: 60, EndMinute: 120},
		},
		CreatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}, got[0])
	assert.Equal(t, discount.Promotion{
		ID: bare, CampaignID: campaign, CampaignName: "Opening", Name: "bare",
		Scope: "BILL", Kind: "PERCENT", Value: 10,
		CategoryIDs: map[uuid.UUID]struct{}{},
		MenuItemIDs: map[uuid.UUID]struct{}{},
		From:        discount.Date{Year: 2020, Month: time.January, Day: 1},
		CreatedAt:   time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC),
	}, got[1])
}
