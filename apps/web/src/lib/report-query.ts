import { keepPreviousData } from "@tanstack/react-query";
import { toReportApiParams, type DateRange } from "@/lib/date-range";
import type { ApiError } from "@/lib/unwrap";

export interface ReportApiParams {
  from: string;
  to: string;
  tz_offset_minutes?: number;
}

export interface ReportQueryConfig<TEnvelope, TData> {
  staleTime: number;
  refetchOnWindowFocus: boolean;
  enabled: boolean;
  select: (res: TEnvelope) => TData;
  placeholderData: typeof keepPreviousData;
}

export interface ReportQueryState<TData> {
  data: TData | undefined;
  isPending: boolean;
  isFetching: boolean;
  error: ApiError | null;
  refetch: () => Promise<unknown>;
}

export interface ReportQueryResult<TData> {
  report: TData | null;
  isPending: boolean;
  isFetching: boolean;
  error: ApiError | null;
  refetch: () => Promise<unknown>;
}

export const REPORT_QUERY_OPTIONS = {
  staleTime: 30_000,
  refetchOnWindowFocus: false,
} as const;

const EMPTY_PARAMS: ReportApiParams = { from: "", to: "" };

/** Query params for a report range: API bounds when valid, empty params while disabled. */
export function reportQueryParams(range: DateRange | null): ReportApiParams {
  return range ? toReportApiParams(range) : EMPTY_PARAMS;
}

/** Shared Orval query options for report hooks: 30s stale, range-gated, keepPreviousData, unwrap select. */
export function reportQueryOptions<TEnvelope, TData>(
  range: DateRange | null,
  select: (res: TEnvelope) => TData,
): { query: ReportQueryConfig<TEnvelope, TData> } {
  return {
    query: {
      ...REPORT_QUERY_OPTIONS,
      enabled: range !== null,
      select,
      placeholderData: keepPreviousData,
    },
  };
}

/** Maps any generated report query result to the shell's report/loading/error/refetch shape. */
export function useReportQuery<TData>(query: ReportQueryState<TData>): ReportQueryResult<TData> {
  return {
    report: query.data ?? null,
    isPending: query.isPending,
    isFetching: query.isFetching,
    error: query.error ?? null,
    refetch: () => query.refetch(),
  };
}
