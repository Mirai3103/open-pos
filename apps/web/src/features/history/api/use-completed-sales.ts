import { useInfiniteQuery } from "@tanstack/react-query";
import { getGetSalesCompletedSalesQueryKey, getSalesCompletedSales } from "@/api/generated/endpoints/sales/sales";
import type { GetSalesCompletedSalesParams } from "@/api/generated/models";
import { unwrap } from "@/lib/unwrap";
import { toCompletedSalesParams, type SalesFilters, type SalesViewer } from "../lib/sales-filters";

/**
 * The paged "Đơn đã bán" list. Scope comes from the server: a Cashier's request
 * carries no window and the response says CURRENT_SHIFT. A window the server
 * would reject (over 31 days, or backwards) never becomes a request; the panel
 * shows `rangeError` instead.
 */
export function useCompletedSales(filters: SalesFilters, scope: SalesViewer) {
  let params: GetSalesCompletedSalesParams | undefined;
  let rangeError: string | null = null;
  try {
    params = toCompletedSalesParams(filters, scope);
  } catch (error) {
    rangeError = error instanceof Error ? error.message : "Khoảng thời gian không hợp lệ";
  }

  const query = useInfiniteQuery({
    queryKey: [...getGetSalesCompletedSalesQueryKey(params), "infinite"],
    queryFn: ({ pageParam, signal }) =>
      getSalesCompletedSales(pageParam ? { ...(params ?? {}), cursor: pageParam } : params, undefined, signal).then(
        unwrap,
      ),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.next_cursor || undefined,
    enabled: params !== undefined,
  });

  return { ...query, params, rangeError };
}
