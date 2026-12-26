import { keepPreviousData, type QueryObserverResult } from "@tanstack/react-query";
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
import { toReportApiParams, type ResolvedReportRange } from "@/features/reports/lib/period";
import { messageForError } from "@/lib/error-messages";
import { resolveForbidden } from "@/lib/query-client";
import { ApiError, unwrap } from "@/lib/unwrap";

export type InventoryReportExportSection = GetInventoryReportsExportXlsxSection;

const REPORT_QUERY_OPTIONS = {
  staleTime: 30_000,
  refetchOnWindowFocus: false,
} as const;

const EMPTY_PARAMS = { from: "", to: "" } as const;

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

function reportQueryParams(range: ResolvedReportRange | null) {
  return range ? toReportApiParams(range) : EMPTY_PARAMS;
}

function buildQueryConfig<TEnvelope, TData>(
  range: ResolvedReportRange | null,
  select: (res: TEnvelope) => TData,
) {
  return {
    query: {
      ...REPORT_QUERY_OPTIONS,
      enabled: range !== null,
      select,
      placeholderData: keepPreviousData,
    },
  };
}

function toReportResult<TData>(query: {
  data: TData | undefined;
  isPending: boolean;
  isFetching: boolean;
  error: ApiError | null;
  refetch: () => Promise<QueryObserverResult<TData, ApiError>>;
}) {
  return {
    report: query.data ?? null,
    isPending: query.isPending,
    isFetching: query.isFetching,
    error: query.error ?? null,
    refetch: () => query.refetch(),
  };
}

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
export function useStockMovementReport(range: ResolvedReportRange | null) {
  const query = useGetInventoryReportsStockMovement<
    InventoryStockMovementReportResponse,
    ApiError
  >(reportQueryParams(range), buildQueryConfig(range, selectStockMovement));
  return toReportResult(query);
}

/** Fetches the gross-profit and COGS report for a resolved range. */
export function useGrossProfitReport(range: ResolvedReportRange | null) {
  const query = useGetInventoryReportsGrossProfit<
    InventoryGrossProfitResponse,
    ApiError
  >(reportQueryParams(range), buildQueryConfig(range, selectGrossProfit));
  return toReportResult(query);
}

/** Fetches the ingredient purchasing spend report for a resolved range. */
export function usePurchasingReport(range: ResolvedReportRange | null) {
  const query = useGetInventoryReportsPurchasing<
    InventoryPurchasingReportResponse,
    ApiError
  >(reportQueryParams(range), buildQueryConfig(range, selectPurchasing));
  return toReportResult(query);
}

/** Fetches the shrinkage and stock-adjustment report for a resolved range. */
export function useShrinkageReport(range: ResolvedReportRange | null) {
  const query = useGetInventoryReportsShrinkage<
    InventoryShrinkageReportResponse,
    ApiError
  >(reportQueryParams(range), buildQueryConfig(range, selectShrinkage));
  return toReportResult(query);
}

/** Builds the .xlsx download filename for a resolved range and inventory report section. */
export function inventoryReportExportFilename(
  range: ResolvedReportRange,
  section: InventoryReportExportSection,
): string {
  const prefix = section === "all" ? "bao-cao-kho" : `bao-cao-kho-${section}`;
  return `${prefix}-${range.fromKey}_${range.toKey}.xlsx`;
}

/** Downloads an inventory report Excel (.xlsx) workbook and triggers browser file download. */
export async function downloadInventoryReportsXLSX(
  range: ResolvedReportRange,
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
    void resolveForbidden(error);
    throw new Error(inventoryReportErrorMessage(error), { cause: error });
  }

  if (typeof window === "undefined" || typeof document === "undefined") {
    throw new Error("Trình duyệt không hỗ trợ tải xuống tập tin Excel.");
  }

  const objectUrl = URL.createObjectURL(blob);
  const anchor = document.createElement("a");
  anchor.href = objectUrl;
  anchor.download = filename;
  anchor.style.display = "none";
  document.body.appendChild(anchor);
  try {
    anchor.click();
  } finally {
    anchor.remove();
    window.setTimeout(() => URL.revokeObjectURL(objectUrl), 1000);
  }
  return filename;
}
