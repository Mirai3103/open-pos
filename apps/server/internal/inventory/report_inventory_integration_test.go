//go:build integration

package inventory_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/inventory"
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func zipSheetNames(t *testing.T, data []byte) []string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	require.NoError(t, err)

	var wbBytes []byte
	for _, f := range zr.File {
		rc, openErr := f.Open()
		require.NoError(t, openErr)
		b, readErr := io.ReadAll(rc)
		require.NoError(t, rc.Close())
		require.NoError(t, readErr)
		require.NoError(t, xml.Unmarshal(b, new(any)), "invalid XML in %s", f.Name)
		if f.Name == "xl/workbook.xml" {
			wbBytes = b
		}
	}
	require.NotEmpty(t, wbBytes, "workbook must contain xl/workbook.xml")

	var wb struct {
		Sheets []struct {
			Name string `xml:"name,attr"`
		} `xml:"sheets>sheet"`
	}
	require.NoError(t, xml.Unmarshal(wbBytes, &wb))
	names := make([]string, 0, len(wb.Sheets))
	for _, s := range wb.Sheets {
		names = append(names, s.Name)
	}
	return names
}

func TestInventoryReports_FullLifecycle(t *testing.T) {
	ctx := context.Background()
	env := newInvEnv(t)
	reads := newReads()

	// Record a prior-period receipt for Powder (1000 g @ 200 VND/g) strictly before `from`
	// so opening_qty and prev_unit_cost_vnd are populated.
	from := time.Now().UTC().Truncate(time.Microsecond)
	priorAt := from.Add(-48 * time.Hour)
	_, _, err := env.Commands.RecordReceipt(ctx, env.Manager, inventory.RecordReceiptCommand{
		RequestID:  uuid.New(),
		OccurredAt: &priorAt,
		Lines:      []inventory.ReceiptLineInput{receiptLine(env.Ing.Powder.ID, 1, code("kg"), 200000)},
	})
	require.NoError(t, err)

	// Enable inventory feature for the period and ensure cleanup on exit.
	env.SetFeature(t, true)
	defer env.SetFeature(t, false)

	// In-period receipt for Powder: 2000 g for 500,000 VND (250 VND/g, +25.0% vs 200 VND/g).
	inPeriodReceipt := recordReceipt(t, env.Commands, env.Manager,
		receiptLine(env.Ing.Powder.ID, 2, code("kg"), 500000))

	// Second in-period receipt for Powder, then voided: excluded from totals/cost, counted as voided.
	voidedReceipt := recordReceipt(t, env.Commands, env.Manager,
		receiptLine(env.Ing.Powder.ID, 500, code("g"), 150000))
	_, _, err = env.Commands.VoidReceipt(ctx, env.Manager, inventory.VoidCommand{
		RequestID: uuid.New(),
		ID:        voidedReceipt.ID,
		Reason:    "Nhập nhầm số lượng",
	})
	require.NoError(t, err)

	// Batch production of Base: 1 batch = 1000 ml Base, consumes 250 g Powder.
	_, _, err = env.Commands.RecordProduction(ctx, env.Manager, inventory.RecordProductionCommand{
		RequestID:    uuid.New(),
		IngredientID: env.Ing.Base.ID,
		Batches:      1,
	})
	require.NoError(t, err)

	// Second batch production, then voided: excluded from production_in_qty and production_out_qty.
	_, voidedProd, err := env.Commands.RecordProduction(ctx, env.Manager, inventory.RecordProductionCommand{
		RequestID:    uuid.New(),
		IngredientID: env.Ing.Base.ID,
		Batches:      2,
	})
	require.NoError(t, err)
	_, _, err = env.Commands.VoidProduction(ctx, env.Manager, inventory.VoidCommand{
		RequestID: uuid.New(),
		ID:        voidedProd.ID,
		Reason:    "Bấm nhầm số mẻ",
	})
	require.NoError(t, err)

	// Sales, brew waste + remake, and cancellation:
	// Coffee recipe: 40 ml Base (2,500 VND) + 30 g Condensed (1,973.69 VND) = 4,473.69 VND.
	// Active units: sold[0] + sold[1] (WASTED) + remake = 3 units; sold[2] (CANCELLED) excluded.
	sold := env.Submit(t, env.Menu.CoffeeID, nil, nil, 3)
	env.WasteAndRemake(t, sold[1].ID)
	env.Cancel(t, sold[2].ID)

	// Stock adjustments:
	// - OPENING (SET 500 g on Sugar): excluded from Shrinkage, increments baseline_reset_count.
	// - DAMAGED (DELTA -50 g on Powder)
	// - EXPIRED (DELTA -20 g on Condensed)
	// - CORRECTION (DELTA +10 g on Powder with note)
	adjust(t, env.Commands, env.Manager, env.Ing.Sugar.ID, inventory.ModeSet, 500, "g", inventory.ReasonOpening)
	adjust(t, env.Commands, env.Manager, env.Ing.Powder.ID, inventory.ModeDelta, -50, "g", inventory.ReasonDamaged)
	adjust(t, env.Commands, env.Manager, env.Ing.Condensed.ID, inventory.ModeDelta, -20, "g", inventory.ReasonExpired)
	corrNote := "Kiểm kê thừa 10g"
	_, corrRes, err := env.Commands.RecordAdjustment(ctx, env.Manager, inventory.RecordAdjustmentCommand{
		RequestID:    uuid.New(),
		IngredientID: env.Ing.Powder.ID,
		Mode:         inventory.ModeDelta,
		Quantity:     10,
		Unit:         code("g"),
		Reason:       inventory.ReasonCorrection,
		Note:         &corrNote,
	})
	require.NoError(t, err)

	// Toggle inventory feature OFF and back ON inside [from, to) so disabled_intervals is non-empty.
	env.SetFeature(t, false)
	env.SetFeature(t, true)

	to := time.Now().UTC().Truncate(time.Microsecond).Add(time.Second)
	tzOffset := 420
	period := inventory.ReportPeriodQuery{From: from, To: to, TZOffsetMinutes: tzOffset}

	// 1. Stock Movement
	sm, err := reads.StockMovement(ctx, env.Manager, period)
	require.NoError(t, err)
	assert.NotEmpty(t, sm.DisabledIntervals, "feature was toggled off inside [from, to)")

	smByID := make(map[uuid.UUID]inventory.StockMovementRow, len(sm.Rows))
	for _, r := range sm.Rows {
		smByID[r.IngredientID] = r
	}

	powderSM, ok := smByID[env.Ing.Powder.ID]
	require.True(t, ok, "Powder row must exist")
	require.NotNil(t, powderSM.OpeningQty)
	assert.Equal(t, 1000.0, *powderSM.OpeningQty)
	assert.Equal(t, 2000.0, powderSM.ReceiptInQty)
	assert.Equal(t, int64(500000), powderSM.ReceiptInValueVND)
	assert.Equal(t, 0.0, powderSM.ProductionInQty)
	assert.Equal(t, 250.0, powderSM.ProductionOutQty)
	assert.Equal(t, 0.0, powderSM.SaleOutQty)
	assert.Equal(t, 0.0, powderSM.SaleOutValueVND)
	assert.Equal(t, -40.0, powderSM.AdjustmentNetQty)
	assert.Equal(t, int64(0), powderSM.BaselineResetCount)
	require.NotNil(t, powderSM.ClosingQty)
	assert.Equal(t, 2710.0, *powderSM.ClosingQty)
	assert.False(t, powderSM.ClosingNegative)
	require.NotNil(t, powderSM.UnitCostVND)
	assert.Equal(t, 250.0, *powderSM.UnitCostVND)
	require.NotNil(t, powderSM.OpeningValueVND)
	assert.Equal(t, 250000.0, *powderSM.OpeningValueVND)
	require.NotNil(t, powderSM.ClosingValueVND)
	assert.Equal(t, 677500.0, *powderSM.ClosingValueVND)
	assert.True(t, powderSM.HasActivity)

	baseSM, ok := smByID[env.Ing.Base.ID]
	require.True(t, ok, "Base row must exist")
	assert.Nil(t, baseSM.OpeningQty)
	assert.Equal(t, 1000.0, baseSM.ProductionInQty)
	assert.Equal(t, 0.0, baseSM.ProductionOutQty)
	assert.Equal(t, 120.0, baseSM.SaleOutQty)
	assert.Equal(t, 7500.0, baseSM.SaleOutValueVND)
	assert.Equal(t, 0.0, baseSM.AdjustmentNetQty)
	require.NotNil(t, baseSM.ClosingQty)
	assert.Equal(t, 880.0, *baseSM.ClosingQty)
	assert.False(t, baseSM.ClosingNegative)
	require.NotNil(t, baseSM.UnitCostVND)
	assert.Equal(t, 62.5, *baseSM.UnitCostVND)
	assert.Nil(t, baseSM.OpeningValueVND)
	require.NotNil(t, baseSM.ClosingValueVND)
	assert.Equal(t, 55000.0, *baseSM.ClosingValueVND)
	assert.True(t, baseSM.HasActivity)

	condSM, ok := smByID[env.Ing.Condensed.ID]
	require.True(t, ok, "Condensed row must exist")
	assert.Nil(t, condSM.OpeningQty)
	assert.Equal(t, 0.0, condSM.ReceiptInQty)
	assert.Equal(t, 90.0, condSM.SaleOutQty)
	assert.Equal(t, 5921.07, condSM.SaleOutValueVND)
	assert.Equal(t, -20.0, condSM.AdjustmentNetQty)
	require.NotNil(t, condSM.ClosingQty)
	assert.Equal(t, -20.0, *condSM.ClosingQty, "sales before first manual entry do not start a baseline")
	assert.True(t, condSM.ClosingNegative)
	require.NotNil(t, condSM.UnitCostVND)
	assert.Equal(t, 65.7895, *condSM.UnitCostVND)
	assert.Nil(t, condSM.OpeningValueVND)
	assert.Nil(t, condSM.ClosingValueVND, "negative closing stock is excluded from valuation")
	assert.True(t, condSM.HasActivity)

	sugarSM, ok := smByID[env.Ing.Sugar.ID]
	require.True(t, ok, "Sugar row must exist")
	assert.Nil(t, sugarSM.OpeningQty)
	assert.Equal(t, 500.0, sugarSM.AdjustmentNetQty)
	assert.Equal(t, int64(1), sugarSM.BaselineResetCount)
	require.NotNil(t, sugarSM.ClosingQty)
	assert.Equal(t, 500.0, *sugarSM.ClosingQty)
	assert.Nil(t, sugarSM.UnitCostVND)
	assert.Nil(t, sugarSM.OpeningValueVND)
	assert.Nil(t, sugarSM.ClosingValueVND)
	assert.True(t, sugarSM.HasActivity)

	// Verify Totals reconcile with the returned rows.
	var wantOpenVal, wantSaleVal, wantCloseVal float64
	var wantReceiptVal int64
	var wantTracked, wantNeg, wantUncosted int64
	for _, r := range sm.Rows {
		if r.OpeningValueVND != nil {
			wantOpenVal += *r.OpeningValueVND
		}
		wantReceiptVal += r.ReceiptInValueVND
		wantSaleVal += r.SaleOutValueVND
		if r.ClosingValueVND != nil {
			wantCloseVal += *r.ClosingValueVND
		}
		if r.OpeningQty != nil || r.ClosingQty != nil {
			wantTracked++
		}
		if r.ClosingNegative {
			wantNeg++
		}
		if r.UnitCostVND == nil &&
			((r.OpeningQty != nil && *r.OpeningQty > 0) ||
				(r.ClosingQty != nil && *r.ClosingQty > 0) ||
				r.HasActivity) {
			wantUncosted++
		}
	}
	assert.Equal(t, inventory.Round2(wantOpenVal), sm.Totals.OpeningValueVND)
	assert.Equal(t, wantReceiptVal, sm.Totals.ReceiptInValueVND)
	assert.Equal(t, inventory.Round2(wantSaleVal), sm.Totals.SaleOutValueVND)
	assert.Equal(t, inventory.Round2(wantCloseVal), sm.Totals.ClosingValueVND)
	assert.Equal(t, wantTracked, sm.Totals.TrackedIngredientCount)
	assert.Equal(t, wantNeg, sm.Totals.NegativeStockCount)
	assert.Equal(t, wantUncosted, sm.Totals.UncostedIngredientCount)
	assert.Equal(t, int64(0), sm.Totals.UncostedSaleLines)

	// 2. Purchasing
	pu, err := reads.Purchasing(ctx, env.Manager, period)
	require.NoError(t, err)
	assert.NotEmpty(t, pu.DisabledIntervals)
	assert.Equal(t, int64(500000), pu.Summary.TotalSpendVND)
	assert.Equal(t, int64(1), pu.Summary.ReceiptCount)
	assert.Equal(t, int64(1), pu.Summary.LineCount)
	assert.Equal(t, int64(1), pu.Summary.UniqueIngredients)
	assert.Equal(t, int64(500000), pu.Summary.AvgReceiptVND)
	assert.Equal(t, int64(1), pu.Summary.VoidedReceiptCount)
	assert.Equal(t, int64(150000), pu.Summary.VoidedAmountVND)

	loc := time.FixedZone("client", tzOffset*60)
	require.Len(t, pu.Daily, 1)
	assert.Equal(t, inPeriodReceipt.OccurredAt.In(loc).Format("2006-01-02"), pu.Daily[0].Date)
	assert.Equal(t, int64(1), pu.Daily[0].ReceiptCount)
	assert.Equal(t, int64(500000), pu.Daily[0].SpendVND)

	require.Len(t, pu.Ingredients, 1)
	powderPU := pu.Ingredients[0]
	assert.Equal(t, env.Ing.Powder.ID, powderPU.IngredientID)
	assert.Equal(t, 2000.0, powderPU.TotalStockQty)
	assert.Equal(t, int64(500000), powderPU.TotalSpendVND)
	require.NotNil(t, powderPU.SpendSharePct)
	assert.Equal(t, 100.0, *powderPU.SpendSharePct)
	assert.Equal(t, 250.0, powderPU.AvgUnitCostVND)
	assert.Equal(t, 250.0, powderPU.MinUnitCostVND)
	assert.Equal(t, 250.0, powderPU.MaxUnitCostVND)
	assert.Equal(t, 250.0, powderPU.LatestUnitCostVND)
	require.NotNil(t, powderPU.PrevUnitCostVND)
	assert.Equal(t, 200.0, *powderPU.PrevUnitCostVND)
	require.NotNil(t, powderPU.PriceChangePct)
	assert.Equal(t, 25.0, *powderPU.PriceChangePct)

	// 3. Shrinkage
	sh, err := reads.Shrinkage(ctx, env.Manager, period)
	require.NoError(t, err)
	assert.NotEmpty(t, sh.DisabledIntervals)
	assert.Equal(t, int64(1), sh.Summary.WastedUnitCount)
	assert.Equal(t, 4473.69, sh.Summary.BrewWasteCostVND)
	assert.Equal(t, 12500.0, sh.Summary.DamagedLossValueVND)
	assert.Equal(t, 1315.79, sh.Summary.ExpiredLossValueVND)
	assert.Equal(t, 0.0, sh.Summary.OtherLossValueVND)
	assert.Equal(t, 2500.0, sh.Summary.AdjustmentGainValueVND)
	assert.Equal(t, 18289.48, sh.Summary.TotalLossValueVND)
	assert.Equal(t, int64(3), sh.Summary.AdjustmentEntryCount)
	assert.Equal(t, int64(0), sh.Summary.UncostedEntriesCount)
	assert.False(t, sh.AdjustmentsTruncated)

	require.Len(t, sh.ByReason, 5)
	assert.Equal(t, []inventory.ShrinkageReasonRow{
		{Reason: "WASTED", EntryCount: 1, NegativeCount: 1, LossValueVND: 4473.69, NetValueVND: -4473.69},
		{Reason: inventory.ReasonDamaged, EntryCount: 1, NegativeCount: 1, LossValueVND: 12500, NetValueVND: -12500},
		{Reason: inventory.ReasonExpired, EntryCount: 1, NegativeCount: 1, LossValueVND: 1315.79, NetValueVND: -1315.79},
		{Reason: inventory.ReasonCorrection, EntryCount: 1, PositiveCount: 1, GainValueVND: 2500, NetValueVND: 2500},
		{Reason: inventory.ReasonOther},
	}, sh.ByReason)

	shByIng := make(map[uuid.UUID]inventory.ShrinkageIngredientRow, len(sh.ByIngredient))
	for _, r := range sh.ByIngredient {
		shByIng[r.IngredientID] = r
	}
	require.Len(t, sh.ByIngredient, 3)
	_, hasSugar := shByIng[env.Ing.Sugar.ID]
	assert.False(t, hasSugar, "OPENING adjustment on Sugar must be excluded from Shrinkage")

	assert.Equal(t, 50.0, shByIng[env.Ing.Powder.ID].DamagedQty)
	assert.Equal(t, 10.0, shByIng[env.Ing.Powder.ID].GainQty)
	assert.Equal(t, 12500.0, shByIng[env.Ing.Powder.ID].TotalLossValueVND)
	assert.Equal(t, 30.0, shByIng[env.Ing.Condensed.ID].BrewWasteQty)
	assert.Equal(t, 1973.69, shByIng[env.Ing.Condensed.ID].BrewWasteCostVND)
	assert.Equal(t, 20.0, shByIng[env.Ing.Condensed.ID].ExpiredQty)
	assert.Equal(t, 1315.79, shByIng[env.Ing.Condensed.ID].AdjustmentLossValueVND)
	assert.Equal(t, 3289.48, shByIng[env.Ing.Condensed.ID].TotalLossValueVND)
	assert.Equal(t, 40.0, shByIng[env.Ing.Base.ID].BrewWasteQty)
	assert.Equal(t, 2500.0, shByIng[env.Ing.Base.ID].BrewWasteCostVND)
	assert.Equal(t, 2500.0, shByIng[env.Ing.Base.ID].TotalLossValueVND)

	require.Len(t, sh.Adjustments, 3)
	var sawCorr, sawDamaged, sawExpired bool
	for _, a := range sh.Adjustments {
		assert.NotEqual(t, env.Ing.Sugar.ID, a.IngredientID, "OPENING adjustment must not appear in Shrinkage log")
		assert.NotEqual(t, inventory.ReasonOpening, a.Reason)
		switch a.Reason {
		case inventory.ReasonCorrection:
			sawCorr = true
			assert.Equal(t, corrRes.ID, a.ID)
			require.NotNil(t, a.Note)
			assert.Equal(t, corrNote, *a.Note)
			assert.Equal(t, 10.0, a.StockDelta)
			require.NotNil(t, a.EstimatedValueVND)
			assert.Equal(t, 2500.0, *a.EstimatedValueVND)
		case inventory.ReasonDamaged:
			sawDamaged = true
			assert.Equal(t, -50.0, a.StockDelta)
			require.NotNil(t, a.EstimatedValueVND)
			assert.Equal(t, -12500.0, *a.EstimatedValueVND)
		case inventory.ReasonExpired:
			sawExpired = true
			assert.Equal(t, -20.0, a.StockDelta)
			require.NotNil(t, a.EstimatedValueVND)
			assert.Equal(t, -1315.79, *a.EstimatedValueVND)
		}
	}
	assert.True(t, sawCorr && sawDamaged && sawExpired)

	// 4. ExportXLSX (all + each individual section)
	startStr := from.In(loc).Format("2006-01-02")
	endStr := to.Add(-time.Nanosecond).In(loc).Format("2006-01-02")
	dateSpan := fmt.Sprintf("%s_%s", startStr, endStr)

	allName, allData, err := reads.ExportXLSX(ctx, env.Manager, period, inventory.ExportSectionAll)
	require.NoError(t, err)
	assert.Equal(t, fmt.Sprintf("bao-cao-kho-%s.xlsx", dateSpan), allName)
	assert.Equal(t, []string{
		"Nhap_Xuat_Ton",
		"Lai_Gop_Mon",
		"Lai_Gop_Ngay",
		"Chi_Phi_Nhap",
		"Hao_Hut_Kiem_Ke",
	}, zipSheetNames(t, allData))

	sections := []struct {
		section inventory.ExportSection
		sheets  []string
	}{
		{section: inventory.ExportSectionStockMovement, sheets: []string{"Nhap_Xuat_Ton"}},
		{section: inventory.ExportSectionGrossProfit, sheets: []string{"Lai_Gop_Mon", "Lai_Gop_Ngay"}},
		{section: inventory.ExportSectionPurchasing, sheets: []string{"Chi_Phi_Nhap"}},
		{section: inventory.ExportSectionShrinkage, sheets: []string{"Hao_Hut_Kiem_Ke"}},
	}
	for _, tc := range sections {
		name, data, exportErr := reads.ExportXLSX(ctx, env.Manager, period, tc.section)
		require.NoError(t, exportErr)
		assert.Equal(t, fmt.Sprintf("bao-cao-kho-%s-%s.xlsx", tc.section, dateSpan), name)
		assert.Equal(t, tc.sheets, zipSheetNames(t, data))
	}
}

func TestInventoryReports_HTTPAuthzAndValidation(t *testing.T) {
	e := newServer(t)
	manager := signIn(t, e, auth.RoleManager)
	cashier := signIn(t, e, auth.RoleCashier)
	barista := signIn(t, e, auth.RoleBarista)

	now := time.Now().UTC().Truncate(time.Second)
	fromQ := url.QueryEscape(now.Add(-time.Hour).Format(time.RFC3339))
	toQ := url.QueryEscape(now.Add(time.Hour).Format(time.RFC3339))
	qs := fmt.Sprintf("from=%s&to=%s&tz_offset_minutes=420", fromQ, toQ)

	endpoints := []string{
		"/api/v1/inventory/reports/gross-profit?" + qs,
		"/api/v1/inventory/reports/stock-movement?" + qs,
		"/api/v1/inventory/reports/purchasing?" + qs,
		"/api/v1/inventory/reports/shrinkage?" + qs,
		"/api/v1/inventory/reports/export.xlsx?" + qs + "&section=all",
	}

	// Feature disabled: MANAGER gets 403 FEATURE_DISABLED on all 5 endpoints.
	setFeature(t, e, manager, false)
	for _, path := range endpoints {
		rec := do(t, e, http.MethodGet, path, manager, nil)
		assert.Equal(t, http.StatusForbidden, rec.Code, path)
		assert.Contains(t, rec.Body.String(), "FEATURE_DISABLED", path)
	}

	// Feature enabled; always clean up.
	setFeature(t, e, manager, true)
	defer setFeature(t, e, manager, false)

	// MANAGER gets 200 on all 5 endpoints; validate XLSX headers and zip sheets.
	for _, path := range endpoints {
		rec := do(t, e, http.MethodGet, path, manager, nil)
		assert.Equal(t, http.StatusOK, rec.Code, "%s: %s", path, rec.Body.String())
		if path == endpoints[4] {
			assert.True(t,
				bytes.HasPrefix([]byte(rec.Header().Get(echo.HeaderContentType)), []byte("application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")),
				"unexpected Content-Type: %q", rec.Header().Get(echo.HeaderContentType))
			assert.Contains(t, rec.Header().Get(echo.HeaderContentDisposition), `attachment; filename="bao-cao-kho-`)
			assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
			assert.Equal(t, []string{
				"Nhap_Xuat_Ton",
				"Lai_Gop_Mon",
				"Lai_Gop_Ngay",
				"Chi_Phi_Nhap",
				"Hao_Hut_Kiem_Ke",
			}, zipSheetNames(t, rec.Body.Bytes()))
		}
	}

	countInventoryDenials := func() int {
		var n int
		require.NoError(t, invTestDB.QueryRow(
			`SELECT COUNT(*) FROM audit_events WHERE event_type = $1`,
			inventory.EventAuthorizationDenied,
		).Scan(&n))
		return n
	}

	// CASHIER and BARISTA get 403 and each denial writes an inventory.authorization_denied audit row.
	denialsBefore := countInventoryDenials()
	for _, tc := range []struct {
		role  string
		token string
	}{
		{role: auth.RoleCashier, token: cashier},
		{role: auth.RoleBarista, token: barista},
	} {
		for _, path := range endpoints {
			rec := do(t, e, http.MethodGet, path, tc.token, nil)
			assert.Equal(t, http.StatusForbidden, rec.Code, "%s %s", tc.role, path)
			assert.NotContains(t, rec.Body.String(), "FEATURE_DISABLED", "%s %s", tc.role, path)
		}
	}
	assert.Equal(t, denialsBefore+2*len(endpoints), countInventoryDenials(), "every capability denial must be audited")

	// Unauthorized caller with invalid query parameters still gets 403 + audit row (authorize before validate).
	badUnauthorized := do(t, e, http.MethodGet, "/api/v1/inventory/reports/stock-movement?from=bad&to=bad", cashier, nil)
	assert.Equal(t, http.StatusForbidden, badUnauthorized.Code)
	assert.Equal(t, denialsBefore+2*len(endpoints)+1, countInventoryDenials())

	// Unauthenticated gets 401 on all 5 endpoints.
	for _, path := range endpoints {
		rec := do(t, e, http.MethodGet, path, "", nil)
		assert.Equal(t, http.StatusUnauthorized, rec.Code, path)
	}

	// Validation: from >= to -> 400 INVALID_PERIOD on all 5 endpoints.
	for _, badQS := range []string{
		fmt.Sprintf("from=%s&to=%s&tz_offset_minutes=420", toQ, fromQ),
		fmt.Sprintf("from=%s&to=%s&tz_offset_minutes=420", fromQ, fromQ),
	} {
		for _, path := range []string{
			"/api/v1/inventory/reports/gross-profit?" + badQS,
			"/api/v1/inventory/reports/stock-movement?" + badQS,
			"/api/v1/inventory/reports/purchasing?" + badQS,
			"/api/v1/inventory/reports/shrinkage?" + badQS,
			"/api/v1/inventory/reports/export.xlsx?" + badQS + "&section=all",
		} {
			rec := do(t, e, http.MethodGet, path, manager, nil)
			assert.Equal(t, http.StatusBadRequest, rec.Code, path)
			assert.Contains(t, rec.Body.String(), "INVALID_PERIOD", path)
		}
	}

	// Validation: invalid section -> 400 INVALID_SECTION.
	badSection := do(t, e, http.MethodGet, "/api/v1/inventory/reports/export.xlsx?"+qs+"&section=nope", manager, nil)
	assert.Equal(t, http.StatusBadRequest, badSection.Code)
	assert.Contains(t, badSection.Body.String(), "INVALID_SECTION")
}

func TestInventoryReports_StockMovementReconciliationDelta(t *testing.T) {
	ctx := context.Background()
	env := newInvEnv(t)
	reads := newReads()
	env.SetFeature(t, true)
	defer env.SetFeature(t, false)

	from := time.Now().UTC().Truncate(time.Microsecond).Add(-time.Second)

	// Submit 1 Coffee before Condensed has any baseline or receipt (consumes 30 g Condensed).
	env.Submit(t, env.Menu.CoffeeID, nil, nil, 1)

	// Establish Condensed baseline with OPENING SET = 500 g (discarding prior 30 g consumption from LoadStock).
	adjust(t, env.Commands, env.Manager, env.Ing.Condensed.ID, inventory.ModeSet, 500, "g", inventory.ReasonOpening)

	to := time.Now().UTC().Truncate(time.Microsecond).Add(time.Second)
	sm, err := reads.StockMovement(ctx, env.Manager, inventory.ReportPeriodQuery{
		From: from, To: to, TZOffsetMinutes: 420,
	})
	require.NoError(t, err)

	var condensedRow *inventory.StockMovementRow
	for i := range sm.Rows {
		if sm.Rows[i].IngredientID == env.Ing.Condensed.ID {
			condensedRow = &sm.Rows[i]
			break
		}
	}
	require.NotNil(t, condensedRow)
	require.NotNil(t, condensedRow.ClosingQty)
	assert.InDelta(t, 500.0, *condensedRow.ClosingQty, 0.001)
	assert.InDelta(t, 30.0, condensedRow.SaleOutQty, 0.001)
	assert.InDelta(t, 500.0, condensedRow.AdjustmentNetQty, 0.001)
	assert.InDelta(t, 30.0, condensedRow.ReconciliationDeltaQty, 0.001, "reconciles pre-SET consumption so row balances")
	assert.GreaterOrEqual(t, sm.Totals.ReconciliationDeltaCount, int64(1))
}
