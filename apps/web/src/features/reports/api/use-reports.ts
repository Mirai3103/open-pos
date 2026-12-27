import { useEffect, useState } from "react";
import { keepPreviousData, useQueryClient } from "@tanstack/react-query";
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
import { messageForError } from "@/lib/error-messages";
import { resolveForbidden } from "@/lib/query-client";
import { ApiError, unwrap } from "@/lib/unwrap";
import { signalInterval, useRealtimeStore } from "@/stores/use-realtime-store";
import { toReportApiParams, type ResolvedReportRange } from "../lib/period";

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

export function useOverviewReport(range: ResolvedReportRange | null) {
  const query = useGetReportsOverview<ReportsOverviewReportResponse, ApiError>(
    range ? toReportApiParams(range) : { from: "", to: "" },
    {
      query: {
        ...REPORT_QUERY_OPTIONS,
        enabled: range !== null,
        select: selectOverview,
        placeholderData: keepPreviousData,
      },
    },
  );
  return {
    report: query.data ?? null,
    isPending: query.isPending,
    isFetching: query.isFetching,
    error: query.error ?? null,
    refetch: () => query.refetch(),
  };
}

export function useProductsReport(range: ResolvedReportRange | null, enabled = true) {
  const query = useGetReportsProducts<ReportsProductsReportResponse, ApiError>(
    range ? toReportApiParams(range) : { from: "", to: "" },
    {
      query: {
        ...REPORT_QUERY_OPTIONS,
        enabled: enabled && range !== null,
        select: selectProducts,
        placeholderData: keepPreviousData,
      },
    },
  );
  return {
    report: query.data ?? null,
    isPending: query.isPending,
    isFetching: query.isFetching,
    error: query.error ?? null,
    refetch: () => query.refetch(),
  };
}

export function useShiftsReport(range: ResolvedReportRange | null) {
  const query = useGetReportsShifts<ReportsShiftsReportResponse, ApiError>(
    range ? toReportApiParams(range) : { from: "", to: "" },
    {
      query: {
        ...REPORT_QUERY_OPTIONS,
        enabled: range !== null,
        select: selectShifts,
        placeholderData: keepPreviousData,
      },
    },
  );
  return {
    report: query.data ?? null,
    isPending: query.isPending,
    isFetching: query.isFetching,
    error: query.error ?? null,
    refetch: () => query.refetch(),
  };
}

export function useOperationsReport(range: ResolvedReportRange | null) {
  const query = useGetReportsOperations<ReportsOperationsReportResponse, ApiError>(
    range ? toReportApiParams(range) : { from: "", to: "" },
    {
      query: {
        ...REPORT_QUERY_OPTIONS,
        enabled: range !== null,
        select: selectOperations,
        placeholderData: keepPreviousData,
      },
    },
  );
  return {
    report: query.data ?? null,
    isPending: query.isPending,
    isFetching: query.isFetching,
    error: query.error ?? null,
    refetch: () => query.refetch(),
  };
}

export function usePromotionsReport(range: ResolvedReportRange | null) {
  const query = useGetReportsPromotions<ReportsPromotionsReportResponse, ApiError>(
    range ? toReportApiParams(range) : { from: "", to: "" },
    {
      query: {
        ...REPORT_QUERY_OPTIONS,
        enabled: range !== null,
        select: selectPromotions,
        placeholderData: keepPreviousData,
      },
    },
  );
  return {
    report: query.data ?? null,
    isPending: query.isPending,
    isFetching: query.isFetching,
    error: query.error ?? null,
    refetch: () => query.refetch(),
  };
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

export function reportExportFilename(
  range: ResolvedReportRange,
  section: ReportExportSection,
): string {
  const prefix = section === "all" ? "bao-cao-kinh-doanh" : `bao-cao-${section}`;
  return `${prefix}-${range.fromKey}_${range.toKey}.xlsx`;
}

export async function downloadReportsXLSX(
  range: ResolvedReportRange,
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
    void resolveForbidden(error);
    throw new Error(reportErrorMessage(error), { cause: error });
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
