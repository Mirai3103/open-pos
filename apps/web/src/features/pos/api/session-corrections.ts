import type {
  SalesPreparationUnitResponse,
  SalesServiceSessionResponse,
} from "@/api/generated/models";
import type { CancellationPrintInput } from "@/features/printing/use-operational-print";
import { messageForError } from "@/lib/error-messages";
import { isDineIn } from "../lib/dine-in";
import {
  cancelActionFor,
  canWithdrawRound,
  type CancelAction,
  type CancelSurface,
} from "../lib/session-actions";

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

export interface CancelRequest {
  surface: CancelSurface;
  action: NonNullable<CancelAction>;
}

export interface SessionCorrectionsContext {
  activeSessionId: string | null;
  session: SalesServiceSessionResponse | null;
  sendError: string | null;
}

export interface SessionCorrectionsCommands {
  abandon(reason: AbandonReason): Promise<unknown>;
  clearDraft(): Promise<unknown>;
  withdrawRound(reason: string, note?: string): Promise<unknown>;
  cancelUnit(unitId: string, reason: string, note?: string): Promise<unknown>;
  merge(intoSessionId: string): Promise<unknown>;
}

export interface SessionCorrectionsEffects {
  clearSession(): void;
  leaveToFloor(): void;
  switchSession(sessionId: string): void;
  clearSendError(): void;
  onError(message: string): void;
}

export interface SessionCorrectionsPrintPort {
  canPrintKitchen: boolean;
  autoPrintCancellationTicket(input: CancellationPrintInput): void;
  showPostCancelBanner(itemName: string, input: CancellationPrintInput): void;
}

export interface SessionCorrectionsState {
  cancelRequest: CancelRequest | null;
  withdrawOpen: boolean;
  cancelUnit: SalesPreparationUnitResponse | null;
  mergeOpen: boolean;
  changeTablesOpen: boolean;
  isPending: boolean;
  isModalOpen: boolean;
}

export interface SessionCorrections {
  getState(): SessionCorrectionsState;
  subscribe(listener: () => void): () => void;
  sync(context: SessionCorrectionsContext): void;
  requestCancel(surface: CancelSurface): void;
  dismissCancel(): void;
  confirmCancel(): Promise<void>;
  requestWithdraw(): void;
  dismissWithdraw(): void;
  confirmWithdraw(reason: string, note?: string): Promise<void>;
  requestCancelUnit(unit: SalesPreparationUnitResponse): void;
  dismissCancelUnit(): void;
  confirmCancelUnit(reason: string, note?: string): Promise<void>;
  openMerge(): void;
  closeMerge(): void;
  confirmMerge(intoSessionId: string): Promise<void>;
  openChangeTables(): void;
  closeChangeTables(): void;
  changeTablesOpened(sessionId: string): void;
}

export interface SessionCorrectionsDeps {
  context: SessionCorrectionsContext;
  commands: SessionCorrectionsCommands;
  effects: SessionCorrectionsEffects;
  print: SessionCorrectionsPrintPort;
}

const REST_STATE: SessionCorrectionsState = {
  cancelRequest: null,
  withdrawOpen: false,
  cancelUnit: null,
  mergeOpen: false,
  changeTablesOpen: false,
  isPending: false,
  isModalOpen: false,
};

/** Builds the kitchen cancellation ticket payload for one cancelled unit. */
export function buildCancellationPrintInput(
  session: SalesServiceSessionResponse | null | undefined,
  unit: SalesPreparationUnitResponse,
  reason: string,
  note?: string,
  now: Date = new Date(),
): CancellationPrintInput {
  return {
    serviceNumber: session?.service_number ?? unit.service_number ?? "",
    serviceMode: isDineIn(session) ? "DINE_IN" : "TAKEAWAY",
    tableNames: (session?.tables ?? [])
      .map((table) => table.name?.trim() ?? "")
      .filter((name) => name.length > 0),
    reasonLabel: note?.trim() || CANCEL_UNIT_REASON_LABELS[reason] || reason,
    orderNote: session?.order_note ?? null,
    occurredAt: now,
    units: [
      {
        id: unit.id ?? "",
        itemName: unit.item_name ?? "",
        sizeName: unit.size_name ?? null,
        modifiers: (unit.modifiers ?? [])
          .map((modifier) => modifier.option_name?.trim() ?? "")
          .filter(Boolean),
        preparationNote: unit.preparation_note ?? null,
        stationName: unit.station_name?.trim() || null,
        skipKitchenTicket: unit.skip_kitchen_ticket ?? false,
        printLabel: unit.print_label ?? false,
        priority: unit.priority,
        state: "CANCELLED",
        unitPriceVnd: null,
      },
    ],
  };
}

export function createSessionCorrections(deps: SessionCorrectionsDeps): SessionCorrections {
  const { commands, effects, print } = deps;
  let context = deps.context;
  let generation = 0;
  let pending = 0;
  let state = REST_STATE;
  const listeners = new Set<() => void>();

  const emit = () => {
    for (const listener of listeners) listener();
  };

  const setState = (patch: Partial<SessionCorrectionsState>) => {
    const next = { ...state, ...patch };
    next.isModalOpen =
      next.cancelRequest !== null ||
      next.withdrawOpen ||
      next.cancelUnit !== null ||
      next.mergeOpen ||
      next.changeTablesOpen;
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

  const requestCancel = (surface: CancelSurface) => {
    if (!context.activeSessionId) return;
    const action = cancelActionFor(context.session, surface);
    if (action) setState({ cancelRequest: { surface, action } });
  };

  const dismissCancel = () => {
    if (state.cancelRequest === null) return;
    setState({ cancelRequest: null });
  };

  const confirmCancel = async (): Promise<void> => {
    const request = state.cancelRequest;
    if (!request) return;
    const token = generation;
    beginPending();
    try {
      switch (request.action) {
        case "abandon-takeaway": {
          const reason: AbandonReason =
            request.surface === "check" ? "CUSTOMER_LEFT" : "CUSTOMER_REQUEST";
          await commands.abandon(reason);
          if (token === generation) effects.clearSession();
          break;
        }
        case "clear-draft":
          await commands.clearDraft();
          break;
        case "abandon-table": {
          const hadTables = (context.session?.tables?.length ?? 0) > 0;
          await commands.abandon("CUSTOMER_REQUEST");
          if (token === generation) {
            if (hadTables) effects.leaveToFloor();
            else effects.clearSession();
          }
          break;
        }
      }
    } catch (err) {
      if (token === generation) effects.onError(messageForError(err));
    } finally {
      if (token === generation) {
        setState({ cancelRequest: null });
        endPending(token);
      }
    }
  };

  const requestWithdraw = () => {
    if (!context.activeSessionId) return;
    if (!canWithdrawRound(context.session, context.sendError)) return;
    setState({ withdrawOpen: true });
  };

  const dismissWithdraw = () => {
    if (!state.withdrawOpen) return;
    setState({ withdrawOpen: false });
  };

  const confirmWithdraw = async (reason: string, note?: string): Promise<void> => {
    if (!state.withdrawOpen) return;
    const token = generation;
    beginPending();
    try {
      await commands.withdrawRound(reason, note);
      if (token !== generation) return;
      effects.clearSendError();
      setState({ withdrawOpen: false });
    } catch (err) {
      if (token === generation) effects.onError(messageForError(err));
    } finally {
      endPending(token);
    }
  };

  const requestCancelUnit = (unit: SalesPreparationUnitResponse) => {
    if (!context.activeSessionId || !unit.id) return;
    setState({ cancelUnit: unit });
  };

  const dismissCancelUnit = () => {
    if (state.cancelUnit === null) return;
    setState({ cancelUnit: null });
  };

  const confirmCancelUnit = async (reason: string, note?: string): Promise<void> => {
    const targetUnit = state.cancelUnit;
    if (!targetUnit?.id) return;
    const unitId = targetUnit.id;
    const token = generation;
    beginPending();
    try {
      await commands.cancelUnit(unitId, reason, note);
      if (token !== generation) return;
      const input = buildCancellationPrintInput(context.session, targetUnit, reason, note);
      print.autoPrintCancellationTicket(input);
      if (print.canPrintKitchen) {
        print.showPostCancelBanner(targetUnit.item_name ?? "món", input);
      }
      setState({ cancelUnit: null });
    } catch (err) {
      if (token === generation) effects.onError(messageForError(err));
    } finally {
      endPending(token);
    }
  };

  const openMerge = () => {
    if (!context.activeSessionId) return;
    setState({ mergeOpen: true });
  };

  const closeMerge = () => {
    if (!state.mergeOpen) return;
    setState({ mergeOpen: false });
  };

  const confirmMerge = async (intoSessionId: string): Promise<void> => {
    if (!state.mergeOpen) return;
    const token = generation;
    beginPending();
    try {
      await commands.merge(intoSessionId);
      if (token !== generation) return;
      setState({ mergeOpen: false });
      effects.switchSession(intoSessionId);
    } catch (err) {
      if (token === generation) effects.onError(messageForError(err));
    } finally {
      endPending(token);
    }
  };

  const openChangeTables = () => {
    if (state.changeTablesOpen) return;
    setState({ changeTablesOpen: true });
  };

  const closeChangeTables = () => {
    if (!state.changeTablesOpen) return;
    setState({ changeTablesOpen: false });
  };

  const changeTablesOpened = (sessionId: string) => {
    effects.switchSession(sessionId);
    if (state.changeTablesOpen) setState({ changeTablesOpen: false });
  };

  const sync = (next: SessionCorrectionsContext) => {
    const switched = next.activeSessionId !== context.activeSessionId;
    context = next;
    if (!switched) return;
    generation += 1;
    pending = 0;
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
    requestCancel,
    dismissCancel,
    confirmCancel,
    requestWithdraw,
    dismissWithdraw,
    confirmWithdraw,
    requestCancelUnit,
    dismissCancelUnit,
    confirmCancelUnit,
    openMerge,
    closeMerge,
    confirmMerge,
    openChangeTables,
    closeChangeTables,
    changeTablesOpened,
  };
}
