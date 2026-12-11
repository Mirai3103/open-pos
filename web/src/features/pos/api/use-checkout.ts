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
  hasMultipleOpenChecks,
  hasUnsubmittedWork,
  type PosPhase,
  type SubmitStatus,
} from "../lib/phase";
import { latestPaymentChangeDue } from "../lib/payment";
import type { PaymentMethod } from "../lib/payment-method";
import { nextPayRequestId } from "../lib/pay-request-id";
import type {
  SalesPayCashCommand,
  SalesServiceSessionResponse,
} from "@/api/generated/models";

/**
 * Commits the Order Draft: the server revalidates it, freezes prices into
 * immutable Committed Items, and charges a Check.
 *
 * The response carries the new Check with the amount actually owed, which is
 * the only figure the following payment may apply. Client-side pricing is a
 * display estimate and must never reach the wire.
 */
export function useCommitDraft(sessionId: string) {
  const queryClient = useQueryClient();
  const mutation = usePostSalesServiceSessionsIdDraftCommit();

  return {
    ...mutation,
    commitDraft: async (requestId?: string, targetSessionId?: string) => {
      const sid = targetSessionId || sessionId;
      const rid = requestId ?? newRequestId();
      const res = await mutation.mutateAsync({ id: sid, data: { request_id: rid } });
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
  const commitRequestIdRef = React.useRef<string | null>(null);
  const payRequestIdRef = React.useRef<string | null>(null);
  // The method the current pay request id was minted for. Switching method
  // after a failed attempt needs a new id, or the server would answer the
  // other method's request (REQUEST_CONFLICT) or replay it.
  const payMethodRef = React.useRef<PaymentMethod | null>(null);
  const submitRequestIdRef = React.useRef<string | null>(null);
  const [submitStatus, setSubmitStatus] = React.useState<SubmitStatus>("idle");
  const [submitError, setSubmitError] = React.useState<string | null>(null);

  // Another session carries other work: forget this one's submit attempt.
  React.useEffect(() => {
    submitRequestIdRef.current = null;
    // oxlint-disable-next-line react/set-state-in-effect
    setSubmitStatus("idle");
    setSubmitError(null);
  }, [activeSessionId]);

  const refetchSession = (sid: string) =>
    queryClient.invalidateQueries({ queryKey: getGetSalesServiceSessionsIdQueryKey(sid) });

  const payRequestIdFor = (method: PaymentMethod): string => {
    const next = nextPayRequestId({ id: payRequestIdRef.current, method: payMethodRef.current }, method, newRequestId);
    payRequestIdRef.current = next.id;
    payMethodRef.current = next.method;
    return next.id;
  };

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
  const runSubmit = async (sid: string): Promise<boolean> => {
    submitRequestIdRef.current = submitRequestIdRef.current ?? newRequestId();
    setSubmitStatus("submitting");
    setSubmitError(null);

    try {
      await postSubmit(submitRequestIdRef.current, sid);
    } catch (err) {
      if (err instanceof ApiError && SUBMIT_ALREADY_DONE_CODES.has(err.code)) {
        await refetchSession(sid);
      } else {
        if (isConflictError(err)) void refetchSession(sid);
        playErrorBuzz();
        setSubmitStatus("failed");
        setSubmitError(messageForError(err));
        return false;
      }
    }

    submitRequestIdRef.current = null;
    setSubmitStatus("submitted");
    return true;
  };

  const submitOrder = async () => {
    if (!activeSessionId || phase !== "AWAITING_SUBMIT" || submitStatus === "submitting") return;
    if (await runSubmit(activeSessionId)) playSuccessChirp();
  };

  const openPaymentDialog = () => {
    if (!isShiftOpen && phase === "DRAFTING") return;
    if (phase !== "DRAFTING" && phase !== "AWAITING_PAYMENT") return;
    if (phase === "DRAFTING" && draftItemCount === 0) return;
    // An ambiguous session (more than one open Check) has no single Check to
    // collect against; refuse via every entry point, not just the button.
    if (phase === "AWAITING_PAYMENT" && hasMultipleOpenChecks(session)) return;

    commitRequestIdRef.current = commitRequestIdRef.current ?? newRequestId();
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
  const confirmPayment = async (tenderedVnd: number) => {
    if (!activeSessionId) return;
    setPaymentError(null);
    setIsPaying(true);

    try {
      let projection = session;

      if (phase === "DRAFTING") {
        projection = await commitDraft(commitRequestIdRef.current ?? undefined, activeSessionId);
      }

      const check = selectOpenCheck(projection);
      if (!check?.id) {
        throw new ApiError(0, "CHECK_NOT_FOUND", "Không tìm thấy hóa đơn vừa chốt");
      }

      const paid = await payCash(
        check.id,
        {
          applied_amount_vnd: check.balance_vnd ?? 0,
          cash_tendered_vnd: tenderedVnd,
        },
        payRequestIdFor("CASH"),
        activeSessionId,
      );

      setChangeDueVnd(latestPaymentChangeDue(findCheckById(paid, check.id)));
      setPaidMethod("CASH");
      setPaidAmountVnd(check.balance_vnd ?? 0);
      playSuccessChirp();

      // Takeaway submits once every Check is settled.
      if (!selectOpenCheck(paid) && hasUnsubmittedWork(paid)) {
        await runSubmit(activeSessionId);
      }
    } catch (err) {
      // A failed commit leaves the draft editable, so the cashier belongs back
      // on the bill to fix whatever the server rejected.
      handlePaymentFailure(err);
    } finally {
      setIsPaying(false);
    }
  };

  const prepareQr = async () => {
    if (!activeSessionId || phase !== "DRAFTING" || isPaying) return;
    setPaymentError(null);
    setIsPaying(true);
    try {
      await commitDraft(commitRequestIdRef.current ?? undefined, activeSessionId);
    } catch (err) {
      handlePaymentFailure(err);
    } finally {
      setIsPaying(false);
    }
  };

  const confirmQrPayment = async () => {
    if (!activeSessionId || phase !== "AWAITING_PAYMENT" || isPaying) return;
    const check = selectOpenCheck(session);
    if (!check?.id) return;
    setPaymentError(null);
    setIsPaying(true);
    try {
      const appliedVnd = check.balance_vnd ?? 0;
      const paid = await payManualQr(check.id, appliedVnd, payRequestIdFor("MANUAL_QR"), activeSessionId);
      setPaidMethod("MANUAL_QR");
      setPaidAmountVnd(appliedVnd);
      setChangeDueVnd(0);
      playSuccessChirp();
      if (!selectOpenCheck(paid) && hasUnsubmittedWork(paid)) {
        await runSubmit(activeSessionId);
      }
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
    commitRequestIdRef.current = null;
    payRequestIdRef.current = null;
    payMethodRef.current = null;
    setPaidMethod(null);
    setPaidAmountVnd(null);
  };

  const nextCustomer = () => {
    commitRequestIdRef.current = null;
    payRequestIdRef.current = null;
    payMethodRef.current = null;
    setPaidMethod(null);
    setPaidAmountVnd(null);
    submitRequestIdRef.current = null;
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
  };
}
