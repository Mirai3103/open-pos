import * as React from "react";
import { useQueryClient } from "@tanstack/react-query";
import { usePostPreparationUnitsCancel } from "@/api/generated/endpoints/preparation/preparation";
import {
  usePostSalesServiceSessionsIdAbandon,
  usePostSalesServiceSessionsIdDraftClear,
  usePostSalesServiceSessionsIdMerge,
  usePostSalesServiceSessionsIdWithdrawRound,
} from "@/api/generated/endpoints/sales/sales";
import { createRetryableRequestId } from "@/lib/command";
import { unwrap } from "@/lib/unwrap";
import type { PreparationCancelUnitsResponse } from "@/api/generated/models";
import { applySessionProjection } from "./sales-session-command";

export type AbandonReason = "CUSTOMER_REQUEST" | "CUSTOMER_LEFT";

export const CANCEL_UNIT_REASONS = [
  { value: "CUSTOMER_REQUEST", label: "Khách yêu cầu" },
  { value: "ORDER_ENTRY_ERROR", label: "Lỗi nhập đơn" },
  { value: "ITEM_UNAVAILABLE", label: "Món không có sẵn" },
  { value: "OTHER", label: "Lý do khác" },
] as const;

export const CANCEL_UNIT_REASON_LABELS: Record<string, string> = {
  CUSTOMER_REQUEST: "Khách yêu cầu",
  ORDER_ENTRY_ERROR: "Lỗi nhập đơn",
  ITEM_UNAVAILABLE: "Món không có sẵn",
  OTHER: "Lý do khác",
};

/**
 * Hủy đơn / Hủy bàn, Xóa món đang soạn, Bỏ đợt chưa gửi bếp and Gộp bàn for
 * one Session. Each returns the projection the server answered with.
 *
 * Merge answers the SURVIVOR's projection, so it is written under the
 * survivor's key; the absorbed Session is invalidated, which makes a tab
 * still on it read MERGED and follow the party.
 */
export function useSessionActions(sessionId: string) {
  const queryClient = useQueryClient();
  const abandonMutation = usePostSalesServiceSessionsIdAbandon();
  const clearMutation = usePostSalesServiceSessionsIdDraftClear();
  const withdrawMutation = usePostSalesServiceSessionsIdWithdrawRound();
  const mergeMutation = usePostSalesServiceSessionsIdMerge();
  const cancelUnitsMutation = usePostPreparationUnitsCancel({
    mutation: { meta: { sessionId } },
  });

  const [ids] = React.useState(() => ({
    abandon: createRetryableRequestId(),
    clear: createRetryableRequestId(),
    withdraw: createRetryableRequestId(),
    merge: createRetryableRequestId(),
    cancelUnits: createRetryableRequestId(),
  }));

  return {
    isPending:
      abandonMutation.isPending ||
      clearMutation.isPending ||
      withdrawMutation.isPending ||
      mergeMutation.isPending ||
      cancelUnitsMutation.isPending,

    abandon: async (reason: AbandonReason) => {
      const requestIds = ids.abandon;
      const res = await abandonMutation.mutateAsync({
        id: sessionId,
        data: { request_id: requestIds.idFor(`${sessionId}|${reason}`), reason },
      });
      const projection = applySessionProjection(queryClient, {
        write: { sessionId, response: res },
        invalidate: ["sessionList", "tablesOverview"],
      });
      requestIds.reset();
      return projection;
    },

    clearDraft: async () => {
      const requestIds = ids.clear;
      const res = await clearMutation.mutateAsync({
        id: sessionId,
        data: { request_id: requestIds.idFor(sessionId) },
      });
      const projection = applySessionProjection(queryClient, {
        write: { sessionId, response: res },
        invalidate: ["sessionList", "tablesOverview"],
      });
      requestIds.reset();
      return projection;
    },

    withdrawRound: async (reason: string, note?: string) => {
      const requestIds = ids.withdraw;
      const res = await withdrawMutation.mutateAsync({
        id: sessionId,
        data: {
          request_id: requestIds.idFor(`${sessionId}|${reason}|${note ?? ""}`),
          reason,
          note,
        },
      });
      const projection = applySessionProjection(queryClient, {
        write: { sessionId, response: res },
        invalidate: ["sessionList", "tablesOverview"],
      });
      requestIds.reset();
      return projection;
    },

    merge: async (intoSessionId: string) => {
      const requestIds = ids.merge;
      const res = await mergeMutation.mutateAsync({
        id: sessionId,
        data: {
          request_id: requestIds.idFor(`${sessionId}|${intoSessionId}`),
          into_service_session_id: intoSessionId,
        },
      });
      const survivor = applySessionProjection(queryClient, {
        write: { sessionId: intoSessionId, response: res },
        invalidateSessionIds: [sessionId],
        invalidate: ["sessionList", "tablesOverview"],
      });
      requestIds.reset();
      return survivor;
    },

    cancelUnit: async (
      unitId: string,
      reason: string,
      note?: string,
    ): Promise<PreparationCancelUnitsResponse> => {
      const requestIds = ids.cancelUnits;
      const trimmedNote = note?.trim() || undefined;
      const res = await cancelUnitsMutation.mutateAsync({
        data: {
          request_id: requestIds.idFor(`${sessionId}|${unitId}|${reason}|${trimmedNote ?? ""}`),
          kind: "CANCELLATION",
          preparation_unit_ids: [unitId],
          reason,
          note: trimmedNote,
        },
      });
      const data = unwrap(res);
      requestIds.reset();
      applySessionProjection(queryClient, {
        invalidateSessionIds: [sessionId],
        invalidate: ["sessionList", "preparationQueue"],
      });
      return data;
    },
  };
}
