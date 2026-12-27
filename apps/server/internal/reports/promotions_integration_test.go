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
	"github.com/Mirai3103/open-pos/apps/server/internal/preparation"
	"github.com/Mirai3103/open-pos/apps/server/internal/reports"
	"github.com/Mirai3103/open-pos/apps/server/internal/sales"
	"github.com/Mirai3103/open-pos/apps/server/internal/testdb/fixtures"
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
)

// promoWorld sells through the real Sales and Preparation commands, so the
// reports are checked against the money those commands leave on each Check.
type promoWorld struct {
	*reportsFixture
	sales                *sales.Runner
	prep                 *preparation.Runner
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
	w := &promoWorld{
		reportsFixture: &reportsFixture{
			db: db, app: app, tzOffset: 420,
			from: now.Add(-24 * time.Hour), to: now.Add(24 * time.Hour),
			manager: newStaffSeed(t, q, "Quản lý Minh", "MGR01", auth.RoleManager, auth.WorkspaceManager),
		},
		sales: sales.NewRunner(db, q),
		prep:  preparation.NewRunner(db, q),
	}
	pin, err := auth.HashPin(fixtures.PIN)
	require.NoError(t, err)
	mustExec(t, db, `UPDATE staff_identities SET pin_hash = $1 WHERE id = $2`, pin, w.manager.actor.StaffID)
	w.shiftID = fixtures.OpenShift(t, q, w.manager.actor.StaffID)
	w.tableID = mustInsertUUID(t, db, `INSERT INTO tables (name, normalized_name, available)
		VALUES ('Bàn 1', 'bàn 1', true) RETURNING id`)

	category := mustInsertUUID(t, db, `INSERT INTO menu_categories (name, normalized_name)
		VALUES ('Đồ uống', 'đồ uống') RETURNING id`)
	item := func(name string, price int64) uuid.UUID {
		return mustInsertUUID(t, db, `INSERT INTO menu_items (category_id, name, normalized_name, price_vnd, available)
			VALUES ($1, $2, lower($2), $3, true) RETURNING id`, category, name, price)
	}
	w.latte, w.cake, w.tea = item("Latte", 50_000), item("Bánh kem", 100_000), item("Trà", 20_000)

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

type line struct {
	item     uuid.UUID
	quantity int
}

func (w *promoWorld) actor() sales.Actor { return w.manager.actor }

// commit adds the lines to the Session's draft and commits it, returning the
// sole Check's id.
func (w *promoWorld) commit(t *testing.T, sessionID uuid.UUID, lines ...line) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	for _, l := range lines {
		for range l.quantity {
			_, _, err := sales.NewAddDraftItemHandler(w.sales).Handle(ctx, w.actor(),
				sales.AddDraftItemCommand{RequestID: uuid.New(), ServiceSessionID: sessionID, MenuItemID: l.item})
			require.NoError(t, err)
		}
	}
	_, committed, err := sales.NewCommitOrderDraftHandler(w.sales).Handle(ctx, w.actor(),
		sales.CommitOrderDraftCommand{RequestID: uuid.New(), ServiceSessionID: sessionID})
	require.NoError(t, err)
	require.Len(t, committed.Checks, 1)
	return committed.Checks[0].ID
}

// open seats a dine-in Session and submits its first round.
func (w *promoWorld) open(t *testing.T, lines ...line) (sessionID, checkID uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	_, session, err := sales.NewStartDineInSessionHandler(w.sales).Handle(ctx, w.actor(),
		sales.StartDineInSessionCommand{RequestID: uuid.New(), TableIDs: []uuid.UUID{w.tableID}})
	require.NoError(t, err)
	checkID = w.commit(t, session.ID, lines...)
	_, _, err = sales.NewSubmitOrderHandler(w.sales).Handle(ctx, w.actor(),
		sales.SubmitOrderCommand{RequestID: uuid.New(), ServiceSessionID: session.ID})
	require.NoError(t, err)
	return session.ID, checkID
}

// secondRound commits a further round and leaves it unsubmitted.
func (w *promoWorld) secondRound(t *testing.T, sessionID uuid.UUID, lines ...line) {
	t.Helper()
	_, _, err := sales.NewStartNewOrderDraftHandler(w.sales).Handle(context.Background(), w.actor(),
		sales.StartNewOrderDraftCommand{RequestID: uuid.New(), ServiceSessionID: sessionID})
	require.NoError(t, err)
	w.commit(t, sessionID, lines...)
}

func (w *promoWorld) withdraw(t *testing.T, sessionID uuid.UUID) {
	t.Helper()
	_, _, err := sales.NewWithdrawRoundHandler(w.sales).Handle(context.Background(), w.actor(),
		sales.CheckoutRecoveryCommand{RequestID: uuid.New(), ServiceSessionID: sessionID,
			Reason: sales.RecoveryReasonCustomerLeft})
	require.NoError(t, err)
}

func (w *promoWorld) pay(t *testing.T, checkID uuid.UUID, amount int64) {
	t.Helper()
	_, _, err := sales.NewPayCashHandler(w.sales).Handle(context.Background(), w.actor(),
		sales.PayCashCommand{RequestID: uuid.New(), CheckID: checkID,
			AppliedAmountVND: amount, CashTenderedVND: amount})
	require.NoError(t, err)
}

func (w *promoWorld) unit(t *testing.T, sessionID, menuItemID uuid.UUID) uuid.UUID {
	t.Helper()
	return mustInsertUUID(t, w.db, `
		SELECT pu.id FROM preparation_units AS pu
		JOIN order_items AS oi ON oi.id = pu.order_item_id
		JOIN orders AS o ON o.id = oi.order_id
		JOIN committed_items AS ci ON ci.id = oi.committed_item_id
		WHERE o.service_session_id = $1 AND ci.menu_item_id = $2 AND pu.state = 'QUEUED'
		ORDER BY pu.unit_number LIMIT 1`, sessionID, menuItemID)
}

func (w *promoWorld) cancel(t *testing.T, sessionID, menuItemID uuid.UUID) {
	t.Helper()
	_, _, err := preparation.NewCancelUnitsHandler(w.prep).Handle(context.Background(), w.actor(),
		preparation.CancelUnitsCommand{RequestID: uuid.New(),
			PreparationUnitIDs: []uuid.UUID{w.unit(t, sessionID, menuItemID)},
			Kind:               preparation.CancelKindCancellation, Reason: preparation.ReasonCustomerRequest})
	require.NoError(t, err)
}

func (w *promoWorld) advance(t *testing.T, unitID uuid.UUID, states ...string) {
	t.Helper()
	for _, state := range states {
		_, _, err := preparation.NewAdvanceUnitHandler(w.prep).Handle(context.Background(), w.actor(),
			preparation.AdvanceUnitCommand{RequestID: uuid.New(), UnitID: unitID, TargetState: state})
		require.NoError(t, err)
	}
}

// comp wastes one unit of the item and comps it.
func (w *promoWorld) comp(t *testing.T, sessionID, menuItemID uuid.UUID) {
	t.Helper()
	w.compWaste(t, w.waste(t, sessionID, menuItemID))
}

// waste spoils one unit of the item and returns the Waste id.
func (w *promoWorld) waste(t *testing.T, sessionID, menuItemID uuid.UUID) uuid.UUID {
	t.Helper()
	unitID := w.unit(t, sessionID, menuItemID)
	w.advance(t, unitID, preparation.StateInPreparation)
	_, waste, err := preparation.NewWasteUnitHandler(w.prep).Handle(context.Background(), w.actor(),
		preparation.WasteUnitCommand{RequestID: uuid.New(), UnitID: unitID, Reason: preparation.ReasonQualityFailure})
	require.NoError(t, err)
	return waste.ID
}

func (w *promoWorld) compWaste(t *testing.T, wasteID uuid.UUID) {
	t.Helper()
	_, _, err := sales.NewCompWasteHandler(w.sales).Handle(context.Background(), w.actor(), sales.CompWasteCommand{
		RequestID: uuid.New(), WasteID: wasteID, Reason: sales.CompReasonCafeError,
		ManagerApproval: sales.ManagerApprovalInput{ApproverLoginCode: "MGR01", ManagerPIN: fixtures.PIN},
	})
	require.NoError(t, err)
}

// sellSplit completes a Sale whose Check was split in two, then comps one of its
// units after the sale.
func (w *promoWorld) sellSplit(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	session, source := w.open(t, line{w.latte, 3}, line{w.cake, 1})
	committedItem := mustInsertUUID(t, w.db, `
		SELECT ca.committed_item_id FROM charge_allocations AS ca
		JOIN committed_items AS ci ON ci.id = ca.committed_item_id
		WHERE ca.check_id = $1 AND ci.menu_item_id = $2`, source, w.latte)
	_, split, err := sales.NewSplitCheckHandler(w.sales).Handle(ctx, w.actor(), sales.SplitCheckCommand{
		RequestID: uuid.New(), SourceCheckID: source,
		Destination: sales.SplitDestination{Type: "NEW_CHECK"},
		Items:       []sales.SplitItem{{CommittedItemID: committedItem, Quantity: 2}},
	})
	require.NoError(t, err)
	require.Len(t, split.Checks, 2)
	wasteID := w.waste(t, session, w.latte)
	for _, check := range split.Checks {
		if check.ID != source {
			w.pay(t, check.ID, check.ChargeVND)
		}
	}
	w.finish(t, session, source)
	w.compWaste(t, wasteID)
}

// finish pays what the Check still owes, serves every live unit and closes the
// Session into a Completed Sale.
func (w *promoWorld) finish(t *testing.T, sessionID, checkID uuid.UUID) {
	t.Helper()
	var balance int64
	require.NoError(t, w.db.QueryRow(`
		SELECT c.charge_vnd - COALESCE((SELECT sum(applied_amount_vnd) FROM payments WHERE check_id = c.id), 0)
		FROM checks AS c WHERE c.id = $1`, checkID).Scan(&balance))
	if balance > 0 {
		w.pay(t, checkID, balance)
	}
	rows, err := w.db.Query(`
		SELECT pu.id, pu.state FROM preparation_units AS pu
		JOIN order_items AS oi ON oi.id = pu.order_item_id
		JOIN orders AS o ON o.id = oi.order_id
		WHERE o.service_session_id = $1 AND pu.state IN ('QUEUED', 'IN_PREPARATION', 'READY')`, sessionID)
	require.NoError(t, err)
	defer rows.Close()
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		var state string
		require.NoError(t, rows.Scan(&id, &state))
		ids = append(ids, id)
	}
	require.NoError(t, rows.Err())
	for _, id := range ids {
		w.advance(t, id, preparation.StateInPreparation, preparation.StateReady, preparation.StateFulfilled)
	}
	_, _, err = sales.NewCloseServiceSessionHandler(w.sales).Handle(context.Background(), w.actor(),
		sales.CloseServiceSessionCommand{RequestID: uuid.New(), ServiceSessionID: sessionID})
	require.NoError(t, err)
}

// sellMix completes three Sales covering item and bill discounts, and units
// cancelled, comped and withdrawn both before and after the discounts lock.
// Two of the cancellations are a Latte before payment and a cake after it, so
// cancelled units are worth 150,000 at menu price.
func (w *promoWorld) sellMix(t *testing.T) {
	t.Helper()
	a, checkA := w.open(t, line{w.latte, 3}, line{w.cake, 2})
	w.cancel(t, a, w.latte)
	w.comp(t, a, w.cake)
	w.secondRound(t, a, line{w.tea, 1})
	w.withdraw(t, a)
	w.finish(t, a, checkA)

	b, checkB := w.open(t, line{w.latte, 3}, line{w.cake, 1})
	w.pay(t, checkB, 10_000)
	w.cancel(t, b, w.cake)
	w.comp(t, b, w.latte)
	w.finish(t, b, checkB)

	c, checkC := w.open(t, line{w.latte, 1})
	w.secondRound(t, c, line{w.cake, 1})
	w.pay(t, checkC, 10_000)
	w.withdraw(t, c)
	w.finish(t, c, checkC)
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
	session, check := w.open(t, line{w.latte, 1}, line{w.cake, 1})
	w.pay(t, check, 10_000)
	w.cancel(t, session, w.cake)
	require.EqualValues(t, 90_000, w.scalar(t,
		`SELECT amount_vnd FROM charge_adjustments WHERE kind = 'CANCELLATION'`), "the adjustment is net")
	w.finish(t, session, check)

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
	session, check := w.open(t, line{w.latte, 2}, line{w.cake, 1})
	w.finish(t, session, check)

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
	session, check := w.open(t, line{w.latte, 2}, line{w.cake, 1})
	w.pay(t, check, 10_000)
	w.cancel(t, session, w.latte)
	w.finish(t, session, check)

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
	assert.Zero(t, got.Total)
	assert.Zero(t, got.BillCount)
}

func TestHandover_IncludesDiscount(t *testing.T) {
	w := newPromoWorld(t)
	w.sellMix(t)
	session := mustInsertUUID(t, w.db, `SELECT id FROM staff_access_sessions LIMIT 1`)
	mustExec(t, w.db, `
		INSERT INTO shift_reconciliations (
			sales_shift_id, started_by_staff_identity_id, started_staff_access_session_id,
			opening_float_vnd, pay_in_vnd, pay_out_vnd, cash_payment_vnd, cash_payment_void_vnd,
			cash_refund_vnd, expected_cash_vnd, manual_qr_payment_vnd, manual_qr_payment_void_vnd,
			expected_manual_qr_received_vnd, manual_qr_refund_vnd
		) VALUES ($1, $2, $3, 100000, 0, 0, 0, 0, 0, 100000, 0, 0, 0, 0)`,
		w.shiftID, w.manager.actor.StaffID, session)
	mustExec(t, w.db, `UPDATE sales_shifts SET state = 'CLOSING' WHERE id = $1`, w.shiftID)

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
