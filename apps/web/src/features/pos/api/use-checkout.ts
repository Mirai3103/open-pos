import * as React from "react";
import { useQueryClient } from "@tanstack/react-query";
import {
  usePostSalesServiceSessionsIdDraftCommit,
  usePostSalesChecksCheckIdPaymentsCash,
  usePostSalesChecksCheckIdPaymentsManualQr,
  usePostSalesServiceSessionsIdSubmit,
  getGetSalesServiceSessionsIdQueryKey,
  getGetSalesServiceSessionsQueryKey,
} from "@/api/generated/endpoints/sales/sales";
import { unwrap, ApiError, isConflictError } from "@/lib/unwrap";
import { newRequestId } from "@/lib/command";
import { messageForError } from "@/lib/error-messages";
import { playSuccessChirp, playErrorBuzz } from "@/lib/sound";
import {
  selectOpenCheck,
  findCheckById,
  listLiveChecks,
  hasMultipleOpenChecks,
  hasUnsubmittedWork,
  type PosPhase,
  type SubmitStatus,
} from "../lib/phase";
import { latestPaymentChangeDue } from "../lib/payment";
import type { PaymentMethod } from "../lib/payment-method";
import {
  EMPTY_CHECKOUT_IDS,
  finishPayment as finishPaymentIds,
  nextCustomer as nextCustomerIds,
  openPayment as openPaymentIds,
  payId,
  sessionChanged,
  submitDone,
  submitId,
} from "../lib/checkout-ids";
import { draftExpectedChargeVnd } from "../lib/discounts";
import { zeroConfirmDiscountAmountVnd } from "../lib/manual-discount";
import { findNewlySubmittedOrderId } from "@/features/printing/use-operational-print";
import type {
  SalesPayCashCommand,
  SalesServiceSessionResponse,
} from "@/api/generated/models";

/**
 * Shown when Commit lands a balance different from the estimate the cashier saw
 * (e.g. a promotion window closed right before confirming).
 */
export const COMMITTED_TOTAL_CHANGED_MESSAGE =
  "Số tiền đã thay đổi sau khi chốt đơn. Vui lòng kiểm tra và xác nhận lại.";

export interface CheckoutSettledOutcome {
  session: SalesServiceSessionResponse;
  checkId: string;
  submittedOrderId: string | null;
  submitSucceeded: boolean;
}

export interface SubmitRunResult {
  ok: boolean;
  session: SalesServiceSessionResponse | null;
  orderId: string | null;
}

type RunSubmit = (options?: { suppressOnSubmitted?: boolean }) => Promise<SubmitRunResult>;

/**
 * Coordinates the submit + callback that follow a settled Takeaway Check.
 * When `onCheckoutSettled` is provided, suppresses the separate `onSubmitted`
 * callback so customer receipt and kitchen/label auto-printing run in one
 * coordinated decision without double `window.print()`.
 *
 * Returns whether this call got the order to the bar.
 */
export async function settleAfterCheckout(params: {
  paid: SalesServiceSessionResponse;
  checkId: string;
  runSubmit: RunSubmit;
  onCheckoutSettled?: (outcome: CheckoutSettledOutcome) => void;
}): Promise<boolean> {
  const { paid, checkId, runSubmit, onCheckoutSettled } = params;
  if (selectOpenCheck(paid)) return false;
  const sub = hasUnsubmittedWork(paid)
    ? await runSubmit({ suppressOnSubmitted: Boolean(onCheckoutSettled) })
    : null;
  try {
    onCheckoutSettled?.({
      session: sub?.session ?? paid,
      checkId,
      submittedOrderId: sub?.orderId ?? null,
      submitSucceeded: sub?.ok ?? false,
    });
  } catch {
    // Printing hooks must never break checkout.
  }
  return sub?.ok ?? false;
}

/** The two ways a bill that needs no money reaches the bar. */
export interface ZeroBillDeps {
  /** Shows the "nothing to collect" result, before the submit starts. */
  onSettledZero: () => void;
  runSubmit: RunSubmit;
  onCheckoutSettled?: (outcome: CheckoutSettledOutcome) => void;
  /** The success chirp. */
  onSuccess: () => void;
}

/** The Check a Commit settled at 0 ₫: the one still waiting for the bar. */
function findSettledZeroCheckId(projection: SalesServiceSessionResponse): string {
  const check = listLiveChecks(projection).find((candidate) =>
    hasUnsubmittedWork({ ...projection, checks: [candidate] }),
  );
  return check?.id ?? "";
}

/** A Commit that settled the bill at 0 ₫: chirp only once the bar has it. */
async function submitSettledZero(
  projection: SalesServiceSessionResponse,
  deps: ZeroBillDeps,
): Promise<void> {
  deps.onSettledZero();
  const submitted = await settleAfterCheckout({
    paid: projection,
    checkId: findSettledZeroCheckId(projection),
    runSubmit: deps.runSubmit,
    onCheckoutSettled: deps.onCheckoutSettled,
  });
  if (submitted) deps.onSuccess();
}

/** Commits for the VietQR tab; a bill settled at 0 ₫ needs no QR and is submitted. */
export async function runCheckoutPrepareQr(
  deps: ZeroBillDeps & { commitDraft: () => Promise<SalesServiceSessionResponse> },
): Promise<void> {
  const projection = await deps.commitDraft();
  if (!selectOpenCheck(projection) && hasUnsubmittedWork(projection)) {
    await submitSettledZero(projection, deps);
  }
}

export interface CheckoutCashDeps extends ZeroBillDeps {
  session: SalesServiceSessionResponse | null;
  phase: PosPhase;
  tenderedVnd: number;
  expectedTotalVnd: number | null;
  commitDraft: () => Promise<SalesServiceSessionResponse>;
  payCash: (checkId: string, command: SalesPayCashCommand) => Promise<SalesServiceSessionResponse>;
  /** Shows the change due. Runs as soon as the money is recorded, before the submit. */
  onPaid: (paid: { appliedVnd: number; changeDueVnd: number }) => void;
}

export type CheckoutCashResult =
  | { outcome: "total-changed"; committedBalanceVnd: number; message: string }
  | { outcome: "settled-zero" }
  | { outcome: "paid"; checkId: string; appliedVnd: number; changeDueVnd: number; needsSubmit: boolean };

/**
 * Commits (when still drafting) and collects cash against the committed
 * Check's `balance_vnd`. If Commit settles the bill at zero, skips payment and
 * submits straight to the bar. If Commit's balance differs from the estimate
 * the cashier saw, stops without posting cash so they confirm the new total.
 */
export async function runCheckoutCashPayment(deps: CheckoutCashDeps): Promise<CheckoutCashResult> {
  let projection = deps.session;
  const didCommit = deps.phase === "DRAFTING";

  if (didCommit) {
    projection = await deps.commitDraft();
  }

  const check = selectOpenCheck(projection);
  if (!check?.id) {
    if (didCommit && projection && hasUnsubmittedWork(projection)) {
      await submitSettledZero(projection, deps);
      return { outcome: "settled-zero" };
    }
    throw new ApiError(0, "CHECK_NOT_FOUND", "Không tìm thấy hóa đơn vừa chốt");
  }

  const committedBalanceVnd = check.balance_vnd ?? 0;
  if (didCommit && deps.expectedTotalVnd !== null && committedBalanceVnd !== deps.expectedTotalVnd) {
    return {
      outcome: "total-changed",
      committedBalanceVnd,
      message: COMMITTED_TOTAL_CHANGED_MESSAGE,
    };
  }

  const paid = await deps.payCash(check.id, {
    applied_amount_vnd: committedBalanceVnd,
    cash_tendered_vnd: deps.tenderedVnd,
  });

  const changeDueVnd = latestPaymentChangeDue(findCheckById(paid, check.id));
  deps.onPaid({ appliedVnd: committedBalanceVnd, changeDueVnd });
  deps.onSuccess();

  // Takeaway submits once every Check is settled.
  const needsSubmit = !selectOpenCheck(paid) && hasUnsubmittedWork(paid);
  await settleAfterCheckout({
    paid,
    checkId: check.id,
    runSubmit: deps.runSubmit,
    onCheckoutSettled: deps.onCheckoutSettled,
  });

  return {
    outcome: "paid",
    checkId: check.id,
    appliedVnd: committedBalanceVnd,
    changeDueVnd,
    needsSubmit,
  };
}

/**
 * Commits the Order Draft: the server revalidates it, freezes prices into
 * immutable Committed Items, and charges a Check.
 *
 * The response carries the new Check with the amount actually owed, which is
 * the only figure the following payment may apply. Client-side pricing is a
 * display estimate and must never reach the wire.
 */
/** True when the server refused a Check or Commit because it drops the Check to 0 ₫ without confirmation. */
export function isZeroDiscountUnconfirmedError(err: unknown): boolean {
  return err instanceof ApiError && err.code === "DISCOUNT_ZERO_UNCONFIRMED";
}

export function useCommitDraft(sessionId: string) {
  const queryClient = useQueryClient();
  const mutation = usePostSalesServiceSessionsIdDraftCommit();

  return {
    ...mutation,
    commitDraft: async (requestId?: string, targetSessionId?: string, confirmZero?: boolean) => {
      const sid = targetSessionId || sessionId;
      const rid = requestId ?? newRequestId();
      const res = await mutation.mutateAsync({
        id: sid,
        data: { request_id: rid, ...(confirmZero ? { confirm_zero: true } : {}) },
      });
      const data = unwrap(res);
      queryClient.setQueryData(getGetSalesServiceSessionsIdQueryKey(sid), res);
      return data;
    },
  };
}

/**
 * Records cash against one Check. The Check settles in the same transaction
 * when the payment brings its balance to zero.
 */
export function usePayCash(sessionId: string) {
  const queryClient = useQueryClient();
  const mutation = usePostSalesChecksCheckIdPaymentsCash();

  return {
    ...mutation,
    payCash: async (
      checkId: string,
      command: SalesPayCashCommand,
      requestId?: string,
      targetSessionId?: string,
    ) => {
      const sid = targetSessionId || sessionId;
      const rid = requestId ?? command.request_id ?? newRequestId();
      const res = await mutation.mutateAsync({
        checkId,
        data: { ...command, request_id: rid },
      });
      const data = unwrap(res);
      queryClient.setQueryData(getGetSalesServiceSessionsIdQueryKey(sid), res);
      return data;
    },
  };
}

/**
 * Records a Manual QR Payment for the whole amount staff saw arrive in the
 * bank app (ADR-019). The Transfer Reference is not sent: the Payment reaches
 * it through its Check (ADR-068).
 */
export function usePayManualQr(sessionId: string) {
  const queryClient = useQueryClient();
  const mutation = usePostSalesChecksCheckIdPaymentsManualQr();

  return {
    ...mutation,
    payManualQr: async (checkId: string, appliedVnd: number, requestId?: string, targetSessionId?: string) => {
      const sid = targetSessionId || sessionId;
      const res = await mutation.mutateAsync({
        checkId,
        data: {
          request_id: requestId ?? newRequestId(),
          applied_amount_vnd: appliedVnd,
          receipt_observed_in_bank_app: true,
        },
      });
      const data = unwrap(res);
      queryClient.setQueryData(getGetSalesServiceSessionsIdQueryKey(sid), res);
      return data;
    },
  };
}

/**
 * Submits the committed round to the bar: an Order, its Order Items, and one
 * Preparation Unit per unit of quantity. A takeaway Session must be settled
 * first, so this always runs after the cash is taken.
 */
export function useSubmitOrder(sessionId: string) {
  const queryClient = useQueryClient();
  const mutation = usePostSalesServiceSessionsIdSubmit();

  return {
    ...mutation,
    submitOrder: async (requestId?: string, targetSessionId?: string) => {
      const sid = targetSessionId || sessionId;
      const rid = requestId ?? newRequestId();
      const res = await mutation.mutateAsync({ id: sid, data: { request_id: rid } });
      const data = unwrap(res);
      queryClient.setQueryData(getGetSalesServiceSessionsIdQueryKey(sid), res);
      void queryClient.invalidateQueries({ queryKey: getGetSalesServiceSessionsQueryKey() });
      return data;
    },
  };
}

/** Submit refusals that mean the work already reached the bar. */
export const SUBMIT_ALREADY_DONE_CODES = new Set(["NOTHING_TO_SUBMIT"]);

/** Commit-time revalidation failures that send the cashier back to the draft. */
export const COMMIT_FAILURE_CODES = new Set([
  "EMPTY_DRAFT",
  "COMMIT_MENU_ITEM_UNAVAILABLE",
  "COMMIT_MENU_ITEM_RETIRED",
  "COMMIT_SIZE_REQUIRED",
  "COMMIT_SIZE_INVALID",
  "COMMIT_SIZE_UNAVAILABLE",
  "COMMIT_SIZE_RETIRED",
  "COMMIT_MODIFIER_OPTION_INVALID",
  "COMMIT_MODIFIER_OPTION_UNAVAILABLE",
  "COMMIT_MODIFIER_OPTION_RETIRED",
  "COMMIT_MODIFIER_GROUP_INVALID",
  "COMMIT_MODIFIER_GROUP_RETIRED",
]);

export interface CheckoutFlowOptions {
  activeSessionId: string | null;
  session: SalesServiceSessionResponse | null;
  /**
   * Where the sale stands, derived by the caller from the server projection.
   * The hook reads it and never re-derives or caches it — a cached copy would
   * be the client-side state machine this terminal deliberately does without.
   */
  phase: PosPhase;
  isShiftOpen: boolean;
  draftItemCount: number;
  clearSession: () => void;
  /** Routes commit-revalidation failures back to the page-level toast. */
  onDraftError: (message: string) => void;
  /** Fired (non-blocking) once a fresh submit returns the updated session and new Order ID. */
  onSubmitted?: (session: SalesServiceSessionResponse, submittedOrderId: string) => void;
  /**
   * Fired (non-blocking) when a Takeaway checkout settles its Check, paid or 0 ₫.
   * When supplied, suppresses the separate `onSubmitted` callback inside
   * `confirmPayment` / `confirmQrPayment` / `prepareQr` so auto-print stays
   * single-batch.
   */
  onCheckoutSettled?: (outcome: CheckoutSettledOutcome) => void;
}

export interface CheckoutFlow {
  isPaymentOpen: boolean;
  isPaying: boolean;
  paymentError: string | null;
  changeDueVnd: number | null;
  /** How the last payment in this dialog was taken; null before payment. */
  paidMethod: PaymentMethod | null;
  /** What that payment applied; the Check settles, so it is kept here. */
  paidAmountVnd: number | null;
  openPaymentDialog: () => void;
  closePaymentDialog: () => void;
  confirmPayment: (tenderedVnd: number) => Promise<void>;
  /** Commits the draft so the VietQR tab can draw the Check's QR. */
  prepareQr: () => Promise<void>;
  /** Records the transfer staff saw arrive, then submits like cash. */
  confirmQrPayment: () => Promise<void>;
  finishPayment: () => void;
  nextCustomer: () => void;
  submitStatus: SubmitStatus;
  submitError: string | null;
  /** Submits a paid session that has not reached the bar ("Gửi bếp", F9). */
  submitOrder: () => Promise<void>;
  /** Pending zero-check confirmation when Commit returned DISCOUNT_ZERO_UNCONFIRMED. */
  zeroConfirm: { discountAmountVnd: number } | null;
  confirmZeroCommit: () => Promise<void>;
  dismissZeroCommit: () => void;
}

/**
 * Drives the cash checkout: open the dialog, commit the draft, take the cash,
 * then hand the terminal back for the next customer.
 */
export function useCheckoutFlow(options: CheckoutFlowOptions): CheckoutFlow {
  const {
    activeSessionId,
    session,
    phase,
    isShiftOpen,
    draftItemCount,
    clearSession,
    onDraftError,
    onSubmitted,
    onCheckoutSettled,
  } = options;

  const { commitDraft } = useCommitDraft(activeSessionId ?? "");
  const { payCash } = usePayCash(activeSessionId ?? "");
  const { payManualQr } = usePayManualQr(activeSessionId ?? "");
  const { submitOrder: postSubmit } = useSubmitOrder(activeSessionId ?? "");
  const queryClient = useQueryClient();

  const [isPaymentOpen, setIsPaymentOpen] = React.useState(false);
  const [isPaying, setIsPaying] = React.useState(false);
  const [paymentError, setPaymentError] = React.useState<string | null>(null);
  const [changeDueVnd, setChangeDueVnd] = React.useState<number | null>(null);
  const [paidMethod, setPaidMethod] = React.useState<PaymentMethod | null>(null);
  const [paidAmountVnd, setPaidAmountVnd] = React.useState<number | null>(null);

  // One request id per intent, retained across retries so a replay after a
  // network failure reproduces the original outcome instead of charging twice.
  // The rules for when each id is minted, kept or dropped live in
  // ../lib/checkout-ids; the ref only holds the current state.
  const idsRef = React.useRef(EMPTY_CHECKOUT_IDS);
  const pendingZeroCommitRef = React.useRef<{
    mode: "cash" | "qr";
    tenderedVnd: number;
    discountAmountVnd: number;
  } | null>(null);
  const [zeroConfirm, setZeroConfirm] = React.useState<{ discountAmountVnd: number } | null>(null);
  const [submitStatus, setSubmitStatus] = React.useState<SubmitStatus>("idle");
  const [submitError, setSubmitError] = React.useState<string | null>(null);

  // Another session carries other work: forget every request id of this one.
  React.useEffect(() => {
    idsRef.current = sessionChanged(idsRef.current);
    pendingZeroCommitRef.current = null;
    // oxlint-disable-next-line react/set-state-in-effect
    setZeroConfirm(null);
    setSubmitStatus("idle");
    setSubmitError(null);
  }, [activeSessionId]);

  const refetchSession = (sid: string) =>
    queryClient.invalidateQueries({ queryKey: getGetSalesServiceSessionsIdQueryKey(sid) });

  /** Commit failures go back to the draft, as in confirmPayment. */
  const handlePaymentFailure = (err: unknown) => {
    playErrorBuzz();
    const message = messageForError(err);
    if (err instanceof ApiError && COMMIT_FAILURE_CODES.has(err.code)) {
      setIsPaymentOpen(false);
      onDraftError(message);
    } else {
      setPaymentError(message);
    }
  };

  /**
   * Sends the committed round to the bar. Never throws: the money is already
   * recorded, so a failure is reported on its own and never as a payment
   * failure.
   */
  const runSubmit = async (
    sid: string,
    submitOptions?: { suppressOnSubmitted?: boolean },
  ): Promise<SubmitRunResult> => {
    const submit = submitId(idsRef.current, newRequestId);
    idsRef.current = submit.ids;
    const previousOrderIds = new Set(
      (session?.orders ?? []).flatMap((order) => (order.id ? [order.id] : [])),
    );
    setSubmitStatus("submitting");
    setSubmitError(null);

    let submittedSession: SalesServiceSessionResponse | null = null;
    try {
      submittedSession = await postSubmit(submit.id, sid);
    } catch (err) {
      if (err instanceof ApiError && SUBMIT_ALREADY_DONE_CODES.has(err.code)) {
        await refetchSession(sid);
      } else {
        if (isConflictError(err)) void refetchSession(sid);
        playErrorBuzz();
        setSubmitStatus("failed");
        setSubmitError(messageForError(err));
        return { ok: false, session: null, orderId: null };
      }
    }

    idsRef.current = submitDone(idsRef.current);
    setSubmitStatus("submitted");
    let orderId: string | null = null;
    if (submittedSession) {
      orderId = findNewlySubmittedOrderId(previousOrderIds, submittedSession);
      if (orderId && !submitOptions?.suppressOnSubmitted) {
        try {
          onSubmitted?.(submittedSession, orderId);
        } catch {
          // Printing hooks must never break checkout.
        }
      }
    }
    return { ok: true, session: submittedSession, orderId };
  };

  const submitOrder = async () => {
    if (!activeSessionId || phase !== "AWAITING_SUBMIT" || submitStatus === "submitting") return;
    if ((await runSubmit(activeSessionId)).ok) playSuccessChirp();
  };

  const showResult = (method: PaymentMethod, appliedVnd: number, changeVnd: number) => {
    setPaidMethod(method);
    setPaidAmountVnd(appliedVnd);
    setChangeDueVnd(changeVnd);
  };

  const openPaymentDialog = () => {
    if (!isShiftOpen && phase === "DRAFTING") return;
    if (phase !== "DRAFTING" && phase !== "AWAITING_PAYMENT") return;
    if (phase === "DRAFTING" && draftItemCount === 0) return;
    // An ambiguous session (more than one open Check) has no single Check to
    // collect against; refuse via every entry point, not just the button.
    if (phase === "AWAITING_PAYMENT" && hasMultipleOpenChecks(session)) return;

    idsRef.current = openPaymentIds(idsRef.current, newRequestId);
    setPaymentError(null);
    setChangeDueVnd(null);
    setPaidMethod(null);
    setPaidAmountVnd(null);
    setIsPaymentOpen(true);
  };

  const closePaymentDialog = () => {
    if (isPaying) return;
    setIsPaymentOpen(false);
    setPaymentError(null);
  };

  /**
   * Commit, then take the cash.
   *
   * The applied amount comes from the commit response, never from the
   * client-side subtotal: commit revalidates and freezes prices, so the Check
   * is the only authority on what is owed.
   */
  const runConfirmPayment = async (tenderedVnd: number, confirmZero?: boolean) => {
    if (!activeSessionId) return;
    setPaymentError(null);
    setIsPaying(true);

    try {
      const expectedTotalVnd = phase === "DRAFTING" ? draftExpectedChargeVnd(session?.draft) : null;
      const result = await runCheckoutCashPayment({
        session,
        phase,
        tenderedVnd,
        expectedTotalVnd,
        commitDraft: () =>
          commitDraft(idsRef.current.commit ?? undefined, activeSessionId, confirmZero),
        payCash: (checkId, command) => {
          const cashPay = payId(idsRef.current, "CASH", newRequestId);
          idsRef.current = cashPay.ids;
          return payCash(checkId, command, cashPay.id, activeSessionId);
        },
        runSubmit: (submitOptions) => runSubmit(activeSessionId, submitOptions),
        onCheckoutSettled,
        onSettledZero: () => showResult("CASH", 0, 0),
        onPaid: ({ appliedVnd, changeDueVnd }) => showResult("CASH", appliedVnd, changeDueVnd),
        onSuccess: playSuccessChirp,
      });

      if (result.outcome === "total-changed") {
        setPaymentError(result.message);
      }
    } catch (err) {
      if (isZeroDiscountUnconfirmedError(err) && !confirmZero) {
        const discountAmountVnd = zeroConfirmDiscountAmountVnd(session);
        pendingZeroCommitRef.current = { mode: "cash", tenderedVnd, discountAmountVnd };
        setZeroConfirm({ discountAmountVnd });
        return;
      }
      // A failed commit leaves the draft editable, so the cashier belongs back
      // on the bill to fix whatever the server rejected.
      handlePaymentFailure(err);
    } finally {
      setIsPaying(false);
    }
  };

  const confirmPayment = async (tenderedVnd: number) => runConfirmPayment(tenderedVnd, false);

  const runPrepareQr = async (confirmZero?: boolean) => {
    if (!activeSessionId || phase !== "DRAFTING" || isPaying) return;
    setPaymentError(null);
    setIsPaying(true);
    try {
      await runCheckoutPrepareQr({
        commitDraft: () =>
          commitDraft(idsRef.current.commit ?? undefined, activeSessionId, confirmZero),
        runSubmit: (submitOptions) => runSubmit(activeSessionId, submitOptions),
        onCheckoutSettled,
        onSettledZero: () => showResult("MANUAL_QR", 0, 0),
        onSuccess: playSuccessChirp,
      });
    } catch (err) {
      if (isZeroDiscountUnconfirmedError(err) && !confirmZero) {
        const discountAmountVnd = zeroConfirmDiscountAmountVnd(session);
        pendingZeroCommitRef.current = { mode: "qr", tenderedVnd: 0, discountAmountVnd };
        setZeroConfirm({ discountAmountVnd });
        return;
      }
      handlePaymentFailure(err);
    } finally {
      setIsPaying(false);
    }
  };

  const prepareQr = async () => runPrepareQr(false);

  const confirmZeroCommit = async () => {
    const pending = pendingZeroCommitRef.current;
    if (!pending) return;
    pendingZeroCommitRef.current = null;
    setZeroConfirm(null);
    // Confirming zero settlement is a new command intent: always mint a new request_id.
    idsRef.current = { ...idsRef.current, commit: newRequestId() };
    if (pending.mode === "cash") {
      await runConfirmPayment(pending.tenderedVnd, true);
    } else {
      await runPrepareQr(true);
    }
  };

  const dismissZeroCommit = () => {
    pendingZeroCommitRef.current = null;
    setZeroConfirm(null);
  };

  const confirmQrPayment = async () => {
    if (!activeSessionId || phase !== "AWAITING_PAYMENT" || isPaying) return;
    const check = selectOpenCheck(session);
    if (!check?.id) return;
    setPaymentError(null);
    setIsPaying(true);
    try {
      const appliedVnd = check.balance_vnd ?? 0;
      const qrPay = payId(idsRef.current, "MANUAL_QR", newRequestId);
      idsRef.current = qrPay.ids;
      const paid = await payManualQr(check.id, appliedVnd, qrPay.id, activeSessionId);
      showResult("MANUAL_QR", appliedVnd, 0);
      playSuccessChirp();
      await settleAfterCheckout({
        paid,
        checkId: check.id,
        runSubmit: (submitOptions) => runSubmit(activeSessionId, submitOptions),
        onCheckoutSettled,
      });
    } catch (err) {
      handlePaymentFailure(err);
    } finally {
      setIsPaying(false);
    }
  };

  const finishPayment = () => {
    setIsPaymentOpen(false);
    setChangeDueVnd(null);
    setPaymentError(null);
    idsRef.current = finishPaymentIds(idsRef.current);
    setPaidMethod(null);
    setPaidAmountVnd(null);
  };

  const nextCustomer = () => {
    idsRef.current = nextCustomerIds();
    setPaidMethod(null);
    setPaidAmountVnd(null);
    setSubmitStatus("idle");
    setSubmitError(null);
    clearSession();
  };

  return {
    isPaymentOpen,
    isPaying,
    paymentError,
    changeDueVnd,
    paidMethod,
    paidAmountVnd,
    openPaymentDialog,
    closePaymentDialog,
    confirmPayment,
    prepareQr,
    confirmQrPayment,
    finishPayment,
    nextCustomer,
    submitStatus,
    submitError,
    submitOrder,
    zeroConfirm,
    confirmZeroCommit,
    dismissZeroCommit,
  };
}
