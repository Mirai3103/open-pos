package reports

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseExportSection(t *testing.T) {
	tests := []struct {
		raw     string
		want    ExportSection
		wantErr bool
	}{
		{raw: "", want: ExportAll},
		{raw: "  ", want: ExportAll},
		{raw: "all", want: ExportAll},
		{raw: "ALL", want: ExportAll},
		{raw: "overview", want: ExportOverview},
		{raw: " products ", want: ExportProducts},
		{raw: "shifts", want: ExportShifts},
		{raw: "operations", want: ExportOperations},
		{raw: "promotions", want: ExportPromotions},
		{raw: "inventory", wantErr: true},
		{raw: "csv", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.raw, func(t *testing.T) {
			got, err := ParseExportSection(tc.raw)
			if tc.wantErr {
				require.Error(t, err)
				assert.True(t, errors.Is(err, response.ErrInvalid))
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func sampleExportPayload(period PeriodQuery) exportPayload {
	aov := int64(50_000)
	share60 := 60.0
	share40 := 40.0
	sizeM := "M"
	wastePct := 5.0
	waitSec := 12.5
	prepSec := 85.0
	totalSec := 97.5
	p90Sec := 140.0
	handoffSec := 18.0
	opener := StaffRef{ID: uuid.MustParse("11111111-1111-1111-1111-111111111111"), DisplayName: "Lan", LoginCode: "LAN"}
	closer := StaffRef{ID: uuid.MustParse("22222222-2222-2222-2222-222222222222"), DisplayName: "Minh", LoginCode: "MINH"}

	return exportPayload{
		promotions: &PromotionsReportResponse{From: period.From, To: period.To, Campaigns: []CampaignTotalRow{}},
		store: HandoverStoreInfo{
			StoreName: "Cafe Mộc",
			Address:   "123 Lê Lợi",
			Hotline:   "0909000111",
		},
		overview: &OverviewReportResponse{
			From:            period.From,
			To:              period.To,
			TZOffsetMinutes: period.TZOffsetMinutes,
			Totals: OverviewTotals{
				CompletedSalesCount:  10,
				UnitsSold:            15,
				GrossSalesVND:        520_000,
				CompVND:              20_000,
				CancelledVND:         30_000,
				RefundedVND:          20_000,
				NetRevenueVND:        500_000,
				DeductionsVND:        50_000,
				TotalNetCollectedVND: 480_000,
				AverageOrderValueVND: &aov,
			},
			PreviousTotals: OverviewTotals{
				CompletedSalesCount:  8,
				UnitsSold:            12,
				GrossSalesVND:        400_000,
				NetRevenueVND:        400_000,
				TotalNetCollectedVND: 400_000,
			},
			PaymentMethods: []PaymentMethodBreakdown{
				{Method: "CASH", ReceivedVND: 300_000, ReceivedCount: 6, RefundedVND: 20_000, RefundedCount: 1, NetCollectedVND: 280_000, SharePct: &share60},
				{Method: "MANUAL_QR", ReceivedVND: 200_000, ReceivedCount: 4, RefundedVND: 0, RefundedCount: 0, NetCollectedVND: 200_000, SharePct: &share40},
			},
			ServiceModes: []ServiceModeBreakdown{
				{ServiceMode: "DINE_IN", SalesCount: 6, UnitsSold: 9, NetRevenueVND: 300_000, AverageOrderValueVND: &aov, SharePct: &share60},
				{ServiceMode: "TAKEAWAY", SalesCount: 4, UnitsSold: 6, NetRevenueVND: 200_000, AverageOrderValueVND: &aov, SharePct: &share40},
			},
			Days: []DailyOverviewRow{
				{Date: "2026-12-26", SalesCount: 6, UnitsSold: 9, CashNetVND: 180_000, ManualQRNetVND: 120_000, RefundedVND: 20_000, CompVND: 20_000, NetRevenueVND: 300_000},
				{Date: "2026-12-27", SalesCount: 4, UnitsSold: 6, CashNetVND: 100_000, ManualQRNetVND: 80_000, RefundedVND: 0, CompVND: 0, NetRevenueVND: 200_000},
			},
			Hours: buildHourlyRows(nil),
		},
		products: &ProductsReportResponse{
			From:               period.From,
			To:                 period.To,
			TZOffsetMinutes:    period.TZOffsetMinutes,
			TotalUnitsSold:     15,
			TotalNetRevenueVND: 500_000,
			Categories: []CategorySalesRow{
				{CategoryName: "Cà phê", UnitsSold: 15, GrossRevenueVND: 520_000, CompVND: 20_000, NetRevenueVND: 500_000, SharePct: &share60},
			},
			Items: []ProductSalesRow{
				{
					MenuItemID:      uuid.MustParse("33333333-3333-3333-3333-333333333333"),
					ItemName:        "Cà phê sữa đá",
					CategoryName:    "Cà phê",
					UnitsSold:       15,
					GrossRevenueVND: 520_000,
					CompVND:         20_000,
					NetRevenueVND:   500_000,
					SharePct:        &share60,
					Sizes:           []ProductSizeRow{{SizeName: &sizeM, UnitsSold: 15, NetRevenueVND: 500_000}},
				},
			},
			Modifiers: []ModifierSalesRow{
				{GroupName: "Topping", OptionName: "Trân châu trắng", SelectionCount: 6, SurchargeTotalVND: 60_000},
			},
		},
		shifts: &ShiftsReportResponse{
			From:            period.From,
			To:              period.To,
			TZOffsetMinutes: period.TZOffsetMinutes,
			Summary: ShiftsPeriodSummary{
				ClosedShiftsCount:            1,
				DiscrepancyShiftsCount:       1,
				TotalNetCashSalesVND:         280_000,
				TotalNetQRSalesVND:           200_000,
				TotalPayInVND:                100_000,
				TotalPayOutVND:               50_000,
				TotalCashDifferenceVND:       -10_000,
				TotalQRReceivedDifferenceVND: 0,
				TotalQRRefundedDifferenceVND: 0,
			},
			Shifts: []ClosedShiftReportRow{
				{
					ShiftID:                       uuid.MustParse("44444444-4444-4444-4444-444444444444"),
					ClosureID:                     uuid.MustParse("55555555-5555-5555-5555-555555555555"),
					OpenedAt:                      time.Date(2026, 12, 26, 1, 0, 0, 0, time.UTC),
					ClosedAt:                      time.Date(2026, 12, 26, 9, 0, 0, 0, time.UTC),
					Opener:                        opener,
					Closer:                        closer,
					CompletedSalesCount:           10,
					OpeningFloatVND:               500_000,
					PayInVND:                      100_000,
					PayOutVND:                     50_000,
					CashPaymentVND:                300_000,
					CashPaymentVoidVND:            0,
					CashRefundVND:                 20_000,
					ExpectedCashVND:               830_000,
					ObservedCashVND:               820_000,
					CashDifferenceVND:             -10_000,
					ExpectedManualQRReceivedVND:   200_000,
					ObservedManualQRReceivedVND:   200_000,
					ManualQRReceivedDifferenceVND: 0,
					ManualQRRefundVND:             0,
					ObservedManualQRRefundedVND:   0,
					ManualQRRefundedDifferenceVND: 0,
					HasDiscrepancy:                true,
				},
			},
		},
		operations: &OperationsReportResponse{
			From:            period.From,
			To:              period.To,
			TZOffsetMinutes: period.TZOffsetMinutes,
			Losses: LossesSummary{
				Cancellations: LossCategoryFigure{Count: 1, AmountVND: 30_000},
				Wastes:        LossCategoryFigure{Count: 1, AmountVND: 35_000},
				Remakes:       LossCategoryFigure{Count: 1, AmountVND: 35_000},
				Comps:         LossCategoryFigure{Count: 1, AmountVND: 20_000},
				Refunds:       LossCategoryFigure{Count: 1, AmountVND: 20_000},
				PaymentVoids:  LossCategoryFigure{Count: 0, AmountVND: 0},
			},
			ByReason: []LossReasonRow{
				{Kind: "WASTE", Reason: "SPILLED", Count: 1, AmountVND: 35_000},
			},
			KDS: KDSSpeedSummary{
				TotalUnits:        21,
				FulfilledUnits:    19,
				CancelledUnits:    1,
				WastedUnits:       1,
				RemakeUnits:       1,
				WasteRatePct:      &wastePct,
				AvgWaitSeconds:    &waitSec,
				AvgPrepSeconds:    &prepSec,
				AvgTotalSeconds:   &totalSec,
				P90TotalSeconds:   &p90Sec,
				AvgHandoffSeconds: &handoffSec,
			},
			Staff: []StaffActivityRow{
				{
					StaffID:              closer.ID,
					DisplayName:          "Minh",
					LoginCode:            "MINH",
					Roles:                []string{"CASHIER", "MANAGER"},
					CompletedSalesCount:  10,
					PaymentsCollectedVND: 500_000,
					PaymentsCount:        10,
					UnitsPreparedCount:   5,
					CancellationsCount:   1,
					WastesCount:          1,
					RefundsCount:         1,
					PaymentVoidsCount:    0,
				},
			},
		},
	}
}

func readWorkbookSheets(t *testing.T, data []byte) ([]string, map[string]string) {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	require.NoError(t, err)

	files := make(map[string]string, len(zr.File))
	for _, f := range zr.File {
		rc, err := f.Open()
		require.NoError(t, err)
		b, err := io.ReadAll(rc)
		require.NoError(t, rc.Close())
		require.NoError(t, err)
		files[f.Name] = string(b)
	}

	wbXML, ok := files["xl/workbook.xml"]
	require.True(t, ok, "missing xl/workbook.xml")

	var wb struct {
		Sheets []struct {
			Name string `xml:"name,attr"`
		} `xml:"sheets>sheet"`
	}
	require.NoError(t, xml.Unmarshal([]byte(wbXML), &wb))

	names := make([]string, 0, len(wb.Sheets))
	for _, s := range wb.Sheets {
		names = append(names, s.Name)
	}
	return names, files
}

func TestBuildExportWorkbookSections(t *testing.T) {
	period := PeriodQuery{
		From:            time.Date(2026, 12, 25, 17, 0, 0, 0, time.UTC),
		To:              time.Date(2026, 12, 27, 17, 0, 0, 0, time.UTC),
		TZOffsetMinutes: 420,
	}
	exportedAt := time.Date(2026, 12, 27, 18, 30, 0, 0, time.UTC) // 2026-12-28 01:30 UTC+7
	payload := sampleExportPayload(period)

	tests := []struct {
		section    ExportSection
		wantSheets []string
	}{
		{
			section: ExportAll,
			wantSheets: []string{
				"Tong quan",
				"Theo ngay",
				"Theo gio",
				"Mon ban & Topping",
				"Ca lam viec",
				"Van hanh & Nhan vien",
				"Khuyến mãi",
			},
		},
		{
			section:    ExportOverview,
			wantSheets: []string{"Tong quan", "Theo ngay", "Theo gio"},
		},
		{
			section:    ExportProducts,
			wantSheets: []string{"Mon ban & Topping"},
		},
		{
			section:    ExportShifts,
			wantSheets: []string{"Ca lam viec"},
		},
		{
			section:    ExportOperations,
			wantSheets: []string{"Van hanh & Nhan vien"},
		},
		{
			section:    ExportPromotions,
			wantSheets: []string{"Khuyến mãi"},
		},
	}

	for _, tc := range tests {
		t.Run(string(tc.section), func(t *testing.T) {
			wb := buildExportWorkbook(period, tc.section, "Quản lý A", exportedAt, payload)
			var buf bytes.Buffer
			require.NoError(t, wb.Encode(&buf))

			sheetNames, files := readWorkbookSheets(t, buf.Bytes())
			assert.Equal(t, tc.wantSheets, sheetNames)

			// Verify every sheet XML parses cleanly and carries banner metadata in local timezone.
			for i := range tc.wantSheets {
				path := "xl/worksheets/sheet" + string(rune('1'+i)) + ".xml"
				content, ok := files[path]
				require.True(t, ok, "missing %s", path)
				assert.Contains(t, content, "Cafe Mộc")
				assert.Contains(t, content, "Quản lý A")
				assert.Contains(t, content, "2026-12-28 01:30:00")
				assert.True(t, xml.Unmarshal([]byte(content), new(any)) == nil, "%s must be well-formed XML", path)
			}

			if tc.section == ExportAll {
				assert.Contains(t, files["xl/worksheets/sheet1.xml"], "Tổng cộng")
				assert.Contains(t, files["xl/worksheets/sheet1.xml"], "Giảm trừ (Miễn phí &amp; Hủy) (VND)")
				assert.NotContains(t, files["xl/worksheets/sheet1.xml"], "Tổng giảm trừ")
				assert.Contains(t, files["xl/worksheets/sheet2.xml"], "500000")
				assert.Contains(t, files["xl/worksheets/sheet4.xml"], "Cà phê sữa đá")
				assert.Contains(t, files["xl/worksheets/sheet4.xml"], "Trân châu trắng")
				assert.Contains(t, files["xl/worksheets/sheet5.xml"], "830000")
				assert.Contains(t, files["xl/worksheets/sheet6.xml"], "SPILLED")
				assert.Contains(t, files["xl/worksheets/sheet6.xml"], "Thu ngân")
				assert.NotContains(t, files["xl/worksheets/sheet6.xml"], "Tổng cộng (gồm Remake tham khảo)")
				assert.Contains(t, files["xl/worksheets/sheet6.xml"], "không cộng thành một tổng")
			}
		})
	}
}

func TestExportLabelMappers(t *testing.T) {
	assert.Equal(t, "Đang mở", shiftStateLabel("OPEN"))
	assert.Equal(t, "Đang đối soát", shiftStateLabel("CLOSING"))
	assert.Equal(t, "Đã đóng", shiftStateLabel("CLOSED"))
	assert.Equal(t, "Khách yêu cầu", lossReasonLabel("CANCELLATION", "CUSTOMER_REQUEST"))
	assert.Equal(t, "Lỗi pha chế", lossReasonLabel("WASTE", "PREPARATION_ERROR"))
	assert.Equal(t, "Thu trùng", lossReasonLabel("PAYMENT_VOID", "DUPLICATE_PAYMENT"))
	assert.Equal(t, "Quản lý, Thu ngân", staffRolesLabel([]string{"MANAGER", "CASHIER"}))
}

func TestExportFilename(t *testing.T) {
	period := PeriodQuery{
		From:            time.Date(2026, 12, 25, 17, 0, 0, 0, time.UTC), // 2026-12-26 UTC+7
		To:              time.Date(2026, 12, 28, 17, 0, 0, 0, time.UTC), // 2026-12-29 UTC+7 (exclusive -> last day 2026-12-28)
		TZOffsetMinutes: 420,
	}
	assert.Equal(t, "bao-cao-kinh-doanh-2026-12-26_2026-12-28.xlsx", exportFilename(period))
}

func TestExportInputValidation(t *testing.T) {
	_, err := ParseExportSection("invalid")
	require.Error(t, err)
	assert.True(t, errors.Is(err, response.ErrInvalid))
}

func TestExportPromotionsSheetListsManualDiscounts(t *testing.T) {
	period := PeriodQuery{
		From:            time.Date(2026, 12, 25, 17, 0, 0, 0, time.UTC),
		To:              time.Date(2026, 12, 27, 17, 0, 0, 0, time.UTC),
		TZOffsetMinutes: 420,
	}
	payload := sampleExportPayload(period)
	payload.promotions.ManualDiscounts = []ManualDiscountStaffRow{
		{DisplayName: "Chủ quán", BillCount: 2, DiscountVND: 13_000},
		{DisplayName: "Thu ngân", BillCount: 1, DiscountVND: 7_000},
	}

	var buf bytes.Buffer
	require.NoError(t, buildExportWorkbook(period, ExportPromotions, "Quản lý A", time.Now(), payload).Encode(&buf))
	_, files := readWorkbookSheets(t, buf.Bytes())
	sheet := files["xl/worksheets/sheet1.xml"]
	require.NoError(t, xml.Unmarshal([]byte(sheet), new(any)))
	for _, want := range []string{"Giảm tay", "Chủ quán", "13000", "Thu ngân", "7000", "Tổng giảm tay", "20000"} {
		assert.Contains(t, sheet, want)
	}
}
