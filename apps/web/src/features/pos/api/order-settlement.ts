import type { SalesCheckResponse, SalesServiceSessionResponse } from "@/api/generated/models";
import { findNewlySubmittedOrderId } from "@/features/printing/use-operational-print";
import { newRequestId } from "@/lib/command";
import { messageForError } from "@/lib/error-messages";
import { ApiError } from "@/lib/unwrap";
import { canCollect, deriveDineInStatus, planSendToBar } from "../lib/dine-in";
import { draftExpectedChargeVnd } from "../lib/discounts";
import { zeroConfirmDiscountAmountVnd } from "../lib/manual-discount";
import { latestPaymentChangeDue } from "../lib/payment";
import type { PaymentMethod } from "../lib/payment-method";
import {
  derivePosPhase,
  findCheckById,
  hasMultipleOpenChecks,
  hasUnsubmittedWork,
  listLiveChecks,
  selectOpenCheck,
  type SubmitStatus,
} from "../lib/phase";

/**
 * Shown when Commit lands a balance different from the estimate the cashier saw
 * (e.g. a promotion window closed right before confirming).
 */
export const COMMITTED_TOTAL_CHANGED_MESSAGE =
  "Số tiền đã thay đổi sau khi chốt đơn. Vui lòng kiểm tra và xác nhận lại.";

/** Shown when confirmPayment catches the Check drifting under the dialog. */
export const STALE_PAYMENT_TOTAL_MESSAGE = "Số tiền cần thu đã thay đổi, vui lòng thử lại.";

/** Commit-time revalidation failures that send the cashier back to the draft. */
export const COMMIT_FAILURE_CODES: Readonly<Record<string, true>> = {
  EMPTY_DRAFT: true,
  COMMIT_MENU_ITEM_UNAVAILABLE: true,
  COMMIT_MENU_ITEM_RETIRED: true,
  COMMIT_SIZE_REQUIRED: true,
  COMMIT_SIZE_INVALID: true,
  COMMIT_SIZE_UNAVAILABLE: true,
  COMMIT_SIZE_RETIRED: true,
  COMMIT_MODIFIER_OPTION_INVALID: true,
  COMMIT_MODIFIER_OPTION_UNAVAILABLE: true,
  COMMIT_MODIFIER_OPTION_RETIRED: true,
  COMMIT_MODIFIER_GROUP_INVALID: true,
  COMMIT_MODIFIER_GROUP_RETIRED: true,
};

/** Submit refusals that mean the work already reached the bar. */
export const SUBMIT_ALREADY_DONE_CODES: Readonly<Record<string, true>> = {
  NOTHING_TO_SUBMIT: true,
};

/** True when the server refused a Check or Commit because it drops the Check to 0 ₫ without confirmation. */
export function isZeroDiscountUnconfirmedError(err: unknown): boolean {
  return err instanceof ApiError && err.code === "DISCOUNT_ZERO_UNCONFIRMED";
}

export function classifySendFailure(err: unknown): "draft" | "done" | "retry" {
  if (err instanceof ApiError && COMMIT_FAILURE_CODES[err.code] === true) return "draft";
  if (err instanceof ApiError && SUBMIT_ALREADY_DONE_CODES[err.code] === true) return "done";
  return "retry";
}

export type SettlementMode = "TAKEAWAY" | "DINE_IN";

export interface OrderSettlementContext {
  activeSessionId: string | null;
  session: SalesServiceSessionResponse | null;
  isShiftOpen: boolean;
  mode: SettlementMode;
}

/** The Sales commands Order Settlement calls; production maps them to HTTP + React Query, tests to an in-memory Sales server. */
export interface OrderSettlementCommands {
  commitDraft(
    sessionId: string,
    command: { request_id: string; confirm_zero?: boolean },
  ): Promise<SalesServiceSessionResponse>;
  payCash(
    checkId: string,
    command: { request_id: string; applied_amount_vnd: number; cash_tendered_vnd: number },
  ): Promise<SalesServiceSessionResponse>;
  payManualQr(
    checkId: string,
    command: { request_id: string; applied_amount_vnd: number; receipt_observed_in_bank_app: true },
  ): Promise<SalesServiceSessionResponse>;
  submitOrder(
    sessionId: string,
    command: { request_id: string },
  ): Promise<SalesServiceSessionResponse>;
  /** Marks the Session detail stale after a refusal that proves it moved (NOTHING_TO_SUBMIT). */
  invalidateSession(sessionId: string): void;
}

export interface SettlementOutcome {
  session: SalesServiceSessionResponse;
  checkId: string;
  submittedOrderId: string | null;
  submitSucceeded: boolean;
  serviceMode: SettlementMode;
}

export interface OrderSettlementEffects {
  /** The success chirp. */
  success(): void;
  /** The error buzz. */
  error(): void;
  /** Commit revalidation failures belong on the page-level draft toast. */
  onDraftError(message: string): void;
  /** Fired (non-blocking) once a fresh submit returns the updated session and new Order ID. */
  onSubmitted?(session: SalesServiceSessionResponse, submittedOrderId: string): void;
  /** Fired (non-blocking) when the money side settles; receipt/kitchen auto-print attaches here. */
  onSettled?(outcome: SettlementOutcome): void;
  /** Clears the active Session for the next customer. */
  clearSession?(): void;
}

export interface OrderSettlementState {
  isPaymentOpen: boolean;
  isPaying: boolean;
  paymentError: string | null;
  changeDueVnd: number | null;
  paidMethod: PaymentMethod | null;
  paidAmountVnd: number | null;
  /** The amount shown on the payment dialog: draft estimate, or the captured Check balance once committed. */
  paymentTotalVnd: number;
  isSending: boolean;
  sendError: string | null;
  submitStatus: SubmitStatus;
  submitError: string | null;
  /** Pending zero-bill confirmation when a Commit returned DISCOUNT_ZERO_UNCONFIRMED. */
  zeroConfirm: { discountAmountVnd: number } | null;
}

export interface OrderSettlement {
  getState(): OrderSettlementState;
  subscribe(listener: () => void): () => void;
  sync(context: OrderSettlementContext): void;
  openPaymentDialog(): void;
  closePaymentDialog(): void;
  confirmPayment(tenderedVnd: number): Promise<void>;
  prepareQr(): Promise<void>;
  confirmQrPayment(): Promise<void>;
  sendToBar(): Promise<void>;
  submitOrder(): Promise<void>;
  finishPayment(): void;
  nextCustomer(): void;
  clearSendError(): void;
  confirmZero(): Promise<void>;
  dismissZero(): void;
}

export interface OrderSettlementDeps {
  context: OrderSettlementContext;
  commands: OrderSettlementCommands;
  effects: OrderSettlementEffects;
  mint?: () => string;
}

export interface PaymentSnapshot {
  checkId: string;
  balanceVnd: number;
}

/**
 * True when the Check being paid moved since the dialog captured it: a
 * different Check opened, its balance changed because another terminal sent a
 * new round into the same one, or it disappeared (settled elsewhere).
 */
export function isPaymentSnapshotStale(
  captured: PaymentSnapshot | null,
  current: { id?: string | null; balance_vnd?: number | null } | null | undefined,
): boolean {
  if (!captured) return false;
  if (!current?.id) return true;
  return current.id !== captured.checkId || (current.balance_vnd ?? 0) !== captured.balanceVnd;
}

interface PayIntent {
  id: string | null;
  method: PaymentMethod | null;
  checkId: string | null;
  balanceVnd: number | null;
}

interface SettlementIds {
  commit: string | null;
  submit: string | null;
  pay: PayIntent;
}

type PendingZero = { kind: "cash"; tenderedVnd: number } | { kind: "qr" } | { kind: "send" };

interface SubmitRunResult {
  ok: boolean;
  session: SalesServiceSessionResponse | null;
  orderId: string | null;
}

type SubmitAttempt =
  | { ok: true; session: SalesServiceSessionResponse | null; orderId: string | null }
  | { ok: false; error: unknown };

function emptyPayIntent(): PayIntent {
  return { id: null, method: null, checkId: null, balanceVnd: null };
}

function emptyIds(): SettlementIds {
  return { commit: null, submit: null, pay: emptyPayIntent() };
}

function resetState(): OrderSettlementState {
  return {
    isPaymentOpen: false,
    isPaying: false,
    paymentError: null,
    changeDueVnd: null,
    paidMethod: null,
    paidAmountVnd: null,
    paymentTotalVnd: 0,
    isSending: false,
    sendError: null,
    submitStatus: "idle",
    submitError: null,
    zeroConfirm: null,
  };
}

/** The Check a Commit settled at 0 ₫: the one still waiting for the bar. */
function findSettledZeroCheckId(projection: SalesServiceSessionResponse): string {
  const check = listLiveChecks(projection).find((candidate) =>
    hasUnsubmittedWork({ ...projection, checks: [candidate] }),
  );
  return check?.id ?? "";
}

/**
 * Owns Takeaway and Dine-In Order Settlement: Commit, Cash Payment, Manual QR
 * Payment, Submit, the zero-discount confirmation retry, the Check-drift guard,
 * and per-intent request ids. React Query stays authoritative for the Session,
 * Check, and Payment projections (ADR-053); this module owns only transient
 * dialog, retry, and idempotency state and reaches the outside world through
 * the commands and effects ports.
 */
export function createOrderSettlement(deps: OrderSettlementDeps): OrderSettlement {
  const { commands, effects } = deps;
  const mint = deps.mint ?? newRequestId;

  let context = deps.context;
  let sessionKey = `${context.mode}:${context.activeSessionId ?? ""}`;
  let generation = 0;
  let state = resetState();
  let ids = emptyIds();
  let snapshot: PaymentSnapshot | null = null;
  let pendingZero: PendingZero | null = null;
  const listeners = new Set<() => void>();

  const emit = () => {
    for (const listener of listeners) listener();
  };
  const setState = (patch: Partial<OrderSettlementState>) => {
    state = { ...state, ...patch };
    emit();
  };
  const isCurrent = (token: number, sid: string) =>
    token === generation && context.activeSessionId === sid;

  const takeCommitId = (): string => {
    const id = ids.commit ?? mint();
    ids = { ...ids, commit: id };
    return id;
  };
  const takeSubmitId = (): string => {
    const id = ids.submit ?? mint();
    ids = { ...ids, submit: id };
    return id;
  };
  const takePayId = (checkId: string, balanceVnd: number, method: PaymentMethod): string => {
    const current = ids.pay;
    if (
      current.id &&
      current.checkId === checkId &&
      current.balanceVnd === balanceVnd &&
      current.method === method
    ) {
      return current.id;
    }
    const id = mint();
    ids = { ...ids, pay: { id, method, checkId, balanceVnd } };
    return id;
  };

  const notifySubmitted = (session: SalesServiceSessionResponse, orderId: string) => {
    if (!effects.onSubmitted) return;
    try {
      effects.onSubmitted(session, orderId);
    } catch {
      // Printing hooks must never break checkout.
    }
  };
  const notifySettled = (outcome: SettlementOutcome) => {
    if (!effects.onSettled) return;
    try {
      effects.onSettled(outcome);
    } catch {
      // Printing hooks must never break checkout.
    }
  };

  /**
   * Refuses when the live Check moved since the dialog captured it, re-captures
   * the new Check/total so the cashier confirms it, and drops the pay intent so
   * the next payment mints a fresh request id. True means refused.
   */
  const refuseIfStale = (check: Pick<SalesCheckResponse, "id" | "balance_vnd"> | null | undefined): boolean => {
    if (!snapshot) return false;
    if (!isPaymentSnapshotStale(snapshot, check)) return false;
    const next = check?.id ? { checkId: check.id, balanceVnd: check.balance_vnd ?? 0 } : null;
    snapshot = next;
    ids = { ...ids, pay: emptyPayIntent() };
    setState({
      paymentTotalVnd: next ? next.balanceVnd : 0,
      paymentError: STALE_PAYMENT_TOTAL_MESSAGE,
    });
    return true;
  };

  const failPayment = (err: unknown) => {
    effects.error();
    const message = messageForError(err);
    if (err instanceof ApiError && COMMIT_FAILURE_CODES[err.code] === true) {
      ids = { ...ids, commit: null };
      setState({ isPaymentOpen: false, paymentError: null });
      effects.onDraftError(message);
      return;
    }
    setState({ paymentError: message });
  };

  const notifyDineInSettled = (paid: SalesServiceSessionResponse, checkId: string) => {
    const paidCheck = findCheckById(paid, checkId);
    if (paidCheck && paidCheck.state !== "SETTLED" && (paidCheck.balance_vnd ?? 0) > 0) {
      return;
    }
    notifySettled({
      session: paid,
      checkId,
      submittedOrderId: null,
      submitSucceeded: false,
      serviceMode: "DINE_IN",
    });
  };

  const postSubmit = async (sid: string, token: number): Promise<SubmitAttempt> => {
    const submitId = takeSubmitId();
    const previousOrderIds = new Set(
      (context.session?.orders ?? []).flatMap((order) => (order.id ? [order.id] : [])),
    );
    let submittedSession: SalesServiceSessionResponse | null = null;
    try {
      submittedSession = await commands.submitOrder(sid, { request_id: submitId });
    } catch (err) {
      if (err instanceof ApiError && SUBMIT_ALREADY_DONE_CODES[err.code] === true) {
        commands.invalidateSession(sid);
        if (isCurrent(token, sid)) ids = { ...ids, submit: null };
        return { ok: true, session: null, orderId: null };
      }
      return { ok: false, error: err };
    }
    if (!isCurrent(token, sid)) return { ok: false, error: null };
    ids = { ...ids, submit: null };
    const orderId = submittedSession
      ? findNewlySubmittedOrderId(previousOrderIds, submittedSession)
      : null;
    return { ok: true, session: submittedSession, orderId };
  };

  /** Takeaway submit: reports on submitStatus/submitError and buzzes on failure. */
  const runTakeawaySubmit = async (
    sid: string,
    token: number,
    options?: { suppressOnSubmitted?: boolean },
  ): Promise<SubmitRunResult> => {
    setState({ submitStatus: "submitting", submitError: null });
    const result = await postSubmit(sid, token);
    if (!isCurrent(token, sid)) return { ok: false, session: null, orderId: null };
    if (!result.ok) {
      effects.error();
      setState({ submitStatus: "failed", submitError: messageForError(result.error) });
      return { ok: false, session: null, orderId: null };
    }
    setState({ submitStatus: "submitted", submitError: null });
    if (result.session && result.orderId && !options?.suppressOnSubmitted) {
      notifySubmitted(result.session, result.orderId);
    }
    return { ok: true, session: result.session, orderId: result.orderId };
  };

  /**
   * Coordinates the submit + settle callback that follow a settled Takeaway
   * Check. When `onSettled` is attached, the separate `onSubmitted` callback is
   * suppressed so customer receipt and kitchen/label auto-printing run in one
   * coordinated decision without double printing (ADR-091).
   */
  const settleAfterCheckout = async (
    paid: SalesServiceSessionResponse,
    checkId: string,
    sid: string,
    token: number,
  ): Promise<boolean> => {
    if (!isCurrent(token, sid)) return false;
    if (selectOpenCheck(paid)) return false;
    let submitted: SubmitRunResult | null = null;
    if (hasUnsubmittedWork(paid)) {
      submitted = await runTakeawaySubmit(sid, token, {
        suppressOnSubmitted: Boolean(effects.onSettled),
      });
      if (!isCurrent(token, sid)) return false;
    }
    notifySettled({
      session: submitted?.session ?? paid,
      checkId,
      submittedOrderId: submitted?.orderId ?? null,
      submitSucceeded: submitted?.ok ?? false,
      serviceMode: context.mode,
    });
    return submitted?.ok ?? false;
  };

  const runCash = async (tenderedVnd: number, confirmZero: boolean): Promise<void> => {
    const sid = context.activeSessionId;
    if (!sid || state.isPaying) return;
    const token = generation;
    setState({ isPaying: true, paymentError: null });
    try {
      if (context.mode === "DINE_IN") {
        const status = deriveDineInStatus(context.session);
        const check = status.openCheck;
        if (!check?.id) {
          if (refuseIfStale(null)) return;
          return;
        }
        if (!canCollect(status)) return;
        if (refuseIfStale(check)) return;
        const balanceVnd = check.balance_vnd ?? 0;
        const payId = takePayId(check.id, balanceVnd, "CASH");
        const paid = await commands.payCash(check.id, {
          request_id: payId,
          applied_amount_vnd: balanceVnd,
          cash_tendered_vnd: tenderedVnd,
        });
        if (!isCurrent(token, sid)) return;
        const changeDueVnd = latestPaymentChangeDue(findCheckById(paid, check.id));
        setState({
          paidMethod: "CASH",
          paidAmountVnd: balanceVnd,
          changeDueVnd,
          paymentError: null,
        });
        effects.success();
        notifyDineInSettled(paid, check.id);
        return;
      }

      const phase = derivePosPhase(context.session);
      const expectedTotalVnd =
        phase === "DRAFTING" ? draftExpectedChargeVnd(context.session?.draft) : null;
      let projection: SalesServiceSessionResponse | null = context.session;
      let didCommit = false;
      if (phase === "DRAFTING") {
        const commitId = takeCommitId();
        projection = await commands.commitDraft(sid, {
          request_id: commitId,
          ...(confirmZero ? { confirm_zero: true } : {}),
        });
        didCommit = true;
        if (!isCurrent(token, sid)) return;
      }

      const check = selectOpenCheck(projection);
      if (!check?.id) {
        if (didCommit && projection && hasUnsubmittedWork(projection)) {
          setState({
            paidMethod: "CASH",
            paidAmountVnd: 0,
            changeDueVnd: 0,
            paymentError: null,
          });
          const submitted = await settleAfterCheckout(
            projection,
            findSettledZeroCheckId(projection),
            sid,
            token,
          );
          if (isCurrent(token, sid) && submitted) effects.success();
          return;
        }
        if (didCommit) {
          throw new ApiError(0, "CHECK_NOT_FOUND", "Không tìm thấy hóa đơn vừa chốt");
        }
        if (refuseIfStale(null)) return;
        throw new ApiError(0, "CHECK_NOT_FOUND", "Không tìm thấy hóa đơn vừa chốt");
      }

      const committedBalanceVnd = check.balance_vnd ?? 0;
      if (didCommit && expectedTotalVnd !== null && committedBalanceVnd !== expectedTotalVnd) {
        snapshot = { checkId: check.id, balanceVnd: committedBalanceVnd };
        setState({
          paymentTotalVnd: committedBalanceVnd,
          paymentError: COMMITTED_TOTAL_CHANGED_MESSAGE,
        });
        return;
      }
      if (!didCommit && refuseIfStale(check)) return;

      snapshot = { checkId: check.id, balanceVnd: committedBalanceVnd };
      const payId = takePayId(check.id, committedBalanceVnd, "CASH");
      const paid = await commands.payCash(check.id, {
        request_id: payId,
        applied_amount_vnd: committedBalanceVnd,
        cash_tendered_vnd: tenderedVnd,
      });
      if (!isCurrent(token, sid)) return;
      const changeDueVnd = latestPaymentChangeDue(findCheckById(paid, check.id));
      setState({
        paymentTotalVnd: committedBalanceVnd,
        paidMethod: "CASH",
        paidAmountVnd: committedBalanceVnd,
        changeDueVnd,
        paymentError: null,
      });
      effects.success();
      await settleAfterCheckout(paid, check.id, sid, token);
    } catch (err) {
      if (!isCurrent(token, sid)) return;
      if (isZeroDiscountUnconfirmedError(err) && !confirmZero) {
        pendingZero = { kind: "cash", tenderedVnd };
        setState({
          zeroConfirm: { discountAmountVnd: zeroConfirmDiscountAmountVnd(context.session) },
        });
        return;
      }
      failPayment(err);
    } finally {
      if (isCurrent(token, sid)) setState({ isPaying: false });
    }
  };

  const runPrepareQr = async (confirmZero: boolean): Promise<void> => {
    const sid = context.activeSessionId;
    if (!sid || context.mode !== "TAKEAWAY") return;
    if (derivePosPhase(context.session) !== "DRAFTING" || state.isPaying) return;
    const token = generation;
    setState({ isPaying: true, paymentError: null });
    try {
      const commitId = takeCommitId();
      const projection = await commands.commitDraft(sid, {
        request_id: commitId,
        ...(confirmZero ? { confirm_zero: true } : {}),
      });
      if (!isCurrent(token, sid)) return;
      const check = selectOpenCheck(projection);
      if (check?.id) {
        const balanceVnd = check.balance_vnd ?? 0;
        snapshot = { checkId: check.id, balanceVnd };
        setState({ paymentTotalVnd: balanceVnd, paymentError: null });
        return;
      }
      if (hasUnsubmittedWork(projection)) {
        setState({
          paidMethod: "MANUAL_QR",
          paidAmountVnd: 0,
          changeDueVnd: 0,
          paymentError: null,
        });
        const submitted = await settleAfterCheckout(
          projection,
          findSettledZeroCheckId(projection),
          sid,
          token,
        );
        if (isCurrent(token, sid) && submitted) effects.success();
      }
    } catch (err) {
      if (!isCurrent(token, sid)) return;
      if (isZeroDiscountUnconfirmedError(err) && !confirmZero) {
        pendingZero = { kind: "qr" };
        setState({
          zeroConfirm: { discountAmountVnd: zeroConfirmDiscountAmountVnd(context.session) },
        });
        return;
      }
      failPayment(err);
    } finally {
      if (isCurrent(token, sid)) setState({ isPaying: false });
    }
  };

  const runManualQr = async (): Promise<void> => {
    const sid = context.activeSessionId;
    if (!sid || state.isPaying) return;
    const token = generation;
    setState({ isPaying: true, paymentError: null });
    try {
      if (context.mode === "DINE_IN") {
        const status = deriveDineInStatus(context.session);
        const check = status.openCheck;
        if (!check?.id) {
          if (refuseIfStale(null)) return;
          return;
        }
        if (!canCollect(status)) return;
        if (refuseIfStale(check)) return;
        const balanceVnd = check.balance_vnd ?? 0;
        const payId = takePayId(check.id, balanceVnd, "MANUAL_QR");
        const paid = await commands.payManualQr(check.id, {
          request_id: payId,
          applied_amount_vnd: balanceVnd,
          receipt_observed_in_bank_app: true,
        });
        if (!isCurrent(token, sid)) return;
        setState({
          paidMethod: "MANUAL_QR",
          paidAmountVnd: balanceVnd,
          changeDueVnd: 0,
          paymentError: null,
        });
        effects.success();
        notifyDineInSettled(paid, check.id);
        return;
      }

      const check = selectOpenCheck(context.session);
      if (!check?.id) {
        if (refuseIfStale(null)) return;
        return;
      }
      if (derivePosPhase(context.session) !== "AWAITING_PAYMENT") return;
      if (refuseIfStale(check)) return;
      const balanceVnd = check.balance_vnd ?? 0;
      const payId = takePayId(check.id, balanceVnd, "MANUAL_QR");
      const paid = await commands.payManualQr(check.id, {
        request_id: payId,
        applied_amount_vnd: balanceVnd,
        receipt_observed_in_bank_app: true,
      });
      if (!isCurrent(token, sid)) return;
      snapshot = { checkId: check.id, balanceVnd };
      setState({
        paymentTotalVnd: balanceVnd,
        paidMethod: "MANUAL_QR",
        paidAmountVnd: balanceVnd,
        changeDueVnd: 0,
        paymentError: null,
      });
      effects.success();
      await settleAfterCheckout(paid, check.id, sid, token);
    } catch (err) {
      if (!isCurrent(token, sid)) return;
      failPayment(err);
    } finally {
      if (isCurrent(token, sid)) setState({ isPaying: false });
    }
  };

  const runSendToBar = async (confirmZero: boolean): Promise<void> => {
    const sid = context.activeSessionId;
    if (!sid || context.mode !== "DINE_IN" || state.isSending) return;
    const plan = planSendToBar(deriveDineInStatus(context.session));
    if (!plan.submit) return;
    const token = generation;
    setState({ isSending: true, sendError: null });
    try {
      if (plan.commit) {
        const commitId = takeCommitId();
        await commands.commitDraft(sid, {
          request_id: commitId,
          ...(confirmZero ? { confirm_zero: true } : {}),
        });
        if (!isCurrent(token, sid)) return;
        ids = { ...ids, commit: null };
      }
      const result = await postSubmit(sid, token);
      if (!isCurrent(token, sid)) return;
      if (!result.ok) throw result.error;
      effects.success();
      if (result.session && result.orderId) notifySubmitted(result.session, result.orderId);
    } catch (err) {
      if (!isCurrent(token, sid)) return;
      if (isZeroDiscountUnconfirmedError(err) && !confirmZero) {
        pendingZero = { kind: "send" };
        setState({
          zeroConfirm: { discountAmountVnd: zeroConfirmDiscountAmountVnd(context.session) },
        });
        return;
      }
      effects.error();
      const message = messageForError(err);
      if (classifySendFailure(err) === "draft") {
        ids = { ...ids, commit: null };
        effects.onDraftError(message);
      } else {
        setState({ sendError: message });
      }
    } finally {
      if (isCurrent(token, sid)) setState({ isSending: false });
    }
  };

  const submitOrder = async (): Promise<void> => {
    const sid = context.activeSessionId;
    if (!sid || context.mode !== "TAKEAWAY") return;
    if (derivePosPhase(context.session) !== "AWAITING_SUBMIT") return;
    if (state.submitStatus === "submitting") return;
    const token = generation;
    const result = await runTakeawaySubmit(sid, token);
    if (isCurrent(token, sid) && result.ok) effects.success();
  };

  const openPaymentDialog = (): void => {
    const { session, mode } = context;
    const phase = derivePosPhase(session);
    let check: SalesCheckResponse | null = null;
    if (mode === "DINE_IN") {
      const status = deriveDineInStatus(session);
      if (!canCollect(status)) return;
      check = status.openCheck;
    } else {
      if (!context.isShiftOpen && phase === "DRAFTING") return;
      if (phase !== "DRAFTING" && phase !== "AWAITING_PAYMENT") return;
      if (phase === "DRAFTING" && (session?.draft?.items?.length ?? 0) === 0) return;
      if (phase === "AWAITING_PAYMENT" && hasMultipleOpenChecks(session)) return;
      check = phase === "AWAITING_PAYMENT" ? selectOpenCheck(session) : null;
    }
    const totalVnd = check?.id
      ? (check.balance_vnd ?? 0)
      : draftExpectedChargeVnd(session?.draft);
    snapshot = check?.id ? { checkId: check.id, balanceVnd: totalVnd } : null;
    setState({
      paymentTotalVnd: totalVnd,
      paymentError: null,
      changeDueVnd: null,
      paidMethod: null,
      paidAmountVnd: null,
      isPaymentOpen: true,
    });
  };

  const closePaymentDialog = (): void => {
    if (state.isPaying) return;
    setState({ isPaymentOpen: false, paymentError: null });
  };

  const finishPayment = (): void => {
    ids = { ...ids, commit: null, pay: emptyPayIntent() };
    snapshot = null;
    setState({
      isPaymentOpen: false,
      changeDueVnd: null,
      paymentError: null,
      paidMethod: null,
      paidAmountVnd: null,
    });
  };

  const nextCustomer = (): void => {
    ids = emptyIds();
    snapshot = null;
    pendingZero = null;
    setState({
      paidMethod: null,
      paidAmountVnd: null,
      submitStatus: "idle",
      submitError: null,
    });
    effects.clearSession?.();
  };

  const confirmZero = async (): Promise<void> => {
    const pending = pendingZero;
    if (!pending) return;
    pendingZero = null;
    ids = { ...ids, commit: mint() };
    setState({ zeroConfirm: null });
    if (pending.kind === "cash") {
      await runCash(pending.tenderedVnd, true);
    } else if (pending.kind === "qr") {
      await runPrepareQr(true);
    } else {
      await runSendToBar(true);
    }
  };

  const dismissZero = (): void => {
    pendingZero = null;
    setState({ zeroConfirm: null });
  };

  return {
    getState: () => state,
    subscribe: (listener) => {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
    sync: (next) => {
      const nextKey = `${next.mode}:${next.activeSessionId ?? ""}`;
      context = next;
      if (nextKey === sessionKey) return;
      sessionKey = nextKey;
      generation += 1;
      ids = emptyIds();
      snapshot = null;
      pendingZero = null;
      state = resetState();
      emit();
    },
    openPaymentDialog,
    closePaymentDialog,
    confirmPayment: (tenderedVnd) => runCash(tenderedVnd, false),
    prepareQr: () => runPrepareQr(false),
    confirmQrPayment: () => runManualQr(),
    sendToBar: () => runSendToBar(false),
    submitOrder,
    finishPayment,
    nextCustomer,
    clearSendError: () => setState({ sendError: null }),
    confirmZero,
    dismissZero,
  };
}
