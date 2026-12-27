import * as React from "react";
import { useQueryClient } from "@tanstack/react-query";
import {
  getGetPreparationQueueQueryKey,
  usePostPreparationUnitsCancel,
} from "@/api/generated/endpoints/preparation/preparation";
import {
  getGetSalesServiceSessionsIdQueryKey,
  getGetSalesServiceSessionsQueryKey,
  usePostSalesServiceSessionsIdAbandon,
  usePostSalesServiceSessionsIdDraftClear,
  usePostSalesServiceSessionsIdMerge,
  usePostSalesServiceSessionsIdWithdrawRound,
} from "@/api/generated/endpoints/sales/sales";
import { getGetTablesOverviewQueryKey } from "@/api/generated/endpoints/tables/tables";
import { newRequestId } from "@/lib/command";
import { isConflictError, unwrap } from "@/lib/unwrap";
import type {
  PreparationCancelUnitsResponse,
  SalesServiceSessionResponse,
} from "@/api/generated/models";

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
 * A request id that survives a failed attempt, so a retry of the same command
 * is idempotent on the server, and changes when the command itself changes: a
 * different reason or survivor is a different request.
 */
export function createRequestIds() {
  let current: { fingerprint: string; id: string } | null = null;
  return {
    forCommand(fingerprint: string): string {
      if (current?.fingerprint !== fingerprint) current = { fingerprint, id: newRequestId() };
      return current.id;
    },
    clear(): void {
      current = null;
    },
  };
}

type Envelope = Parameters<typeof unwrap<SalesServiceSessionResponse>>[0];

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
  const cancelUnitsMutation = usePostPreparationUnitsCancel();

  const idsRef = React.useRef({
    abandon: createRequestIds(),
    clear: createRequestIds(),
    withdraw: createRequestIds(),
    merge: createRequestIds(),
    cancelUnits: createRequestIds(),
  });

  const settle = (res: Envelope, writeTo: string): SalesServiceSessionResponse => {
    const projection = unwrap(res);
    queryClient.setQueryData(getGetSalesServiceSessionsIdQueryKey(writeTo), res);
    void queryClient.invalidateQueries({ queryKey: getGetSalesServiceSessionsQueryKey() });
    void queryClient.invalidateQueries({ queryKey: getGetTablesOverviewQueryKey() });
    return projection;
  };

  /**
   * A 409 means the command raced the server's state, and on a tab idle on a
   * Session another terminal merged it is the only signal there is: nothing
   * polls an idle Session. Refetch it so the pointer can follow the party.
   */
  const refetchOnConflict = async <T>(run: () => Promise<T>): Promise<T> => {
    try {
      return await run();
    } catch (err) {
      if (isConflictError(err)) {
        void queryClient.invalidateQueries({
          queryKey: getGetSalesServiceSessionsIdQueryKey(sessionId),
        });
      }
      throw err;
    }
  };

  return {
    isPending:
      abandonMutation.isPending ||
      clearMutation.isPending ||
      withdrawMutation.isPending ||
      mergeMutation.isPending ||
      cancelUnitsMutation.isPending,

    abandon: (reason: AbandonReason) =>
      refetchOnConflict(async () => {
        const ids = idsRef.current.abandon;
        const res = await abandonMutation.mutateAsync({
          id: sessionId,
          data: { request_id: ids.forCommand(`${sessionId}|${reason}`), reason },
        });
        const projection = settle(res, sessionId);
        ids.clear();
        return projection;
      }),

    clearDraft: () =>
      refetchOnConflict(async () => {
        const ids = idsRef.current.clear;
        const res = await clearMutation.mutateAsync({
          id: sessionId,
          data: { request_id: ids.forCommand(sessionId) },
        });
        const projection = settle(res, sessionId);
        ids.clear();
        return projection;
      }),

    withdrawRound: (reason: string, note?: string) =>
      refetchOnConflict(async () => {
        const ids = idsRef.current.withdraw;
        const res = await withdrawMutation.mutateAsync({
          id: sessionId,
          data: {
            request_id: ids.forCommand(`${sessionId}|${reason}|${note ?? ""}`),
            reason,
            note,
          },
        });
        const projection = settle(res, sessionId);
        ids.clear();
        return projection;
      }),

    merge: (intoSessionId: string) =>
      refetchOnConflict(async () => {
        const ids = idsRef.current.merge;
        const res = await mergeMutation.mutateAsync({
          id: sessionId,
          data: {
            request_id: ids.forCommand(`${sessionId}|${intoSessionId}`),
            into_service_session_id: intoSessionId,
          },
        });
        const survivor = settle(res, intoSessionId);
        ids.clear();
        void queryClient.invalidateQueries({
          queryKey: getGetSalesServiceSessionsIdQueryKey(sessionId),
        });
        return survivor;
      }),

    cancelUnit: (
      unitId: string,
      reason: string,
      note?: string,
    ): Promise<PreparationCancelUnitsResponse> =>
      refetchOnConflict(async () => {
        const ids = idsRef.current.cancelUnits;
        const trimmedNote = note?.trim() || undefined;
        const res = await cancelUnitsMutation.mutateAsync({
          data: {
            request_id: ids.forCommand(`${sessionId}|${unitId}|${reason}|${trimmedNote ?? ""}`),
            kind: "CANCELLATION",
            preparation_unit_ids: [unitId],
            reason,
            note: trimmedNote,
          },
        });
        const data = unwrap(res);
        ids.clear();
        void queryClient.invalidateQueries({
          queryKey: getGetSalesServiceSessionsIdQueryKey(sessionId),
        });
        void queryClient.invalidateQueries({ queryKey: getGetSalesServiceSessionsQueryKey() });
        void queryClient.invalidateQueries({ queryKey: getGetPreparationQueueQueryKey() });
        return data;
      }),
  };
}
