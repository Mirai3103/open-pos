import type {
  SalesCheckResponse,
  SalesDraftItemResponse,
  SalesManualDiscountResponse,
  SalesServiceSessionResponse,
} from "@/api/generated/models";
import { newRequestId } from "@/lib/command";
import { messageForError } from "@/lib/error-messages";
import {
  isCheckDiscountsLocked,
  zeroConfirmDiscountAmountVnd,
  type ManualDiscountKind,
  type ManualDiscountScope,
} from "../lib/manual-discount";
import { findCheckById, listLiveChecks } from "../lib/phase";
import { isZeroDiscountUnconfirmedError } from "./order-settlement";

export type ManualDiscountTargetKind = "DRAFT_ITEM" | "DRAFT_BILL" | "CHECK" | "COMMITTED_ITEM";

export interface ManualDiscountTarget {
  sessionId: string;
  scope: ManualDiscountScope;
  kind: ManualDiscountTargetKind;
  targetId: string;
  current: SalesManualDiscountResponse | null;
  error: string | null;
}

export interface ManualDiscountInput {
  kind: ManualDiscountKind;
  value: number;
  reason: string;
}

export interface ManualDiscountContext {
  activeSessionId: string | null;
  session: SalesServiceSessionResponse | null;
}

export interface SetManualDiscountCommand {
  request_id: string;
  kind: ManualDiscountKind;
  value: number;
  reason: string;
  confirm_zero?: boolean;
}

export interface ManualDiscountCommands {
  setDraftItemDiscount(itemId: string, command: SetManualDiscountCommand): Promise<void>;
  removeDraftItemDiscount(itemId: string, requestId: string): Promise<void>;
  setDraftBillDiscount(command: SetManualDiscountCommand): Promise<void>;
  removeDraftBillDiscount(requestId: string): Promise<void>;
  setCheckDiscount(checkId: string, command: SetManualDiscountCommand): Promise<void>;
  removeCheckDiscount(checkId: string, requestId: string): Promise<void>;
  setCommittedItemDiscount(
    committedItemId: string,
    command: SetManualDiscountCommand,
  ): Promise<void>;
  removeCommittedItemDiscount(committedItemId: string, requestId: string): Promise<void>;
}

export interface ManualDiscountEffects {
  onError(message: string): void;
}

export interface ManualDiscountState {
  target: ManualDiscountTarget | null;
  zeroConfirm: { discountAmountVnd: number } | null;
  isPending: boolean;
  isModalOpen: boolean;
}

export interface ManualDiscount {
  getState(): ManualDiscountState;
  subscribe(listener: () => void): () => void;
  sync(context: ManualDiscountContext): void;
  editDraftItem(item: SalesDraftItemResponse): void;
  editCommittedItem(
    committedItemId: string,
    current: SalesManualDiscountResponse | null,
  ): void;
  editBill(checkId?: string, current?: SalesManualDiscountResponse | null): void;
  closeDialog(): void;
  submit(input: ManualDiscountInput): Promise<void>;
  removeTarget(): Promise<void>;
  removeDraftItemDiscount(itemId: string): Promise<void>;
  removeCommittedItemDiscount(committedItemId: string): Promise<void>;
  removeBillDiscount(checkId?: string): Promise<void>;
  removeDraftBillDiscount(): Promise<void>;
  confirmZero(): Promise<void>;
  dismissZero(): void;
}

export interface ManualDiscountDeps {
  context: ManualDiscountContext;
  commands: ManualDiscountCommands;
  effects: ManualDiscountEffects;
  mintRequestId?: () => string;
}

/**
 * Finds the latest OPEN Check that a `CURRENT_UNPAID` draft commits onto,
 * matching the server's `LockCurrentOpenCheck` ordering (`created_at DESC`).
 */
export function latestOpenCheck(
  session: SalesServiceSessionResponse | null | undefined,
): SalesCheckResponse | null {
  const open = listLiveChecks(session).filter((check) => check.state === "OPEN");
  if (open.length === 0) return null;
  return open.reduce((latest, candidate) => {
    const latestAt = latest.created_at ?? "";
    const candidateAt = candidate.created_at ?? "";
    if (candidateAt !== "" && latestAt !== "" && candidateAt >= latestAt) {
      return candidate;
    }
    if (latestAt === "" && candidateAt !== "") return candidate;
    return latestAt === "" && candidateAt === "" ? candidate : latest;
  });
}

export type BillDiscountTarget =
  | { kind: "CHECK"; checkId: string; current: SalesManualDiscountResponse | null }
  | { kind: "DRAFT"; sessionId: string; current: SalesManualDiscountResponse | null }
  | { kind: "LOCKED" }
  | { kind: "NONE" };

/**
 * Decides which resource the POS bill discount control targets:
 * - An editable draft with NO open target Check edits the draft bill discount.
 * - An editable draft targeting an open Check (or a session with an open Check
 *   and no editable draft) edits that Check, or is LOCKED if it has a payment.
 */
export function resolveBillDiscountTarget(
  session: SalesServiceSessionResponse | null | undefined,
): BillDiscountTarget {
  if (!session?.id) return { kind: "NONE" };
  const draft = session.draft;
  const hasEditableDraft = draft?.state === "EDITABLE";
  const targetsExistingCheck =
    !hasEditableDraft || (draft?.check_target ?? "CURRENT_UNPAID") === "CURRENT_UNPAID";

  if (targetsExistingCheck) {
    const targetCheck = latestOpenCheck(session);
    if (targetCheck?.id) {
      if (isCheckDiscountsLocked(targetCheck)) return { kind: "LOCKED" };
      return {
        kind: "CHECK",
        checkId: targetCheck.id,
        current: targetCheck.manual_discount ?? null,
      };
    }
  }

  if (hasEditableDraft) {
    return {
      kind: "DRAFT",
      sessionId: session.id,
      current: draft?.manual_discount ?? null,
    };
  }

  return { kind: "NONE" };
}

/**
 * The Check a line discount would bring to zero, among those holding the item:
 * only one with nothing else on it can get there.
 */
export function zeroConfirmCheckForItem(
  session: SalesServiceSessionResponse | null | undefined,
  committedItemId: string,
): SalesCheckResponse | null {
  const holding = listLiveChecks(session).filter((check) =>
    (check.allocations ?? []).some((a) => a.committed_item_id === committedItemId),
  );
  const alone = holding.find((check) =>
    (check.allocations ?? []).every((a) => a.withdrawn || a.committed_item_id === committedItemId),
  );
  return alone ?? holding[0] ?? null;
}

/**
 * The bill discount still held by the unsent items while the bill control points
 * at a Check (typically after a table merge). Commit may refuse it, so the
 * cashier needs its own way to remove it.
 */
export function strandedDraftDiscount(
  session: SalesServiceSessionResponse | null | undefined,
): SalesManualDiscountResponse | null {
  if (session?.draft?.state !== "EDITABLE") return null;
  const target = resolveBillDiscountTarget(session);
  if (target.kind !== "CHECK" && target.kind !== "LOCKED") return null;
  return session.draft.manual_discount ?? null;
}

const REST_STATE: ManualDiscountState = {
  target: null,
  zeroConfirm: null,
  isPending: false,
  isModalOpen: false,
};

export function createManualDiscountWorkflow(deps: ManualDiscountDeps): ManualDiscount {
  const { commands, effects } = deps;
  const mint = deps.mintRequestId ?? newRequestId;
  let context = deps.context;
  let generation = 0;
  let pending = 0;
  let state = REST_STATE;
  let zeroIntent: { target: ManualDiscountTarget; input: ManualDiscountInput } | null = null;
  const listeners = new Set<() => void>();

  const emit = () => {
    for (const listener of listeners) listener();
  };

  const setState = (patch: Partial<ManualDiscountState>) => {
    const next = { ...state, ...patch };
    next.isModalOpen = next.target !== null || next.zeroConfirm !== null;
    state = next;
    emit();
  };

  const beginPending = () => {
    pending += 1;
    setState({ isPending: true });
  };

  const endPending = (token: number) => {
    if (token !== generation) return;
    pending = Math.max(0, pending - 1);
    setState({ isPending: pending > 0 });
  };

  const sendSet = (
    target: ManualDiscountTarget,
    input: ManualDiscountInput,
    confirmZero: boolean,
    requestId: string,
  ): Promise<void> => {
    const command: SetManualDiscountCommand = {
      request_id: requestId,
      kind: input.kind,
      value: input.value,
      reason: input.reason,
    };
    switch (target.kind) {
      case "DRAFT_ITEM":
        return commands.setDraftItemDiscount(target.targetId, command);
      case "DRAFT_BILL":
        return commands.setDraftBillDiscount(command);
      case "CHECK":
        return commands.setCheckDiscount(
          target.targetId,
          confirmZero ? { ...command, confirm_zero: true } : command,
        );
      case "COMMITTED_ITEM":
        return commands.setCommittedItemDiscount(
          target.targetId,
          confirmZero ? { ...command, confirm_zero: true } : command,
        );
    }
  };

  const runSet = async (
    target: ManualDiscountTarget,
    input: ManualDiscountInput,
    confirmZero: boolean,
  ): Promise<void> => {
    const token = generation;
    const requestId = mint();
    beginPending();
    try {
      await sendSet(target, input, confirmZero, requestId);
      if (token !== generation) return;
      if (!confirmZero) setState({ target: null });
    } catch (err) {
      if (token !== generation) return;
      if (isZeroDiscountUnconfirmedError(err) && !confirmZero) {
        const targetCheck =
          target.kind === "CHECK"
            ? findCheckById(context.session, target.targetId)
            : target.kind === "COMMITTED_ITEM"
              ? zeroConfirmCheckForItem(context.session, target.targetId)
              : null;
        zeroIntent = { target, input };
        setState({
          target: null,
          zeroConfirm: {
            discountAmountVnd: zeroConfirmDiscountAmountVnd(context.session, targetCheck),
          },
        });
        return;
      }
      const message = messageForError(err);
      if (confirmZero) {
        effects.onError(message);
        return;
      }
      if (state.target) setState({ target: { ...state.target, error: message } });
    } finally {
      endPending(token);
    }
  };

  const runDirect = async (operation: () => Promise<void>): Promise<void> => {
    const token = generation;
    beginPending();
    try {
      await operation();
    } catch (err) {
      if (token === generation) effects.onError(messageForError(err));
    } finally {
      endPending(token);
    }
  };

  const editDraftItem = (item: SalesDraftItemResponse) => {
    if (!context.activeSessionId || !item.id) return;
    setState({
      target: {
        sessionId: context.activeSessionId,
        scope: "ITEM",
        kind: "DRAFT_ITEM",
        targetId: item.id,
        current: item.manual_discount ?? null,
        error: null,
      },
    });
  };

  const editCommittedItem = (
    committedItemId: string,
    current: SalesManualDiscountResponse | null,
  ) => {
    if (!context.activeSessionId || !committedItemId) return;
    setState({
      target: {
        sessionId: context.activeSessionId,
        scope: "ITEM",
        kind: "COMMITTED_ITEM",
        targetId: committedItemId,
        current: current ?? null,
        error: null,
      },
    });
  };

  const editBill = (checkId?: string, current?: SalesManualDiscountResponse | null) => {
    if (!context.activeSessionId) return;
    if (typeof checkId === "string" && checkId.length > 0) {
      setState({
        target: {
          sessionId: context.activeSessionId,
          scope: "BILL",
          kind: "CHECK",
          targetId: checkId,
          current: current ?? null,
          error: null,
        },
      });
      return;
    }
    const target = resolveBillDiscountTarget(context.session);
    if (target.kind === "CHECK") {
      setState({
        target: {
          sessionId: context.activeSessionId,
          scope: "BILL",
          kind: "CHECK",
          targetId: target.checkId,
          current: target.current,
          error: null,
        },
      });
    } else if (target.kind === "DRAFT") {
      setState({
        target: {
          sessionId: context.activeSessionId,
          scope: "BILL",
          kind: "DRAFT_BILL",
          targetId: context.activeSessionId,
          current: target.current,
          error: null,
        },
      });
    }
  };

  const closeDialog = () => {
    if (state.target === null) return;
    setState({ target: null });
  };

  const submit = async (input: ManualDiscountInput): Promise<void> => {
    const target = state.target;
    if (!target) return;
    await runSet(target, input, false);
  };

  const removeTarget = async (): Promise<void> => {
    const target = state.target;
    if (!target) return;
    const token = generation;
    const requestId = mint();
    beginPending();
    try {
      switch (target.kind) {
        case "DRAFT_ITEM":
          await commands.removeDraftItemDiscount(target.targetId, requestId);
          break;
        case "DRAFT_BILL":
          await commands.removeDraftBillDiscount(requestId);
          break;
        case "CHECK":
          await commands.removeCheckDiscount(target.targetId, requestId);
          break;
        case "COMMITTED_ITEM":
          await commands.removeCommittedItemDiscount(target.targetId, requestId);
          break;
      }
      if (token !== generation) return;
      setState({ target: null });
    } catch (err) {
      if (token !== generation) return;
      if (state.target) setState({ target: { ...state.target, error: messageForError(err) } });
    } finally {
      endPending(token);
    }
  };

  const removeDraftItemDiscount = async (itemId: string): Promise<void> => {
    if (!context.activeSessionId || !itemId) return;
    await runDirect(() => commands.removeDraftItemDiscount(itemId, mint()));
  };

  const removeCommittedItemDiscount = async (committedItemId: string): Promise<void> => {
    if (!context.activeSessionId || !committedItemId) return;
    await runDirect(() => commands.removeCommittedItemDiscount(committedItemId, mint()));
  };

  const removeBillDiscount = async (checkId?: string): Promise<void> => {
    if (!context.activeSessionId) return;
    if (typeof checkId === "string" && checkId.length > 0) {
      await runDirect(() => commands.removeCheckDiscount(checkId, mint()));
      return;
    }
    const target = resolveBillDiscountTarget(context.session);
    if (target.kind === "CHECK") {
      await runDirect(() => commands.removeCheckDiscount(target.checkId, mint()));
    } else if (target.kind === "DRAFT") {
      await runDirect(() => commands.removeDraftBillDiscount(mint()));
    }
  };

  const removeDraftBillDiscount = async (): Promise<void> => {
    if (!context.activeSessionId) return;
    await runDirect(() => commands.removeDraftBillDiscount(mint()));
  };

  const confirmZero = async (): Promise<void> => {
    const intent = zeroIntent;
    if (!intent) return;
    const token = generation;
    await runSet(intent.target, intent.input, true);
    if (token !== generation) return;
    zeroIntent = null;
    if (state.zeroConfirm !== null) setState({ zeroConfirm: null });
  };

  const dismissZero = () => {
    zeroIntent = null;
    if (state.zeroConfirm !== null) setState({ zeroConfirm: null });
  };

  const sync = (next: ManualDiscountContext) => {
    const switched = next.activeSessionId !== context.activeSessionId;
    context = next;
    if (!switched) return;
    generation += 1;
    pending = 0;
    zeroIntent = null;
    state = REST_STATE;
    emit();
  };

  return {
    getState: () => state,
    subscribe: (listener) => {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
    sync,
    editDraftItem,
    editCommittedItem,
    editBill,
    closeDialog,
    submit,
    removeTarget,
    removeDraftItemDiscount,
    removeCommittedItemDiscount,
    removeBillDiscount,
    removeDraftBillDiscount,
    confirmZero,
    dismissZero,
  };
}
