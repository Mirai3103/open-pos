import {
  getInventoryReportsExportXlsx,
  useGetInventoryReportsGrossProfit,
  useGetInventoryReportsPurchasing,
  useGetInventoryReportsShrinkage,
  useGetInventoryReportsStockMovement,
} from "@/api/generated/endpoints/inventory/inventory";
import type {
  GetInventoryReportsExportXlsxSection,
  GetInventoryReportsGrossProfit200,
  GetInventoryReportsPurchasing200,
  GetInventoryReportsShrinkage200,
  GetInventoryReportsStockMovement200,
  InventoryGrossProfitResponse,
  InventoryPurchasingReportResponse,
  InventoryShrinkageReportResponse,
  InventoryStockMovementReportResponse,
} from "@/api/generated/models";
import type { ReportExportConfig } from "@/components/reports/report-page-shell";
import { toReportApiParams, type DateRange } from "@/lib/date-range";
import { downloadBlobFile } from "@/lib/download-blob";
import { messageForError } from "@/lib/error-messages";
import { reportQueryOptions, reportQueryParams, useReportQuery } from "@/lib/report-query";
import { ApiError, unwrap } from "@/lib/unwrap";

export type InventoryReportExportSection = GetInventoryReportsExportXlsxSection;

const selectStockMovement = (
  res: GetInventoryReportsStockMovement200,
): InventoryStockMovementReportResponse => unwrap(res);
const selectGrossProfit = (
  res: GetInventoryReportsGrossProfit200,
): InventoryGrossProfitResponse => unwrap(res);
const selectPurchasing = (
  res: GetInventoryReportsPurchasing200,
): InventoryPurchasingReportResponse => unwrap(res);
const selectShrinkage = (
  res: GetInventoryReportsShrinkage200,
): InventoryShrinkageReportResponse => unwrap(res);

/** Translates inventory report API errors (including opaque blob HTTP errors) to Vietnamese messages. */
export function inventoryReportErrorMessage(error: unknown): string {
  if (error instanceof ApiError) {
    if (error.code === "INVALID_PERIOD") {
      return "Khoảng thời gian báo cáo không hợp lệ (tối đa 366 ngày).";
    }
    if (error.code === "INVALID_SECTION") {
      return "Phần báo cáo xuất Excel không hợp lệ.";
    }
    if (error.code === "FEATURE_DISABLED") {
      return "Tính năng Quản lý kho đang tắt. Vui lòng bật lại trong cài đặt cửa hàng.";
    }
    if (error.code === "UNKNOWN") {
      if (error.status === 401) return "Phiên đăng nhập đã hết hạn. Vui lòng đăng nhập lại.";
      if (error.status === 403) return "Bạn không có quyền xem hoặc xuất báo cáo kho.";
      if (error.status === 400) return "Tham số báo cáo kho không hợp lệ.";
      if (error.status === 404) return "Không tìm thấy dữ liệu báo cáo kho.";
    }
  }
  return messageForError(error);
}

/** Fetches the stock movement (nhập – xuất – tồn) inventory report for a resolved range. */
export function useStockMovementReport(range: DateRange | null) {
  return useReportQuery(
    useGetInventoryReportsStockMovement<InventoryStockMovementReportResponse, ApiError>(
      reportQueryParams(range),
      reportQueryOptions(range, selectStockMovement),
    ),
  );
}

/** Fetches the gross-profit and COGS report for a resolved range. */
export function useGrossProfitReport(range: DateRange | null) {
  return useReportQuery(
    useGetInventoryReportsGrossProfit<InventoryGrossProfitResponse, ApiError>(
      reportQueryParams(range),
      reportQueryOptions(range, selectGrossProfit),
    ),
  );
}

/** Fetches the ingredient purchasing spend report for a resolved range. */
export function usePurchasingReport(range: DateRange | null) {
  return useReportQuery(
    useGetInventoryReportsPurchasing<InventoryPurchasingReportResponse, ApiError>(
      reportQueryParams(range),
      reportQueryOptions(range, selectPurchasing),
    ),
  );
}

/** Fetches the shrinkage and stock-adjustment report for a resolved range. */
export function useShrinkageReport(range: DateRange | null) {
  return useReportQuery(
    useGetInventoryReportsShrinkage<InventoryShrinkageReportResponse, ApiError>(
      reportQueryParams(range),
      reportQueryOptions(range, selectShrinkage),
    ),
  );
}

/** Export config for one inventory report tab; all-sections export is shared across the slice. */
export function inventoryReportExportConfig(
  section: Exclude<InventoryReportExportSection, "all">,
  sectionHint: string,
): ReportExportConfig {
  return {
    allLabel: "Xuất toàn bộ báo cáo Kho",
    allHint: "Nhập–Xuất–Tồn, Lãi gộp, Nhập hàng & Hao hụt (5 sheet)",
    sectionLabel: "Xuất tab hiện tại",
    sectionHint,
    download: (range, target) =>
      downloadInventoryReportsXLSX(range, target === "all" ? "all" : section),
  };
}

/** Builds the .xlsx download filename for a resolved range and inventory report section. */
export function inventoryReportExportFilename(
  range: DateRange,
  section: InventoryReportExportSection,
): string {
  const prefix = section === "all" ? "bao-cao-kho" : `bao-cao-kho-${section}`;
  return `${prefix}-${range.fromKey}_${range.toKey}.xlsx`;
}

/** Downloads an inventory report Excel (.xlsx) workbook and triggers browser file download. */
export async function downloadInventoryReportsXLSX(
  range: DateRange,
  section: InventoryReportExportSection = "all",
): Promise<string> {
  const filename = inventoryReportExportFilename(range, section);
  let blob: Blob;
  try {
    blob = await getInventoryReportsExportXlsx({
      ...toReportApiParams(range),
      section,
    });
  } catch (error) {
    throw new Error(inventoryReportErrorMessage(error), { cause: error });
  }
  downloadBlobFile(blob, filename);
  return filename;
}
