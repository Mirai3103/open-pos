import { useQueryClient } from "@tanstack/react-query";
import {
  getGetSalesServiceSessionsIdQueryKey,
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
import { newRequestId } from "@/lib/command";
import { unwrap } from "@/lib/unwrap";
import {
  zeroConfirmDiscountAmountVnd,
  type ManualDiscountKind,
} from "../lib/manual-discount";
import { findCheckById, listLiveChecks } from "../lib/phase";
import { isZeroDiscountUnconfirmedError } from "./use-checkout";

export interface SetManualDiscountInput {
  kind: ManualDiscountKind;
  value: number;
  reason: string;
  confirmZero?: boolean;
  requestId?: string;
}

export type ManualDiscountMutationTarget = {
  sessionId: string;
  kind: "DRAFT_ITEM" | "DRAFT_BILL" | "CHECK" | "COMMITTED_ITEM";
  targetId: string;
};

export interface ManualDiscountSubmitDeps {
  session: SalesServiceSessionResponse | null;
  setDraftItemDiscount: (itemId: string, input: SetManualDiscountInput) => Promise<unknown>;
  setDraftBillDiscount: (input: SetManualDiscountInput) => Promise<unknown>;
  setCheckDiscount: (checkId: string, input: SetManualDiscountInput) => Promise<unknown>;
  setCommittedItemDiscount: (
    committedItemId: string,
    input: SetManualDiscountInput,
  ) => Promise<unknown>;
  onSuccess: () => void;
  onZeroConfirm: (pending: { discountAmountVnd: number; retry: () => Promise<void> }) => void;
  onError: (err: unknown, confirmZero: boolean) => void;
  mintRequestId?: () => string;
}

/**
 * Runs a manual discount PUT mutation and intercepts DISCOUNT_ZERO_UNCONFIRMED
 * on Check/committed-item targets so confirming zero resends with
 * `confirmZero: true` and a NEW `request_id`.
 */
export async function executeManualDiscountSubmit(
  deps: ManualDiscountSubmitDeps,
  target: ManualDiscountMutationTarget,
  input: { kind: ManualDiscountKind; value: number; reason: string },
  confirmZero = false,
): Promise<void> {
  const mintId = deps.mintRequestId ?? newRequestId;
  const requestId = mintId();
  try {
    switch (target.kind) {
      case "DRAFT_ITEM":
        await deps.setDraftItemDiscount(target.targetId, { ...input, requestId });
        break;
      case "DRAFT_BILL":
        await deps.setDraftBillDiscount({ ...input, requestId });
        break;
      case "CHECK":
        await deps.setCheckDiscount(target.targetId, {
          ...input,
          requestId,
          confirmZero,
        });
        break;
      case "COMMITTED_ITEM":
        await deps.setCommittedItemDiscount(target.targetId, {
          ...input,
          requestId,
          confirmZero,
        });
        break;
    }
    deps.onSuccess();
  } catch (err) {
    if (isZeroDiscountUnconfirmedError(err) && !confirmZero) {
      const targetCheck =
        target.kind === "CHECK"
          ? findCheckById(deps.session, target.targetId)
          : target.kind === "COMMITTED_ITEM"
            ? (listLiveChecks(deps.session).find((c) =>
                (c.allocations ?? []).some((a) => a.committed_item_id === target.targetId),
              ) ?? null)
            : null;
      const discountAmountVnd = zeroConfirmDiscountAmountVnd(deps.session, targetCheck);
      deps.onZeroConfirm({
        discountAmountVnd,
        // Confirming zero settlement mints a fresh request_id on retry.
        retry: () => executeManualDiscountSubmit(deps, target, input, true),
      });
      return;
    }
    deps.onError(err, confirmZero);
  }
}

/**
 * Wraps the four manual discount PUT/DELETE pairs (draft item, draft bill,
 * committed item, Check bill) and keeps the active Session projection in sync.
 */
export function useManualDiscountMutations(sessionId: string) {
  const queryClient = useQueryClient();

  const putDraftItem = usePutSalesServiceSessionsIdDraftItemsItemIdDiscount();
  const deleteDraftItem = useDeleteSalesServiceSessionsIdDraftItemsItemIdDiscount();
  const putDraftBill = usePutSalesServiceSessionsIdDraftDiscount();
  const deleteDraftBill = useDeleteSalesServiceSessionsIdDraftDiscount();
  const putCheck = usePutSalesChecksCheckIdDiscount();
  const deleteCheck = useDeleteSalesChecksCheckIdDiscount();
  const putCommittedItem = usePutSalesServiceSessionsIdCommittedItemsCommittedItemIdDiscount();
  const deleteCommittedItem = useDeleteSalesServiceSessionsIdCommittedItemsCommittedItemIdDiscount();

  const storeProjection = (sid: string, res: unknown): SalesServiceSessionResponse => {
    const data = unwrap(res as { success?: boolean; data?: SalesServiceSessionResponse });
    queryClient.setQueryData(getGetSalesServiceSessionsIdQueryKey(sid), res);
    return data;
  };

  const refetchSession = (sid: string) =>
    queryClient.invalidateQueries({ queryKey: getGetSalesServiceSessionsIdQueryKey(sid) });

  const isPending =
    putDraftItem.isPending ||
    deleteDraftItem.isPending ||
    putDraftBill.isPending ||
    deleteDraftBill.isPending ||
    putCheck.isPending ||
    deleteCheck.isPending ||
    putCommittedItem.isPending ||
    deleteCommittedItem.isPending;

  return {
    isPending,
    refetchSession: (sid?: string) => refetchSession(sid || sessionId),

    setDraftItemDiscount: async (itemId: string, input: SetManualDiscountInput) => {
      const res = await putDraftItem.mutateAsync({
        id: sessionId,
        itemId,
        data: {
          request_id: input.requestId ?? newRequestId(),
          kind: input.kind,
          value: input.value,
          reason: input.reason,
        },
      });
      return storeProjection(sessionId, res);
    },

    removeDraftItemDiscount: async (itemId: string, requestId?: string) => {
      const rid = requestId ?? newRequestId();
      const res = await deleteDraftItem.mutateAsync({
        id: sessionId,
        itemId,
        data: { request_id: rid },
        params: { request_id: rid },
      });
      return storeProjection(sessionId, res);
    },

    setDraftBillDiscount: async (input: SetManualDiscountInput) => {
      const res = await putDraftBill.mutateAsync({
        id: sessionId,
        data: {
          request_id: input.requestId ?? newRequestId(),
          kind: input.kind,
          value: input.value,
          reason: input.reason,
        },
      });
      return storeProjection(sessionId, res);
    },

    removeDraftBillDiscount: async (requestId?: string) => {
      const rid = requestId ?? newRequestId();
      const res = await deleteDraftBill.mutateAsync({
        id: sessionId,
        data: { request_id: rid },
        params: { request_id: rid },
      });
      return storeProjection(sessionId, res);
    },

    setCheckDiscount: async (checkId: string, input: SetManualDiscountInput) => {
      const res = await putCheck.mutateAsync({
        checkId,
        data: {
          request_id: input.requestId ?? newRequestId(),
          kind: input.kind,
          value: input.value,
          reason: input.reason,
          ...(input.confirmZero ? { confirm_zero: true } : {}),
        },
      });
      return storeProjection(sessionId, res);
    },

    removeCheckDiscount: async (checkId: string, requestId?: string) => {
      const rid = requestId ?? newRequestId();
      const res = await deleteCheck.mutateAsync({
        checkId,
        data: { request_id: rid },
        params: { request_id: rid },
      });
      return storeProjection(sessionId, res);
    },

    setCommittedItemDiscount: async (committedItemId: string, input: SetManualDiscountInput) => {
      const res = await putCommittedItem.mutateAsync({
        id: sessionId,
        committedItemId,
        data: {
          request_id: input.requestId ?? newRequestId(),
          kind: input.kind,
          value: input.value,
          reason: input.reason,
          ...(input.confirmZero ? { confirm_zero: true } : {}),
        },
      });
      return storeProjection(sessionId, res);
    },

    removeCommittedItemDiscount: async (committedItemId: string, requestId?: string) => {
      const rid = requestId ?? newRequestId();
      const res = await deleteCommittedItem.mutateAsync({
        id: sessionId,
        committedItemId,
        data: { request_id: rid },
        params: { request_id: rid },
      });
      return storeProjection(sessionId, res);
    },
  };
}
