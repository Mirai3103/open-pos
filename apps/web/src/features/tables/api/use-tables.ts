import { useQueryClient, type UseQueryResult } from "@tanstack/react-query";
import {
  useGetTablesOverview,
  usePostTables,
  usePatchTablesTableIdName,
  usePatchTablesTableIdAvailability,
} from "@/api/generated/endpoints/tables/tables";
import {
  usePostSalesServiceSessionsDineIn,
  usePutSalesServiceSessionsIdTables,
} from "@/api/generated/endpoints/sales/sales";
import type { TablesTableOverviewRow } from "@/api/generated/models";
import { applySessionProjection } from "@/features/pos/api/sales-session-command";
import { unwrap, type ApiError } from "@/lib/unwrap";
import { signalInterval, useRealtimeStore } from "@/stores/use-realtime-store";

/** The floor's fallback poll while change signals are not arriving. */
export const TABLES_OVERVIEW_POLL_MS = 10_000;

export function useTablesOverview(): UseQueryResult<TablesTableOverviewRow[], ApiError> {
  const healthy = useRealtimeStore((s) => s.healthy);
  return useGetTablesOverview<TablesTableOverviewRow[], ApiError>({
    query: { select: unwrap, refetchInterval: signalInterval(healthy, TABLES_OVERVIEW_POLL_MS) },
  });
}

function useInvalidateFloor() {
  const queryClient = useQueryClient();
  return () => {
    applySessionProjection(queryClient, {
      invalidate: ["tablesOverview", "sessionList"],
    });
  };
}

/** Seats a party: opens a dine-in Service Session at one or more Tables. */
export function useStartDineInSession() {
  const queryClient = useQueryClient();
  const invalidateFloor = useInvalidateFloor();
  const mutation = usePostSalesServiceSessionsDineIn();

  return {
    isPending: mutation.isPending,
    startDineIn: async (tableIds: string[], requestId: string) => {
      const res = await mutation.mutateAsync({ data: { request_id: requestId, table_ids: tableIds } });
      return applySessionProjection(queryClient, {
        write: { response: res },
        invalidate: ["tablesOverview", "sessionList"],
      });
    },
  };
}

/** Replaces a dine-in Session's Tables: move, add, and release in one command. */
export function useSetSessionTables() {
  const queryClient = useQueryClient();
  const invalidateFloor = useInvalidateFloor();
  const mutation = usePutSalesServiceSessionsIdTables();

  return {
    isPending: mutation.isPending,
    setTables: async (sessionId: string, tableIds: string[], requestId: string) => {
      const res = await mutation.mutateAsync({
        id: sessionId,
        data: { request_id: requestId, table_ids: tableIds },
      });
      return applySessionProjection(queryClient, {
        write: { sessionId, response: res },
        invalidate: ["tablesOverview", "sessionList"],
      });
    },
  };
}

/** Table administration, for holders of tables.administer. */
export function useTableAdmin() {
  const invalidateFloor = useInvalidateFloor();
  const create = usePostTables();
  const rename = usePatchTablesTableIdName();
  const availability = usePatchTablesTableIdAvailability();

  return {
    isPending: create.isPending || rename.isPending || availability.isPending,
    createTable: async (name: string, requestId: string) => {
      const data = unwrap(await create.mutateAsync({ data: { request_id: requestId, name } }));
      invalidateFloor();
      return data;
    },
    renameTable: async (tableId: string, name: string, requestId: string) => {
      const data = unwrap(
        await rename.mutateAsync({ tableId, data: { request_id: requestId, name } }),
      );
      invalidateFloor();
      return data;
    },
    setAvailability: async (tableId: string, available: boolean, requestId: string) => {
      const data = unwrap(
        await availability.mutateAsync({ tableId, data: { request_id: requestId, available } }),
      );
      invalidateFloor();
      return data;
    },
  };
}
