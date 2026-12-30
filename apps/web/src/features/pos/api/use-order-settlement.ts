import * as React from "react";
import { useQueryClient } from "@tanstack/react-query";
import {
  usePostSalesChecksCheckIdPaymentsCash,
  usePostSalesChecksCheckIdPaymentsManualQr,
  usePostSalesServiceSessionsIdDraftCommit,
  usePostSalesServiceSessionsIdSubmit,
} from "@/api/generated/endpoints/sales/sales";
import type { SalesServiceSessionResponse } from "@/api/generated/models";
import { playErrorBuzz, playSuccessChirp } from "@/lib/sound";
import { isDineIn } from "../lib/dine-in";
import {
  createOrderSettlement,
  type OrderSettlement,
  type OrderSettlementCommands,
  type OrderSettlementEffects,
  type OrderSettlementState,
  type SettlementMode,
  type SettlementOutcome,
} from "./order-settlement";
import { applySessionProjection } from "./sales-session-command";

export interface UseOrderSettlementOptions {
  activeSessionId: string | null;
  session: SalesServiceSessionResponse | null;
  isShiftOpen: boolean;
  onDraftError: (message: string) => void;
  onSubmitted?: (session: SalesServiceSessionResponse, submittedOrderId: string) => void;
  onSettled?: (outcome: SettlementOutcome) => void;
  clearSession: () => void;
}

export type OrderSettlementFlow = OrderSettlementState &
  Omit<OrderSettlement, "getState" | "subscribe" | "sync">;

/**
 * Thin React adapter over the framework-free Order Settlement module: supplies
 * the generated mutation hooks + React Query projection reconciliation as the
 * command port, the real chirp/buzz and page callbacks as the effects port,
 * and subscribes the component to transient settlement state.
 */
export function useOrderSettlement(options: UseOrderSettlementOptions): OrderSettlementFlow {
  const queryClient = useQueryClient();
  const sid = options.activeSessionId ?? "";
  const commitMutation = usePostSalesServiceSessionsIdDraftCommit();
  const cashMutation = usePostSalesChecksCheckIdPaymentsCash({
    mutation: { meta: { sessionId: sid } },
  });
  const qrMutation = usePostSalesChecksCheckIdPaymentsManualQr({
    mutation: { meta: { sessionId: sid } },
  });
  const submitMutation = usePostSalesServiceSessionsIdSubmit();
  const mode: SettlementMode = isDineIn(options.session) ? "DINE_IN" : "TAKEAWAY";

  const buildCommands = (): OrderSettlementCommands => ({
    commitDraft: async (sessionId, command) => {
      const response = await commitMutation.mutateAsync({ id: sessionId, data: command });
      return applySessionProjection(queryClient, { write: { sessionId, response } });
    },
    payCash: async (checkId, command) => {
      const response = await cashMutation.mutateAsync({ checkId, data: command });
      return applySessionProjection(queryClient, { write: { sessionId: sid, response } });
    },
    payManualQr: async (checkId, command) => {
      const response = await qrMutation.mutateAsync({ checkId, data: command });
      return applySessionProjection(queryClient, { write: { sessionId: sid, response } });
    },
    submitOrder: async (sessionId, command) => {
      const response = await submitMutation.mutateAsync({ id: sessionId, data: command });
      return applySessionProjection(queryClient, {
        write: { sessionId, response },
        invalidate: ["sessionList"],
      });
    },
    invalidateSession: (sessionId) => {
      applySessionProjection(queryClient, { invalidateSessionIds: [sessionId] });
    },
  });

  // The settlement instance and its port objects are stable for the hook's
  // lifetime; the ports are refreshed in place after every render so their
  // closures always use the current mutation hooks and callbacks.
  const [bridge] = React.useState(() => {
    const commands = buildCommands();
    const effects: OrderSettlementEffects = {
      success: () => playSuccessChirp(),
      error: () => playErrorBuzz(),
      onDraftError: options.onDraftError,
      onSubmitted: options.onSubmitted,
      onSettled: options.onSettled,
      clearSession: options.clearSession,
    };
    const settlement = createOrderSettlement({
      context: {
        activeSessionId: options.activeSessionId,
        session: options.session,
        isShiftOpen: options.isShiftOpen,
        mode,
      },
      commands,
      effects,
    });
    return { settlement, commands, effects };
  });

  React.useEffect(() => {
    Object.assign(bridge.commands, buildCommands());
    Object.assign(bridge.effects, {
      onDraftError: (message: string) => options.onDraftError(message),
      onSubmitted: options.onSubmitted,
      onSettled: options.onSettled,
      clearSession: options.clearSession,
    });
  });

  React.useEffect(() => {
    bridge.settlement.sync({
      activeSessionId: options.activeSessionId,
      session: options.session,
      isShiftOpen: options.isShiftOpen,
      mode,
    });
  }, [bridge.settlement, options.activeSessionId, options.session, options.isShiftOpen, mode]);

  const state = React.useSyncExternalStore(bridge.settlement.subscribe, bridge.settlement.getState);
  return {
    ...state,
    openPaymentDialog: bridge.settlement.openPaymentDialog,
    closePaymentDialog: bridge.settlement.closePaymentDialog,
    confirmPayment: bridge.settlement.confirmPayment,
    prepareQr: bridge.settlement.prepareQr,
    confirmQrPayment: bridge.settlement.confirmQrPayment,
    sendToBar: bridge.settlement.sendToBar,
    submitOrder: bridge.settlement.submitOrder,
    finishPayment: bridge.settlement.finishPayment,
    nextCustomer: bridge.settlement.nextCustomer,
    clearSendError: bridge.settlement.clearSendError,
    confirmZero: bridge.settlement.confirmZero,
    dismissZero: bridge.settlement.dismissZero,
  };
}
