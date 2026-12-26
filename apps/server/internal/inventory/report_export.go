package inventory

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/features"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/xlsx"
	"github.com/google/uuid"
)

// ExportSection selects which worksheets ExportXLSX includes in the workbook.
type ExportSection string

// Supported Inventory report export sections.
const (
	ExportSectionAll           ExportSection = "all"
	ExportSectionStockMovement ExportSection = "stock_movement"
	ExportSectionGrossProfit   ExportSection = "gross_profit"
	ExportSectionPurchasing    ExportSection = "purchasing"
	ExportSectionShrinkage     ExportSection = "shrinkage"
)

// ParseExportSection validates and normalizes the export section query value.
// An empty string defaults to ExportSectionAll.
func ParseExportSection(raw string) (ExportSection, error) {
	switch strings.TrimSpace(strings.ToLower(raw)) {
	case "", string(ExportSectionAll):
		return ExportSectionAll, nil
	case string(ExportSectionStockMovement):
		return ExportSectionStockMovement, nil
	case string(ExportSectionGrossProfit):
		return ExportSectionGrossProfit, nil
	case string(ExportSectionPurchasing):
		return ExportSectionPurchasing, nil
	case string(ExportSectionShrinkage):
		return ExportSectionShrinkage, nil
	default:
		return "", fmt.Errorf("%w: unsupported export section %q", ErrInvalidSection, raw)
	}
}

type inventoryExportPayload struct {
	stockMovement *StockMovementReportResponse
	grossProfit   *GrossProfitResponse
	purchasing    *PurchasingReportResponse
	shrinkage     *ShrinkageReportResponse
}

// ExportXLSX generates a formatted multi-sheet (or single-section) .xlsx
// workbook from one consistent repeatable-read snapshot.
func (r *Reads) ExportXLSX(
	ctx context.Context,
	actor Actor,
	query ReportPeriodQuery,
	section ExportSection,
) (filename string, data []byte, err error) {
	now := time.Now().UTC()
	var parsedSection ExportSection
	data, err = executeReadOp(ctx, r.runner, actor, opReportExportXLSX, CapViewCosts, func(rc ReadContext) ([]byte, error) {
		if err := ValidateReportPeriodQuery(query); err != nil {
			return nil, err
		}
		var err error
		parsedSection, err = ParseExportSection(string(section))
		if err != nil {
			return nil, err
		}

		q := rc.Queries
		storeName, err := q.InventoryReportGetStoreName(ctx)
		if err != nil {
			return nil, fmt.Errorf("export load store name: %w", err)
		}

		exportedBy := "—"
		if actor.StaffID != uuid.Nil {
			staffRows, err := q.InventoryListStaffNames(ctx, []uuid.UUID{actor.StaffID})
			if err != nil {
				return nil, fmt.Errorf("export load actor name: %w", err)
			}
			if len(staffRows) > 0 && strings.TrimSpace(staffRows[0].DisplayName) != "" {
				exportedBy = strings.TrimSpace(staffRows[0].DisplayName)
			}
		}

		var payload inventoryExportPayload
		if parsedSection == ExportSectionAll || parsedSection == ExportSectionStockMovement {
			sm, err := loadStockMovement(ctx, q, query, now)
			if err != nil {
				return nil, err
			}
			payload.stockMovement = &sm
		}
		if parsedSection == ExportSectionAll || parsedSection == ExportSectionGrossProfit {
			gp, err := loadGrossProfit(ctx, q, GrossProfitQuery(query))
			if err != nil {
				return nil, err
			}
			payload.grossProfit = &gp
		}
		if parsedSection == ExportSectionAll || parsedSection == ExportSectionPurchasing {
			pu, err := loadPurchasing(ctx, q, query)
			if err != nil {
				return nil, err
			}
			payload.purchasing = &pu
		}
		if parsedSection == ExportSectionAll || parsedSection == ExportSectionShrinkage {
			sh, err := loadShrinkage(ctx, q, query)
			if err != nil {
				return nil, err
			}
			payload.shrinkage = &sh
		}

		wb := buildInventoryWorkbook(query, parsedSection, storeName, exportedBy, now, payload)
		var buf bytes.Buffer
		if err := wb.Encode(&buf); err != nil {
			return nil, fmt.Errorf("encode xlsx workbook: %w", err)
		}
		return buf.Bytes(), nil
	})
	if err != nil {
		return "", nil, err
	}
	return inventoryExportFilename(query, parsedSection), data, nil
}

func inventoryExportFilename(q ReportPeriodQuery, section ExportSection) string {
	prefix := "bao-cao-kho"
	if section != "" && section != ExportSectionAll {
		prefix = fmt.Sprintf("bao-cao-kho-%s", section)
	}
	if !q.From.Before(q.To) {
		return prefix + ".xlsx"
	}
	loc := periodLocation(q.TZOffsetMinutes)
	startDate := q.From.In(loc).Format("2006-01-02")
	endDate := q.To.Add(-time.Nanosecond).In(loc).Format("2006-01-02")
	return fmt.Sprintf("%s-%s_%s.xlsx", prefix, startDate, endDate)
}

func buildInventoryWorkbook(
	q ReportPeriodQuery,
	section ExportSection,
	storeName string,
	exportedBy string,
	exportedAt time.Time,
	payload inventoryExportPayload,
) *xlsx.Workbook {
	wb := xlsx.NewWorkbook()
	if (section == ExportSectionAll || section == ExportSectionStockMovement) && payload.stockMovement != nil {
		writeStockMovementSheet(wb, q, storeName, exportedBy, exportedAt, payload.stockMovement)
	}
	if (section == ExportSectionAll || section == ExportSectionGrossProfit) && payload.grossProfit != nil {
		writeGrossProfitItemsSheet(wb, q, storeName, exportedBy, exportedAt, payload.grossProfit)
		writeGrossProfitDailySheet(wb, q, storeName, exportedBy, exportedAt, payload.grossProfit)
	}
	if (section == ExportSectionAll || section == ExportSectionPurchasing) && payload.purchasing != nil {
		writePurchasingSheet(wb, q, storeName, exportedBy, exportedAt, payload.purchasing)
	}
	if (section == ExportSectionAll || section == ExportSectionShrinkage) && payload.shrinkage != nil {
		writeShrinkageSheet(wb, q, storeName, exportedBy, exportedAt, payload.shrinkage)
	}
	return wb
}

type countedSheet struct {
	sheet *xlsx.Sheet
	rows  int
}

func newCountedSheet(wb *xlsx.Workbook, name string) *countedSheet {
	return &countedSheet{sheet: wb.AddSheet(name)}
}

func (cs *countedSheet) addRow(cells ...xlsx.Cell) {
	cs.sheet.AddRow(cells...)
	cs.rows++
}

func (cs *countedSheet) freezeHere() {
	cs.sheet.SetFreezeRow(cs.rows)
}

func periodLocation(tzOffsetMinutes int) *time.Location {
	return time.FixedZone("client", tzOffsetMinutes*60)
}

func formatTZOffset(minutes int) string {
	sign := "+"
	if minutes < 0 {
		sign = "-"
		minutes = -minutes
	}
	return fmt.Sprintf("UTC%s%02d:%02d", sign, minutes/60, minutes%60)
}

func formatDisabledIntervalsWarning(disabled []features.Interval, loc *time.Location) string {
	parts := make([]string, 0, len(disabled))
	for _, iv := range disabled {
		parts = append(parts, fmt.Sprintf("%s – %s",
			iv.From.In(loc).Format("2006-01-02 15:04"),
			iv.To.In(loc).Format("2006-01-02 15:04"),
		))
	}
	return fmt.Sprintf("Lưu ý: Theo dõi kho đã bị tắt trong khoảng: %s. Số liệu trong các khoảng này có thể chưa đầy đủ.", strings.Join(parts, "; "))
}

func addInventorySheetBanner(
	cs *countedSheet,
	storeName string,
	title string,
	q ReportPeriodQuery,
	exportedBy string,
	exportedAt time.Time,
	notes []string,
	disabled []features.Interval,
) {
	loc := periodLocation(q.TZOffsetMinutes)
	startDate := q.From.In(loc).Format("2006-01-02")
	endDate := q.To.Add(-time.Nanosecond).In(loc).Format("2006-01-02")
	if strings.TrimSpace(storeName) == "" {
		storeName = "Cửa hàng"
	}
	if strings.TrimSpace(exportedBy) == "" {
		exportedBy = "—"
	}

	cs.addRow(xlsx.TextCell(storeName, xlsx.StyleTitle))
	cs.addRow(xlsx.TextCell(title, xlsx.StyleTitle))
	cs.addRow(xlsx.TextCell(fmt.Sprintf("Kỳ báo cáo: %s – %s (%s)", startDate, endDate, formatTZOffset(q.TZOffsetMinutes)), xlsx.StyleMeta))
	cs.addRow(xlsx.TextCell(fmt.Sprintf("Xuất bởi: %s | Thời điểm xuất: %s", exportedBy, exportedAt.In(loc).Format("2006-01-02 15:04:05")), xlsx.StyleMeta))
	for _, note := range notes {
		if strings.TrimSpace(note) != "" {
			cs.addRow(xlsx.TextCell(note, xlsx.StyleMeta))
		}
	}
	if len(disabled) > 0 {
		cs.addRow(xlsx.TextCell(formatDisabledIntervalsWarning(disabled, loc), xlsx.StyleMeta))
	}
	cs.addRow()
}

func optFloatCell(v *float64, style xlsx.StyleID) xlsx.Cell {
	if v == nil {
		return xlsx.TextCell("—", style)
	}
	return xlsx.FloatCell(*v, style)
}

func writeStockMovementSheet(
	wb *xlsx.Workbook,
	q ReportPeriodQuery,
	storeName string,
	exportedBy string,
	exportedAt time.Time,
	sm *StockMovementReportResponse,
) {
	cs := newCountedSheet(wb, "Nhap_Xuat_Ton")
	notes := []string{
		"Lưu ý: Giá trị tồn đầu/cuối kỳ ước tính theo đơn giá hiện tại; nguyên liệu tồn âm không cộng vào tổng giá trị tồn.",
	}
	if sm.Totals.UncostedSaleLines > 0 {
		notes = append(notes, fmt.Sprintf("Lưu ý: Có %d dòng xuất bán chưa có đơn giá nên giá vốn xuất bán có thể chưa đầy đủ.", sm.Totals.UncostedSaleLines))
	}
	if sm.Totals.ReconciliationDeltaCount > 0 {
		notes = append(notes, fmt.Sprintf("Lưu ý: Có %d nguyên liệu phát sinh Chênh lệch đối chiếu (= Tồn cuối - [Tồn đầu + Nhập + SX vào - Xuất bán - Xuất SX + Điều chỉnh]) do chốt tồn kiểm kê (SET), bán trước khi nhập kho lần đầu, hoặc sửa/hủy chứng từ trước mốc chốt tồn.", sm.Totals.ReconciliationDeltaCount))
	}
	addInventorySheetBanner(cs, storeName, "BÁO CÁO NHẬP – XUẤT – TỒN KHO", q, exportedBy, exportedAt, notes, sm.DisabledIntervals)

	cs.addRow(
		xlsx.TextCell("Nguyên liệu", xlsx.StyleHeaderLeft),
		xlsx.TextCell("Loại", xlsx.StyleHeaderLeft),
		xlsx.TextCell("ĐVT", xlsx.StyleHeaderLeft),
		xlsx.TextCell("Tồn đầu kỳ", xlsx.StyleHeaderRight),
		xlsx.TextCell("Giá trị đầu kỳ", xlsx.StyleHeaderRight),
		xlsx.TextCell("Nhập kho", xlsx.StyleHeaderRight),
		xlsx.TextCell("Giá trị nhập", xlsx.StyleHeaderRight),
		xlsx.TextCell("Sản xuất vào", xlsx.StyleHeaderRight),
		xlsx.TextCell("Xuất sản xuất", xlsx.StyleHeaderRight),
		xlsx.TextCell("Xuất bán", xlsx.StyleHeaderRight),
		xlsx.TextCell("Giá vốn xuất bán", xlsx.StyleHeaderRight),
		xlsx.TextCell("Điều chỉnh", xlsx.StyleHeaderRight),
		xlsx.TextCell("Chênh lệch đối chiếu", xlsx.StyleHeaderRight),
		xlsx.TextCell("Tồn cuối kỳ", xlsx.StyleHeaderRight),
		xlsx.TextCell("Đơn giá hiện tại", xlsx.StyleHeaderRight),
		xlsx.TextCell("Giá trị cuối kỳ", xlsx.StyleHeaderRight),
		xlsx.TextCell("Trạng thái", xlsx.StyleHeaderLeft),
	)
	cs.freezeHere()

	for _, r := range sm.Rows {
		cs.addRow(
			xlsx.TextCell(r.Name, xlsx.StyleText),
			xlsx.TextCell(ingredientKindLabel(r.Kind), xlsx.StyleText),
			xlsx.TextCell(r.StockUnit, xlsx.StyleText),
			optFloatCell(r.OpeningQty, xlsx.StyleDecimal),
			optFloatCell(r.OpeningValueVND, xlsx.StyleVND),
			xlsx.FloatCell(r.ReceiptInQty, xlsx.StyleDecimal),
			xlsx.IntCell(r.ReceiptInValueVND, xlsx.StyleVND),
			xlsx.FloatCell(r.ProductionInQty, xlsx.StyleDecimal),
			xlsx.FloatCell(r.ProductionOutQty, xlsx.StyleDecimal),
			xlsx.FloatCell(r.SaleOutQty, xlsx.StyleDecimal),
			xlsx.FloatCell(r.SaleOutValueVND, xlsx.StyleVND),
			xlsx.FloatCell(r.AdjustmentNetQty, xlsx.StyleDecimal),
			xlsx.FloatCell(r.ReconciliationDeltaQty, xlsx.StyleDecimal),
			optFloatCell(r.ClosingQty, xlsx.StyleDecimal),
			optFloatCell(r.UnitCostVND, xlsx.StyleDecimal),
			optFloatCell(r.ClosingValueVND, xlsx.StyleVND),
			xlsx.TextCell(stockMovementStatus(r), xlsx.StyleText),
		)
	}
	cs.addRow(
		xlsx.TextCell("Tổng cộng", xlsx.StyleTotalText),
		xlsx.TextCell("", xlsx.StyleTotalText),
		xlsx.TextCell("", xlsx.StyleTotalText),
		xlsx.TextCell("", xlsx.StyleTotalText),
		xlsx.FloatCell(sm.Totals.OpeningValueVND, xlsx.StyleTotalVND),
		xlsx.TextCell("", xlsx.StyleTotalText),
		xlsx.IntCell(sm.Totals.ReceiptInValueVND, xlsx.StyleTotalVND),
		xlsx.TextCell("", xlsx.StyleTotalText),
		xlsx.TextCell("", xlsx.StyleTotalText),
		xlsx.TextCell("", xlsx.StyleTotalText),
		xlsx.FloatCell(sm.Totals.SaleOutValueVND, xlsx.StyleTotalVND),
		xlsx.TextCell("", xlsx.StyleTotalText),
		xlsx.TextCell("", xlsx.StyleTotalText),
		xlsx.TextCell("", xlsx.StyleTotalText),
		xlsx.TextCell("", xlsx.StyleTotalText),
		xlsx.FloatCell(sm.Totals.ClosingValueVND, xlsx.StyleTotalVND),
		xlsx.TextCell("", xlsx.StyleTotalText),
	)

	cs.addRow()
	cs.addRow(xlsx.TextCell("Tóm tắt chỉ số (KPI)", xlsx.StyleHeaderLeft))
	cs.addRow(xlsx.TextCell("Chỉ số", xlsx.StyleHeaderLeft), xlsx.TextCell("Giá trị", xlsx.StyleHeaderRight))
	cs.addRow(xlsx.TextCell("Tổng giá trị tồn đầu kỳ", xlsx.StyleText), xlsx.FloatCell(sm.Totals.OpeningValueVND, xlsx.StyleVND))
	cs.addRow(xlsx.TextCell("Tổng chi nhập kho", xlsx.StyleText), xlsx.IntCell(sm.Totals.ReceiptInValueVND, xlsx.StyleVND))
	cs.addRow(xlsx.TextCell("Tổng giá vốn xuất bán", xlsx.StyleText), xlsx.FloatCell(sm.Totals.SaleOutValueVND, xlsx.StyleVND))
	cs.addRow(xlsx.TextCell("Tổng giá trị tồn cuối kỳ", xlsx.StyleText), xlsx.FloatCell(sm.Totals.ClosingValueVND, xlsx.StyleVND))
	cs.addRow(xlsx.TextCell("Số NL đang theo dõi", xlsx.StyleText), xlsx.IntCell(sm.Totals.TrackedIngredientCount, xlsx.StyleVND))
	cs.addRow(xlsx.TextCell("Số NL tồn âm", xlsx.StyleText), xlsx.IntCell(sm.Totals.NegativeStockCount, xlsx.StyleVND))
	cs.addRow(xlsx.TextCell("Số NL chưa có đơn giá", xlsx.StyleText), xlsx.IntCell(sm.Totals.UncostedIngredientCount, xlsx.StyleVND))
	cs.addRow(xlsx.TextCell("Số NL có chênh lệch đối chiếu", xlsx.StyleText), xlsx.IntCell(sm.Totals.ReconciliationDeltaCount, xlsx.StyleVND))
}

func writeGrossProfitItemsSheet(
	wb *xlsx.Workbook,
	q ReportPeriodQuery,
	storeName string,
	exportedBy string,
	exportedAt time.Time,
	gp *GrossProfitResponse,
) {
	cs := newCountedSheet(wb, "Lai_Gop_Mon")
	notes := grossProfitNotes(gp)
	addInventorySheetBanner(cs, storeName, "BÁO CÁO LÃI GỘP THEO MÓN", q, exportedBy, exportedAt, notes, gp.DisabledIntervals)

	cs.addRow(
		xlsx.TextCell("Món", xlsx.StyleHeaderLeft),
		xlsx.TextCell("Size", xlsx.StyleHeaderLeft),
		xlsx.TextCell("Số phần", xlsx.StyleHeaderRight),
		xlsx.TextCell("Doanh thu", xlsx.StyleHeaderRight),
		xlsx.TextCell("Giá vốn", xlsx.StyleHeaderRight),
		xlsx.TextCell("Lãi gộp", xlsx.StyleHeaderRight),
		xlsx.TextCell("Tỷ suất %", xlsx.StyleHeaderRight),
		xlsx.TextCell("Hao hụt pha chế", xlsx.StyleHeaderRight),
	)
	cs.freezeHere()

	for _, item := range gp.Items {
		if len(item.Sizes) == 0 {
			addGrossProfitItemRow(cs, item.ItemName, "Mặc định", item.Figures)
			continue
		}
		for _, sz := range item.Sizes {
			sizeLabel := "Mặc định"
			if sz.SizeName != nil && strings.TrimSpace(*sz.SizeName) != "" {
				sizeLabel = *sz.SizeName
			}
			addGrossProfitItemRow(cs, item.ItemName, sizeLabel, sz.Figures)
		}
	}
	cs.addRow(
		xlsx.TextCell("Tổng cộng", xlsx.StyleTotalText),
		xlsx.TextCell("", xlsx.StyleTotalText),
		xlsx.IntCell(int64(gp.Totals.Units), xlsx.StyleTotalVND),
		xlsx.IntCell(gp.Totals.RevenueVND, xlsx.StyleTotalVND),
		xlsx.FloatCell(gp.Totals.CostVND, xlsx.StyleTotalVND),
		xlsx.FloatCell(gp.Totals.GrossProfitVND, xlsx.StyleTotalVND),
		xlsx.PctCell(gp.Totals.GrossMarginPct, xlsx.StyleTotalPct),
		xlsx.FloatCell(gp.Totals.WasteCostVND, xlsx.StyleTotalVND),
	)

	cs.addRow()
	cs.addRow(xlsx.TextCell("Tóm tắt chỉ số (KPI)", xlsx.StyleHeaderLeft))
	cs.addRow(xlsx.TextCell("Chỉ số", xlsx.StyleHeaderLeft), xlsx.TextCell("Giá trị", xlsx.StyleHeaderRight))
	cs.addRow(xlsx.TextCell("Doanh thu", xlsx.StyleText), xlsx.IntCell(gp.Totals.RevenueVND, xlsx.StyleVND))
	cs.addRow(xlsx.TextCell("Giá vốn", xlsx.StyleText), xlsx.FloatCell(gp.Totals.CostVND, xlsx.StyleVND))
	cs.addRow(xlsx.TextCell("Lãi gộp", xlsx.StyleText), xlsx.FloatCell(gp.Totals.GrossProfitVND, xlsx.StyleVND))
	cs.addRow(xlsx.TextCell("Tỷ suất lãi gộp", xlsx.StyleText), xlsx.PctCell(gp.Totals.GrossMarginPct, xlsx.StylePct))
	cs.addRow(xlsx.TextCell("Hao hụt pha chế", xlsx.StyleText), xlsx.FloatCell(gp.Totals.WasteCostVND, xlsx.StyleVND))
	cs.addRow(xlsx.TextCell("Số phần đã bán", xlsx.StyleText), xlsx.IntCell(int64(gp.Totals.Units), xlsx.StyleVND))
	cs.addRow(xlsx.TextCell("Chưa tính đủ giá vốn", xlsx.StyleText), xlsx.IntCell(int64(gp.Totals.UnitsCostNone+gp.Totals.UnitsCostPartial), xlsx.StyleVND))
}

func addGrossProfitItemRow(cs *countedSheet, itemName, sizeLabel string, f GrossProfitFigures) {
	cs.addRow(
		xlsx.TextCell(itemName, xlsx.StyleText),
		xlsx.TextCell(sizeLabel, xlsx.StyleText),
		xlsx.IntCell(int64(f.Units), xlsx.StyleVND),
		xlsx.IntCell(f.RevenueVND, xlsx.StyleVND),
		xlsx.FloatCell(f.CostVND, xlsx.StyleVND),
		xlsx.FloatCell(f.GrossProfitVND, xlsx.StyleVND),
		xlsx.PctCell(f.GrossMarginPct, xlsx.StylePct),
		xlsx.FloatCell(f.WasteCostVND, xlsx.StyleVND),
	)
}

func writeGrossProfitDailySheet(
	wb *xlsx.Workbook,
	q ReportPeriodQuery,
	storeName string,
	exportedBy string,
	exportedAt time.Time,
	gp *GrossProfitResponse,
) {
	cs := newCountedSheet(wb, "Lai_Gop_Ngay")
	notes := grossProfitNotes(gp)
	addInventorySheetBanner(cs, storeName, "BÁO CÁO LÃI GỘP THEO NGÀY", q, exportedBy, exportedAt, notes, gp.DisabledIntervals)

	cs.addRow(
		xlsx.TextCell("Ngày", xlsx.StyleHeaderLeft),
		xlsx.TextCell("Số phần", xlsx.StyleHeaderRight),
		xlsx.TextCell("Doanh thu", xlsx.StyleHeaderRight),
		xlsx.TextCell("Giá vốn", xlsx.StyleHeaderRight),
		xlsx.TextCell("Lãi gộp", xlsx.StyleHeaderRight),
		xlsx.TextCell("Tỷ suất %", xlsx.StyleHeaderRight),
		xlsx.TextCell("Hao hụt pha chế", xlsx.StyleHeaderRight),
	)
	cs.freezeHere()

	for _, d := range gp.Days {
		cs.addRow(
			xlsx.TextCell(d.Date, xlsx.StyleText),
			xlsx.IntCell(int64(d.Figures.Units), xlsx.StyleVND),
			xlsx.IntCell(d.Figures.RevenueVND, xlsx.StyleVND),
			xlsx.FloatCell(d.Figures.CostVND, xlsx.StyleVND),
			xlsx.FloatCell(d.Figures.GrossProfitVND, xlsx.StyleVND),
			xlsx.PctCell(d.Figures.GrossMarginPct, xlsx.StylePct),
			xlsx.FloatCell(d.Figures.WasteCostVND, xlsx.StyleVND),
		)
	}
	cs.addRow(
		xlsx.TextCell("Tổng cộng", xlsx.StyleTotalText),
		xlsx.IntCell(int64(gp.Totals.Units), xlsx.StyleTotalVND),
		xlsx.IntCell(gp.Totals.RevenueVND, xlsx.StyleTotalVND),
		xlsx.FloatCell(gp.Totals.CostVND, xlsx.StyleTotalVND),
		xlsx.FloatCell(gp.Totals.GrossProfitVND, xlsx.StyleTotalVND),
		xlsx.PctCell(gp.Totals.GrossMarginPct, xlsx.StyleTotalPct),
		xlsx.FloatCell(gp.Totals.WasteCostVND, xlsx.StyleTotalVND),
	)
}

func grossProfitNotes(gp *GrossProfitResponse) []string {
	notes := []string{
		"Lưu ý: Số liệu quản trị — doanh thu chưa trừ hoàn tiền (Refund), không thay thế đối soát ca.",
	}
	if gp.Totals.UnitsCostNone > 0 || gp.Totals.UnitsCostPartial > 0 {
		notes = append(notes, fmt.Sprintf("Lưu ý: Có %d phần chưa có giá vốn và %d phần chỉ có giá vốn một phần.", gp.Totals.UnitsCostNone, gp.Totals.UnitsCostPartial))
	}
	return notes
}

func writePurchasingSheet(
	wb *xlsx.Workbook,
	q ReportPeriodQuery,
	storeName string,
	exportedBy string,
	exportedAt time.Time,
	pu *PurchasingReportResponse,
) {
	cs := newCountedSheet(wb, "Chi_Phi_Nhap")
	var notes []string
	if pu.Summary.VoidedReceiptCount > 0 {
		notes = append(notes, fmt.Sprintf("Lưu ý: Có %d phiếu nhập đã hủy (tổng %d VND) không được cộng vào tổng chi nhập hàng.", pu.Summary.VoidedReceiptCount, pu.Summary.VoidedAmountVND))
	}
	addInventorySheetBanner(cs, storeName, "BÁO CÁO CHI PHÍ NHẬP HÀNG", q, exportedBy, exportedAt, notes, pu.DisabledIntervals)
	cs.freezeHere()

	cs.addRow(xlsx.TextCell("Tóm tắt chỉ số (KPI)", xlsx.StyleHeaderLeft))
	cs.addRow(xlsx.TextCell("Chỉ số", xlsx.StyleHeaderLeft), xlsx.TextCell("Giá trị", xlsx.StyleHeaderRight))
	cs.addRow(xlsx.TextCell("Tổng chi nhập hàng", xlsx.StyleText), xlsx.IntCell(pu.Summary.TotalSpendVND, xlsx.StyleVND))
	cs.addRow(xlsx.TextCell("Số phiếu nhập", xlsx.StyleText), xlsx.IntCell(pu.Summary.ReceiptCount, xlsx.StyleVND))
	cs.addRow(xlsx.TextCell("Số dòng nhập", xlsx.StyleText), xlsx.IntCell(pu.Summary.LineCount, xlsx.StyleVND))
	cs.addRow(xlsx.TextCell("Số NL đã nhập", xlsx.StyleText), xlsx.IntCell(pu.Summary.UniqueIngredients, xlsx.StyleVND))
	cs.addRow(xlsx.TextCell("Giá trị TB / phiếu", xlsx.StyleText), xlsx.IntCell(pu.Summary.AvgReceiptVND, xlsx.StyleVND))
	cs.addRow(xlsx.TextCell("Số phiếu đã hủy (không tính)", xlsx.StyleText), xlsx.IntCell(pu.Summary.VoidedReceiptCount, xlsx.StyleVND))
	cs.addRow(xlsx.TextCell("Giá trị phiếu đã hủy (VND)", xlsx.StyleText), xlsx.IntCell(pu.Summary.VoidedAmountVND, xlsx.StyleVND))
	cs.addRow()

	cs.addRow(xlsx.TextCell("Chi phí nhập theo nguyên liệu", xlsx.StyleHeaderLeft))
	cs.addRow(
		xlsx.TextCell("Nguyên liệu", xlsx.StyleHeaderLeft),
		xlsx.TextCell("ĐVT", xlsx.StyleHeaderLeft),
		xlsx.TextCell("Số phiếu", xlsx.StyleHeaderRight),
		xlsx.TextCell("Lượng nhập", xlsx.StyleHeaderRight),
		xlsx.TextCell("Tổng chi", xlsx.StyleHeaderRight),
		xlsx.TextCell("Tỷ trọng %", xlsx.StyleHeaderRight),
		xlsx.TextCell("Giá BQ kỳ", xlsx.StyleHeaderRight),
		xlsx.TextCell("Giá thấp nhất", xlsx.StyleHeaderRight),
		xlsx.TextCell("Giá cao nhất", xlsx.StyleHeaderRight),
		xlsx.TextCell("Giá gần nhất", xlsx.StyleHeaderRight),
		xlsx.TextCell("Giá kỳ trước", xlsx.StyleHeaderRight),
		xlsx.TextCell("Biến động %", xlsx.StyleHeaderRight),
	)
	for _, r := range pu.Ingredients {
		cs.addRow(
			xlsx.TextCell(r.IngredientName, xlsx.StyleText),
			xlsx.TextCell(r.StockUnit, xlsx.StyleText),
			xlsx.IntCell(r.ReceiptCount, xlsx.StyleVND),
			xlsx.FloatCell(r.TotalStockQty, xlsx.StyleDecimal),
			xlsx.IntCell(r.TotalSpendVND, xlsx.StyleVND),
			xlsx.PctCell(r.SpendSharePct, xlsx.StylePct),
			xlsx.FloatCell(r.AvgUnitCostVND, xlsx.StyleDecimal),
			xlsx.FloatCell(r.MinUnitCostVND, xlsx.StyleDecimal),
			xlsx.FloatCell(r.MaxUnitCostVND, xlsx.StyleDecimal),
			xlsx.FloatCell(r.LatestUnitCostVND, xlsx.StyleDecimal),
			optFloatCell(r.PrevUnitCostVND, xlsx.StyleDecimal),
			xlsx.PctCell(r.PriceChangePct, xlsx.StylePct),
		)
	}
	var totalShare *float64
	if pu.Summary.TotalSpendVND > 0 {
		v := 100.0
		totalShare = &v
	}
	cs.addRow(
		xlsx.TextCell("Tổng cộng", xlsx.StyleTotalText),
		xlsx.TextCell("", xlsx.StyleTotalText),
		xlsx.IntCell(pu.Summary.ReceiptCount, xlsx.StyleTotalVND),
		xlsx.TextCell("", xlsx.StyleTotalText),
		xlsx.IntCell(pu.Summary.TotalSpendVND, xlsx.StyleTotalVND),
		xlsx.PctCell(totalShare, xlsx.StyleTotalPct),
		xlsx.TextCell("", xlsx.StyleTotalText),
		xlsx.TextCell("", xlsx.StyleTotalText),
		xlsx.TextCell("", xlsx.StyleTotalText),
		xlsx.TextCell("", xlsx.StyleTotalText),
		xlsx.TextCell("", xlsx.StyleTotalText),
		xlsx.TextCell("", xlsx.StyleTotalText),
	)
	cs.addRow()

	cs.addRow(xlsx.TextCell("Chi phí nhập theo ngày", xlsx.StyleHeaderLeft))
	cs.addRow(
		xlsx.TextCell("Ngày", xlsx.StyleHeaderLeft),
		xlsx.TextCell("Số phiếu", xlsx.StyleHeaderRight),
		xlsx.TextCell("Tổng chi", xlsx.StyleHeaderRight),
	)
	var dayReceipts, daySpend int64
	for _, d := range pu.Daily {
		dayReceipts += d.ReceiptCount
		daySpend += d.SpendVND
		cs.addRow(
			xlsx.TextCell(d.Date, xlsx.StyleText),
			xlsx.IntCell(d.ReceiptCount, xlsx.StyleVND),
			xlsx.IntCell(d.SpendVND, xlsx.StyleVND),
		)
	}
	cs.addRow(
		xlsx.TextCell("Tổng cộng", xlsx.StyleTotalText),
		xlsx.IntCell(dayReceipts, xlsx.StyleTotalVND),
		xlsx.IntCell(daySpend, xlsx.StyleTotalVND),
	)
}

func writeShrinkageSheet(
	wb *xlsx.Workbook,
	q ReportPeriodQuery,
	storeName string,
	exportedBy string,
	exportedAt time.Time,
	sh *ShrinkageReportResponse,
) {
	cs := newCountedSheet(wb, "Hao_Hut_Kiem_Ke")
	loc := periodLocation(q.TZOffsetMinutes)
	notes := []string{
		"Lưu ý: Hao hụt pha chế dùng giá vốn thực ghi nhận; hư hỏng/hết hạn/kiểm kê ước tính theo đơn giá hiện tại.",
	}
	if sh.AdjustmentsTruncated {
		notes = append(notes, fmt.Sprintf("Lưu ý: Nhật ký điều chỉnh chỉ hiển thị tối đa %d dòng gần nhất (tổng %d lượt điều chỉnh trong kỳ).", maxShrinkageAdjustmentLog, sh.Summary.AdjustmentEntryCount))
	}
	addInventorySheetBanner(cs, storeName, "BÁO CÁO HAO HỤT & KIỂM KÊ KHO", q, exportedBy, exportedAt, notes, sh.DisabledIntervals)
	cs.freezeHere()

	cs.addRow(xlsx.TextCell("Tóm tắt chỉ số (KPI)", xlsx.StyleHeaderLeft))
	cs.addRow(xlsx.TextCell("Chỉ số", xlsx.StyleHeaderLeft), xlsx.TextCell("Giá trị", xlsx.StyleHeaderRight))
	cs.addRow(xlsx.TextCell("Tổng giá trị hao hụt", xlsx.StyleText), xlsx.FloatCell(sh.Summary.TotalLossValueVND, xlsx.StyleVND))
	cs.addRow(xlsx.TextCell("Hao hụt pha chế", xlsx.StyleText), xlsx.FloatCell(sh.Summary.BrewWasteCostVND, xlsx.StyleVND))
	cs.addRow(xlsx.TextCell("Số phần pha hỏng", xlsx.StyleText), xlsx.IntCell(sh.Summary.WastedUnitCount, xlsx.StyleVND))
	cs.addRow(xlsx.TextCell("Hư hỏng", xlsx.StyleText), xlsx.FloatCell(sh.Summary.DamagedLossValueVND, xlsx.StyleVND))
	cs.addRow(xlsx.TextCell("Hết hạn", xlsx.StyleText), xlsx.FloatCell(sh.Summary.ExpiredLossValueVND, xlsx.StyleVND))
	cs.addRow(xlsx.TextCell("Chênh lệch kiểm kê / khác", xlsx.StyleText), xlsx.FloatCell(sh.Summary.OtherLossValueVND, xlsx.StyleVND))
	cs.addRow(xlsx.TextCell("Điều chỉnh tăng (thừa)", xlsx.StyleText), xlsx.FloatCell(sh.Summary.AdjustmentGainValueVND, xlsx.StyleVND))
	cs.addRow(xlsx.TextCell("Số dòng chưa có đơn giá", xlsx.StyleText), xlsx.IntCell(sh.Summary.UncostedEntriesCount, xlsx.StyleVND))
	cs.addRow()

	cs.addRow(xlsx.TextCell("Tổng hợp theo lý do", xlsx.StyleHeaderLeft))
	cs.addRow(
		xlsx.TextCell("Lý do", xlsx.StyleHeaderLeft),
		xlsx.TextCell("Số lượt", xlsx.StyleHeaderRight),
		xlsx.TextCell("Số lượt giảm", xlsx.StyleHeaderRight),
		xlsx.TextCell("Số lượt tăng", xlsx.StyleHeaderRight),
		xlsx.TextCell("Giá trị hao hụt", xlsx.StyleHeaderRight),
		xlsx.TextCell("Giá trị tăng", xlsx.StyleHeaderRight),
		xlsx.TextCell("Giá trị ròng", xlsx.StyleHeaderRight),
		xlsx.TextCell("Chưa có đơn giá", xlsx.StyleHeaderRight),
	)
	var rEntries, rNeg, rPos, rUncosted int64
	var rLoss, rGain, rNet float64
	for _, r := range sh.ByReason {
		rEntries += r.EntryCount
		rNeg += r.NegativeCount
		rPos += r.PositiveCount
		rLoss += r.LossValueVND
		rGain += r.GainValueVND
		rNet += r.NetValueVND
		rUncosted += r.UncostedCount
		cs.addRow(
			xlsx.TextCell(shrinkageReasonLabel(r.Reason), xlsx.StyleText),
			xlsx.IntCell(r.EntryCount, xlsx.StyleVND),
			xlsx.IntCell(r.NegativeCount, xlsx.StyleVND),
			xlsx.IntCell(r.PositiveCount, xlsx.StyleVND),
			xlsx.FloatCell(r.LossValueVND, xlsx.StyleVND),
			xlsx.FloatCell(r.GainValueVND, xlsx.StyleVND),
			xlsx.FloatCell(r.NetValueVND, xlsx.StyleVND),
			xlsx.IntCell(r.UncostedCount, xlsx.StyleVND),
		)
	}
	cs.addRow(
		xlsx.TextCell("Tổng cộng", xlsx.StyleTotalText),
		xlsx.IntCell(rEntries, xlsx.StyleTotalVND),
		xlsx.IntCell(rNeg, xlsx.StyleTotalVND),
		xlsx.IntCell(rPos, xlsx.StyleTotalVND),
		xlsx.FloatCell(cleanZero(Round2(rLoss)), xlsx.StyleTotalVND),
		xlsx.FloatCell(cleanZero(Round2(rGain)), xlsx.StyleTotalVND),
		xlsx.FloatCell(cleanZero(Round2(rNet)), xlsx.StyleTotalVND),
		xlsx.IntCell(rUncosted, xlsx.StyleTotalVND),
	)
	cs.addRow()

	cs.addRow(xlsx.TextCell("Tổng hợp theo nguyên liệu", xlsx.StyleHeaderLeft))
	cs.addRow(
		xlsx.TextCell("Nguyên liệu", xlsx.StyleHeaderLeft),
		xlsx.TextCell("ĐVT", xlsx.StyleHeaderLeft),
		xlsx.TextCell("Đơn giá hiện tại", xlsx.StyleHeaderRight),
		xlsx.TextCell("SL pha hỏng", xlsx.StyleHeaderRight),
		xlsx.TextCell("Giá trị pha hỏng", xlsx.StyleHeaderRight),
		xlsx.TextCell("SL hư hỏng", xlsx.StyleHeaderRight),
		xlsx.TextCell("SL hết hạn", xlsx.StyleHeaderRight),
		xlsx.TextCell("SL hao hụt khác", xlsx.StyleHeaderRight),
		xlsx.TextCell("SL điều chỉnh tăng", xlsx.StyleHeaderRight),
		xlsx.TextCell("Giá trị hao hụt ĐC", xlsx.StyleHeaderRight),
		xlsx.TextCell("Giá trị tăng ĐC", xlsx.StyleHeaderRight),
		xlsx.TextCell("Tổng hao hụt", xlsx.StyleHeaderRight),
	)
	var ingBrewCost, ingAdjLoss, ingAdjGain, ingTotalLoss float64
	for _, r := range sh.ByIngredient {
		ingBrewCost += r.BrewWasteCostVND
		ingAdjLoss += r.AdjustmentLossValueVND
		ingAdjGain += r.AdjustmentGainValueVND
		ingTotalLoss += r.TotalLossValueVND
		cs.addRow(
			xlsx.TextCell(r.IngredientName, xlsx.StyleText),
			xlsx.TextCell(r.StockUnit, xlsx.StyleText),
			optFloatCell(r.UnitCostVND, xlsx.StyleDecimal),
			xlsx.FloatCell(r.BrewWasteQty, xlsx.StyleDecimal),
			xlsx.FloatCell(r.BrewWasteCostVND, xlsx.StyleVND),
			xlsx.FloatCell(r.DamagedQty, xlsx.StyleDecimal),
			xlsx.FloatCell(r.ExpiredQty, xlsx.StyleDecimal),
			xlsx.FloatCell(r.OtherLossQty, xlsx.StyleDecimal),
			xlsx.FloatCell(r.GainQty, xlsx.StyleDecimal),
			xlsx.FloatCell(r.AdjustmentLossValueVND, xlsx.StyleVND),
			xlsx.FloatCell(r.AdjustmentGainValueVND, xlsx.StyleVND),
			xlsx.FloatCell(r.TotalLossValueVND, xlsx.StyleVND),
		)
	}
	cs.addRow(
		xlsx.TextCell("Tổng cộng", xlsx.StyleTotalText),
		xlsx.TextCell("", xlsx.StyleTotalText),
		xlsx.TextCell("", xlsx.StyleTotalText),
		xlsx.TextCell("", xlsx.StyleTotalText),
		xlsx.FloatCell(cleanZero(Round2(ingBrewCost)), xlsx.StyleTotalVND),
		xlsx.TextCell("", xlsx.StyleTotalText),
		xlsx.TextCell("", xlsx.StyleTotalText),
		xlsx.TextCell("", xlsx.StyleTotalText),
		xlsx.TextCell("", xlsx.StyleTotalText),
		xlsx.FloatCell(cleanZero(Round2(ingAdjLoss)), xlsx.StyleTotalVND),
		xlsx.FloatCell(cleanZero(Round2(ingAdjGain)), xlsx.StyleTotalVND),
		xlsx.FloatCell(cleanZero(Round2(ingTotalLoss)), xlsx.StyleTotalVND),
	)
	cs.addRow()

	cs.addRow(xlsx.TextCell("Nhật ký điều chỉnh tồn kho", xlsx.StyleHeaderLeft))
	cs.addRow(
		xlsx.TextCell("Thời điểm", xlsx.StyleHeaderLeft),
		xlsx.TextCell("Nguyên liệu", xlsx.StyleHeaderLeft),
		xlsx.TextCell("ĐVT", xlsx.StyleHeaderLeft),
		xlsx.TextCell("Kiểu", xlsx.StyleHeaderLeft),
		xlsx.TextCell("Lý do", xlsx.StyleHeaderLeft),
		xlsx.TextCell("Chênh lệch", xlsx.StyleHeaderRight),
		xlsx.TextCell("Giá trị ước tính", xlsx.StyleHeaderRight),
		xlsx.TextCell("Người thực hiện", xlsx.StyleHeaderLeft),
		xlsx.TextCell("Ghi chú", xlsx.StyleHeaderLeft),
	)
	for _, a := range sh.Adjustments {
		noteText := ""
		if a.Note != nil {
			noteText = *a.Note
		}
		cs.addRow(
			xlsx.TextCell(a.RecordedAt.In(loc).Format("2006-01-02 15:04"), xlsx.StyleText),
			xlsx.TextCell(a.IngredientName, xlsx.StyleText),
			xlsx.TextCell(a.StockUnit, xlsx.StyleText),
			xlsx.TextCell(adjustmentModeLabel(a.Mode), xlsx.StyleText),
			xlsx.TextCell(shrinkageReasonLabel(a.Reason), xlsx.StyleText),
			xlsx.FloatCell(a.StockDelta, xlsx.StyleDecimal),
			optFloatCell(a.EstimatedValueVND, xlsx.StyleVND),
			xlsx.TextCell(a.ActorName, xlsx.StyleText),
			xlsx.TextCell(noteText, xlsx.StyleText),
		)
	}
	if sh.AdjustmentsTruncated {
		cs.addRow(xlsx.TextCell(
			fmt.Sprintf("Lưu ý: Nhật ký bị cắt bớt — chỉ hiển thị %d/%d dòng điều chỉnh gần nhất (tối đa %d dòng).",
				len(sh.Adjustments), sh.Summary.AdjustmentEntryCount, maxShrinkageAdjustmentLog),
			xlsx.StyleMeta,
		))
	}
}

func ingredientKindLabel(kind string) string {
	switch kind {
	case KindRaw:
		return "Nguyên liệu thô"
	case KindPrepared:
		return "Bán thành phẩm"
	default:
		return kind
	}
}

func stockMovementStatus(r StockMovementRow) string {
	var tags []string
	if r.Retired {
		tags = append(tags, "Ngừng dùng")
	}
	if r.ClosingNegative {
		tags = append(tags, "Tồn âm")
	}
	if r.UnitCostVND == nil &&
		((r.OpeningQty != nil && *r.OpeningQty > 0) ||
			(r.ClosingQty != nil && *r.ClosingQty > 0) ||
			r.HasActivity) {
		tags = append(tags, "Chưa có giá")
	}
	if r.FeatureGap {
		tags = append(tags, "Thiếu dữ liệu theo dõi")
	}
	if r.BaselineResetCount > 0 {
		tags = append(tags, "Đặt lại tồn")
	}
	if len(tags) == 0 {
		return "Bình thường"
	}
	return strings.Join(tags, "; ")
}

func shrinkageReasonLabel(reason string) string {
	switch reason {
	case shrinkageReasonWasted:
		return "Hao hụt pha chế"
	case ReasonDamaged:
		return "Hư hỏng"
	case ReasonExpired:
		return "Hết hạn"
	case ReasonCorrection:
		return "Chênh lệch kiểm kê"
	case ReasonOther:
		return "Khác"
	default:
		return reason
	}
}

func adjustmentModeLabel(mode string) string {
	switch mode {
	case ModeDelta:
		return "Điều chỉnh (±)"
	case ModeSet:
		return "Đặt lại tồn"
	default:
		return mode
	}
}
