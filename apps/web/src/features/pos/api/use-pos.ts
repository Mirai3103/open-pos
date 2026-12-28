import { useQueryClient } from "@tanstack/react-query";
import { useGetCatalogMenuSellable } from "@/api/generated/endpoints/catalog/catalog";
import {
  useGetSalesServiceSessionsId,
  useGetSalesServiceSessions,
  getGetSalesServiceSessionsQueryKey,
  useGetSalesServiceSessionsIdCompletedSale,
  getGetSalesServiceSessionsIdQueryKey,
  usePostSalesServiceSessionsTakeaway,
  usePutSalesServiceSessionsIdNote,
  usePutSalesServiceSessionsIdServiceMode,
  usePostSalesServiceSessionsIdDraft,
  usePostSalesServiceSessionsIdDraftItems,
  usePatchSalesServiceSessionsIdDraftItemsItemIdQuantity,
  usePatchSalesServiceSessionsIdDraftItemsItemIdSize,
  usePatchSalesServiceSessionsIdDraftItemsItemIdModifiers,
  usePatchSalesServiceSessionsIdDraftItemsItemIdPreparationNote,
  useDeleteSalesServiceSessionsIdDraftItemsItemId,
} from "@/api/generated/endpoints/sales/sales";
import { getGetPreparationQueueQueryKey } from "@/api/generated/endpoints/preparation/preparation";
import { getGetTablesOverviewQueryKey } from "@/api/generated/endpoints/tables/tables";
import { unwrap, unwrapNullable } from "@/lib/unwrap";
import { shouldPollSession, type ServiceMode } from "../lib/dine-in";
import { newRequestId } from "@/lib/command";
import { signalInterval, useRealtimeStore } from "@/stores/use-realtime-store";
import type {
  SalesServiceSessionResponse,
  SalesAddDraftItemCommand,
  SalesSetDraftItemQuantityCommand,
  SalesSetDraftItemSizeCommand,
  SalesSetDraftItemModifiersCommand,
  SalesSetDraftItemNoteCommand,
} from "@/api/generated/models";

/** The menu's fallback poll while change signals are not arriving. */
export const SELLABLE_MENU_POLL_MS = 30_000;

export function sellableMenuPollInterval(healthy: boolean): number {
  return signalInterval(healthy, SELLABLE_MENU_POLL_MS);
}

/**
 * Reads sellable menu categories and items.
 */
export function useSellableMenu() {
  const healthy = useRealtimeStore((s) => s.healthy);
  return useGetCatalogMenuSellable({
    query: {
      select: unwrapNullable,
      staleTime: 60_000,
      refetchInterval: sellableMenuPollInterval(healthy),
    },
  });
}

/** An in-progress order's fallback poll while change signals are not arriving. */
export const IN_PREPARATION_POLL_MS = 5_000;

/**
 * The open order's polling interval. An order with nothing in preparation has
 * no fast poll, only the slow fallback behind change signals.
 */
export function sessionPollInterval(
  healthy: boolean,
  session: SalesServiceSessionResponse | null | undefined,
): number {
  return signalInterval(healthy, shouldPollSession(session) ? IN_PREPARATION_POLL_MS : false);
}

/**
 * Reads single Service Session with its active Order Draft projection.
 */
export function useServiceSession(sessionId: string | null) {
  const healthy = useRealtimeStore((s) => s.healthy);
  return useGetSalesServiceSessionsId(sessionId ?? "", {
    query: {
      enabled: Boolean(sessionId),
      select: unwrap,
      staleTime: 5_000,
      refetchInterval: (query) => sessionPollInterval(healthy, query.state.data?.data),
    },
  });
}

/**
 * Fast while the cashier is looking at the list, slow while only the badge is.
 * Both are the fallback for change signals.
 */
export const ACTIVE_SESSIONS_POLL_MS = { open: 5_000, closed: 15_000 } as const;

/**
 * Every ACTIVE Service Session with its full projection: the cashier's
 * open-tabs view behind the "Đơn đang chờ" drawer.
 */
export function useActiveSessions(isDrawerOpen: boolean) {
  const healthy = useRealtimeStore((s) => s.healthy);
  return useGetSalesServiceSessions({
    query: {
      select: unwrap,
      refetchInterval: signalInterval(
        healthy,
        isDrawerOpen ? ACTIVE_SESSIONS_POLL_MS.open : ACTIVE_SESSIONS_POLL_MS.closed,
      ),
    },
  });
}

/**
 * The immutable Completed Sale of one closed Session. A Session that has not
 * closed answers 404, so this never retries.
 */
export function useCompletedSale(sessionId: string | null) {
  return useGetSalesServiceSessionsIdCompletedSale(sessionId ?? "", {
    query: {
      enabled: Boolean(sessionId),
      select: unwrap,
      retry: false,
      staleTime: Infinity,
    },
  });
}

/**
 * Mutation to open an anonymous Takeaway Service Session.
 */
export function useStartTakeawaySession() {
  const queryClient = useQueryClient();
  const mutation = usePostSalesServiceSessionsTakeaway();

  return {
    ...mutation,
    startTakeaway: async (requestId?: string) => {
      const rid = requestId ?? newRequestId();
      const res = await mutation.mutateAsync({
        data: { request_id: rid },
      });
      const data = unwrap(res);
      if (data.id) {
        queryClient.setQueryData(getGetSalesServiceSessionsIdQueryKey(data.id), res);
      }
      return data;
    },
  };
}

/**
 * Mutation to add an Order Draft item.
 */
export function useAddDraftItem(sessionId: string) {
  const queryClient = useQueryClient();
  const mutation = usePostSalesServiceSessionsIdDraftItems();

  return {
    ...mutation,
    addDraftItem: async (
      command: SalesAddDraftItemCommand,
      requestId?: string,
      targetSessionId?: string,
    ) => {
      const sid = targetSessionId || sessionId;
      const rid = requestId ?? command.request_id ?? newRequestId();
      const res = await mutation.mutateAsync({
        id: sid,
        data: { ...command, request_id: rid },
      });
      const data = unwrap(res);
      queryClient.setQueryData(getGetSalesServiceSessionsIdQueryKey(sid), res);
      return data;
    },
  };
}

/**
 * Mutation to update draft item quantity.
 */
export function useUpdateDraftItemQuantity(sessionId: string) {
  const queryClient = useQueryClient();
  const mutation = usePatchSalesServiceSessionsIdDraftItemsItemIdQuantity();

  return {
    ...mutation,
    updateQuantity: async (
      itemId: string,
      command: SalesSetDraftItemQuantityCommand,
      requestId?: string,
      targetSessionId?: string,
    ) => {
      const sid = targetSessionId || sessionId;
      const rid = requestId ?? command.request_id ?? newRequestId();
      const res = await mutation.mutateAsync({
        id: sid,
        itemId,
        data: { ...command, request_id: rid },
      });
      const data = unwrap(res);
      queryClient.setQueryData(getGetSalesServiceSessionsIdQueryKey(sid), res);
      return data;
    },
  };
}

/**
 * Mutation to update draft item size.
 */
export function useUpdateDraftItemSize(sessionId: string) {
  const queryClient = useQueryClient();
  const mutation = usePatchSalesServiceSessionsIdDraftItemsItemIdSize();

  return {
    ...mutation,
    updateSize: async (
      itemId: string,
      command: SalesSetDraftItemSizeCommand,
      requestId?: string,
      targetSessionId?: string,
    ) => {
      const sid = targetSessionId || sessionId;
      const rid = requestId ?? command.request_id ?? newRequestId();
      const res = await mutation.mutateAsync({
        id: sid,
        itemId,
        data: { ...command, request_id: rid },
      });
      const data = unwrap(res);
      queryClient.setQueryData(getGetSalesServiceSessionsIdQueryKey(sid), res);
      return data;
    },
  };
}

/**
 * Mutation to update draft item modifier options.
 */
export function useUpdateDraftItemModifiers(sessionId: string) {
  const queryClient = useQueryClient();
  const mutation = usePatchSalesServiceSessionsIdDraftItemsItemIdModifiers();

  return {
    ...mutation,
    updateModifiers: async (
      itemId: string,
      command: SalesSetDraftItemModifiersCommand,
      requestId?: string,
      targetSessionId?: string,
    ) => {
      const sid = targetSessionId || sessionId;
      const rid = requestId ?? command.request_id ?? newRequestId();
      const res = await mutation.mutateAsync({
        id: sid,
        itemId,
        data: { ...command, request_id: rid },
      });
      const data = unwrap(res);
      queryClient.setQueryData(getGetSalesServiceSessionsIdQueryKey(sid), res);
      return data;
    },
  };
}

/**
 * Mutation to update draft item preparation note.
 */
export function useUpdateDraftItemPreparationNote(sessionId: string) {
  const queryClient = useQueryClient();
  const mutation = usePatchSalesServiceSessionsIdDraftItemsItemIdPreparationNote();

  return {
    ...mutation,
    updatePreparationNote: async (
      itemId: string,
      command: SalesSetDraftItemNoteCommand,
      requestId?: string,
      targetSessionId?: string,
    ) => {
      const sid = targetSessionId || sessionId;
      const rid = requestId ?? command.request_id ?? newRequestId();
      const res = await mutation.mutateAsync({
        id: sid,
        itemId,
        data: { ...command, request_id: rid },
      });
      const data = unwrap(res);
      queryClient.setQueryData(getGetSalesServiceSessionsIdQueryKey(sid), res);
      return data;
    },
  };
}

/**
 * Mutation to remove one draft item.
 */
export function useRemoveDraftItem(sessionId: string) {
  const queryClient = useQueryClient();
  const mutation = useDeleteSalesServiceSessionsIdDraftItemsItemId();

  return {
    ...mutation,
    removeDraftItem: async (
      itemId: string,
      requestId?: string,
      targetSessionId?: string,
    ) => {
      const sid = targetSessionId || sessionId;
      const rid = requestId ?? newRequestId();
      const res = await mutation.mutateAsync({
        id: sid,
        itemId,
        data: { request_id: rid },
        params: { request_id: rid },
      });
      const data = unwrap(res);
      queryClient.setQueryData(getGetSalesServiceSessionsIdQueryKey(sid), res);
      return data;
    },
  };
}

/**
 * Opens a dine-in Session's next round. The server refuses while a draft is
 * editable or a committed round is unsent.
 */
export function useStartNextDraft() {
  const queryClient = useQueryClient();
  const mutation = usePostSalesServiceSessionsIdDraft();

  return {
    ...mutation,
    startNextDraft: async (sessionId: string, requestId?: string) => {
      const res = await mutation.mutateAsync({
        id: sessionId,
        data: { request_id: requestId ?? newRequestId() },
      });
      const data = unwrap(res);
      queryClient.setQueryData(getGetSalesServiceSessionsIdQueryKey(sessionId), res);
      return data;
    },
  };
}

/**
 * Sets or clears the single order note of an ACTIVE Service Session (including
 * after full payment). Does not trigger kitchen ticket printing.
 */
export function useSetOrderNote(sessionId: string) {
  const queryClient = useQueryClient();
  const mutation = usePutSalesServiceSessionsIdNote();

  return {
    isPending: mutation.isPending,
    setOrderNote: async (
      note: string,
      requestId?: string,
      targetSessionId?: string,
    ): Promise<SalesServiceSessionResponse> => {
      const sid = targetSessionId || sessionId;
      const res = await mutation.mutateAsync({
        id: sid,
        data: {
          request_id: requestId ?? newRequestId(),
          note: note.trim(),
        },
      });
      const data = unwrap(res);
      queryClient.setQueryData(getGetSalesServiceSessionsIdQueryKey(sid), res);
      void queryClient.invalidateQueries({ queryKey: getGetSalesServiceSessionsQueryKey() });
      void queryClient.invalidateQueries({ queryKey: getGetPreparationQueueQueryKey() });
      return data;
    },
  };
}

/**
 * Switches an active, uncommitted Service Session between DINE_IN and TAKEAWAY.
 */
export function useSetServiceMode() {
  const queryClient = useQueryClient();
  const mutation = usePutSalesServiceSessionsIdServiceMode();

  return {
    isPending: mutation.isPending,
    setServiceMode: async (
      sessionId: string,
      serviceMode: ServiceMode,
      requestId?: string,
    ): Promise<SalesServiceSessionResponse> => {
      const res = await mutation.mutateAsync({
        id: sessionId,
        data: {
          request_id: requestId ?? newRequestId(),
          service_mode: serviceMode,
        },
      });
      const data = unwrap(res);
      queryClient.setQueryData(getGetSalesServiceSessionsIdQueryKey(sessionId), res);
      void queryClient.invalidateQueries({ queryKey: getGetSalesServiceSessionsQueryKey() });
      void queryClient.invalidateQueries({ queryKey: getGetTablesOverviewQueryKey() });
      return data;
    },
  };
}
