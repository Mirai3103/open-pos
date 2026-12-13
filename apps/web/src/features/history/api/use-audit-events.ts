import { useInfiniteQuery } from "@tanstack/react-query";
import {
  getAuditEvents,
  getGetAuditEventsQueryKey,
  useGetAuditEventsActors,
} from "@/api/generated/endpoints/audit/audit";
import type { AxiosRequestConfig } from "axios";
import type { GetAuditEventsParams } from "@/api/generated/models";
import { unwrap } from "@/lib/unwrap";
import { toAuditEventsParams, type AuditFilters } from "../lib/audit-filters";

// Axios would otherwise send `area[]=sales`; the server reads repeated `area`.
export const AUDIT_PARAMS_SERIALIZER: AxiosRequestConfig = { paramsSerializer: { indexes: null } };

/**
 * The paged Nhật ký read. A linked sale replaces the window with its Session id;
 * a window the server would reject (over 31 days, or backwards) never becomes a
 * request and surfaces as `rangeError` instead.
 */
export function useAuditEvents(filters: AuditFilters, now: Date, serviceSessionId?: string) {
  let params: GetAuditEventsParams | undefined;
  let rangeError: string | null = null;
  try {
    params = toAuditEventsParams(filters, now, serviceSessionId);
  } catch (error) {
    rangeError = error instanceof Error ? error.message : "Khoảng thời gian không hợp lệ";
  }

  const query = useInfiniteQuery({
    queryKey: [...getGetAuditEventsQueryKey(params), "infinite"],
    queryFn: ({ pageParam, signal }) =>
      getAuditEvents(
        pageParam ? { ...(params ?? {}), cursor: pageParam } : params,
        AUDIT_PARAMS_SERIALIZER,
        signal,
      ).then(unwrap),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.next_cursor || undefined,
    enabled: params !== undefined,
  });

  return { ...query, params, rangeError };
}

/** The staff facet: every identity that appears as an actor, all time. */
export function useAuditActors(enabled: boolean) {
  return useGetAuditEventsActors({ query: { select: unwrap, enabled } });
}
