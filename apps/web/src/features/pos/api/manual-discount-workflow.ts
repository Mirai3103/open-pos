import type {
  SalesDraftItemResponse,
  SalesManualDiscountResponse,
  SalesServiceSessionResponse,
} from "@/api/generated/models";
import { newRequestId } from "@/lib/command";
import { messageForError } from "@/lib/error-messages";
import {
  resolveBillDiscountTarget,
  zeroConfirmCheckForItem,
  zeroConfirmDiscountAmountVnd,
  type ManualDiscountKind,
  type ManualDiscountScope,
} from "../lib/manual-discount";
import { findCheckById } from "../lib/phase";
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
