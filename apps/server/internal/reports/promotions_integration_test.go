//go:build integration

package reports_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/reports"
	"github.com/Mirai3103/open-pos/apps/server/internal/sales"
	"github.com/Mirai3103/open-pos/apps/server/internal/testdb/fixtures"
	"github.com/Mirai3103/open-pos/apps/server/internal/testworld"
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
)

// promoWorld sells through testworld's real Sales, Preparation, and Shift
// commands, so the reports are checked against the money those commands leave
// on each Check.
type promoWorld struct {
	*reportsFixture
	*testworld.World
	shiftID              uuid.UUID
	tableID              uuid.UUID
	latte, cake, tea     uuid.UUID
	campaignID           uuid.UUID
	itemPromo, billPromo uuid.UUID
}

func newPromoWorld(t *testing.T) *promoWorld {
	t.Helper()
	db := reportsTestDB
	q := sqlc.New(db)
	truncateReports(t, db)
	mustExec(t, db, `
		INSERT INTO store_profile (id, store_name, address, hotline, transfer_prefix)
		VALUES (1, 'The MAY Coffee', '123 Lê Lợi', '0909000111', 'MAY')
		ON CONFLICT (id) DO NOTHING`)

	app := echo.New()
	reports.NewSlices(db, q).RegisterRoutes(app.Group("/api/v1"), auth.NewMiddleware(q).RequireAuth())
	now := time.Now().UTC().Truncate(time.Second)
	manager := newStaffSeed(t, q, "Quản lý Minh", "MGR01", auth.RoleManager, auth.WorkspaceManager)
	pin, err := auth.HashPin(fixtures.PIN)
	require.NoError(t, err)
	mustExec(t, db, `UPDATE staff_identities SET pin_hash = $1 WHERE id = $2`, pin, manager.actor.StaffID)

	world := testworld.New(db, q, manager.actor, testworld.Approver{LoginCode: "MGR01", PIN: fixtures.PIN})
	w := &promoWorld{
		reportsFixture: &reportsFixture{
			db: db, app: app, tzOffset: 420,
			from: now.Add(-24 * time.Hour), to: now.Add(24 * time.Hour),
			manager: manager,
		},
		World: world,
	}
	w.shiftID = w.OpenShift(t, fixtures.OpeningFloatVND).ID
	w.tableID = w.AddTable(t, "Bàn 1")
	category := w.AddCategory(t, "Đồ uống")
	w.latte = w.AddItem(t, category, "Latte", 50_000)
	w.cake = w.AddItem(t, category, "Bánh kem", 100_000)
	w.tea = w.AddItem(t, category, "Trà", 20_000)

	w.campaignID = mustInsertUUID(t, db, `INSERT INTO promotion_campaigns (name, starts_on)
		VALUES ('Khai trương', '2020-01-01') RETURNING id`)
	w.itemPromo = mustInsertUUID(t, db, `INSERT INTO promotions (campaign_id, name, scope, kind, value)
		VALUES ($1, 'Latte -20%', 'ITEM', 'PERCENT', 20) RETURNING id`, w.campaignID)
	mustExec(t, db, `INSERT INTO promotion_target_items (promotion_id, item_id) VALUES ($1, $2)`,
		w.itemPromo, w.latte)
	w.billPromo = mustInsertUUID(t, db, `INSERT INTO promotions (campaign_id, name, scope, kind, value)
		VALUES ($1, 'Bill -10%', 'BILL', 'PERCENT', 10) RETURNING id`, w.campaignID)
	return w
}

type line = testworld.Line

// open seats a dine-in Session and submits its first round.
func (w *promoWorld) open(t *testing.T, lines ...line) (sessionID, checkID uuid.UUID) {
	t.Helper()
	return w.OpenDineIn(t, w.tableID, lines...)
}

func (w *promoWorld) pay(t *testing.T, sessionID, checkID uuid.UUID, amount int64) {
	t.Helper()
	w.PayCash(t, sessionID, checkID, amount, amount)
}

// sellSplit completes a Sale whose Check was split in two, then comps one of its
// units after the sale.
func (w *promoWorld) sellSplit(t *testing.T) {
	t.Helper()
	session, source := w.open(t, line{Item: w.latte, Quantity: 3}, line{Item: w.cake, Quantity: 1})
	checks := w.SplitCheck(t, session, source, w.latte, 2)
	require.Len(t, checks, 2)
	wasteID := w.WasteUnit(t, session, w.latte)
	for _, check := range checks {
		if check.ID != source {
			w.pay(t, session, check.ID, check.ChargeVND)
		}
	}
	w.FinishSale(t, session, source)
	w.CompWaste(t, wasteID)
}

// sellMix completes three Sales covering item and bill discounts, and units
// cancelled, comped and withdrawn both before and after the discounts lock.
// Two of the cancellations are a Latte before payment and a cake after it, so
// cancelled units are worth 150,000 at menu price.
func (w *promoWorld) sellMix(t *testing.T) {
	t.Helper()
	a, checkA := w.open(t, line{Item: w.latte, Quantity: 3}, line{Item: w.cake, Quantity: 2})
	w.CancelUnit(t, a, w.latte)
	w.CompUnit(t, a, w.cake)
	w.SecondRound(t, a, line{Item: w.tea, Quantity: 1})
	w.WithdrawRound(t, a)
	w.FinishSale(t, a, checkA)

	b, checkB := w.open(t, line{Item: w.latte, Quantity: 3}, line{Item: w.cake, Quantity: 1})
	w.pay(t, b, checkB, 10_000)
	w.CancelUnit(t, b, w.cake)
	w.CompUnit(t, b, w.latte)
	w.FinishSale(t, b, checkB)

	c, checkC := w.open(t, line{Item: w.latte, Quantity: 1})
	w.SecondRound(t, c, line{Item: w.cake, Quantity: 1})
	w.pay(t, c, checkC, 10_000)
	w.WithdrawRound(t, c)
	w.FinishSale(t, c, checkC)
}

func (w *promoWorld) report(t *testing.T, path string, into any) string {
	t.Helper()
	rec := w.get("/api/v1/reports/"+path, w.manager.token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	env := decodeEnvelope(t, rec)
	require.NoError(t, json.Unmarshal(env.Data, into))
	return string(env.Data)
}

func (w *promoWorld) scalar(t *testing.T, query string) int64 {
	t.Helper()
	var v int64
	require.NoError(t, w.db.QueryRow(query).Scan(&v))
	return v
}

const (
	completedChargesSQL = `SELECT COALESCE(sum(c.charge_vnd), 0) FROM checks AS c
		JOIN completed_sales AS cs ON cs.service_session_id = c.service_session_id`
	completedDiscountsSQL = `SELECT COALESCE(sum(e.amount_vnd), 0) FROM effective_check_discounts AS e
		JOIN checks AS c ON c.id = e.check_id
		JOIN completed_sales AS cs ON cs.service_session_id = c.service_session_id`
)

type money struct {
	Gross     int64 `json:"gross_sales_vnd"`
	Revenue   int64 `json:"gross_revenue_vnd"`
	Discount  int64 `json:"discount_vnd"`
	Comp      int64 `json:"comp_vnd"`
	Net       int64 `json:"net_revenue_vnd"`
	Cancelled int64 `json:"cancelled_vnd"`
	Deducted  int64 `json:"deductions_vnd"`
}

type overviewWire struct {
	Totals       money   `json:"totals"`
	ServiceModes []money `json:"service_modes"`
	Days         []money `json:"days"`
	Hours        []money `json:"hours"`
}

type promotionsWire struct {
	Total     int64 `json:"total_discount_vnd"`
	BillCount int64 `json:"bill_count"`
	Campaigns []struct {
		ID         uuid.UUID `json:"campaign_id"`
		Name       string    `json:"campaign_name"`
		BillCount  int64     `json:"bill_count"`
		Discount   int64     `json:"discount_vnd"`
		Promotions []struct {
			ID        uuid.UUID `json:"promotion_id"`
			Name      string    `json:"promotion_name"`
			BillCount int64     `json:"bill_count"`
			Discount  int64     `json:"discount_vnd"`
		} `json:"promotions"`
	} `json:"campaigns"`
}

func TestOverview_NetEqualsCompletedCheckCharges(t *testing.T) {
	w := newPromoWorld(t)
	w.sellMix(t)
	w.sellSplit(t)

	var got overviewWire
	w.report(t, "overview?"+w.periodQuery(), &got)

	postSaleComp := w.scalar(t, `SELECT COALESCE(sum(amount_vnd), 0) FROM charge_adjustments
		WHERE kind = 'COMP' AND scope = 'POST_SALE'`)
	require.Positive(t, postSaleComp)
	assert.Equal(t, w.scalar(t, completedChargesSQL)-postSaleComp, got.Totals.Net,
		"net equals the Check charges less the post-sale Comp")
	assert.Equal(t, got.Totals.Gross-got.Totals.Discount-got.Totals.Comp, got.Totals.Net)
	assert.Equal(t, w.scalar(t, completedDiscountsSQL), got.Totals.Discount)
	assert.Positive(t, got.Totals.Discount)
	assert.Positive(t, got.Totals.Comp)
	assert.Equal(t, got.Totals.Comp+got.Totals.Cancelled, got.Totals.Deducted)
}

func TestOverview_CancellationAfterPaymentStaysAtMenuPrice(t *testing.T) {
	w := newPromoWorld(t)
	session, check := w.open(t, line{Item: w.latte, Quantity: 1}, line{Item: w.cake, Quantity: 1})
	w.pay(t, session, check, 10_000)
	w.CancelUnit(t, session, w.cake)
	require.EqualValues(t, 90_000, w.scalar(t,
		`SELECT amount_vnd FROM charge_adjustments WHERE kind = 'CANCELLATION'`), "the adjustment is net")
	w.FinishSale(t, session, check)

	var overview overviewWire
	w.report(t, "overview?"+w.periodQuery(), &overview)
	assert.EqualValues(t, 100_000, overview.Totals.Cancelled)

	var ops reports.OperationsReportResponse
	w.report(t, "operations?"+w.periodQuery(), &ops)
	assert.EqualValues(t, 100_000, ops.Losses.Cancellations.AmountVND)
	require.Len(t, ops.RecentIncidents, 1)
	assert.EqualValues(t, 100_000, ops.RecentIncidents[0].AmountVND)
}

func TestOverview_BreakdownsSumToTotals(t *testing.T) {
	w := newPromoWorld(t)
	w.sellMix(t)

	var overview overviewWire
	w.report(t, "overview?"+w.periodQuery(), &overview)
	totals := overview.Totals
	require.Positive(t, totals.Discount)

	sum := func(rows []money) (s money) {
		for _, r := range rows {
			s.Discount += r.Discount
			s.Comp += r.Comp
			s.Net += r.Net
			s.Revenue += r.Revenue
		}
		return s
	}
	assert.Equal(t, totals.Net, sum(overview.ServiceModes).Net)
	assert.Equal(t, totals.Net, sum(overview.Hours).Net)
	days := sum(overview.Days)
	assert.Equal(t, [2]int64{totals.Net, totals.Discount}, [2]int64{days.Net, days.Discount})

	var products struct {
		Net        int64   `json:"total_net_revenue_vnd"`
		Categories []money `json:"categories"`
		Items      []struct {
			money
			Sizes []money `json:"sizes"`
		} `json:"items"`
	}
	w.report(t, "products?"+w.periodQuery(), &products)
	assert.Equal(t, totals.Net, products.Net)
	var items, sizes []money
	for _, item := range products.Items {
		items = append(items, item.money)
		sizes = append(sizes, item.Sizes...)
	}
	for _, rows := range [][]money{products.Categories, items} {
		s := sum(rows)
		assert.Equal(t, [3]int64{totals.Gross, totals.Discount, totals.Net}, [3]int64{s.Revenue, s.Discount, s.Net})
		assert.Equal(t, s.Revenue-s.Discount-s.Comp, s.Net)
	}
	s := sum(sizes)
	assert.Equal(t, [2]int64{totals.Discount, totals.Net}, [2]int64{s.Discount, s.Net})
}

func TestPromotionReport_CountsBillOncePerCampaign(t *testing.T) {
	w := newPromoWorld(t)
	session, check := w.open(t, line{Item: w.latte, Quantity: 2}, line{Item: w.cake, Quantity: 1})
	w.FinishSale(t, session, check)

	var got promotionsWire
	w.report(t, "promotions?"+w.periodQuery(), &got)

	assert.EqualValues(t, 38_000, got.Total)
	assert.EqualValues(t, 1, got.BillCount)
	require.Len(t, got.Campaigns, 1)
	campaign := got.Campaigns[0]
	assert.Equal(t, w.campaignID, campaign.ID)
	assert.Equal(t, "Khai trương", campaign.Name)
	assert.EqualValues(t, 1, campaign.BillCount)
	assert.EqualValues(t, 38_000, campaign.Discount)
	require.Len(t, campaign.Promotions, 2)
	assert.Equal(t, w.itemPromo, campaign.Promotions[0].ID, "largest first")
	assert.EqualValues(t, 20_000, campaign.Promotions[0].Discount)
	assert.EqualValues(t, 1, campaign.Promotions[0].BillCount)
	assert.Equal(t, w.billPromo, campaign.Promotions[1].ID)
	assert.EqualValues(t, 18_000, campaign.Promotions[1].Discount)
}

func TestPromotionReport_ExcludesCancelledUnits(t *testing.T) {
	w := newPromoWorld(t)
	session, check := w.open(t, line{Item: w.latte, Quantity: 2}, line{Item: w.cake, Quantity: 1})
	w.pay(t, session, check, 10_000)
	w.CancelUnit(t, session, w.latte)
	w.FinishSale(t, session, check)

	var got promotionsWire
	w.report(t, "promotions?"+w.periodQuery(), &got)

	assert.EqualValues(t, 38_000-14_000, got.Total, "the cancelled Latte's 10,000 and 4,000 are gone")
	assert.Equal(t, w.scalar(t, completedDiscountsSQL), got.Total)
}

func TestPromotionReport_EmptyPeriodReturnsEmptyArray(t *testing.T) {
	w := newPromoWorld(t)
	v := url.Values{}
	v.Set("from", "2001-01-01T00:00:00Z")
	v.Set("to", "2001-01-02T00:00:00Z")

	var got promotionsWire
	raw := w.report(t, "promotions?"+v.Encode(), &got)

	assert.Contains(t, raw, `"campaigns":[]`)
	assert.Contains(t, raw, `"manual_discounts":[]`)
	assert.Zero(t, got.Total)
	assert.Zero(t, got.BillCount)
}

func TestPromotionReport_ManualDiscountSeparatedAndAttributedToEnterer(t *testing.T) {
	w := newPromoWorld(t)
	staffA := newStaffSeed(t, w.Queries, "Thu ngân Lan", "CSHA1", auth.RoleCashier, "")
	staffB := newStaffSeed(t, w.Queries, "Thu ngân Hùng", "CSHB2", auth.RoleCashier, "")

	// Disable the item promo so only billPromo (10% automatic) applies to cake.
	mustExec(t, w.db, `UPDATE promotions SET enabled = FALSE WHERE id = $1`, w.itemPromo)

	// Sale with 1 cake (100,000): automatic bill promo = 10,000; manual bill
	// discount entered by Staff A = 15,000; collected and closed by Staff B.
	session, check := w.open(t, line{Item: w.cake, Quantity: 1})
	_, _, err := sales.NewSetCheckDiscountHandler(w.Sales).Handle(
		context.Background(), staffA.actor, sales.SetCheckDiscountCommand{
			RequestID: uuid.New(),
			CheckID:   check,
			Kind:      "FIXED",
			Value:     15_000,
			Reason:    "Khách quen",
		})
	require.NoError(t, err)

	collector := testworld.New(w.db, w.Queries, staffB.actor, testworld.Approver{LoginCode: "MGR01", PIN: fixtures.PIN})
	checkAfter := collector.Check(t, session, check)
	collector.PayCash(t, session, check, checkAfter.BalanceVND, checkAfter.BalanceVND)
	w.FulfillAll(t, session)
	w.CloseSession(t, session)

	var got reports.PromotionsReportResponse
	raw := w.report(t, "promotions?"+w.periodQuery(), &got)

	assert.NotContains(t, raw, `"discount_count"`)
	assert.EqualValues(t, 10_000, got.TotalDiscountVND, "period total is automatic promotions only")
	assert.EqualValues(t, 1, got.BillCount)
	require.Len(t, got.Campaigns, 1)
	assert.EqualValues(t, 10_000, got.Campaigns[0].DiscountVND)
	require.Len(t, got.Campaigns[0].Promotions, 1)
	assert.Equal(t, w.billPromo, got.Campaigns[0].Promotions[0].PromotionID)
	assert.EqualValues(t, 10_000, got.Campaigns[0].Promotions[0].DiscountVND)

	require.Len(t, got.ManualDiscounts, 1)
	assert.Equal(t, staffA.actor.StaffID, got.ManualDiscounts[0].StaffIdentityID, "attributed to enterer, not collector")
	assert.Equal(t, "Thu ngân Lan", got.ManualDiscounts[0].DisplayName)
	assert.EqualValues(t, 1, got.ManualDiscounts[0].BillCount)
	assert.EqualValues(t, 15_000, got.ManualDiscounts[0].DiscountVND)

	var overview overviewWire
	w.report(t, "overview?"+w.periodQuery(), &overview)
	assert.EqualValues(t, 100_000, overview.Totals.Gross)
	assert.EqualValues(t, 25_000, overview.Totals.Discount, "promo + manual discount")
	assert.EqualValues(t, 75_000, overview.Totals.Net)
	assert.Equal(t, overview.Totals.Gross-overview.Totals.Discount-overview.Totals.Comp, overview.Totals.Net)
}

// Two staff discounting one bill each count it once.
func TestPromotionReport_ManualDiscountTwoStaffOneBill(t *testing.T) {
	w := newPromoWorld(t)
	staffA := newStaffSeed(t, w.Queries, "Thu ngân Lan", "CSHA1", auth.RoleCashier, "")
	staffB := newStaffSeed(t, w.Queries, "Thu ngân Hùng", "CSHB2", auth.RoleCashier, "")
	mustExec(t, w.db, `UPDATE promotions SET enabled = FALSE WHERE id IN ($1, $2)`, w.itemPromo, w.billPromo)

	sess, check := w.open(t, line{Item: w.cake, Quantity: 1}, line{Item: w.tea, Quantity: 1})
	_, _, err := sales.NewSetCommittedItemDiscountHandler(w.Sales).Handle(
		context.Background(), staffA.actor, sales.SetCommittedItemDiscountCommand{
			RequestID: uuid.New(), ServiceSessionID: sess,
			CommittedItemID: w.CommittedItem(t, sess, check, w.cake),
			Kind:            "FIXED", Value: 10_000, Reason: "Món",
		})
	require.NoError(t, err)
	_, _, err = sales.NewSetCheckDiscountHandler(w.Sales).Handle(
		context.Background(), staffB.actor, sales.SetCheckDiscountCommand{
			RequestID: uuid.New(), CheckID: check, Kind: "FIXED", Value: 5_000, Reason: "Đơn",
		})
	require.NoError(t, err)
	w.FinishSale(t, sess, check)

	var got reports.PromotionsReportResponse
	w.report(t, "promotions?"+w.periodQuery(), &got)

	require.Len(t, got.ManualDiscounts, 2)
	totals := map[uuid.UUID][2]int64{}
	for _, row := range got.ManualDiscounts {
		totals[row.StaffIdentityID] = [2]int64{row.BillCount, row.DiscountVND}
	}
	assert.Equal(t, map[uuid.UUID][2]int64{
		staffA.actor.StaffID: {1, 10_000},
		staffB.actor.StaffID: {1, 5_000},
	}, totals)
}

func TestPromotionReport_ManualDiscountCancelledUnits(t *testing.T) {
	w := newPromoWorld(t)
	staffA := newStaffSeed(t, w.Queries, "Thu ngân Lan", "CSHA1", auth.RoleCashier, "")
	staffB := newStaffSeed(t, w.Queries, "Thu ngân Hùng", "CSHB2", auth.RoleCashier, "")

	mustExec(t, w.db, `UPDATE promotions SET enabled = FALSE WHERE id IN ($1, $2)`, w.itemPromo, w.billPromo)

	// Sale 1: 2 cakes (200k), Staff A applies 20% manual bill discount (40k = 20k/cake).
	// Partial pay locks discounts; cancelling 1 cake releases 20k, leaving 20k net.
	sessA, checkA := w.open(t, line{Item: w.cake, Quantity: 2})
	_, _, err := sales.NewSetCheckDiscountHandler(w.Sales).Handle(
		context.Background(), staffA.actor, sales.SetCheckDiscountCommand{
			RequestID: uuid.New(),
			CheckID:   checkA,
			Kind:      "PERCENT",
			Value:     20,
			Reason:    "Giảm theo hóa đơn",
		})
	require.NoError(t, err)
	w.pay(t, sessA, checkA, 10_000)
	w.CancelUnit(t, sessA, w.cake)
	w.FinishSale(t, sessA, checkA)

	// Sale 2: 1 cake (100k) + 1 tea (20k), Staff B applies a 10k line discount on
	// the cake, partial pay to lock, cancel the cake (leaving 0 effective discount on Staff B's row),
	// and finish the sale with the remaining tea.
	sessB, checkB := w.open(t, line{Item: w.cake, Quantity: 1}, line{Item: w.tea, Quantity: 1})
	cakeItemID := w.CommittedItem(t, sessB, checkB, w.cake)
	_, _, err = sales.NewSetCommittedItemDiscountHandler(w.Sales).Handle(
		context.Background(), staffB.actor, sales.SetCommittedItemDiscountCommand{
			RequestID:        uuid.New(),
			ServiceSessionID: sessB,
			CommittedItemID:  cakeItemID,
			Kind:             "FIXED",
			Value:            10_000,
			Reason:           "Ưu đãi thử nghiệm",
		})
	require.NoError(t, err)
	w.pay(t, sessB, checkB, 10_000)
	w.CancelUnit(t, sessB, w.cake)
	w.FinishSale(t, sessB, checkB)

	var got reports.PromotionsReportResponse
	raw := w.report(t, "promotions?"+w.periodQuery(), &got)

	assert.Contains(t, raw, `"campaigns":[]`)
	assert.Zero(t, got.TotalDiscountVND)
	assert.Zero(t, got.BillCount)
	require.Len(t, got.ManualDiscounts, 1)
	assert.Equal(t, staffA.actor.StaffID, got.ManualDiscounts[0].StaffIdentityID)
	assert.Equal(t, "Thu ngân Lan", got.ManualDiscounts[0].DisplayName)
	assert.EqualValues(t, 1, got.ManualDiscounts[0].BillCount)
	assert.EqualValues(t, 20_000, got.ManualDiscounts[0].DiscountVND)
}

func TestHandover_IncludesDiscount(t *testing.T) {
	w := newPromoWorld(t)
	w.sellMix(t)
	w.StartReconciliation(t, w.shiftID, fixtures.OpeningFloatVND)

	var got struct {
		Sales money `json:"sales_summary"`
	}
	w.report(t, "shifts/"+w.shiftID.String()+"/handover", &got)

	assert.Equal(t, w.scalar(t, completedDiscountsSQL), got.Sales.Discount)
	assert.Positive(t, got.Sales.Discount)
	assert.Equal(t, w.scalar(t, completedChargesSQL), got.Sales.Net)
	assert.EqualValues(t, 150_000, got.Sales.Cancelled)
}

func TestExport_HasPromotionSheet(t *testing.T) {
	w := newPromoWorld(t)
	w.sellMix(t)

	for section, want := range map[string]int{"": 7, "promotions": 1} {
		rec := w.get("/api/v1/reports/export.xlsx?"+w.periodQuery()+"&section="+section, w.manager.token)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		names, files := readXLSXSheets(t, rec.Body.Bytes())
		require.Len(t, names, want)
		assert.Equal(t, "Khuyến mãi", names[len(names)-1])
		all := strings.Builder{}
		for _, content := range files {
			all.WriteString(content)
		}
		assert.Contains(t, all.String(), "Latte -20%")
		if section == "" {
			assert.Contains(t, all.String(), "Giảm giá (VND)")
		}
	}
}
