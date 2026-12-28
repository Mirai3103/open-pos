package reports

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/period"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/xlsx"
	"github.com/Mirai3103/open-pos/apps/server/internal/response"
)

// ExportSection selects which sheets ExportXLSX includes in the workbook.
type ExportSection string

const (
	ExportAll        ExportSection = "all"
	ExportOverview   ExportSection = "overview"
	ExportProducts   ExportSection = "products"
	ExportShifts     ExportSection = "shifts"
	ExportOperations ExportSection = "operations"
	ExportPromotions ExportSection = "promotions"
)

// ParseExportSection validates and normalizes the export section query value.
// An empty string defaults to ExportAll.
func ParseExportSection(raw string) (ExportSection, error) {
	switch strings.TrimSpace(strings.ToLower(raw)) {
	case "", string(ExportAll):
		return ExportAll, nil
	case string(ExportOverview):
		return ExportOverview, nil
	case string(ExportProducts):
		return ExportProducts, nil
	case string(ExportShifts):
		return ExportShifts, nil
	case string(ExportOperations):
		return ExportOperations, nil
	case string(ExportPromotions):
		return ExportPromotions, nil
	default:
		return "", fmt.Errorf("%w: unsupported export section %q", response.ErrInvalid, raw)
	}
}

type exportPayload struct {
	store      HandoverStoreInfo
	overview   *OverviewReportResponse
	products   *ProductsReportResponse
	shifts     *ShiftsReportResponse
	operations *OperationsReportResponse
	promotions *PromotionsReportResponse
}

// ExportXLSX generates a formatted multi-sheet (or single-section) .xlsx
// workbook from one consistent repeatable-read snapshot.
func (r *Reads) ExportXLSX(
	ctx context.Context,
	actor Actor,
	raw period.Raw,
	rawSection string,
	exportedBy string,
) (filename string, data []byte, err error) {
	now := time.Now().UTC()
	data, err = executePeriodRead(ctx, r.runner, actor, OpExportXLSX, raw, func(queries *sqlc.Queries, q PeriodQuery) ([]byte, error) {
		filename = exportFilename(q)
		parsedSection, err := ParseExportSection(rawSection)
		if err != nil {
			return nil, err
		}

		resolvedExportedBy := strings.TrimSpace(exportedBy)
		if resolvedExportedBy == "" {
			staff, err := queries.GetStaffSummary(ctx, actor.StaffID)
			if err != nil {
				return nil, fmt.Errorf("export load actor summary: %w", err)
			}
			resolvedExportedBy = staff.DisplayName
		}

		storeRow, err := queries.ReportsGetStoreProfileForHandover(ctx)
		if err != nil {
			return nil, fmt.Errorf("export load store profile: %w", err)
		}
		payload := exportPayload{
			store: HandoverStoreInfo{
				StoreName: storeRow.StoreName,
				Address:   storeRow.Address,
				Hotline:   storeRow.Hotline,
			},
		}

		if parsedSection == ExportAll || parsedSection == ExportOverview {
			ov, err := loadOverview(ctx, queries, q, now)
			if err != nil {
				return nil, err
			}
			payload.overview = &ov
		}
		if parsedSection == ExportAll || parsedSection == ExportProducts {
			pr, err := loadProducts(ctx, queries, q)
			if err != nil {
				return nil, err
			}
			payload.products = &pr
		}
		if parsedSection == ExportAll || parsedSection == ExportShifts {
			sh, err := loadShifts(ctx, queries, q)
			if err != nil {
				return nil, err
			}
			payload.shifts = &sh
		}
		if parsedSection == ExportAll || parsedSection == ExportOperations {
			op, err := loadOperations(ctx, queries, q)
			if err != nil {
				return nil, err
			}
			payload.operations = &op
		}
		if parsedSection == ExportAll || parsedSection == ExportPromotions {
			promo, err := loadPromotions(ctx, queries, q)
			if err != nil {
				return nil, err
			}
			payload.promotions = &promo
		}

		wb := buildExportWorkbook(q, parsedSection, resolvedExportedBy, now, payload)
		var buf bytes.Buffer
		if err := wb.Encode(&buf); err != nil {
			return nil, fmt.Errorf("encode xlsx workbook: %w", err)
		}
		return buf.Bytes(), nil
	})
	if err != nil {
		return "", nil, err
	}
	return filename, data, nil
}

func exportFilename(q PeriodQuery) string {
	days := q.DayKeys()
	if len(days) == 0 {
		return "bao-cao-kinh-doanh.xlsx"
	}
	return fmt.Sprintf("bao-cao-kinh-doanh-%s_%s.xlsx", days[0], days[len(days)-1])
}

func buildExportWorkbook(
	q PeriodQuery,
	section ExportSection,
	exportedBy string,
	exportedAt time.Time,
	payload exportPayload,
) *xlsx.Workbook {
	wb := xlsx.NewWorkbook()
	if (section == ExportAll || section == ExportOverview) && payload.overview != nil {
		writeOverviewSheet(wb, q, exportedBy, exportedAt, payload.store, payload.overview)
		writeDailySheet(wb, q, exportedBy, exportedAt, payload.store, payload.overview)
		writeHourlySheet(wb, q, exportedBy, exportedAt, payload.store, payload.overview)
	}
	if (section == ExportAll || section == ExportProducts) && payload.products != nil {
		writeProductsSheet(wb, q, exportedBy, exportedAt, payload.store, payload.products)
	}
	if (section == ExportAll || section == ExportShifts) && payload.shifts != nil {
		writeShiftsSheet(wb, q, exportedBy, exportedAt, payload.store, payload.shifts)
	}
	if (section == ExportAll || section == ExportOperations) && payload.operations != nil {
		writeOperationsSheet(wb, q, exportedBy, exportedAt, payload.store, payload.operations)
	}
	if (section == ExportAll || section == ExportPromotions) && payload.promotions != nil {
		writePromotionsSheet(wb, q, exportedBy, exportedAt, payload.store, payload.promotions)
	}
	return wb
}

func addSheetBanner(
	s *xlsx.Sheet,
	store HandoverStoreInfo,
	title string,
	q PeriodQuery,
	exportedBy string,
	exportedAt time.Time,
) {
	days := q.DayKeys()
	periodLabel := ""
	if len(days) > 0 {
		periodLabel = fmt.Sprintf("%s – %s", days[0], days[len(days)-1])
	}
	storeName := store.StoreName
	if storeName == "" {
		storeName = "Open POS"
	}
	loc := q.Location()
	s.AddRow(xlsx.TextCell(storeName, xlsx.StyleTitle))
	s.AddRow(xlsx.TextCell(title, xlsx.StyleTitle))
	s.AddRow(xlsx.TextCell(fmt.Sprintf("Kỳ báo cáo: %s (%s)", periodLabel, formatTZOffset(q.TZOffsetMinutes)), xlsx.StyleMeta))
	s.AddRow(xlsx.TextCell(fmt.Sprintf("Xuất bởi: %s | Thời điểm xuất: %s", exportedBy, exportedAt.In(loc).Format("2006-01-02 15:04:05")), xlsx.StyleMeta))
	s.AddRow()
}

func formatTZOffset(minutes int) string {
	sign := "+"
	if minutes < 0 {
		sign = "-"
		minutes = -minutes
	}
	return fmt.Sprintf("UTC%s%02d:%02d", sign, minutes/60, minutes%60)
}

func optInt64Cell(v *int64, style xlsx.StyleID) xlsx.Cell {
	if v == nil {
		return xlsx.TextCell("—", style)
	}
	return xlsx.IntCell(*v, style)
}

func optFloatCell(v *float64, style xlsx.StyleID) xlsx.Cell {
	if v == nil {
		return xlsx.TextCell("—", style)
	}
	return xlsx.FloatCell(*v, style)
}

func writeOverviewSheet(
	wb *xlsx.Workbook,
	q PeriodQuery,
	exportedBy string,
	exportedAt time.Time,
	store HandoverStoreInfo,
	ov *OverviewReportResponse,
) {
	s := wb.AddSheet("Tong quan")
	addSheetBanner(s, store, "Báo cáo tổng quan & doanh thu", q, exportedBy, exportedAt)
	s.SetFreezeRow(5)

	prevColHeader := "Kỳ trước"
	if ov.PreviousPeriodPartial {
		prevColHeader = "Cùng kỳ trước (đến hiện tại)"
	}
	s.AddRow(xlsx.TextCell("Tóm tắt chỉ số (KPI)", xlsx.StyleHeaderLeft))
	s.AddRow(
		xlsx.TextCell("Chỉ số", xlsx.StyleHeaderLeft),
		xlsx.TextCell("Kỳ này", xlsx.StyleHeaderRight),
		xlsx.TextCell(prevColHeader, xlsx.StyleHeaderRight),
	)
	s.AddRow(xlsx.TextCell("Số đơn hoàn tất", xlsx.StyleText), xlsx.IntCell(ov.Totals.CompletedSalesCount, xlsx.StyleVND), xlsx.IntCell(ov.PreviousTotals.CompletedSalesCount, xlsx.StyleVND))
	s.AddRow(xlsx.TextCell("Số món bán ra", xlsx.StyleText), xlsx.IntCell(ov.Totals.UnitsSold, xlsx.StyleVND), xlsx.IntCell(ov.PreviousTotals.UnitsSold, xlsx.StyleVND))
	s.AddRow(xlsx.TextCell("Doanh thu gộp (VND)", xlsx.StyleText), xlsx.IntCell(ov.Totals.GrossSalesVND, xlsx.StyleVND), xlsx.IntCell(ov.PreviousTotals.GrossSalesVND, xlsx.StyleVND))
	s.AddRow(xlsx.TextCell("Giảm giá (VND)", xlsx.StyleText), xlsx.IntCell(ov.Totals.DiscountVND, xlsx.StyleVND), xlsx.IntCell(ov.PreviousTotals.DiscountVND, xlsx.StyleVND))
	s.AddRow(xlsx.TextCell("Miễn phí / Comp (VND)", xlsx.StyleText), xlsx.IntCell(ov.Totals.CompVND, xlsx.StyleVND), xlsx.IntCell(ov.PreviousTotals.CompVND, xlsx.StyleVND))
	s.AddRow(xlsx.TextCell("Hủy trước pha chế (VND)", xlsx.StyleText), xlsx.IntCell(ov.Totals.CancelledVND, xlsx.StyleVND), xlsx.IntCell(ov.PreviousTotals.CancelledVND, xlsx.StyleVND))
	s.AddRow(xlsx.TextCell("Giảm trừ (Miễn phí & Hủy) (VND)", xlsx.StyleText), xlsx.IntCell(ov.Totals.DeductionsVND, xlsx.StyleVND), xlsx.IntCell(ov.PreviousTotals.DeductionsVND, xlsx.StyleVND))
	s.AddRow(xlsx.TextCell("Hoàn tiền thực chi (VND)", xlsx.StyleText), xlsx.IntCell(ov.Totals.RefundedVND, xlsx.StyleVND), xlsx.IntCell(ov.PreviousTotals.RefundedVND, xlsx.StyleVND))
	s.AddRow(xlsx.TextCell("Doanh thu ròng (VND)", xlsx.StyleTotalText), xlsx.IntCell(ov.Totals.NetRevenueVND, xlsx.StyleTotalVND), xlsx.IntCell(ov.PreviousTotals.NetRevenueVND, xlsx.StyleTotalVND))
	s.AddRow(xlsx.TextCell("Thực thu ròng (VND)", xlsx.StyleTotalText), xlsx.IntCell(ov.Totals.TotalNetCollectedVND, xlsx.StyleTotalVND), xlsx.IntCell(ov.PreviousTotals.TotalNetCollectedVND, xlsx.StyleTotalVND))
	s.AddRow(xlsx.TextCell("Giá trị đơn TB (VND)", xlsx.StyleText), optInt64Cell(ov.Totals.AverageOrderValueVND, xlsx.StyleVND), optInt64Cell(ov.PreviousTotals.AverageOrderValueVND, xlsx.StyleVND))

	if ov.LiveActive != nil {
		s.AddRow()
		s.AddRow(xlsx.TextCell("Phiên đang phục vụ (tham khảo, không cộng doanh thu)", xlsx.StyleHeaderLeft))
		s.AddRow(xlsx.TextCell("Số phiên đang mở", xlsx.StyleText), xlsx.IntCell(ov.LiveActive.ActiveSessionsCount, xlsx.StyleVND))
		s.AddRow(xlsx.TextCell("Tổng tạm tính (VND)", xlsx.StyleText), xlsx.IntCell(ov.LiveActive.OpenChecksChargeVND, xlsx.StyleVND))
		s.AddRow(xlsx.TextCell("Đã tạm thu (VND)", xlsx.StyleText), xlsx.IntCell(ov.LiveActive.PaymentsReceivedVND, xlsx.StyleVND))
	}

	s.AddRow()
	s.AddRow(xlsx.TextCell("Dòng tiền theo phương thức thanh toán", xlsx.StyleHeaderLeft))
	s.AddRow(
		xlsx.TextCell("Phương thức", xlsx.StyleHeaderLeft),
		xlsx.TextCell("Thu vào (VND)", xlsx.StyleHeaderRight),
		xlsx.TextCell("Số giao dịch thu", xlsx.StyleHeaderRight),
		xlsx.TextCell("Hoàn tiền (VND)", xlsx.StyleHeaderRight),
		xlsx.TextCell("Số giao dịch hoàn", xlsx.StyleHeaderRight),
		xlsx.TextCell("Thực thu ròng (VND)", xlsx.StyleHeaderRight),
		xlsx.TextCell("Tỷ trọng", xlsx.StyleHeaderRight),
	)
	var pmReceived, pmRecCount, pmRefunded, pmRefCount, pmNet int64
	for _, pm := range ov.PaymentMethods {
		pmReceived += pm.ReceivedVND
		pmRecCount += pm.ReceivedCount
		pmRefunded += pm.RefundedVND
		pmRefCount += pm.RefundedCount
		pmNet += pm.NetCollectedVND
		s.AddRow(
			xlsx.TextCell(paymentMethodLabel(pm.Method), xlsx.StyleText),
			xlsx.IntCell(pm.ReceivedVND, xlsx.StyleVND),
			xlsx.IntCell(pm.ReceivedCount, xlsx.StyleVND),
			xlsx.IntCell(pm.RefundedVND, xlsx.StyleVND),
			xlsx.IntCell(pm.RefundedCount, xlsx.StyleVND),
			xlsx.IntCell(pm.NetCollectedVND, xlsx.StyleVND),
			xlsx.PctCell(pm.SharePct, xlsx.StylePct),
		)
	}
	var pmTotalShare *float64
	if pmNet > 0 {
		v := 100.0
		pmTotalShare = &v
	}
	s.AddRow(
		xlsx.TextCell("Tổng cộng", xlsx.StyleTotalText),
		xlsx.IntCell(pmReceived, xlsx.StyleTotalVND),
		xlsx.IntCell(pmRecCount, xlsx.StyleTotalVND),
		xlsx.IntCell(pmRefunded, xlsx.StyleTotalVND),
		xlsx.IntCell(pmRefCount, xlsx.StyleTotalVND),
		xlsx.IntCell(pmNet, xlsx.StyleTotalVND),
		xlsx.PctCell(pmTotalShare, xlsx.StyleTotalPct),
	)

	s.AddRow()
	s.AddRow(xlsx.TextCell("Doanh thu theo hình thức phục vụ", xlsx.StyleHeaderLeft))
	s.AddRow(
		xlsx.TextCell("Hình thức", xlsx.StyleHeaderLeft),
		xlsx.TextCell("Số đơn", xlsx.StyleHeaderRight),
		xlsx.TextCell("Số món", xlsx.StyleHeaderRight),
		xlsx.TextCell("Doanh thu ròng (VND)", xlsx.StyleHeaderRight),
		xlsx.TextCell("Giá trị đơn TB (VND)", xlsx.StyleHeaderRight),
		xlsx.TextCell("Tỷ trọng", xlsx.StyleHeaderRight),
	)
	var smSales, smUnits, smNet int64
	for _, sm := range ov.ServiceModes {
		smSales += sm.SalesCount
		smUnits += sm.UnitsSold
		smNet += sm.NetRevenueVND
		s.AddRow(
			xlsx.TextCell(serviceModeLabel(sm.ServiceMode), xlsx.StyleText),
			xlsx.IntCell(sm.SalesCount, xlsx.StyleVND),
			xlsx.IntCell(sm.UnitsSold, xlsx.StyleVND),
			xlsx.IntCell(sm.NetRevenueVND, xlsx.StyleVND),
			optInt64Cell(sm.AverageOrderValueVND, xlsx.StyleVND),
			xlsx.PctCell(sm.SharePct, xlsx.StylePct),
		)
	}
	var smTotalShare *float64
	if smNet > 0 {
		v := 100.0
		smTotalShare = &v
	}
	s.AddRow(
		xlsx.TextCell("Tổng cộng", xlsx.StyleTotalText),
		xlsx.IntCell(smSales, xlsx.StyleTotalVND),
		xlsx.IntCell(smUnits, xlsx.StyleTotalVND),
		xlsx.IntCell(smNet, xlsx.StyleTotalVND),
		optInt64Cell(roundedAverageOrderValue(smNet, smSales), xlsx.StyleTotalVND),
		xlsx.PctCell(smTotalShare, xlsx.StyleTotalPct),
	)
}

func writeDailySheet(
	wb *xlsx.Workbook,
	q PeriodQuery,
	exportedBy string,
	exportedAt time.Time,
	store HandoverStoreInfo,
	ov *OverviewReportResponse,
) {
	s := wb.AddSheet("Theo ngay")
	addSheetBanner(s, store, "Doanh thu & dòng tiền theo ngày", q, exportedBy, exportedAt)
	s.AddRow(
		xlsx.TextCell("Ngày", xlsx.StyleHeaderLeft),
		xlsx.TextCell("Số đơn", xlsx.StyleHeaderRight),
		xlsx.TextCell("Số món", xlsx.StyleHeaderRight),
		xlsx.TextCell("Tiền mặt ròng (VND)", xlsx.StyleHeaderRight),
		xlsx.TextCell("VietQR ròng (VND)", xlsx.StyleHeaderRight),
		xlsx.TextCell("Hoàn tiền (VND)", xlsx.StyleHeaderRight),
		xlsx.TextCell("Giảm giá (VND)", xlsx.StyleHeaderRight),
		xlsx.TextCell("Miễn phí / Comp (VND)", xlsx.StyleHeaderRight),
		xlsx.TextCell("Doanh thu ròng (VND)", xlsx.StyleHeaderRight),
	)
	s.SetFreezeRow(6)

	var salesCount, unitsSold, cashNet, qrNet, refunded, discounted, comp, netRev int64
	for _, d := range ov.Days {
		salesCount += d.SalesCount
		unitsSold += d.UnitsSold
		cashNet += d.CashNetVND
		qrNet += d.ManualQRNetVND
		refunded += d.RefundedVND
		discounted += d.DiscountVND
		comp += d.CompVND
		netRev += d.NetRevenueVND
		s.AddRow(
			xlsx.TextCell(d.Date, xlsx.StyleText),
			xlsx.IntCell(d.SalesCount, xlsx.StyleVND),
			xlsx.IntCell(d.UnitsSold, xlsx.StyleVND),
			xlsx.IntCell(d.CashNetVND, xlsx.StyleVND),
			xlsx.IntCell(d.ManualQRNetVND, xlsx.StyleVND),
			xlsx.IntCell(d.RefundedVND, xlsx.StyleVND),
			xlsx.IntCell(d.DiscountVND, xlsx.StyleVND),
			xlsx.IntCell(d.CompVND, xlsx.StyleVND),
			xlsx.IntCell(d.NetRevenueVND, xlsx.StyleVND),
		)
	}
	s.AddRow(
		xlsx.TextCell("Tổng cộng", xlsx.StyleTotalText),
		xlsx.IntCell(salesCount, xlsx.StyleTotalVND),
		xlsx.IntCell(unitsSold, xlsx.StyleTotalVND),
		xlsx.IntCell(cashNet, xlsx.StyleTotalVND),
		xlsx.IntCell(qrNet, xlsx.StyleTotalVND),
		xlsx.IntCell(refunded, xlsx.StyleTotalVND),
		xlsx.IntCell(discounted, xlsx.StyleTotalVND),
		xlsx.IntCell(comp, xlsx.StyleTotalVND),
		xlsx.IntCell(netRev, xlsx.StyleTotalVND),
	)
}

func writeHourlySheet(
	wb *xlsx.Workbook,
	q PeriodQuery,
	exportedBy string,
	exportedAt time.Time,
	store HandoverStoreInfo,
	ov *OverviewReportResponse,
) {
	s := wb.AddSheet("Theo gio")
	addSheetBanner(s, store, "Doanh thu theo khung giờ", q, exportedBy, exportedAt)
	s.AddRow(
		xlsx.TextCell("Khung giờ", xlsx.StyleHeaderLeft),
		xlsx.TextCell("Số đơn", xlsx.StyleHeaderRight),
		xlsx.TextCell("Số món", xlsx.StyleHeaderRight),
		xlsx.TextCell("Doanh thu ròng (VND)", xlsx.StyleHeaderRight),
	)
	s.SetFreezeRow(6)

	var salesCount, unitsSold, netRev int64
	for _, h := range ov.Hours {
		salesCount += h.SalesCount
		unitsSold += h.UnitsSold
		netRev += h.NetRevenueVND
		s.AddRow(
			xlsx.TextCell(fmt.Sprintf("%02d:00 – %02d:59", h.Hour, h.Hour), xlsx.StyleText),
			xlsx.IntCell(h.SalesCount, xlsx.StyleVND),
			xlsx.IntCell(h.UnitsSold, xlsx.StyleVND),
			xlsx.IntCell(h.NetRevenueVND, xlsx.StyleVND),
		)
	}
	s.AddRow(
		xlsx.TextCell("Tổng cộng", xlsx.StyleTotalText),
		xlsx.IntCell(salesCount, xlsx.StyleTotalVND),
		xlsx.IntCell(unitsSold, xlsx.StyleTotalVND),
		xlsx.IntCell(netRev, xlsx.StyleTotalVND),
	)
}

func writeProductsSheet(
	wb *xlsx.Workbook,
	q PeriodQuery,
	exportedBy string,
	exportedAt time.Time,
	store HandoverStoreInfo,
	pr *ProductsReportResponse,
) {
	s := wb.AddSheet("Mon ban & Topping")
	addSheetBanner(s, store, "Thực đơn, món bán & topping", q, exportedBy, exportedAt)
	s.SetFreezeRow(5)

	s.AddRow(xlsx.TextCell("Theo danh mục", xlsx.StyleHeaderLeft))
	s.AddRow(
		xlsx.TextCell("Danh mục", xlsx.StyleHeaderLeft),
		xlsx.TextCell("Số lượng", xlsx.StyleHeaderRight),
		xlsx.TextCell("Doanh thu gộp (VND)", xlsx.StyleHeaderRight),
		xlsx.TextCell("Giảm giá (VND)", xlsx.StyleHeaderRight),
		xlsx.TextCell("Miễn phí / Comp (VND)", xlsx.StyleHeaderRight),
		xlsx.TextCell("Doanh thu ròng (VND)", xlsx.StyleHeaderRight),
		xlsx.TextCell("Tỷ trọng", xlsx.StyleHeaderRight),
	)
	var catUnits, catGross, catDiscount, catComp, catNet int64
	for _, c := range pr.Categories {
		catUnits += c.UnitsSold
		catGross += c.GrossRevenueVND
		catDiscount += c.DiscountVND
		catComp += c.CompVND
		catNet += c.NetRevenueVND
		s.AddRow(
			xlsx.TextCell(c.CategoryName, xlsx.StyleText),
			xlsx.IntCell(c.UnitsSold, xlsx.StyleVND),
			xlsx.IntCell(c.GrossRevenueVND, xlsx.StyleVND),
			xlsx.IntCell(c.DiscountVND, xlsx.StyleVND),
			xlsx.IntCell(c.CompVND, xlsx.StyleVND),
			xlsx.IntCell(c.NetRevenueVND, xlsx.StyleVND),
			xlsx.PctCell(c.SharePct, xlsx.StylePct),
		)
	}
	s.AddRow(
		xlsx.TextCell("Tổng cộng", xlsx.StyleTotalText),
		xlsx.IntCell(catUnits, xlsx.StyleTotalVND),
		xlsx.IntCell(catGross, xlsx.StyleTotalVND),
		xlsx.IntCell(catDiscount, xlsx.StyleTotalVND),
		xlsx.IntCell(catComp, xlsx.StyleTotalVND),
		xlsx.IntCell(catNet, xlsx.StyleTotalVND),
		xlsx.TextCell("—", xlsx.StyleTotalPct),
	)

	s.AddRow()
	s.AddRow(xlsx.TextCell("Theo món bán", xlsx.StyleHeaderLeft))
	s.AddRow(
		xlsx.TextCell("Danh mục", xlsx.StyleHeaderLeft),
		xlsx.TextCell("Tên món", xlsx.StyleHeaderLeft),
		xlsx.TextCell("Số lượng", xlsx.StyleHeaderRight),
		xlsx.TextCell("Doanh thu gộp (VND)", xlsx.StyleHeaderRight),
		xlsx.TextCell("Giảm giá (VND)", xlsx.StyleHeaderRight),
		xlsx.TextCell("Miễn phí / Comp (VND)", xlsx.StyleHeaderRight),
		xlsx.TextCell("Doanh thu ròng (VND)", xlsx.StyleHeaderRight),
		xlsx.TextCell("Tỷ trọng", xlsx.StyleHeaderRight),
		xlsx.TextCell("Chi tiết size", xlsx.StyleHeaderLeft),
	)
	var itemUnits, itemGross, itemDiscount, itemComp, itemNet int64
	for _, item := range pr.Items {
		itemUnits += item.UnitsSold
		itemGross += item.GrossRevenueVND
		itemDiscount += item.DiscountVND
		itemComp += item.CompVND
		itemNet += item.NetRevenueVND
		s.AddRow(
			xlsx.TextCell(item.CategoryName, xlsx.StyleText),
			xlsx.TextCell(item.ItemName, xlsx.StyleText),
			xlsx.IntCell(item.UnitsSold, xlsx.StyleVND),
			xlsx.IntCell(item.GrossRevenueVND, xlsx.StyleVND),
			xlsx.IntCell(item.DiscountVND, xlsx.StyleVND),
			xlsx.IntCell(item.CompVND, xlsx.StyleVND),
			xlsx.IntCell(item.NetRevenueVND, xlsx.StyleVND),
			xlsx.PctCell(item.SharePct, xlsx.StylePct),
			xlsx.TextCell(formatItemSizes(item.Sizes), xlsx.StyleText),
		)
	}
	s.AddRow(
		xlsx.TextCell("Tổng cộng", xlsx.StyleTotalText),
		xlsx.TextCell("", xlsx.StyleTotalText),
		xlsx.IntCell(itemUnits, xlsx.StyleTotalVND),
		xlsx.IntCell(itemGross, xlsx.StyleTotalVND),
		xlsx.IntCell(itemDiscount, xlsx.StyleTotalVND),
		xlsx.IntCell(itemComp, xlsx.StyleTotalVND),
		xlsx.IntCell(itemNet, xlsx.StyleTotalVND),
		xlsx.TextCell("—", xlsx.StyleTotalPct),
		xlsx.TextCell("", xlsx.StyleTotalText),
	)

	s.AddRow()
	s.AddRow(xlsx.TextCell("Theo topping / tùy chọn", xlsx.StyleHeaderLeft))
	s.AddRow(
		xlsx.TextCell("Nhóm tùy chọn", xlsx.StyleHeaderLeft),
		xlsx.TextCell("Tùy chọn", xlsx.StyleHeaderLeft),
		xlsx.TextCell("Lượt chọn", xlsx.StyleHeaderRight),
		xlsx.TextCell("Tổng phụ thu (VND)", xlsx.StyleHeaderRight),
	)
	var modCount, modSurcharge int64
	for _, m := range pr.Modifiers {
		modCount += m.SelectionCount
		modSurcharge += m.SurchargeTotalVND
		s.AddRow(
			xlsx.TextCell(m.GroupName, xlsx.StyleText),
			xlsx.TextCell(m.OptionName, xlsx.StyleText),
			xlsx.IntCell(m.SelectionCount, xlsx.StyleVND),
			xlsx.IntCell(m.SurchargeTotalVND, xlsx.StyleVND),
		)
	}
	s.AddRow(
		xlsx.TextCell("Tổng cộng", xlsx.StyleTotalText),
		xlsx.TextCell("", xlsx.StyleTotalText),
		xlsx.IntCell(modCount, xlsx.StyleTotalVND),
		xlsx.IntCell(modSurcharge, xlsx.StyleTotalVND),
	)
}

func formatItemSizes(sizes []ProductSizeRow) string {
	if len(sizes) == 0 {
		return "—"
	}
	parts := make([]string, 0, len(sizes))
	for _, sz := range sizes {
		label := "Mặc định"
		if sz.SizeName != nil && *sz.SizeName != "" {
			label = *sz.SizeName
		}
		parts = append(parts, fmt.Sprintf("%s: %d (%d đ)", label, sz.UnitsSold, sz.NetRevenueVND))
	}
	return strings.Join(parts, "; ")
}

func writeShiftsSheet(
	wb *xlsx.Workbook,
	q PeriodQuery,
	exportedBy string,
	exportedAt time.Time,
	store HandoverStoreInfo,
	sh *ShiftsReportResponse,
) {
	s := wb.AddSheet("Ca lam viec")
	addSheetBanner(s, store, "Ca làm việc & đối soát", q, exportedBy, exportedAt)
	s.AddRow(
		xlsx.TextCell("Mã ca", xlsx.StyleHeaderLeft),
		xlsx.TextCell("Mở ca", xlsx.StyleHeaderLeft),
		xlsx.TextCell("Đóng ca", xlsx.StyleHeaderLeft),
		xlsx.TextCell("Người mở", xlsx.StyleHeaderLeft),
		xlsx.TextCell("Người đóng", xlsx.StyleHeaderLeft),
		xlsx.TextCell("Số đơn", xlsx.StyleHeaderRight),
		xlsx.TextCell("Quỹ đầu ca (VND)", xlsx.StyleHeaderRight),
		xlsx.TextCell("Nạp tiền (VND)", xlsx.StyleHeaderRight),
		xlsx.TextCell("Chi tiền (VND)", xlsx.StyleHeaderRight),
		xlsx.TextCell("Thu TM (VND)", xlsx.StyleHeaderRight),
		xlsx.TextCell("Hủy thu TM (VND)", xlsx.StyleHeaderRight),
		xlsx.TextCell("Hoàn TM (VND)", xlsx.StyleHeaderRight),
		xlsx.TextCell("TM dự kiến (VND)", xlsx.StyleHeaderRight),
		xlsx.TextCell("TM thực tế (VND)", xlsx.StyleHeaderRight),
		xlsx.TextCell("Chênh lệch TM (VND)", xlsx.StyleHeaderRight),
		xlsx.TextCell("VietQR dự kiến (VND)", xlsx.StyleHeaderRight),
		xlsx.TextCell("VietQR thực tế (VND)", xlsx.StyleHeaderRight),
		xlsx.TextCell("Chênh lệch VietQR (VND)", xlsx.StyleHeaderRight),
		xlsx.TextCell("Hoàn VietQR dự kiến (VND)", xlsx.StyleHeaderRight),
		xlsx.TextCell("Hoàn VietQR thực tế (VND)", xlsx.StyleHeaderRight),
		xlsx.TextCell("Chênh lệch hoàn VietQR (VND)", xlsx.StyleHeaderRight),
		xlsx.TextCell("Có chênh lệch", xlsx.StyleHeaderLeft),
	)
	s.SetFreezeRow(6)

	loc := q.Location()
	var salesCount, openingFloat, cashPay, cashVoid, cashRef int64
	var expCash, obsCash, expQR, obsQR, qrRef, obsQRRef int64
	for _, row := range sh.Shifts {
		salesCount += row.CompletedSalesCount
		openingFloat += row.OpeningFloatVND
		cashPay += row.CashPaymentVND
		cashVoid += row.CashPaymentVoidVND
		cashRef += row.CashRefundVND
		expCash += row.ExpectedCashVND
		obsCash += row.ObservedCashVND
		expQR += row.ExpectedManualQRReceivedVND
		obsQR += row.ObservedManualQRReceivedVND
		qrRef += row.ManualQRRefundVND
		obsQRRef += row.ObservedManualQRRefundedVND

		discText := "Không"
		if row.HasDiscrepancy {
			discText = "Có"
		}
		s.AddRow(
			xlsx.TextCell(row.ShiftID.String(), xlsx.StyleText),
			xlsx.TextCell(row.OpenedAt.In(loc).Format("2006-01-02 15:04"), xlsx.StyleText),
			xlsx.TextCell(row.ClosedAt.In(loc).Format("2006-01-02 15:04"), xlsx.StyleText),
			xlsx.TextCell(row.Opener.DisplayName, xlsx.StyleText),
			xlsx.TextCell(row.Closer.DisplayName, xlsx.StyleText),
			xlsx.IntCell(row.CompletedSalesCount, xlsx.StyleVND),
			xlsx.IntCell(row.OpeningFloatVND, xlsx.StyleVND),
			xlsx.IntCell(row.PayInVND, xlsx.StyleVND),
			xlsx.IntCell(row.PayOutVND, xlsx.StyleVND),
			xlsx.IntCell(row.CashPaymentVND, xlsx.StyleVND),
			xlsx.IntCell(row.CashPaymentVoidVND, xlsx.StyleVND),
			xlsx.IntCell(row.CashRefundVND, xlsx.StyleVND),
			xlsx.IntCell(row.ExpectedCashVND, xlsx.StyleVND),
			xlsx.IntCell(row.ObservedCashVND, xlsx.StyleVND),
			xlsx.IntCell(row.CashDifferenceVND, xlsx.StyleVND),
			xlsx.IntCell(row.ExpectedManualQRReceivedVND, xlsx.StyleVND),
			xlsx.IntCell(row.ObservedManualQRReceivedVND, xlsx.StyleVND),
			xlsx.IntCell(row.ManualQRReceivedDifferenceVND, xlsx.StyleVND),
			xlsx.IntCell(row.ManualQRRefundVND, xlsx.StyleVND),
			xlsx.IntCell(row.ObservedManualQRRefundedVND, xlsx.StyleVND),
			xlsx.IntCell(row.ManualQRRefundedDifferenceVND, xlsx.StyleVND),
			xlsx.TextCell(discText, xlsx.StyleText),
		)
	}
	s.AddRow(
		xlsx.TextCell(fmt.Sprintf("Tổng cộng (%d ca)", sh.Summary.ClosedShiftsCount), xlsx.StyleTotalText),
		xlsx.TextCell("", xlsx.StyleTotalText),
		xlsx.TextCell("", xlsx.StyleTotalText),
		xlsx.TextCell("", xlsx.StyleTotalText),
		xlsx.TextCell("", xlsx.StyleTotalText),
		xlsx.IntCell(salesCount, xlsx.StyleTotalVND),
		xlsx.IntCell(openingFloat, xlsx.StyleTotalVND),
		xlsx.IntCell(sh.Summary.TotalPayInVND, xlsx.StyleTotalVND),
		xlsx.IntCell(sh.Summary.TotalPayOutVND, xlsx.StyleTotalVND),
		xlsx.IntCell(cashPay, xlsx.StyleTotalVND),
		xlsx.IntCell(cashVoid, xlsx.StyleTotalVND),
		xlsx.IntCell(cashRef, xlsx.StyleTotalVND),
		xlsx.IntCell(expCash, xlsx.StyleTotalVND),
		xlsx.IntCell(obsCash, xlsx.StyleTotalVND),
		xlsx.IntCell(sh.Summary.TotalCashDifferenceVND, xlsx.StyleTotalVND),
		xlsx.IntCell(expQR, xlsx.StyleTotalVND),
		xlsx.IntCell(obsQR, xlsx.StyleTotalVND),
		xlsx.IntCell(sh.Summary.TotalQRReceivedDifferenceVND, xlsx.StyleTotalVND),
		xlsx.IntCell(qrRef, xlsx.StyleTotalVND),
		xlsx.IntCell(obsQRRef, xlsx.StyleTotalVND),
		xlsx.IntCell(sh.Summary.TotalQRRefundedDifferenceVND, xlsx.StyleTotalVND),
		xlsx.TextCell(fmt.Sprintf("%d ca lệch", sh.Summary.DiscrepancyShiftsCount), xlsx.StyleTotalText),
	)
	if sh.ActiveShift != nil {
		s.AddRow()
		s.AddRow(xlsx.TextCell(
			fmt.Sprintf("Lưu ý: Ca đang hoạt động (%s – trạng thái %s, mở lúc %s bởi %s) không được cộng vào tổng các ca đã đóng.",
				sh.ActiveShift.ID.String(),
				shiftStateLabel(sh.ActiveShift.State),
				sh.ActiveShift.OpenedAt.In(loc).Format("2006-01-02 15:04"),
				sh.ActiveShift.Opener.DisplayName),
			xlsx.StyleMeta,
		))
	}
}

func writeOperationsSheet(
	wb *xlsx.Workbook,
	q PeriodQuery,
	exportedBy string,
	exportedAt time.Time,
	store HandoverStoreInfo,
	op *OperationsReportResponse,
) {
	s := wb.AddSheet("Van hanh & Nhan vien")
	addSheetBanner(s, store, "Vận hành, thất thoát, KDS & nhân viên", q, exportedBy, exportedAt)
	s.SetFreezeRow(5)

	s.AddRow(xlsx.TextCell("Tóm tắt thất thoát & điều chỉnh", xlsx.StyleHeaderLeft))
	s.AddRow(
		xlsx.TextCell("Loại sự kiện", xlsx.StyleHeaderLeft),
		xlsx.TextCell("Số lượt", xlsx.StyleHeaderRight),
		xlsx.TextCell("Giá trị (VND)", xlsx.StyleHeaderRight),
	)
	lossEntries := []struct {
		label string
		fig   LossCategoryFigure
	}{
		{"Hủy trước pha chế", op.Losses.Cancellations},
		{"Hao hụt / Hủy món (Waste)", op.Losses.Wastes},
		{"Làm lại (Remake - tham khảo)", op.Losses.Remakes},
		{"Miễn phí / Comp", op.Losses.Comps},
		{"Hoàn tiền (Refund)", op.Losses.Refunds},
		{"Hủy thanh toán (Payment Void)", op.Losses.PaymentVoids},
	}
	for _, e := range lossEntries {
		s.AddRow(
			xlsx.TextCell(e.label, xlsx.StyleText),
			xlsx.IntCell(e.fig.Count, xlsx.StyleVND),
			xlsx.IntCell(e.fig.AmountVND, xlsx.StyleVND),
		)
	}
	s.AddRow(xlsx.TextCell(
		"Lưu ý: 6 nhóm trên có thể trùng nhau (ví dụ: món hao hụt cũng có thể được comp hoặc hoàn tiền; Remake là số liệu tham khảo) nên không cộng thành một tổng.",
		xlsx.StyleMeta,
	))

	s.AddRow()
	s.AddRow(xlsx.TextCell("Chi tiết theo lý do", xlsx.StyleHeaderLeft))
	s.AddRow(
		xlsx.TextCell("Loại", xlsx.StyleHeaderLeft),
		xlsx.TextCell("Lý do", xlsx.StyleHeaderLeft),
		xlsx.TextCell("Số lượt", xlsx.StyleHeaderRight),
		xlsx.TextCell("Giá trị (VND)", xlsx.StyleHeaderRight),
	)
	for _, r := range op.ByReason {
		s.AddRow(
			xlsx.TextCell(lossKindLabel(r.Kind), xlsx.StyleText),
			xlsx.TextCell(lossReasonLabel(r.Kind, r.Reason), xlsx.StyleText),
			xlsx.IntCell(r.Count, xlsx.StyleVND),
			xlsx.IntCell(r.AmountVND, xlsx.StyleVND),
		)
	}

	s.AddRow()
	s.AddRow(xlsx.TextCell("Hiệu suất pha chế (KDS)", xlsx.StyleHeaderLeft))
	s.AddRow(
		xlsx.TextCell("Chỉ số", xlsx.StyleHeaderLeft),
		xlsx.TextCell("Giá trị", xlsx.StyleHeaderRight),
	)
	s.AddRow(xlsx.TextCell("Tổng số ly/món vào hàng chờ", xlsx.StyleText), xlsx.IntCell(op.KDS.TotalUnits, xlsx.StyleVND))
	s.AddRow(xlsx.TextCell("Hoàn thành giao món", xlsx.StyleText), xlsx.IntCell(op.KDS.FulfilledUnits, xlsx.StyleVND))
	s.AddRow(xlsx.TextCell("Hủy trước pha chế", xlsx.StyleText), xlsx.IntCell(op.KDS.CancelledUnits, xlsx.StyleVND))
	s.AddRow(xlsx.TextCell("Hao hụt / Hủy món", xlsx.StyleText), xlsx.IntCell(op.KDS.WastedUnits, xlsx.StyleVND))
	s.AddRow(xlsx.TextCell("Làm lại (Remake)", xlsx.StyleText), xlsx.IntCell(op.KDS.RemakeUnits, xlsx.StyleVND))
	s.AddRow(xlsx.TextCell("Tỷ lệ hao hụt", xlsx.StyleText), xlsx.PctCell(op.KDS.WasteRatePct, xlsx.StylePct))
	s.AddRow(xlsx.TextCell("Thời gian chờ TB (giây)", xlsx.StyleText), optFloatCell(op.KDS.AvgWaitSeconds, xlsx.StyleText))
	s.AddRow(xlsx.TextCell("Thời gian pha chế TB (giây)", xlsx.StyleText), optFloatCell(op.KDS.AvgPrepSeconds, xlsx.StyleText))
	s.AddRow(xlsx.TextCell("Tổng thời gian TB (giây)", xlsx.StyleText), optFloatCell(op.KDS.AvgTotalSeconds, xlsx.StyleText))
	s.AddRow(xlsx.TextCell("Tổng thời gian P90 (giây)", xlsx.StyleText), optFloatCell(op.KDS.P90TotalSeconds, xlsx.StyleText))
	s.AddRow(xlsx.TextCell("Thời gian trả món TB (giây)", xlsx.StyleText), optFloatCell(op.KDS.AvgHandoffSeconds, xlsx.StyleText))

	s.AddRow()
	s.AddRow(xlsx.TextCell("Hoạt động nhân viên", xlsx.StyleHeaderLeft))
	s.AddRow(
		xlsx.TextCell("Nhân viên", xlsx.StyleHeaderLeft),
		xlsx.TextCell("Mã đăng nhập", xlsx.StyleHeaderLeft),
		xlsx.TextCell("Vai trò", xlsx.StyleHeaderLeft),
		xlsx.TextCell("Đơn hoàn tất", xlsx.StyleHeaderRight),
		xlsx.TextCell("Tiền đã thu (VND)", xlsx.StyleHeaderRight),
		xlsx.TextCell("Lượt thu", xlsx.StyleHeaderRight),
		xlsx.TextCell("Món đã pha", xlsx.StyleHeaderRight),
		xlsx.TextCell("Hủy món", xlsx.StyleHeaderRight),
		xlsx.TextCell("Hao hụt", xlsx.StyleHeaderRight),
		xlsx.TextCell("Hoàn tiền", xlsx.StyleHeaderRight),
		xlsx.TextCell("Hủy thanh toán", xlsx.StyleHeaderRight),
	)
	var stSales, stCollected, stPayCount, stPrepared, stCancel, stWaste, stRefund, stVoid int64
	for _, st := range op.Staff {
		stSales += st.CompletedSalesCount
		stCollected += st.PaymentsCollectedVND
		stPayCount += st.PaymentsCount
		stPrepared += st.UnitsPreparedCount
		stCancel += st.CancellationsCount
		stWaste += st.WastesCount
		stRefund += st.RefundsCount
		stVoid += st.PaymentVoidsCount
		s.AddRow(
			xlsx.TextCell(st.DisplayName, xlsx.StyleText),
			xlsx.TextCell(st.LoginCode, xlsx.StyleText),
			xlsx.TextCell(staffRolesLabel(st.Roles), xlsx.StyleText),
			xlsx.IntCell(st.CompletedSalesCount, xlsx.StyleVND),
			xlsx.IntCell(st.PaymentsCollectedVND, xlsx.StyleVND),
			xlsx.IntCell(st.PaymentsCount, xlsx.StyleVND),
			xlsx.IntCell(st.UnitsPreparedCount, xlsx.StyleVND),
			xlsx.IntCell(st.CancellationsCount, xlsx.StyleVND),
			xlsx.IntCell(st.WastesCount, xlsx.StyleVND),
			xlsx.IntCell(st.RefundsCount, xlsx.StyleVND),
			xlsx.IntCell(st.PaymentVoidsCount, xlsx.StyleVND),
		)
	}
	s.AddRow(
		xlsx.TextCell("Tổng cộng", xlsx.StyleTotalText),
		xlsx.TextCell("", xlsx.StyleTotalText),
		xlsx.TextCell("", xlsx.StyleTotalText),
		xlsx.IntCell(stSales, xlsx.StyleTotalVND),
		xlsx.IntCell(stCollected, xlsx.StyleTotalVND),
		xlsx.IntCell(stPayCount, xlsx.StyleTotalVND),
		xlsx.IntCell(stPrepared, xlsx.StyleTotalVND),
		xlsx.IntCell(stCancel, xlsx.StyleTotalVND),
		xlsx.IntCell(stWaste, xlsx.StyleTotalVND),
		xlsx.IntCell(stRefund, xlsx.StyleTotalVND),
		xlsx.IntCell(stVoid, xlsx.StyleTotalVND),
	)
}

func writePromotionsSheet(
	wb *xlsx.Workbook,
	q PeriodQuery,
	exportedBy string,
	exportedAt time.Time,
	store HandoverStoreInfo,
	promo *PromotionsReportResponse,
) {
	s := wb.AddSheet("Khuyến mãi")
	addSheetBanner(s, store, "Chương trình khuyến mãi", q, exportedBy, exportedAt)
	s.AddRow(
		xlsx.TextCell("Chương trình", xlsx.StyleHeaderLeft),
		xlsx.TextCell("Khuyến mãi", xlsx.StyleHeaderLeft),
		xlsx.TextCell("Số hóa đơn", xlsx.StyleHeaderRight),
		xlsx.TextCell("Giảm giá (VND)", xlsx.StyleHeaderRight),
	)
	s.SetFreezeRow(6)

	for _, c := range promo.Campaigns {
		s.AddRow(
			xlsx.TextCell(c.CampaignName, xlsx.StyleTotalText),
			xlsx.TextCell("", xlsx.StyleTotalText),
			xlsx.IntCell(c.BillCount, xlsx.StyleTotalVND),
			xlsx.IntCell(c.DiscountVND, xlsx.StyleTotalVND),
		)
		for _, p := range c.Promotions {
			s.AddRow(
				xlsx.TextCell("", xlsx.StyleText),
				xlsx.TextCell(p.PromotionName, xlsx.StyleText),
				xlsx.IntCell(p.BillCount, xlsx.StyleVND),
				xlsx.IntCell(p.DiscountVND, xlsx.StyleVND),
			)
		}
	}
	s.AddRow(
		xlsx.TextCell("Tổng cộng", xlsx.StyleTotalText),
		xlsx.TextCell("", xlsx.StyleTotalText),
		xlsx.IntCell(promo.BillCount, xlsx.StyleTotalVND),
		xlsx.IntCell(promo.TotalDiscountVND, xlsx.StyleTotalVND),
	)
	writeManualDiscountRows(s, promo.ManualDiscounts)
}

// writeManualDiscountRows adds the manual discounts below the Promotion totals,
// which do not include them, so the sheet reconciles with the sales totals.
func writeManualDiscountRows(s *xlsx.Sheet, rows []ManualDiscountStaffRow) {
	if len(rows) == 0 {
		return
	}
	s.AddRow()
	s.AddRow(
		xlsx.TextCell("Giảm tay", xlsx.StyleHeaderLeft),
		xlsx.TextCell("Nhân viên", xlsx.StyleHeaderLeft),
		xlsx.TextCell("Số hóa đơn", xlsx.StyleHeaderRight),
		xlsx.TextCell("Giảm giá (VND)", xlsx.StyleHeaderRight),
	)
	var total int64
	for _, row := range rows {
		total += row.DiscountVND
		s.AddRow(
			xlsx.TextCell("", xlsx.StyleText),
			xlsx.TextCell(row.DisplayName, xlsx.StyleText),
			xlsx.IntCell(row.BillCount, xlsx.StyleVND),
			xlsx.IntCell(row.DiscountVND, xlsx.StyleVND),
		)
	}
	// No bill count: one bill can carry discounts of several staff.
	s.AddRow(
		xlsx.TextCell("Tổng giảm tay", xlsx.StyleTotalText),
		xlsx.TextCell("", xlsx.StyleTotalText),
		xlsx.TextCell("", xlsx.StyleTotalText),
		xlsx.IntCell(total, xlsx.StyleTotalVND),
	)
}

func paymentMethodLabel(method string) string {
	switch method {
	case "CASH":
		return "Tiền mặt"
	case "MANUAL_QR":
		return "VietQR"
	default:
		return method
	}
}

func serviceModeLabel(mode string) string {
	switch mode {
	case "DINE_IN":
		return "Tại chỗ"
	case "TAKEAWAY":
		return "Mang về"
	default:
		return mode
	}
}

func lossKindLabel(kind string) string {
	switch kind {
	case "CANCELLATION":
		return "Hủy trước pha chế"
	case "WASTE":
		return "Hao hụt (Waste)"
	case "REMAKE":
		return "Làm lại (Remake)"
	case "COMP":
		return "Miễn phí (Comp)"
	case "REFUND":
		return "Hoàn tiền"
	case "PAYMENT_VOID":
		return "Hủy thanh toán"
	default:
		return kind
	}
}

func shiftStateLabel(state string) string {
	switch state {
	case "OPEN":
		return "Đang mở"
	case "CLOSING":
		return "Đang đối soát"
	case "CLOSED":
		return "Đã đóng"
	default:
		return state
	}
}

func lossReasonLabel(kind, reason string) string {
	switch kind {
	case "COMP":
		switch reason {
		case "CAFE_ERROR":
			return "Lỗi của quán"
		case "QUALITY_FAILURE":
			return "Không đạt chất lượng"
		case "SERVICE_RECOVERY":
			return "Bù đắp phục vụ"
		case "OTHER":
			return "Lý do khác"
		}
	case "REFUND":
		switch reason {
		case "CUSTOMER_REQUEST":
			return "Khách yêu cầu"
		case "ITEM_UNAVAILABLE":
			return "Hết món"
		case "CAFE_ERROR":
			return "Lỗi của quán"
		case "OTHER":
			return "Lý do khác"
		}
	case "PAYMENT_VOID":
		switch reason {
		case "DUPLICATE_PAYMENT":
			return "Thu trùng"
		case "WRONG_AMOUNT":
			return "Sai số tiền"
		case "WRONG_METHOD":
			return "Sai phương thức"
		case "PAYMENT_RECORDED_IN_ERROR":
			return "Ghi nhận nhầm"
		case "OTHER":
			return "Lý do khác"
		}
	default:
		switch reason {
		case "PREPARATION_ERROR":
			return "Lỗi pha chế"
		case "QUALITY_FAILURE":
			return "Không đạt chất lượng"
		case "CUSTOMER_REQUEST":
			return "Khách yêu cầu"
		case "ORDER_ENTRY_ERROR":
			return "Nhập sai đơn"
		case "ITEM_UNAVAILABLE":
			return "Hết món / nguyên liệu"
		case "OTHER":
			return "Lý do khác"
		}
	}
	return reason
}

func staffRolesLabel(roles []string) string {
	if len(roles) == 0 {
		return "—"
	}
	out := make([]string, len(roles))
	for i, role := range roles {
		switch role {
		case "MANAGER":
			out[i] = "Quản lý"
		case "CASHIER":
			out[i] = "Thu ngân"
		case "BARISTA":
			out[i] = "Pha chế"
		default:
			out[i] = role
		}
	}
	return strings.Join(out, ", ")
}
