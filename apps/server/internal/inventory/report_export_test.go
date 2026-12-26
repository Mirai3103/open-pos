package inventory

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/features"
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
		{raw: "", want: ExportSectionAll},
		{raw: "   ", want: ExportSectionAll},
		{raw: "all", want: ExportSectionAll},
		{raw: " ALL ", want: ExportSectionAll},
		{raw: "stock_movement", want: ExportSectionStockMovement},
		{raw: " Stock_Movement ", want: ExportSectionStockMovement},
		{raw: "gross_profit", want: ExportSectionGrossProfit},
		{raw: "GROSS_PROFIT", want: ExportSectionGrossProfit},
		{raw: "purchasing", want: ExportSectionPurchasing},
		{raw: "  Purchasing", want: ExportSectionPurchasing},
		{raw: "shrinkage", want: ExportSectionShrinkage},
		{raw: "SHRINKAGE  ", want: ExportSectionShrinkage},
		{raw: "bogus", wantErr: true},
		{raw: "csv", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.raw, func(t *testing.T) {
			got, err := ParseExportSection(tc.raw)
			if tc.wantErr {
				require.Error(t, err)
				assert.True(t, errors.Is(err, ErrInvalidSection))
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func sampleInventoryExportPayload(period ReportPeriodQuery) inventoryExportPayload {
	openQty := 10.5
	openVal := 210_000.0
	closeNeg := -2.25
	unitCost := 20_000.0
	sizeM := "M"
	margin60 := 60.0
	margin50 := 50.0
	share60 := 60.0
	prevCost := 18_000.0
	chgPct := 11.1
	estLoss := -40_000.0
	note := "Rơi vỡ"
	disabled := []features.Interval{
		{
			From: time.Date(2026, 12, 26, 2, 0, 0, 0, time.UTC),
			To:   time.Date(2026, 12, 26, 4, 30, 0, 0, time.UTC),
		},
	}

	return inventoryExportPayload{
		stockMovement: &StockMovementReportResponse{
			From: period.From,
			To:   period.To,
			Totals: StockMovementTotals{
				OpeningValueVND:         210_000,
				ReceiptInValueVND:       300_000,
				SaleOutValueVND:         120_000,
				ClosingValueVND:         0,
				TrackedIngredientCount:  2,
				NegativeStockCount:      1,
				UncostedIngredientCount: 1,
				UncostedSaleLines:       2,
			},
			Rows: []StockMovementRow{
				{
					IngredientID:      uuid.MustParse("11111111-1111-1111-1111-111111111111"),
					Name:              "=SUM(A1)",
					Kind:              KindRaw,
					StockUnit:         "g",
					OpeningQty:        &openQty,
					ReceiptInQty:      15.25,
					ReceiptInValueVND: 300_000,
					ProductionInQty:   0,
					SaleOutQty:        6.0,
					SaleOutValueVND:   120_000,
					ProductionOutQty:  0,
					AdjustmentNetQty:  -1.5,
					ClosingQty:        &closeNeg,
					ClosingNegative:   true,
					UnitCostVND:       &unitCost,
					OpeningValueVND:   &openVal,
					ClosingValueVND:   nil,
					HasActivity:       true,
				},
				{
					IngredientID:      uuid.MustParse("22222222-2222-2222-2222-222222222222"),
					Name:              "Sữa tươi",
					Kind:              KindPrepared,
					StockUnit:         "ml",
					OpeningQty:        nil,
					ClosingQty:        nil,
					UnitCostVND:       nil,
					OpeningValueVND:   nil,
					ClosingValueVND:   nil,
					FeatureGap:        true,
					HasActivity:       false,
					Retired:           true,
					ReceiptInValueVND: 0,
				},
			},
			DisabledIntervals: disabled,
		},
		grossProfit: &GrossProfitResponse{
			From: period.From,
			To:   period.To,
			Totals: GrossProfitFigures{
				RevenueVND:       500_000,
				CostVND:          200_000,
				GrossProfitVND:   300_000,
				GrossMarginPct:   &margin60,
				WasteCostVND:     25_000,
				Units:            10,
				UnitsCostNone:    1,
				UnitsCostPartial: 1,
			},
			Items: []GrossProfitItem{
				{
					MenuItemID: uuid.MustParse("33333333-3333-3333-3333-333333333333"),
					ItemName:   "Cà phê sữa",
					Figures: GrossProfitFigures{
						RevenueVND:     500_000,
						CostVND:        200_000,
						GrossProfitVND: 300_000,
						GrossMarginPct: &margin60,
						WasteCostVND:   25_000,
						Units:          10,
					},
					Sizes: []GrossProfitSize{
						{
							SizeName: &sizeM,
							Figures: GrossProfitFigures{
								RevenueVND:     300_000,
								CostVND:        120_000,
								GrossProfitVND: 180_000,
								GrossMarginPct: &margin60,
								WasteCostVND:   25_000,
								Units:          6,
							},
						},
						{
							SizeName: nil,
							Figures: GrossProfitFigures{
								RevenueVND:     200_000,
								CostVND:        80_000,
								GrossProfitVND: 120_000,
								GrossMarginPct: &margin50,
								Units:          4,
							},
						},
					},
				},
			},
			Days: []GrossProfitDay{
				{
					Date: "2026-12-26",
					Figures: GrossProfitFigures{
						RevenueVND:     500_000,
						CostVND:        200_000,
						GrossProfitVND: 300_000,
						GrossMarginPct: &margin60,
						WasteCostVND:   25_000,
						Units:          10,
					},
				},
			},
			DisabledIntervals: disabled,
		},
		purchasing: &PurchasingReportResponse{
			From: period.From,
			To:   period.To,
			Summary: PurchasingSummary{
				TotalSpendVND:      500_000,
				ReceiptCount:       2,
				LineCount:          3,
				UniqueIngredients:  1,
				AvgReceiptVND:      250_000,
				VoidedReceiptCount: 1,
				VoidedAmountVND:    95_000,
			},
			Daily: []PurchasingDay{
				{Date: "2026-12-26", ReceiptCount: 2, SpendVND: 500_000},
			},
			Ingredients: []PurchasingIngredientRow{
				{
					IngredientID:      uuid.MustParse("11111111-1111-1111-1111-111111111111"),
					IngredientName:    "=SUM(A1)",
					StockUnit:         "g",
					ReceiptCount:      2,
					TotalStockQty:     25.5,
					TotalSpendVND:     300_000,
					SpendSharePct:     &share60,
					AvgUnitCostVND:    20_000,
					MinUnitCostVND:    19_000,
					MaxUnitCostVND:    21_000,
					LatestUnitCostVND: 20_000,
					PrevUnitCostVND:   &prevCost,
					PriceChangePct:    &chgPct,
				},
			},
			DisabledIntervals: disabled,
		},
		shrinkage: &ShrinkageReportResponse{
			From: period.From,
			To:   period.To,
			Summary: ShrinkageSummary{
				BrewWasteCostVND:       25_000,
				WastedUnitCount:        2,
				DamagedLossValueVND:    40_000,
				ExpiredLossValueVND:    10_000,
				OtherLossValueVND:      5_000,
				AdjustmentGainValueVND: 15_000,
				TotalLossValueVND:      80_000,
				AdjustmentEntryCount:   205,
				UncostedEntriesCount:   1,
			},
			ByReason: []ShrinkageReasonRow{
				{Reason: shrinkageReasonWasted, EntryCount: 2, NegativeCount: 2, LossValueVND: 25_000, NetValueVND: -25_000},
				{Reason: ReasonDamaged, EntryCount: 1, NegativeCount: 1, LossValueVND: 40_000, NetValueVND: -40_000},
				{Reason: ReasonExpired, EntryCount: 1, NegativeCount: 1, LossValueVND: 10_000, NetValueVND: -10_000},
				{Reason: ReasonCorrection, EntryCount: 2, NegativeCount: 1, PositiveCount: 1, LossValueVND: 5_000, GainValueVND: 15_000, NetValueVND: 10_000},
				{Reason: ReasonOther, EntryCount: 1, NegativeCount: 1, UncostedCount: 1},
			},
			ByIngredient: []ShrinkageIngredientRow{
				{
					IngredientID:           uuid.MustParse("11111111-1111-1111-1111-111111111111"),
					IngredientName:         "=SUM(A1)",
					StockUnit:              "g",
					UnitCostVND:            &unitCost,
					BrewWasteQty:           1.25,
					BrewWasteCostVND:       25_000,
					DamagedQty:             2.0,
					ExpiredQty:             0.5,
					OtherLossQty:           0.25,
					GainQty:                0.75,
					AdjustmentLossValueVND: 55_000,
					AdjustmentGainValueVND: 15_000,
					TotalLossValueVND:      80_000,
				},
			},
			Adjustments: []ShrinkageAdjustmentRow{
				{
					ID:                uuid.MustParse("44444444-4444-4444-4444-444444444444"),
					RecordedAt:        time.Date(2026, 12, 26, 8, 15, 0, 0, time.UTC),
					IngredientID:      uuid.MustParse("11111111-1111-1111-1111-111111111111"),
					IngredientName:    "=SUM(A1)",
					StockUnit:         "g",
					Mode:              ModeDelta,
					Reason:            ReasonDamaged,
					Note:              &note,
					StockDelta:        -2.0,
					EstimatedValueVND: &estLoss,
					ActorName:         "Lan",
				},
			},
			AdjustmentsTruncated: true,
			DisabledIntervals:    disabled,
		},
	}
}

func readInventoryWorkbook(t *testing.T, data []byte) ([]string, map[string]string) {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	require.NoError(t, err)

	files := make(map[string]string, len(zr.File))
	for _, f := range zr.File {
		rc, openErr := f.Open()
		require.NoError(t, openErr)
		b, readErr := io.ReadAll(rc)
		require.NoError(t, rc.Close())
		require.NoError(t, readErr)
		require.NoError(t, xml.Unmarshal(b, new(any)), "invalid XML in %s", f.Name)
		files[f.Name] = string(b)
	}

	var wb struct {
		Sheets []struct {
			Name string `xml:"name,attr"`
		} `xml:"sheets>sheet"`
	}
	require.NoError(t, xml.Unmarshal([]byte(files["xl/workbook.xml"]), &wb))

	names := make([]string, 0, len(wb.Sheets))
	for _, s := range wb.Sheets {
		names = append(names, s.Name)
	}
	return names, files
}

func sheetTextValues(t *testing.T, sheetXML string) []string {
	t.Helper()
	var parsed struct {
		Rows []struct {
			Cells []struct {
				Text string `xml:"is>t"`
			} `xml:"c"`
		} `xml:"sheetData>row"`
	}
	require.NoError(t, xml.Unmarshal([]byte(sheetXML), &parsed))
	var texts []string
	for _, row := range parsed.Rows {
		for _, cell := range row.Cells {
			if cell.Text != "" {
				texts = append(texts, cell.Text)
			}
		}
	}
	return texts
}

func TestBuildInventoryWorkbook_AllSections(t *testing.T) {
	period := ReportPeriodQuery{
		From:            time.Date(2026, 12, 25, 17, 0, 0, 0, time.UTC),
		To:              time.Date(2026, 12, 26, 17, 0, 0, 0, time.UTC),
		TZOffsetMinutes: 420,
	}
	exportedAt := time.Date(2026, 12, 26, 18, 0, 0, 0, time.UTC) // 2026-12-27 01:00:00 UTC+07:00
	wb := buildInventoryWorkbook(period, ExportSectionAll, "Cafe Mộc", "Minh", exportedAt, sampleInventoryExportPayload(period))

	var buf bytes.Buffer
	require.NoError(t, wb.Encode(&buf))

	sheetNames, files := readInventoryWorkbook(t, buf.Bytes())
	assert.Equal(t, []string{
		"Nhap_Xuat_Ton",
		"Lai_Gop_Mon",
		"Lai_Gop_Ngay",
		"Chi_Phi_Nhap",
		"Hao_Hut_Kiem_Ke",
	}, sheetNames)

	// Verify Sheet 1: Nhap_Xuat_Ton (formula guarded via OOXML quotePrefix style s="12", no visible apostrophe)
	s1 := files["xl/worksheets/sheet1.xml"]
	s1Texts := sheetTextValues(t, s1)
	assert.Contains(t, s1Texts, "=SUM(A1)")
	assert.Contains(t, s1, `s="12" t="inlineStr"><is><t xml:space="preserve">=SUM(A1)</t></is>`)
	assert.Contains(t, s1, "ước tính theo đơn giá hiện tại")
	assert.Contains(t, s1, "Theo dõi kho đã bị tắt")
	assert.Contains(t, s1, "2026-12-26 09:00")
	assert.Contains(t, s1, `s="10"`)
	assert.Contains(t, s1Texts, "—")
	assert.Contains(t, s1, "Cafe Mộc")
	assert.Contains(t, s1, "Minh")
	assert.Contains(t, s1, "2026-12-27 01:00:00")

	// Verify Sheet 2 & 3: Lai_Gop_Mon & Lai_Gop_Ngay
	s2 := files["xl/worksheets/sheet2.xml"]
	assert.Contains(t, s2, "<v>0.6</v>")
	assert.Contains(t, s2, "<v>0.5</v>")
	assert.Contains(t, s2, "Theo dõi kho đã bị tắt")
	assert.Contains(t, s2, "chưa trừ hoàn tiền")

	s3 := files["xl/worksheets/sheet3.xml"]
	assert.Contains(t, s3, "2026-12-26")
	assert.Contains(t, s3, "<v>0.6</v>")

	// Verify Sheet 4: Chi_Phi_Nhap
	s4 := files["xl/worksheets/sheet4.xml"]
	s4Texts := sheetTextValues(t, s4)
	assert.Contains(t, s4Texts, "=SUM(A1)")
	assert.Contains(t, s4, `s="12" t="inlineStr"><is><t xml:space="preserve">=SUM(A1)</t></is>`)
	assert.Contains(t, s4, `s="10"`)
	assert.Contains(t, s4, "95000")
	assert.Contains(t, s4, "đã hủy")
	assert.Contains(t, s4, "Theo dõi kho đã bị tắt")

	// Verify Sheet 5: Hao_Hut_Kiem_Ke
	s5 := files["xl/worksheets/sheet5.xml"]
	s5Texts := sheetTextValues(t, s5)
	assert.Contains(t, s5Texts, "=SUM(A1)")
	assert.Contains(t, s5, `s="12" t="inlineStr"><is><t xml:space="preserve">=SUM(A1)</t></is>`)
	assert.Contains(t, s5, `s="10"`)
	assert.Contains(t, s5, "ước tính theo đơn giá hiện tại")
	assert.Contains(t, s5, "200")
	assert.Contains(t, s5, "205")
	assert.Contains(t, s5, "Theo dõi kho đã bị tắt")
}

func TestBuildInventoryWorkbook_SingleSections(t *testing.T) {
	period := ReportPeriodQuery{
		From:            time.Date(2026, 12, 25, 17, 0, 0, 0, time.UTC),
		To:              time.Date(2026, 12, 26, 17, 0, 0, 0, time.UTC),
		TZOffsetMinutes: 420,
	}
	exportedAt := time.Date(2026, 12, 26, 18, 0, 0, 0, time.UTC)
	payload := sampleInventoryExportPayload(period)

	tests := []struct {
		section ExportSection
		want    []string
	}{
		{section: ExportSectionStockMovement, want: []string{"Nhap_Xuat_Ton"}},
		{section: ExportSectionGrossProfit, want: []string{"Lai_Gop_Mon", "Lai_Gop_Ngay"}},
		{section: ExportSectionPurchasing, want: []string{"Chi_Phi_Nhap"}},
		{section: ExportSectionShrinkage, want: []string{"Hao_Hut_Kiem_Ke"}},
	}

	for _, tc := range tests {
		t.Run(string(tc.section), func(t *testing.T) {
			wb := buildInventoryWorkbook(period, tc.section, "Cafe Mộc", "Minh", exportedAt, payload)
			var buf bytes.Buffer
			require.NoError(t, wb.Encode(&buf))

			sheetNames, _ := readInventoryWorkbook(t, buf.Bytes())
			assert.Equal(t, tc.want, sheetNames)
		})
	}
}

func TestInventoryExportFilename(t *testing.T) {
	period := ReportPeriodQuery{
		From:            time.Date(2026, 12, 25, 17, 0, 0, 0, time.UTC), // 2026-12-26 00:00 UTC+7
		To:              time.Date(2026, 12, 28, 17, 0, 0, 0, time.UTC), // 2026-12-29 00:00 UTC+7 (inclusive last day 2026-12-28)
		TZOffsetMinutes: 420,
	}

	assert.Equal(t, "bao-cao-kho-2026-12-26_2026-12-28.xlsx", inventoryExportFilename(period, ExportSectionAll))
	assert.Equal(t, "bao-cao-kho-stock_movement-2026-12-26_2026-12-28.xlsx", inventoryExportFilename(period, ExportSectionStockMovement))
	assert.Equal(t, "bao-cao-kho-gross_profit-2026-12-26_2026-12-28.xlsx", inventoryExportFilename(period, ExportSectionGrossProfit))
	assert.Equal(t, "bao-cao-kho-purchasing-2026-12-26_2026-12-28.xlsx", inventoryExportFilename(period, ExportSectionPurchasing))
	assert.Equal(t, "bao-cao-kho-shrinkage-2026-12-26_2026-12-28.xlsx", inventoryExportFilename(period, ExportSectionShrinkage))
}

func TestExportInputValidation(t *testing.T) {
	err := ValidateReportPeriodQuery(ReportPeriodQuery{TZOffsetMinutes: 420})
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrInvalidPeriod))

	_, err = ParseExportSection("bogus")
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrInvalidSection))
}
