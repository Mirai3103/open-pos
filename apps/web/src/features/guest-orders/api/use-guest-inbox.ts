import { useEffect, useRef } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { create } from "zustand";
import {
  getGetGuestOrdersInboxQueryKey,
  useGetGuestOrdersInbox,
  usePostGuestOrdersBillRequestsIdAcknowledge,
  usePostGuestOrdersIdConfirm,
  usePostGuestOrdersIdReject,
} from "@/api/generated/endpoints/guest-orders/guest-orders";
import { getSalesServiceSessionsId } from "@/api/generated/endpoints/sales/sales";
import type {
  GuestorderConfirmGuestOrderResponse,
  GuestorderStaffInboxResponse,
  SalesServiceSessionResponse,
} from "@/api/generated/models";
import { useOperationalPrint,
  type OperationalPrintController,
} from "@/features/printing/use-operational-print";
import { applySessionProjection } from "@/features/pos/api/sales-session-command";
import { useFeatureEnabled } from "@/features/store-features/api/use-store-features";
import { GUEST_QR_ORDER_FEATURE } from "@/features/store-features/lib/store-features";
import { createRetryableRequestId, type RetryableRequestId } from "@/lib/command";
import { playNewOrderChime } from "@/lib/sound";
import { isConflictError, unwrap, type ApiError } from "@/lib/unwrap";
import {
  usePreferencesStore,
  type KitchenAutoPrintMode,
} from "@/stores/use-preferences-store";
import { signalInterval, useRealtimeStore } from "@/stores/use-realtime-store";
import { useSessionStore } from "@/stores/use-session-store";
import {
  countInboxItems,
  type GuestOrderConfirmInput,
  type GuestOrderRejectInput,
} from "../lib/inbox-helpers";

/**
 * Fetches the updated Service Session after a guest QR order is confirmed and
 * triggers the same operational auto-print flow used for staff-submitted orders.
 * Never throws: a failed fetch/print must never revert a confirmed order.
 */
export async function autoPrintConfirmedGuestOrder(
  payload: Pick<GuestorderConfirmGuestOrderResponse, "service_session_id" | "order_id">,
  deps: {
    kitchenAutoPrint: KitchenAutoPrintMode;
    operationalPrint: Pick<
      OperationalPrintController,
      "canPrintKitchen" | "canPrintLabels" | "autoPrintAfterSubmit"
    >;
    fetchSession: (sessionId: string) => Promise<SalesServiceSessionResponse>;
  },
): Promise<void> {
  const shouldAutoPrint =
    (deps.kitchenAutoPrint === "kitchen" && deps.operationalPrint.canPrintKitchen) ||
    (deps.kitchenAutoPrint === "label" && deps.operationalPrint.canPrintLabels);
  if (!shouldAutoPrint || !payload.service_session_id || !payload.order_id) {
    return;
  }
  try {
    const session = await deps.fetchSession(payload.service_session_id);
    await deps.operationalPrint.autoPrintAfterSubmit(session, payload.order_id);
  } catch {
    // Order is already committed and sent to preparation; print errors stay non-blocking.
  }
}

/**
 * The staff inbox's fallback poll while change signals are not arriving, active
 * while guest QR ordering is on for sales operators.
 */
export const GUEST_INBOX_POLL_MS = 5_000;

interface GuestInboxDrawerState {
  open: boolean;
  filterTableId: string | null;
  openDrawer: (tableId?: string | null) => void;
  setOpen: (open: boolean) => void;
  clearFilter: () => void;
}

/**
 * Shared drawer state so both PosHeader ("Từ bàn") and TablesView floor badges
 * drive one single <GuestInboxDrawer /> instance mounted in the persistent POS shell.
 */
export const useGuestInboxDrawerStore = create<GuestInboxDrawerState>((set) => ({
  open: false,
  filterTableId: null,
  openDrawer: (tableId = null) => set({ open: true, filterTableId: tableId ?? null }),
  setOpen: (open) => set((prev) => ({ open, filterTableId: open ? prev.filterTableId : null })),
  clearFilter: () => set({ filterTableId: null }),
}));

export function useGuestInboxEnabled(): boolean {
  const authenticated = useSessionStore((s) => s.state === "authenticated");
  const canOperateSales = useSessionStore((s) => s.capabilities.includes("sales.operate"));
  const featureEnabled = useFeatureEnabled(GUEST_QR_ORDER_FEATURE);
  return authenticated && canOperateSales && featureEnabled;
}

export interface UseGuestInboxOptions {
  /** Only the single persistent header subscriber enables chime to avoid duplicate sounds. */
  enableChime?: boolean;
}

export function useGuestInbox(options: UseGuestInboxOptions = {}) {
  const { enableChime = false } = options;
  const enabled = useGuestInboxEnabled();
  const healthy = useRealtimeStore((s) => s.healthy);

  const query = useGetGuestOrdersInbox<GuestorderStaffInboxResponse, ApiError>({
    query: {
      select: unwrap,
      enabled,
      refetchInterval: enabled ? signalInterval(healthy, GUEST_INBOX_POLL_MS) : false,
      staleTime: 0,
    },
  });

  const totalCount = countInboxItems(query.data);

  // Skip initial mount load so page load doesn't chime; chime only when total count increases.
  const prevCountRef = useRef<number | null>(null);
  useEffect(() => {
    if (!enabled) {
      prevCountRef.current = null;
      return;
    }
    if (!enableChime || !query.data) return;

    const prev = prevCountRef.current;
    if (prev !== null && totalCount > prev) {
      playNewOrderChime();
    }
    prevCountRef.current = totalCount;
  }, [enableChime, enabled, query.data, totalCount]);

  return {
    ...query,
    enabled,
    totalCount,
  };
}

export function useGuestInboxActions() {
  const queryClient = useQueryClient();
  const confirmMutation = usePostGuestOrdersIdConfirm();
  const rejectMutation = usePostGuestOrdersIdReject();
  const acknowledgeMutation = usePostGuestOrdersBillRequestsIdAcknowledge();
  const operationalPrint = useOperationalPrint();
  const kitchenAutoPrint = usePreferencesStore((s) => s.kitchenAutoPrint);
  const requestIdsRef = useRef(new Map<string, RetryableRequestId>());
  const requestIdFor = (key: string, payload: unknown): string => {
    let ids = requestIdsRef.current.get(key);
    if (!ids) {
      ids = createRetryableRequestId();
      requestIdsRef.current.set(key, ids);
    }
    return ids.idFor(payload);
  };

  const invalidateAfterMutation = (sessionId?: string | null) => {
    void queryClient.invalidateQueries({ queryKey: getGetGuestOrdersInboxQueryKey() });
    applySessionProjection(queryClient, {
      invalidate: ["sessionList", "tablesOverview"],
      invalidateSessionIds: sessionId ? [sessionId] : [],
    });
  };

  return {
    isConfirming: confirmMutation.isPending,
    isRejecting: rejectMutation.isPending,
    isAcknowledging: acknowledgeMutation.isPending,

    confirmOrder: async (orderId: string, data: GuestOrderConfirmInput) => {
      try {
        const key = `confirm:${orderId}`;
        const res = await confirmMutation.mutateAsync({
          id: orderId,
          data: { ...data, request_id: requestIdFor(key, data) },
        });
        const payload = unwrap(res);
        requestIdsRef.current.delete(key);
        invalidateAfterMutation(payload.service_session_id);
        void autoPrintConfirmedGuestOrder(payload, {
          kitchenAutoPrint,
          operationalPrint,
          fetchSession: async (sessionId) => {
            const sessionRes = await getSalesServiceSessionsId(sessionId);
            return applySessionProjection(queryClient, {
              write: { sessionId, response: sessionRes },
            });
          },
        });
        return payload;
      } catch (err) {
        if (isConflictError(err)) {
          void queryClient.invalidateQueries({ queryKey: getGetGuestOrdersInboxQueryKey() });
        }
        throw err;
      }
    },

    rejectOrder: async (orderId: string, data: GuestOrderRejectInput) => {
      try {
        const key = `reject:${orderId}`;
        const res = await rejectMutation.mutateAsync({
          id: orderId,
          data: { ...data, request_id: requestIdFor(key, data) },
        });
        const payload = unwrap(res);
        requestIdsRef.current.delete(key);
        invalidateAfterMutation();
        return payload;
      } catch (err) {
        if (isConflictError(err)) {
          void queryClient.invalidateQueries({ queryKey: getGetGuestOrdersInboxQueryKey() });
        }
        throw err;
      }
    },

    acknowledgeBill: async (billRequestId: string, activeSessionId?: string | null) => {
      try {
        const key = `ack:${billRequestId}`;
        const res = await acknowledgeMutation.mutateAsync({
          id: billRequestId,
          data: { request_id: requestIdFor(key, billRequestId) },
        });
        const payload = unwrap(res);
        requestIdsRef.current.delete(key);
        invalidateAfterMutation(activeSessionId);
        return payload;
      } catch (err) {
        if (isConflictError(err)) {
          void queryClient.invalidateQueries({ queryKey: getGetGuestOrdersInboxQueryKey() });
        }
        throw err;
      }
    },
  };
}
