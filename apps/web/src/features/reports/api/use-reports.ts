import { useEffect, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { getGetFeaturesQueryKey } from "@/api/generated/endpoints/features/features";
import {
  getGetReportsShiftsShiftIdDetailQueryKey,
  getReportsExportXlsx,
  useGetReportsOperations,
  useGetReportsOverview,
  useGetReportsProducts,
  useGetReportsPromotions,
  useGetReportsShifts,
  useGetReportsShiftsShiftIdDetail,
  useGetReportsShiftsShiftIdHandover,
} from "@/api/generated/endpoints/reports/reports";
import type {
  GetReportsExportXlsxSection,
  GetReportsOperations200,
  GetReportsOverview200,
  GetReportsProducts200,
  GetReportsPromotions200,
  GetReportsShifts200,
  GetReportsShiftsShiftIdDetail200,
  GetReportsShiftsShiftIdHandover200,
  ReportsOperationsReportResponse,
  ReportsOverviewReportResponse,
  ReportsProductsReportResponse,
  ReportsPromotionsReportResponse,
  ReportsShiftDetailResponse,
  ReportsShiftHandoverResponse,
  ReportsShiftsReportResponse,
} from "@/api/generated/models";
import type { ReportExportConfig } from "@/components/reports/report-page-shell";
import { toReportApiParams, type DateRange } from "@/lib/date-range";
import { downloadBlobFile } from "@/lib/download-blob";
import { messageForError } from "@/lib/error-messages";
import { reportQueryOptions, reportQueryParams, useReportQuery } from "@/lib/report-query";
import { ApiError, unwrap } from "@/lib/unwrap";
import { signalInterval, useRealtimeStore } from "@/stores/use-realtime-store";

export type ReportExportSection = GetReportsExportXlsxSection;

const REPORT_QUERY_OPTIONS = {
  staleTime: 30_000,
  refetchOnWindowFocus: false,
} as const;

const selectOverview = (res: GetReportsOverview200): ReportsOverviewReportResponse => unwrap(res);
const selectProducts = (res: GetReportsProducts200): ReportsProductsReportResponse => unwrap(res);
const selectShifts = (res: GetReportsShifts200): ReportsShiftsReportResponse => unwrap(res);
const selectOperations = (res: GetReportsOperations200): ReportsOperationsReportResponse => unwrap(res);
const selectPromotions = (res: GetReportsPromotions200): ReportsPromotionsReportResponse => unwrap(res);
const selectHandover = (res: GetReportsShiftsShiftIdHandover200): ReportsShiftHandoverResponse => unwrap(res);
const selectShiftDetail = (res: GetReportsShiftsShiftIdDetail200): ReportsShiftDetailResponse => unwrap(res);

export function reportErrorMessage(error: unknown): string {
  if (error instanceof ApiError) {
    if (error.code === "INVALID_PERIOD") {
      return "Khoảng thời gian báo cáo không hợp lệ (tối đa 366 ngày).";
    }
    if (error.code === "SHIFT_NOT_RECONCILING_OR_CLOSED") {
      return "Ca làm việc chưa ở trạng thái đối soát hoặc đã đóng.";
    }
    if (error.code === "UNKNOWN") {
      if (error.status === 401) return "Phiên đăng nhập đã hết hạn. Vui lòng đăng nhập lại.";
      if (error.status === 403) return "Bạn không có quyền xem hoặc xuất báo cáo.";
      if (error.status === 400) return "Khoảng thời gian báo cáo không hợp lệ.";
      if (error.status === 404) return "Không tìm thấy dữ liệu báo cáo.";
    }
  }
  return messageForError(error);
}

export function useOverviewReport(range: DateRange | null) {
  return useReportQuery(
    useGetReportsOverview<ReportsOverviewReportResponse, ApiError>(
      reportQueryParams(range),
      reportQueryOptions(range, selectOverview),
    ),
  );
}

export function useProductsReport(range: DateRange | null) {
  return useReportQuery(
    useGetReportsProducts<ReportsProductsReportResponse, ApiError>(
      reportQueryParams(range),
      reportQueryOptions(range, selectProducts),
    ),
  );
}

export function useShiftsReport(range: DateRange | null) {
  return useReportQuery(
    useGetReportsShifts<ReportsShiftsReportResponse, ApiError>(
      reportQueryParams(range),
      reportQueryOptions(range, selectShifts),
    ),
  );
}

export function useOperationsReport(range: DateRange | null) {
  return useReportQuery(
    useGetReportsOperations<ReportsOperationsReportResponse, ApiError>(
      reportQueryParams(range),
      reportQueryOptions(range, selectOperations),
    ),
  );
}

export function usePromotionsReport(range: DateRange | null) {
  return useReportQuery(
    useGetReportsPromotions<ReportsPromotionsReportResponse, ApiError>(
      reportQueryParams(range),
      reportQueryOptions(range, selectPromotions),
    ),
  );
}

export function useShiftHandover(shiftId: string | null, enabled = true) {
  const query = useGetReportsShiftsShiftIdHandover<ReportsShiftHandoverResponse, ApiError>(
    shiftId ?? "",
    {
      query: {
        ...REPORT_QUERY_OPTIONS,
        enabled: enabled && shiftId !== null && shiftId.length > 0,
        select: selectHandover,
      },
    },
  );
  return {
    handover: query.data ?? null,
    isPending: query.isPending,
    isFetching: query.isFetching,
    error: query.error ?? null,
    refetch: () => query.refetch(),
  };
}

export function useShiftDetail(
  shiftId: string | null,
  options?: { enabled?: boolean; live?: boolean },
) {
  const queryClient = useQueryClient();
  const live = options?.live ?? false;
  const requestedEnabled = options?.enabled ?? true;
  const healthy = useRealtimeStore((s) => (live ? s.healthy : false));

  const [prevShiftId, setPrevShiftId] = useState(shiftId);
  const [prevRequestedEnabled, setPrevRequestedEnabled] = useState(requestedEnabled);
  const [forbidden, setForbidden] = useState<{ shiftId: string; error: ApiError } | null>(null);

  if (shiftId !== prevShiftId) {
    setPrevShiftId(shiftId);
    if (forbidden !== null) setForbidden(null);
  }
  if (requestedEnabled !== prevRequestedEnabled) {
    setPrevRequestedEnabled(requestedEnabled);
    if (requestedEnabled && forbidden !== null) setForbidden(null);
  }

  const activeForbiddenError =
    shiftId !== null && forbidden?.shiftId === shiftId ? forbidden.error : null;
  const enabled = Boolean(shiftId) && requestedEnabled && activeForbiddenError === null;

  const query = useGetReportsShiftsShiftIdDetail<ReportsShiftDetailResponse, ApiError>(
    shiftId ?? "",
    {
      query: {
        refetchOnWindowFocus: REPORT_QUERY_OPTIONS.refetchOnWindowFocus,
        staleTime: live ? 15_000 : REPORT_QUERY_OPTIONS.staleTime,
        refetchInterval: live ? signalInterval(healthy, false) : false,
        enabled,
        select: selectShiftDetail,
        retry: (count, err) => (err?.status === 403 ? false : count < 1),
      },
    },
  );

  // Latch a 403 before commit so the observer sees enabled: false before
  // removeQueries clears the cache entry (preventing an infinite refetch loop).
  const forbiddenError = query.error?.status === 403 ? query.error : null;
  if (shiftId !== null && forbiddenError !== null && activeForbiddenError === null) {
    setForbidden({ shiftId, error: forbiddenError });
  }

  const effectiveError = activeForbiddenError ?? query.error ?? null;
  const isForbidden = effectiveError?.status === 403;

  // If blind_shift_count is turned on mid-shift while SSE is dropped, purge
  // cached financial figures immediately and refresh /features.
  useEffect(() => {
    if (shiftId && query.error?.status === 403) {
      void queryClient.invalidateQueries({ queryKey: getGetFeaturesQueryKey() });
      queryClient.removeQueries({ queryKey: getGetReportsShiftsShiftIdDetailQueryKey(shiftId) });
    }
  }, [query.error, shiftId, queryClient]);

  return {
    detail: isForbidden ? null : (query.data ?? null),
    isPending: isForbidden ? false : query.isPending,
    isFetching: query.isFetching,
    error: effectiveError,
    refetch: () => {
      if (forbidden !== null) setForbidden(null);
      return query.refetch();
    },
  };
}

const REPORT_EXPORT_SECTION_META: Record<
  Exclude<ReportExportSection, "all">,
  { hint: string }
> = {
  overview: { hint: "Tổng quan, theo ngày & theo giờ (3 sheet)" },
  products: { hint: "Thực đơn, món bán & topping" },
  shifts: { hint: "Ca làm việc & đối soát" },
  operations: { hint: "Vận hành, KDS & thất thoát" },
  promotions: { hint: "Chương trình khuyến mãi" },
};

export function reportExportConfig(
  section: Exclude<ReportExportSection, "all">,
): ReportExportConfig {
  return {
    allLabel: "Xuất toàn bộ kỳ (7 sheet)",
    allHint: "Tổng quan, ngày, giờ, món, ca, vận hành & khuyến mãi",
    sectionLabel: "Xuất tab hiện tại",
    sectionHint: REPORT_EXPORT_SECTION_META[section].hint,
    download: (range, target) => downloadReportsXLSX(range, target === "all" ? "all" : section),
  };
}

export function reportExportFilename(
  range: DateRange,
  section: ReportExportSection,
): string {
  const prefix = section === "all" ? "bao-cao-kinh-doanh" : `bao-cao-${section}`;
  return `${prefix}-${range.fromKey}_${range.toKey}.xlsx`;
}

export async function downloadReportsXLSX(
  range: DateRange,
  section: ReportExportSection = "all",
): Promise<string> {
  const filename = reportExportFilename(range, section);
  let blob: Blob;
  try {
    blob = await getReportsExportXlsx({
      ...toReportApiParams(range),
      section,
    });
  } catch (error) {
    throw new Error(reportErrorMessage(error), { cause: error });
  }
  downloadBlobFile(blob, filename);
  return filename;
}
