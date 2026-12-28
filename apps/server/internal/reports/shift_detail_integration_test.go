//go:build integration

package reports_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/features"
	"github.com/Mirai3103/open-pos/apps/server/internal/reports"
	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/Mirai3103/open-pos/apps/server/internal/sales"
	"github.com/Mirai3103/open-pos/apps/server/internal/testdb/fixtures"
	"github.com/Mirai3103/open-pos/apps/server/internal/testworld"
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type shiftDetailFixture struct {
	*reportsFixture
	q        *sqlc.Queries
	reads    *reports.Reads
	features *features.Slices

	openShiftID    uuid.UUID
	closingShiftID uuid.UUID
}

func setBlindShiftCount(t *testing.T, f *shiftDetailFixture, enabled bool) {
	t.Helper()
	_, _, err := f.features.Set.Handle(context.Background(), f.manager.actor, features.SetFeatureCommand{
		RequestID: uuid.New(),
		Key:       features.KeyBlindShiftCount,
		Enabled:   &enabled,
	})
	require.NoError(t, err)
}

func newShiftDetailAuthFixture(t *testing.T) *shiftDetailFixture {
	t.Helper()
	db := reportsTestDB
	q := sqlc.New(db)
	truncateReports(t, db)
	mustExec(t, db, `
		INSERT INTO store_profile (id, store_name, address, hotline, transfer_prefix)
		VALUES (1, 'The MAY Coffee', '123 Lê Lợi', '0909000111', 'MAY')
		ON CONFLICT (id) DO NOTHING`)
	// truncateReports cascades into store_features via updated_by_staff_identity_id.
	mustExec(t, db, `
		INSERT INTO store_features (key, enabled)
		VALUES ($1, TRUE)
		ON CONFLICT (key) DO UPDATE SET enabled = TRUE, updated_by_staff_identity_id = NULL`,
		features.KeyBlindShiftCount)

	slices := reports.NewSlices(db, q)
	app := echo.New()
	slices.RegisterRoutes(app.Group("/api/v1"), auth.NewMiddleware(q).RequireAuth())

	f := &shiftDetailFixture{
		reportsFixture: &reportsFixture{
			db:       db,
			app:      app,
			manager:  newStaffSeed(t, q, "Quản lý Minh", "MGR01", auth.RoleManager, auth.WorkspaceManager),
			cashierA: newStaffSeed(t, q, "Thu ngân An", "CSHA1", auth.RoleCashier, ""),
			cashierB: newStaffSeed(t, q, "Thu ngân Bình", "CSHB2", auth.RoleCashier, ""),
			barista:  newStaffSeed(t, q, "Pha chế Chi", "BAR01", auth.RoleBarista, ""),
		},
		q:        q,
		reads:    slices.Reads,
		features: features.NewSlices(db, q),
	}

	setBlindShiftCount(t, f, true)
	t.Cleanup(func() {
		_, _, _ = f.features.Set.Handle(context.Background(), f.manager.actor, features.SetFeatureCommand{
			RequestID: uuid.New(),
			Key:       features.KeyBlindShiftCount,
			Enabled:   func() *bool { b := true; return &b }(),
		})
	})

	worldA := testworld.New(db, q, f.cashierA.actor, testworld.Approver{})
	closed := worldA.OpenShift(t, 500_000)
	f.closedShiftID = closed.ID
	closing := worldA.StartReconciliation(t, closed.ID, 500_000)
	qrObs := worldA.RecordQRObservation(t, closed.ID, 0, 0)
	worldA.CloseShift(t, closed.ID, closing.Reconciliation.CashCounts[0].ID, qrObs.ID, nil)

	// Open a second shift owned by cashierA and leave it CLOSING.
	closingShift := worldA.OpenShift(t, 300_000)
	f.closingShiftID = closingShift.ID
	worldA.StartReconciliation(t, closingShift.ID, 300_000)

	// Active OPEN shift owned by cashierB (wait: sales_shifts allows only one non-CLOSED shift;
	// keep one active shift at a time where needed inside subtests).
	return f
}

func assertLastShiftDetailDenial(t *testing.T, f *shiftDetailFixture, staffID uuid.UUID) {
	t.Helper()
	var operation string
	require.NoError(t, f.db.QueryRow(`
		SELECT details->>'operation'
		FROM audit_events
		WHERE event_type = $1 AND actor_id = $2
		ORDER BY occurred_at DESC, id DESC
		LIMIT 1`, reports.EventAuthorizationDenied, staffID).Scan(&operation))
	assert.Equal(t, reports.OpShiftDetail, operation)
}

func TestShiftDetailAuthorizationMatrix(t *testing.T) {
	f := newShiftDetailAuthFixture(t)
	ctx := context.Background()
	unknownID := uuid.New()

	t.Run("manager reads CLOSED and CLOSING regardless of blind_shift_count", func(t *testing.T) {
		for _, blind := range []bool{true, false} {
			setBlindShiftCount(t, f, blind)
			for _, shiftID := range []uuid.UUID{f.closedShiftID, f.closingShiftID} {
				rec := f.get("/api/v1/reports/shifts/"+shiftID.String()+"/detail", f.manager.token)
				require.Equal(t, http.StatusOK, rec.Code, "blind=%v shift=%s body=%s", blind, shiftID, rec.Body.String())
				var out reports.ShiftDetailResponse
				require.NoError(t, json.Unmarshal(decodeEnvelope(t, rec).Data, &out))
				assert.Equal(t, shiftID, out.Shift.ID)
			}
		}
	})

	t.Run("manager unknown UUID returns ErrNotFound and malformed UUID returns ErrInvalid", func(t *testing.T) {
		_, err := f.reads.ShiftDetail(ctx, f.manager.actor, unknownID.String())
		require.ErrorIs(t, err, response.ErrNotFound)

		rec := f.get("/api/v1/reports/shifts/"+unknownID.String()+"/detail", f.manager.token)
		require.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())

		_, err = f.reads.ShiftDetail(ctx, f.manager.actor, "not-a-uuid")
		require.ErrorIs(t, err, response.ErrInvalid)

		rec = f.get("/api/v1/reports/shifts/not-a-uuid/detail", f.manager.token)
		require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	})

	t.Run("cashier unknown UUID returns ErrForbidden and is audited (no existence leak)", func(t *testing.T) {
		before := f.auditDenialCount(t, f.cashierB.actor.StaffID)
		_, err := f.reads.ShiftDetail(ctx, f.cashierB.actor, unknownID.String())
		require.ErrorIs(t, err, reports.ErrForbidden)
		assert.Equal(t, before+1, f.auditDenialCount(t, f.cashierB.actor.StaffID))
		assertLastShiftDetailDenial(t, f, f.cashierB.actor.StaffID)

		rec := f.get("/api/v1/reports/shifts/"+unknownID.String()+"/detail", f.cashierB.token)
		require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
	})

	t.Run("unrelated cashier denied on CLOSED shift; participating cashier allowed", func(t *testing.T) {
		before := f.auditDenialCount(t, f.cashierB.actor.StaffID)
		_, err := f.reads.ShiftDetail(ctx, f.cashierB.actor, f.closedShiftID.String())
		require.ErrorIs(t, err, reports.ErrForbidden)
		assert.Equal(t, before+1, f.auditDenialCount(t, f.cashierB.actor.StaffID))
		assertLastShiftDetailDenial(t, f, f.cashierB.actor.StaffID)

		rec := f.get("/api/v1/reports/shifts/"+f.closedShiftID.String()+"/detail", f.cashierA.token)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

		rec = f.get("/api/v1/reports/shifts/"+f.closingShiftID.String()+"/detail", f.cashierA.token)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	})

	t.Run("barista with malformed UUID returns ErrForbidden (auth before parse) and is audited", func(t *testing.T) {
		before := f.auditDenialCount(t, f.barista.actor.StaffID)
		_, err := f.reads.ShiftDetail(ctx, f.barista.actor, "not-a-uuid")
		require.ErrorIs(t, err, reports.ErrForbidden)
		assert.Equal(t, before+1, f.auditDenialCount(t, f.barista.actor.StaffID))
		assertLastShiftDetailDenial(t, f, f.barista.actor.StaffID)

		rec := f.get("/api/v1/reports/shifts/not-a-uuid/detail", f.barista.token)
		require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
	})

	t.Run("OPEN shift honors blind_shift_count for cashiers and ignores it for managers", func(t *testing.T) {
		// Close the CLOSING shift so we can open a new OPEN shift.
		worldA := testworld.New(f.db, f.q, f.cashierA.actor, testworld.Approver{})
		var cashCountID uuid.UUID
		require.NoError(t, f.db.QueryRow(`
			SELECT sc.id FROM shift_cash_counts sc
			JOIN shift_reconciliations sr ON sr.id = sc.reconciliation_id
			WHERE sr.sales_shift_id = $1 ORDER BY sc.sequence DESC LIMIT 1`, f.closingShiftID).Scan(&cashCountID))
		qrObs := worldA.RecordQRObservation(t, f.closingShiftID, 0, 0)
		worldA.CloseShift(t, f.closingShiftID, cashCountID, qrObs.ID, nil)

		worldB := testworld.New(f.db, f.q, f.cashierB.actor, testworld.Approver{})
		openShift := worldB.OpenShift(t, 200_000)
		f.openShiftID = openShift.ID

		// blind_shift_count = true: Manager succeeds, Cashier denied + audited.
		setBlindShiftCount(t, f, true)
		mgrRec := f.get("/api/v1/reports/shifts/"+f.openShiftID.String()+"/detail", f.manager.token)
		require.Equal(t, http.StatusOK, mgrRec.Code, mgrRec.Body.String())

		before := f.auditDenialCount(t, f.cashierB.actor.StaffID)
		_, err := f.reads.ShiftDetail(ctx, f.cashierB.actor, f.openShiftID.String())
		require.ErrorIs(t, err, reports.ErrForbidden)
		assert.Equal(t, before+1, f.auditDenialCount(t, f.cashierB.actor.StaffID))
		assertLastShiftDetailDenial(t, f, f.cashierB.actor.StaffID)

		cshRec := f.get("/api/v1/reports/shifts/"+f.openShiftID.String()+"/detail", f.cashierB.token)
		require.Equal(t, http.StatusForbidden, cshRec.Code, cshRec.Body.String())

		// blind_shift_count = false: both Manager and Cashier (even non-opener cashierA) succeed.
		setBlindShiftCount(t, f, false)
		mgrRec = f.get("/api/v1/reports/shifts/"+f.openShiftID.String()+"/detail", f.manager.token)
		require.Equal(t, http.StatusOK, mgrRec.Code, mgrRec.Body.String())

		cshBRec := f.get("/api/v1/reports/shifts/"+f.openShiftID.String()+"/detail", f.cashierB.token)
		require.Equal(t, http.StatusOK, cshBRec.Code, cshBRec.Body.String())

		cshARec := f.get("/api/v1/reports/shifts/"+f.openShiftID.String()+"/detail", f.cashierA.token)
		require.Equal(t, http.StatusOK, cshARec.Code, cshARec.Body.String())

		// Missing store_features row MUST fail closed (treat as blind = true).
		mustExec(t, f.db, `DELETE FROM store_feature_changes WHERE key = $1`, features.KeyBlindShiftCount)
		mustExec(t, f.db, `DELETE FROM store_features WHERE key = $1`, features.KeyBlindShiftCount)
		t.Cleanup(func() {
			mustExec(t, f.db, `
				INSERT INTO store_features (key, enabled)
				VALUES ($1, TRUE)
				ON CONFLICT (key) DO NOTHING`, features.KeyBlindShiftCount)
		})
		before = f.auditDenialCount(t, f.cashierB.actor.StaffID)
		_, err = f.reads.ShiftDetail(ctx, f.cashierB.actor, f.openShiftID.String())
		require.ErrorIs(t, err, reports.ErrForbidden)
		assert.Equal(t, before+1, f.auditDenialCount(t, f.cashierB.actor.StaffID))
		assertLastShiftDetailDenial(t, f, f.cashierB.actor.StaffID)
	})
}

type shiftDetailWorld struct {
	*reportsFixture
	*testworld.World
	q           *sqlc.Queries
	shiftID     uuid.UUID
	tableA      uuid.UUID
	tableB      uuid.UUID
	catCoffee   uuid.UUID
	catCake     uuid.UUID
	latte       uuid.UUID
	cake        uuid.UUID
	campaignID  uuid.UUID
	takeawayPro uuid.UUID
}

func newShiftDetailWorld(t *testing.T) *shiftDetailWorld {
	t.Helper()
	db := reportsTestDB
	q := sqlc.New(db)
	truncateReports(t, db)
	mustExec(t, db, `
		INSERT INTO store_profile (id, store_name, address, hotline, transfer_prefix)
		VALUES (1, 'The MAY Coffee', '123 Lê Lợi', '0909000111', 'MAY')
		ON CONFLICT (id) DO NOTHING`)
	// truncateReports cascades into store_features via updated_by_staff_identity_id.
	mustExec(t, db, `
		INSERT INTO store_features (key, enabled)
		VALUES ($1, TRUE)
		ON CONFLICT (key) DO UPDATE SET enabled = TRUE, updated_by_staff_identity_id = NULL`,
		features.KeyBlindShiftCount)

	slices := reports.NewSlices(db, q)
	app := echo.New()
	slices.RegisterRoutes(app.Group("/api/v1"), auth.NewMiddleware(q).RequireAuth())

	manager := newStaffSeed(t, q, "Quản lý Minh", "MGR01", auth.RoleManager, auth.WorkspaceManager)
	pin, err := auth.HashPin(fixtures.PIN)
	require.NoError(t, err)
	mustExec(t, db, `UPDATE staff_identities SET pin_hash = $1 WHERE id = $2`, pin, manager.actor.StaffID)

	world := testworld.New(db, q, manager.actor, testworld.Approver{LoginCode: "MGR01", PIN: fixtures.PIN})
	shiftResp := world.OpenShift(t, 500_000)

	catCoffee := world.AddCategory(t, "Cà phê")
	catCake := world.AddCategory(t, "Bánh")
	latte := world.AddItem(t, catCoffee, "Latte", 50_000)
	cake := world.AddItem(t, catCake, "Croissant", 40_000)

	tableA := world.AddTable(t, "Bàn 1")
	tableB := world.AddTable(t, "Bàn 2")

	return &shiftDetailWorld{
		reportsFixture: &reportsFixture{
			db:      db,
			app:     app,
			manager: manager,
		},
		World:     world,
		q:         q,
		shiftID:   shiftResp.ID,
		tableA:    tableA,
		tableB:    tableB,
		catCoffee: catCoffee,
		catCake:   catCake,
		latte:     latte,
		cake:      cake,
	}
}

func (w *shiftDetailWorld) fetchDetail(t *testing.T) (reports.ShiftDetailResponse, string) {
	t.Helper()
	rec := w.get("/api/v1/reports/shifts/"+w.shiftID.String()+"/detail", w.manager.token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	env := decodeEnvelope(t, rec)
	require.True(t, env.Success)
	var out reports.ShiftDetailResponse
	require.NoError(t, json.Unmarshal(env.Data, &out))
	return out, string(env.Data)
}

func (w *shiftDetailWorld) fetchHandover(t *testing.T) reports.ShiftHandoverResponse {
	t.Helper()
	rec := w.get("/api/v1/reports/shifts/"+w.shiftID.String()+"/handover", w.manager.token)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	env := decodeEnvelope(t, rec)
	require.True(t, env.Success)
	var out reports.ShiftHandoverResponse
	require.NoError(t, json.Unmarshal(env.Data, &out))
	return out
}

func TestShiftDetailOpenShiftAccountingAndUnpaid(t *testing.T) {
	w := newShiftDetailWorld(t)

	// 1. Fresh empty OPEN shift checks.
	empty, emptyRaw := w.fetchDetail(t)
	assert.Nil(t, empty.SalesSummary.AverageOrderValueVND)
	require.NotNil(t, empty.Categories)
	assert.Empty(t, empty.Categories)
	require.NotNil(t, empty.Orders)
	assert.Empty(t, empty.Orders)
	require.NotNil(t, empty.Unpaid.Sessions)
	assert.Empty(t, empty.Unpaid.Sessions)
	require.NotNil(t, empty.Promotions.Promotions)
	assert.Empty(t, empty.Promotions.Promotions)
	require.NotNil(t, empty.CashMovements)
	assert.Empty(t, empty.CashMovements)
	assert.Contains(t, emptyRaw, `"categories":[]`)
	assert.Contains(t, emptyRaw, `"orders":[]`)
	assert.Contains(t, emptyRaw, `"sessions":[]`)
	assert.Contains(t, emptyRaw, `"promotions":[]`)
	assert.Contains(t, emptyRaw, `"manual_discounts":[]`)
	assert.Contains(t, emptyRaw, `"cash_movements":[]`)

	require.Len(t, empty.PaymentMethods, 2)
	assert.Equal(t, "CASH", empty.PaymentMethods[0].Method)
	assert.Equal(t, int64(0), empty.PaymentMethods[0].NetCollectedVND)
	assert.Equal(t, "MANUAL_QR", empty.PaymentMethods[1].Method)
	assert.Equal(t, int64(0), empty.PaymentMethods[1].NetCollectedVND)

	require.Len(t, empty.ServiceModes, 2)
	assert.Equal(t, "DINE_IN", empty.ServiceModes[0].ServiceMode)
	assert.Equal(t, int64(0), empty.ServiceModes[0].NetRevenueVND)
	assert.Equal(t, "TAKEAWAY", empty.ServiceModes[1].ServiceMode)
	assert.Equal(t, int64(0), empty.ServiceModes[1].NetRevenueVND)

	// 2. Seed rich operational scenario:
	// (a) Completed Dine-In cash sale: 1 Latte (50k) + 1 Croissant (40k) = 90k
	sessA, checkA := w.OpenDineIn(t, w.tableA,
		testworld.Line{Item: w.latte, Quantity: 1},
		testworld.Line{Item: w.cake, Quantity: 1},
	)
	w.PayCash(t, sessA, checkA, 90_000, 100_000)
	w.FulfillAll(t, sessA)
	w.CloseSession(t, sessA)

	// (b) Completed Takeaway VietQR sale with a promotion discount: 2 Latte (100k) - 20% = 80k
	w.campaignID = mustInsertUUID(t, w.db, `
		INSERT INTO promotion_campaigns (name, starts_on)
		VALUES ('Khuyến mãi ca sáng', '2020-01-01') RETURNING id`)
	w.takeawayPro = mustInsertUUID(t, w.db, `
		INSERT INTO promotions (campaign_id, name, scope, kind, value)
		VALUES ($1, 'Latte -20%', 'ITEM', 'PERCENT', 20) RETURNING id`, w.campaignID)
	mustExec(t, w.db, `INSERT INTO promotion_target_items (promotion_id, item_id) VALUES ($1, $2)`,
		w.takeawayPro, w.latte)

	sessB, checkB := w.OpenTakeaway(t, testworld.Line{Item: w.latte, Quantity: 2})
	checkBResp := w.Check(t, sessB, checkB)
	require.Equal(t, int64(80_000), checkBResp.ChargeVND)
	w.PayManualQR(t, sessB, checkB, 80_000, "QR-PROMO-01")
	w.Submit(t, sessB)
	w.FulfillAll(t, sessB)
	w.CloseSession(t, sessB)

	// (c) Completed sale with same-shift POST_SALE comp + cash refund:
	// 2 Croissant (80k) so the Latte-targeted promo doesn't apply here.
	sessC, checkC := w.OpenTakeaway(t, testworld.Line{Item: w.cake, Quantity: 2})
	payC := w.PayCash(t, sessC, checkC, 80_000, 80_000)
	w.Submit(t, sessC)
	wasteC := w.WasteUnit(t, sessC, w.cake)
	w.FulfillAll(t, sessC)
	saleC := w.CloseSession(t, sessC)
	compC := w.CompWaste(t, wasteC)
	w.RecordCashRefund(t, checkC, payC.ID, compC.Comp.ChargeAdjustmentID, 40_000)

	// (d) Pay-In (+100k) and Pay-Out (-30k) cash movements
	mustExec(t, w.db, `
		INSERT INTO cash_movements (
			sales_shift_id, method, amount_vnd, reason, note,
			initiated_by_staff_identity_id, initiated_staff_access_session_id,
			approved_by_staff_identity_id
		) VALUES
		($1, 'PAY_IN', 100000, 'ADD_CHANGE_FUND', 'Tiền lẻ đầu ca', $2, $3, $2),
		($1, 'PAY_OUT', 30000, 'SAFE_DROP', 'Nộp két', $2, $3, $2)`,
		w.shiftID, w.manager.actor.StaffID, w.manager.actor.SessionID)

	// (e) ACTIVE open table with unpaid items AND a live COMP on one wasted Croissant
	sessOpen, _ := w.OpenDineIn(t, w.tableB,
		testworld.Line{Item: w.cake, Quantity: 2},
	)
	w.CompUnit(t, sessOpen, w.cake)

	// 3. Assert live ShiftDetail accounting invariants.
	got, _ := w.fetchDetail(t)

	// Live drawer: 500k float + 100k pay-in - 30k pay-out + (90k + 80k) cash - 0 void - 40k cash refund = 700k.
	assert.Equal(t, int64(500_000), got.Drawer.OpeningFloatVND)
	assert.Equal(t, int64(100_000), got.Drawer.PayInVND)
	assert.Equal(t, int64(30_000), got.Drawer.PayOutVND)
	assert.Equal(t, int64(170_000), got.Drawer.CashPaymentVND)
	assert.Equal(t, int64(40_000), got.Drawer.CashRefundVND)
	assert.Equal(t, int64(700_000), got.Drawer.ExpectedCashVND)
	assert.Nil(t, got.Drawer.ObservedCashVND)
	assert.Nil(t, got.Drawer.CashDifferenceVND)

	// Active table's live comp (40k) MUST be excluded from SalesSummary.CompVND.
	assert.Equal(t, int64(40_000), got.SalesSummary.CompVND)
	// Gross: (50k+40k) + 100k + 80k = 270k; Discount: 20k; Comp: 40k; Net: 210k.
	assert.Equal(t, int64(270_000), got.SalesSummary.GrossSalesVND)
	assert.Equal(t, int64(20_000), got.SalesSummary.DiscountVND)
	assert.Equal(t, int64(210_000), got.SalesSummary.NetRevenueVND)
	assert.Equal(t, int64(3), got.SalesSummary.CompletedSalesCount)
	require.NotNil(t, got.SalesSummary.AverageOrderValueVND)
	assert.Equal(t, int64(70_000), *got.SalesSummary.AverageOrderValueVND)

	// Category & item sums match NetRevenueVND.
	var catSum int64
	for _, cat := range got.Categories {
		catSum += cat.NetRevenueVND
		var itemSum int64
		for _, item := range cat.Items {
			itemSum += item.NetRevenueVND
		}
		assert.Equal(t, cat.NetRevenueVND, itemSum, "category %s item sum", cat.CategoryName)
	}
	assert.Equal(t, got.SalesSummary.NetRevenueVND, catSum)

	// Service modes sum matches NetRevenueVND.
	var modeSum int64
	for _, sm := range got.ServiceModes {
		modeSum += sm.NetRevenueVND
	}
	assert.Equal(t, got.SalesSummary.NetRevenueVND, modeSum)

	// Orders invariant: SUM(NetTotalVND - PostSaleCompVND) == SalesSummary.NetRevenueVND.
	require.Len(t, got.Orders, 3)
	var ordersNet int64
	var sawPostSaleComp bool
	for _, o := range got.Orders {
		ordersNet += o.NetTotalVND - o.PostSaleCompVND
		if o.CompletedSaleID == saleC.ID {
			sawPostSaleComp = true
			assert.Equal(t, int64(80_000), o.NetTotalVND, "billed total before post-sale comp")
			assert.Equal(t, int64(40_000), o.PostSaleCompVND)
		}
	}
	assert.True(t, sawPostSaleComp)
	assert.Equal(t, got.SalesSummary.NetRevenueVND, ordersNet)

	// Promotions: 1 promo bill (Latte -20%, 20k discount), 2 unpromoted sales.
	require.Len(t, got.Promotions.Promotions, 1)
	assert.Equal(t, w.takeawayPro, got.Promotions.Promotions[0].PromotionID)
	assert.Equal(t, int64(1), got.Promotions.Promotions[0].BillCount)
	assert.Equal(t, int64(20_000), got.Promotions.Promotions[0].DiscountVND)
	assert.Equal(t, int64(2), got.Promotions.NoPromotionSalesCount)

	// Unpaid: 1 active table, 1 billable Croissant remaining (1 was comped), 40k unpaid.
	assert.Equal(t, int64(1), got.Unpaid.SessionsCount)
	assert.Greater(t, got.Unpaid.ItemsCount, int64(0))
	assert.Greater(t, got.Unpaid.UnpaidTotalVND, int64(0))
	require.Len(t, got.Unpaid.Sessions, 1)
	assert.Equal(t, sessOpen, got.Unpaid.Sessions[0].ServiceSessionID)
}

func TestShiftDetailAndHandoverClosedShiftParity(t *testing.T) {
	w := newShiftDetailWorld(t)

	// Seed a promotion and 2 sales so breakdowns are non-trivial.
	w.campaignID = mustInsertUUID(t, w.db, `
		INSERT INTO promotion_campaigns (name, starts_on)
		VALUES ('Campaign Parity', '2020-01-01') RETURNING id`)
	w.takeawayPro = mustInsertUUID(t, w.db, `
		INSERT INTO promotions (campaign_id, name, scope, kind, value)
		VALUES ($1, 'Latte -10%', 'ITEM', 'PERCENT', 10) RETURNING id`, w.campaignID)
	mustExec(t, w.db, `INSERT INTO promotion_target_items (promotion_id, item_id) VALUES ($1, $2)`,
		w.takeawayPro, w.latte)

	sessA, checkA := w.OpenDineIn(t, w.tableA, testworld.Line{Item: w.latte, Quantity: 2})
	checkAResp := w.Check(t, sessA, checkA)
	w.PayCash(t, sessA, checkA, checkAResp.ChargeVND, checkAResp.ChargeVND)
	w.FulfillAll(t, sessA)
	w.CloseSession(t, sessA)

	sessB, checkB := w.OpenTakeaway(t, testworld.Line{Item: w.cake, Quantity: 1})
	w.PayManualQR(t, sessB, checkB, 40_000, "QR-PARITY-01")
	w.Submit(t, sessB)
	w.FulfillAll(t, sessB)
	w.CloseSession(t, sessB)

	// Reconcile and close shift with exact observed amounts.
	closing := w.StartReconciliation(t, w.shiftID, 500_000+checkAResp.ChargeVND)
	qrObs := w.RecordQRObservation(t, w.shiftID, 40_000, 0)
	w.CloseShift(t, w.shiftID, closing.Reconciliation.CashCounts[0].ID, qrObs.ID, nil)

	detail, detailRaw := w.fetchDetail(t)
	handover := w.fetchHandover(t)

	// Unpaid is strictly empty on CLOSED shifts.
	assert.Equal(t, int64(0), detail.Unpaid.SessionsCount)
	assert.Equal(t, int64(0), detail.Unpaid.ItemsCount)
	assert.Equal(t, int64(0), detail.Unpaid.UnpaidTotalVND)
	require.NotNil(t, detail.Unpaid.Sessions)
	assert.Empty(t, detail.Unpaid.Sessions)
	assert.Contains(t, detailRaw, `"sessions":[]`)

	// Drawer matches frozen shift_closures.
	assert.Equal(t, handover.Reconciliation, detail.Drawer)
	require.NotNil(t, detail.Drawer.ObservedCashVND)
	assert.Equal(t, 500_000+checkAResp.ChargeVND, *detail.Drawer.ObservedCashVND)

	// Exact parity between ShiftDetail and ShiftHandover.
	assert.Equal(t, handover.PaymentMethods, detail.PaymentMethods)
	assert.Equal(t, handover.ServiceModes, detail.ServiceModes)
	assert.Equal(t, handover.Categories, detail.Categories)
	assert.Equal(t, handover.Promotions, detail.Promotions)
	require.NotNil(t, detail.SalesSummary.AverageOrderValueVND)
	assert.Equal(t, handover.SalesSummary.AverageOrderValueVND, detail.SalesSummary.AverageOrderValueVND)
	assert.Equal(t, handover.SalesSummary, detail.SalesSummary.HandoverSalesSummary)
}

func TestShiftDetailManualDiscountsAndNoPromotionSummary(t *testing.T) {
	w := newShiftDetailWorld(t)
	staffA := newStaffSeed(t, w.q, "Thu ngân Lan", "CSHA1", auth.RoleCashier, "")
	staffB := newStaffSeed(t, w.q, "Thu ngân Hùng", "CSHB2", auth.RoleCashier, "")
	collector := testworld.New(w.db, w.q, staffB.actor, testworld.Approver{LoginCode: "MGR01", PIN: fixtures.PIN})

	// 10% automatic promo on Latte only, so Croissant sales have no automatic promo.
	campaignID := mustInsertUUID(t, w.db, `
		INSERT INTO promotion_campaigns (name, starts_on)
		VALUES ('Khuyến mãi Latte', '2020-01-01') RETURNING id`)
	lattePromo := mustInsertUUID(t, w.db, `
		INSERT INTO promotions (campaign_id, name, scope, kind, value)
		VALUES ($1, 'Latte -10%', 'ITEM', 'PERCENT', 10) RETURNING id`, campaignID)
	mustExec(t, w.db, `INSERT INTO promotion_target_items (promotion_id, item_id) VALUES ($1, $2)`,
		lattePromo, w.latte)

	// Sale 1: 1 Latte (50k), auto promo = 5k, manual bill discount 10k entered by Staff A, collected by Staff B.
	sess1, check1 := w.OpenDineIn(t, w.tableA, testworld.Line{Item: w.latte, Quantity: 1})
	_, _, err := sales.NewSetCheckDiscountHandler(w.Sales).Handle(
		context.Background(), staffA.actor, sales.SetCheckDiscountCommand{
			RequestID: uuid.New(),
			CheckID:   check1,
			Kind:      "FIXED",
			Value:     10_000,
			Reason:    "Khách thân thiết",
		})
	require.NoError(t, err)
	check1After := collector.Check(t, sess1, check1)
	collector.PayCash(t, sess1, check1, check1After.BalanceVND, check1After.BalanceVND)
	w.FulfillAll(t, sess1)
	w.CloseSession(t, sess1)

	// Sale 2: 1 Croissant (40k), ONLY manual bill discount 5k entered by Staff A, collected by Staff B.
	// Must remain in no_promotion_sales_count and no_promotion_net_revenue_vnd.
	sess2, check2 := w.OpenDineIn(t, w.tableA, testworld.Line{Item: w.cake, Quantity: 1})
	_, _, err = sales.NewSetCheckDiscountHandler(w.Sales).Handle(
		context.Background(), staffA.actor, sales.SetCheckDiscountCommand{
			RequestID: uuid.New(),
			CheckID:   check2,
			Kind:      "FIXED",
			Value:     5_000,
			Reason:    "Bánh cuối ngày",
		})
	require.NoError(t, err)
	check2After := collector.Check(t, sess2, check2)
	collector.PayCash(t, sess2, check2, check2After.BalanceVND, check2After.BalanceVND)
	w.FulfillAll(t, sess2)
	w.CloseSession(t, sess2)

	// Sale 3: 2 Croissant (80k), manual bill discount 20% (16k = 8k each) entered by Staff A.
	// Partial pay locks discounts; cancelling 1 Croissant releases 8k, leaving 8k net.
	// Also has no automatic promotion, so net = 40k - 8k = 32k stays in no-promotion summary.
	sess3, check3 := w.OpenDineIn(t, w.tableA, testworld.Line{Item: w.cake, Quantity: 2})
	_, _, err = sales.NewSetCheckDiscountHandler(w.Sales).Handle(
		context.Background(), staffA.actor, sales.SetCheckDiscountCommand{
			RequestID: uuid.New(),
			CheckID:   check3,
			Kind:      "PERCENT",
			Value:     20,
			Reason:    "Combo bánh",
		})
	require.NoError(t, err)
	collector.PayCash(t, sess3, check3, 10_000, 10_000)
	w.CancelUnit(t, sess3, w.cake)
	check3After := collector.Check(t, sess3, check3)
	collector.PayCash(t, sess3, check3, check3After.BalanceVND, check3After.BalanceVND)
	w.FulfillAll(t, sess3)
	w.CloseSession(t, sess3)

	// Sale 4: 1 Croissant (40k), no promotion and no manual discount.
	sess4, check4 := w.OpenDineIn(t, w.tableA, testworld.Line{Item: w.cake, Quantity: 1})
	check4After := collector.Check(t, sess4, check4)
	collector.PayCash(t, sess4, check4, check4After.BalanceVND, check4After.BalanceVND)
	w.FulfillAll(t, sess4)
	w.CloseSession(t, sess4)

	detail, raw := w.fetchDetail(t)

	assert.NotContains(t, raw, `"discount_count"`)

	// Automatic promotions only.
	require.Len(t, detail.Promotions.Promotions, 1)
	assert.Equal(t, lattePromo, detail.Promotions.Promotions[0].PromotionID)
	assert.Equal(t, int64(1), detail.Promotions.Promotions[0].BillCount)
	assert.Equal(t, int64(5_000), detail.Promotions.Promotions[0].DiscountVND)

	// Sales 2, 3, and 4 have no automatic promotion (manual-only sales MUST stay here).
	assert.Equal(t, int64(3), detail.Promotions.NoPromotionSalesCount)
	assert.Equal(t, int64(35_000+32_000+40_000), detail.Promotions.NoPromotionNetRevenueVND)

	// Manual discounts grouped by Staff A (enterer), NOT Staff B (collector).
	// Total = 10k + 5k + 8k (net of cancelled cake) = 23k across 3 bills.
	require.Len(t, detail.ManualDiscounts, 1)
	assert.Equal(t, staffA.actor.StaffID, detail.ManualDiscounts[0].StaffIdentityID)
	assert.Equal(t, "Thu ngân Lan", detail.ManualDiscounts[0].DisplayName)
	assert.Equal(t, int64(3), detail.ManualDiscounts[0].BillCount)
	assert.Equal(t, int64(23_000), detail.ManualDiscounts[0].DiscountVND)

	// Shift summary includes both automatic promo (5k) and manual discounts (23k).
	assert.Equal(t, int64(50_000+40_000+40_000+40_000), detail.SalesSummary.GrossSalesVND)
	assert.Equal(t, int64(5_000+23_000), detail.SalesSummary.DiscountVND)
	assert.Equal(t, detail.SalesSummary.GrossSalesVND-detail.SalesSummary.DiscountVND-detail.SalesSummary.CompVND, detail.SalesSummary.NetRevenueVND)
}
