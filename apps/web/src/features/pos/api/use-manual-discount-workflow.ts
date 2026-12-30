import * as React from "react";
import { useQueryClient } from "@tanstack/react-query";
import {
  useDeleteSalesChecksCheckIdDiscount,
  useDeleteSalesServiceSessionsIdCommittedItemsCommittedItemIdDiscount,
  useDeleteSalesServiceSessionsIdDraftDiscount,
  useDeleteSalesServiceSessionsIdDraftItemsItemIdDiscount,
  usePutSalesChecksCheckIdDiscount,
  usePutSalesServiceSessionsIdCommittedItemsCommittedItemIdDiscount,
  usePutSalesServiceSessionsIdDraftDiscount,
  usePutSalesServiceSessionsIdDraftItemsItemIdDiscount,
} from "@/api/generated/endpoints/sales/sales";
import type { SalesServiceSessionResponse } from "@/api/generated/models";
import {
  createManualDiscountWorkflow,
  type ManualDiscount,
  type ManualDiscountCommands,
  type ManualDiscountEffects,
  type ManualDiscountState,
} from "./manual-discount-workflow";
import { applySessionProjection } from "./sales-session-command";

export interface UseManualDiscountWorkflowOptions {
  activeSessionId: string | null;
  session: SalesServiceSessionResponse | null;
  onError: (message: string) => void;
}

export type ManualDiscountFlow = ManualDiscountState &
  Omit<ManualDiscount, "getState" | "subscribe" | "sync">;

/**
 * Thin React adapter over the framework-free Manual Discount workflow:
 * generated PUT/DELETE hooks + React Query projection reconciliation form the
 * command port; the page error toast is the only effect.
 */
export function useManualDiscountWorkflow(
  options: UseManualDiscountWorkflowOptions,
): ManualDiscountFlow {
  const queryClient = useQueryClient();
  const sid = options.activeSessionId ?? "";
  const putDraftItem = usePutSalesServiceSessionsIdDraftItemsItemIdDiscount();
  const deleteDraftItem = useDeleteSalesServiceSessionsIdDraftItemsItemIdDiscount();
  const putDraftBill = usePutSalesServiceSessionsIdDraftDiscount();
  const deleteDraftBill = useDeleteSalesServiceSessionsIdDraftDiscount();
  const putCheck = usePutSalesChecksCheckIdDiscount({ mutation: { meta: { sessionId: sid } } });
  const deleteCheck = useDeleteSalesChecksCheckIdDiscount({
    mutation: { meta: { sessionId: sid } },
  });
  const putCommittedItem =
    usePutSalesServiceSessionsIdCommittedItemsCommittedItemIdDiscount();
  const deleteCommittedItem =
    useDeleteSalesServiceSessionsIdCommittedItemsCommittedItemIdDiscount();

  const buildCommands = (): ManualDiscountCommands => ({
    setDraftItemDiscount: async (itemId, command) => {
      const response = await putDraftItem.mutateAsync({
        id: sid,
        itemId,
        data: {
          request_id: command.request_id,
          kind: command.kind,
          value: command.value,
          reason: command.reason,
        },
      });
      applySessionProjection(queryClient, { write: { sessionId: sid, response } });
    },
    removeDraftItemDiscount: async (itemId, requestId) => {
      const response = await deleteDraftItem.mutateAsync({
        id: sid,
        itemId,
        data: { request_id: requestId },
        params: { request_id: requestId },
      });
      applySessionProjection(queryClient, { write: { sessionId: sid, response } });
    },
    setDraftBillDiscount: async (command) => {
      const response = await putDraftBill.mutateAsync({
        id: sid,
        data: {
          request_id: command.request_id,
          kind: command.kind,
          value: command.value,
          reason: command.reason,
        },
      });
      applySessionProjection(queryClient, { write: { sessionId: sid, response } });
    },
    removeDraftBillDiscount: async (requestId) => {
      const response = await deleteDraftBill.mutateAsync({
        id: sid,
        data: { request_id: requestId },
        params: { request_id: requestId },
      });
      applySessionProjection(queryClient, { write: { sessionId: sid, response } });
    },
    setCheckDiscount: async (checkId, command) => {
      const response = await putCheck.mutateAsync({
        checkId,
        data: {
          request_id: command.request_id,
          kind: command.kind,
          value: command.value,
          reason: command.reason,
          ...(command.confirm_zero ? { confirm_zero: true } : {}),
        },
      });
      applySessionProjection(queryClient, { write: { sessionId: sid, response } });
    },
    removeCheckDiscount: async (checkId, requestId) => {
      const response = await deleteCheck.mutateAsync({
        checkId,
        data: { request_id: requestId },
        params: { request_id: requestId },
      });
      applySessionProjection(queryClient, { write: { sessionId: sid, response } });
    },
    setCommittedItemDiscount: async (committedItemId, command) => {
      const response = await putCommittedItem.mutateAsync({
        id: sid,
        committedItemId,
        data: {
          request_id: command.request_id,
          kind: command.kind,
          value: command.value,
          reason: command.reason,
          ...(command.confirm_zero ? { confirm_zero: true } : {}),
        },
      });
      applySessionProjection(queryClient, { write: { sessionId: sid, response } });
    },
    removeCommittedItemDiscount: async (committedItemId, requestId) => {
      const response = await deleteCommittedItem.mutateAsync({
        id: sid,
        committedItemId,
        data: { request_id: requestId },
        params: { request_id: requestId },
      });
      applySessionProjection(queryClient, { write: { sessionId: sid, response } });
    },
  });

  const [bridge] = React.useState(() => {
    const commands = buildCommands();
    const effects: ManualDiscountEffects = {
      onError: (message) => options.onError(message),
    };
    const workflow = createManualDiscountWorkflow({
      context: {
        activeSessionId: options.activeSessionId,
        session: options.session,
      },
      commands,
      effects,
    });
    return { workflow, commands, effects };
  });

  React.useEffect(() => {
    Object.assign(bridge.commands, buildCommands());
    Object.assign(bridge.effects, {
      onError: (message: string) => options.onError(message),
    });
  });

  React.useEffect(() => {
    bridge.workflow.sync({
      activeSessionId: options.activeSessionId,
      session: options.session,
    });
  }, [bridge.workflow, options.activeSessionId, options.session]);

  const state = React.useSyncExternalStore(bridge.workflow.subscribe, bridge.workflow.getState);
  return {
    ...state,
    editDraftItem: bridge.workflow.editDraftItem,
    editCommittedItem: bridge.workflow.editCommittedItem,
    editBill: bridge.workflow.editBill,
    closeDialog: bridge.workflow.closeDialog,
    submit: bridge.workflow.submit,
    removeTarget: bridge.workflow.removeTarget,
    removeDraftItemDiscount: bridge.workflow.removeDraftItemDiscount,
    removeCommittedItemDiscount: bridge.workflow.removeCommittedItemDiscount,
    removeBillDiscount: bridge.workflow.removeBillDiscount,
    removeDraftBillDiscount: bridge.workflow.removeDraftBillDiscount,
    confirmZero: bridge.workflow.confirmZero,
    dismissZero: bridge.workflow.dismissZero,
  };
}
