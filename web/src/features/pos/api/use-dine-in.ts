import * as React from "react";
import { useQueryClient } from "@tanstack/react-query";
import { getGetSalesServiceSessionsIdQueryKey } from "@/api/generated/endpoints/sales/sales";
import { ApiError, isConflictError } from "@/lib/unwrap";
import { newRequestId } from "@/lib/command";
import { messageForError } from "@/lib/error-messages";
import { playErrorBuzz, playSuccessChirp } from "@/lib/sound";
import {
  COMMIT_FAILURE_CODES,
  SUBMIT_ALREADY_DONE_CODES,
  useCommitDraft,
  usePayCash,
  usePayManualQr,
  useSubmitOrder,
} from "./use-checkout";
import { canCollect, planSendToBar, type DineInStatus } from "../lib/dine-in";
import { findCheckById } from "../lib/phase";
import { latestPaymentChangeDue } from "../lib/payment";
import type { PaymentMethod } from "../lib/payment-method";
import { nextPayRequestId } from "../lib/pay-request-id";

export function classifySendFailure(err: unknown): "draft" | "done" | "retry" {
  if (err instanceof ApiError && COMMIT_FAILURE_CODES.has(err.code)) return "draft";
  if (err instanceof ApiError && SUBMIT_ALREADY_DONE_CODES.has(err.code)) return "done";
  return "retry";
}

export interface PaymentSnapshot {
  checkId: string;
  balanceVnd: number;
}

/**
 * True when the Check being paid moved since the dialog captured it: a
 * different Check opened, or its balance changed because another terminal
 * sent a new round into the same one (the default CURRENT_UNPAID target).
 * confirmPayment must refuse rather than charge a total the cashier never
 * saw on screen.
 */
export function isPaymentSnapshotStale(
  captured: PaymentSnapshot | null,
  current: { id?: string | null; balance_vnd?: number | null } | null | undefined,
): boolean {
  if (!captured) return false;
  if (!current?.id) return true;
  return current.id !== captured.checkId || (current.balance_vnd ?? 0) !== captured.balanceVnd;
}

/** Shown when confirmPayment catches the Check drifting under the dialog. */
export const STALE_PAYMENT_TOTAL_MESSAGE = "Số tiền cần thu đã thay đổi, vui lòng thử lại.";

/**
 * The payment-dialog fields' values right after a Session switch. Another
 * Session's payment dialog must never carry over: a stale `isPaymentOpen`
 * keeps takeaway hotkeys blocked with nothing on screen to explain why, and a
 * stale `dialogTotalVnd` would show the previous party's total if the dialog
 * reopened before the cashier noticed. The `[activeSessionId]` effect applies
 * this same shape, so a change to one is a change to the other.
 */
export const PAYMENT_DIALOG_RESET_STATE: {
  isPaymentOpen: boolean;
  isPaying: boolean;
  paymentError: string | null;
  changeDueVnd: number | null;
  dialogTotalVnd: number;
  paidMethod: PaymentMethod | null;
} = {
  isPaymentOpen: false,
  isPaying: false,
  paymentError: null,
  changeDueVnd: null,
  dialogTotalVnd: 0,
  paidMethod: null,
};

export interface DineInFlowOptions {
  activeSessionId: string | null;
  status: DineInStatus;
  /** Commit revalidation failures belong on the draft, via the page toast. */
  onDraftError: (message: string) => void;
}

export interface DineInFlow {
  isSending: boolean;
  sendError: string | null;
  sendToBar: () => Promise<void>;
  isPaymentOpen: boolean;
  isPaying: boolean;
  paymentError: string | null;
  changeDueVnd: number | null;
  paymentTotalVnd: number;
  openPaymentDialog: () => void;
  closePaymentDialog: () => void;
  /** How the last payment in this dialog was taken; null before payment. */
  paidMethod: PaymentMethod | null;
  confirmPayment: (tenderedVnd: number) => Promise<void>;
  /** Records the transfer staff saw arrive against the open Check. */
  confirmQrPayment: () => Promise<void>;
  finishPayment: () => void;
}

/**
 * Drives a seated party: each round goes to the bar before any money changes
 * hands, and the bill is collected at the end. Takeaway's useCheckoutFlow is
 * untouched; the two share only the commit, submit, and payment seams.
 */
export function useDineInFlow({ activeSessionId, status, onDraftError }: DineInFlowOptions): DineInFlow {
  const sid = activeSessionId ?? "";
  const queryClient = useQueryClient();
  const { commitDraft } = useCommitDraft(sid);
  const { submitOrder } = useSubmitOrder(sid);
  const { payCash } = usePayCash(sid);
  const { payManualQr } = usePayManualQr(sid);

  // One request id per intent, kept across retries so a replay after a lost
  // response reproduces the original outcome instead of duplicating it.
  const commitRequestIdRef = React.useRef<string | null>(null);
  const submitRequestIdRef = React.useRef<string | null>(null);
  const payRequestIdRef = React.useRef<string | null>(null);
  // Which Check payRequestIdRef was minted for; a different Check (a new one,
  // or the same id settled and reopened) needs a fresh id so a stale one
  // can never collide with an unrelated payment.
  const payRequestCheckIdRef = React.useRef<string | null>(null);
  // The method payRequestIdRef was minted for; a new method needs a new id so
  // one method's request is never replayed as the other's.
  const payMethodRef = React.useRef<PaymentMethod | null>(null);
  // Captured when the dialog opens, so confirmPayment can catch the Check
  // drifting underneath it instead of silently charging a new total.
  const paymentSnapshotRef = React.useRef<PaymentSnapshot | null>(null);

  const [isSending, setIsSending] = React.useState(false);
  const [sendError, setSendError] = React.useState<string | null>(null);
  const [isPaymentOpen, setIsPaymentOpen] = React.useState(false);
  const [isPaying, setIsPaying] = React.useState(false);
  const [paymentError, setPaymentError] = React.useState<string | null>(null);
  const [changeDueVnd, setChangeDueVnd] = React.useState<number | null>(null);
  // Captured on open: once paid the Check settles and openCheck becomes null,
  // but the change screen must still show what was collected.
  const [dialogTotalVnd, setDialogTotalVnd] = React.useState(0);
  const [paidMethod, setPaidMethod] = React.useState<PaymentMethod | null>(null);

  // Another Session carries other intents. The payment dialog belongs to the
  // party that just left: a stale isPaymentOpen would keep hotkeys blocked on
  // the next Session, and a stale dialogTotalVnd would show the previous
  // party's total if the dialog reopened before this ran.
  React.useEffect(() => {
    commitRequestIdRef.current = null;
    submitRequestIdRef.current = null;
    payRequestIdRef.current = null;
    payRequestCheckIdRef.current = null;
    payMethodRef.current = null;
    paymentSnapshotRef.current = null;
    // oxlint-disable-next-line react/set-state-in-effect
    setSendError(null);
    // oxlint-disable-next-line react/set-state-in-effect
    setIsPaymentOpen(PAYMENT_DIALOG_RESET_STATE.isPaymentOpen);
    // oxlint-disable-next-line react/set-state-in-effect
    setIsPaying(PAYMENT_DIALOG_RESET_STATE.isPaying);
    // oxlint-disable-next-line react/set-state-in-effect
    setPaymentError(PAYMENT_DIALOG_RESET_STATE.paymentError);
    // oxlint-disable-next-line react/set-state-in-effect
    setChangeDueVnd(PAYMENT_DIALOG_RESET_STATE.changeDueVnd);
    // oxlint-disable-next-line react/set-state-in-effect
    setDialogTotalVnd(PAYMENT_DIALOG_RESET_STATE.dialogTotalVnd);
    // oxlint-disable-next-line react/set-state-in-effect
    setPaidMethod(PAYMENT_DIALOG_RESET_STATE.paidMethod);
  }, [activeSessionId]);

  const refetchSession = () =>
    queryClient.invalidateQueries({ queryKey: getGetSalesServiceSessionsIdQueryKey(sid) });

  const sendToBar = async () => {
    if (!activeSessionId || isSending) return;
    const plan = planSendToBar(status);
    if (!plan.submit) return;

    setIsSending(true);
    setSendError(null);
    try {
      if (plan.commit) {
        commitRequestIdRef.current = commitRequestIdRef.current ?? newRequestId();
        await commitDraft(commitRequestIdRef.current, activeSessionId);
        commitRequestIdRef.current = null;
      }
      submitRequestIdRef.current = submitRequestIdRef.current ?? newRequestId();
      try {
        await submitOrder(submitRequestIdRef.current, activeSessionId);
      } catch (err) {
        if (classifySendFailure(err) !== "done") throw err;
        await refetchSession();
      }
      submitRequestIdRef.current = null;
      playSuccessChirp();
    } catch (err) {
      playErrorBuzz();
      const message = messageForError(err);
      if (classifySendFailure(err) === "draft") {
        // The draft is still editable; fixing it is a new intent.
        commitRequestIdRef.current = null;
        onDraftError(message);
      } else {
        // A landed commit shows as unsubmitted work, so the same button
        // retries the submit alone.
        setSendError(message);
        if (isConflictError(err)) void refetchSession();
      }
    } finally {
      setIsSending(false);
    }
  };

  const openPaymentDialog = () => {
    if (!canCollect(status)) return;
    const check = status.openCheck;
    const checkId = check?.id ?? null;
    // A different Check than the one the current request id was minted for
    // needs its own id; reusing it could collide with an unrelated payment.
    if (payRequestCheckIdRef.current !== checkId) {
      payRequestIdRef.current = newRequestId();
      payRequestCheckIdRef.current = checkId;
      payMethodRef.current = null;
    } else {
      payRequestIdRef.current = payRequestIdRef.current ?? newRequestId();
    }
    const balanceVnd = check?.balance_vnd ?? 0;
    paymentSnapshotRef.current = checkId ? { checkId, balanceVnd } : null;
    setDialogTotalVnd(balanceVnd);
    setPaymentError(null);
    setChangeDueVnd(null);
    setPaidMethod(null);
    setIsPaymentOpen(true);
  };

  const closePaymentDialog = () => {
    if (isPaying) return;
    setIsPaymentOpen(false);
    setPaymentError(null);
  };

  /**
   * Refuses when the Check moved under the dialog (see isPaymentSnapshotStale)
   * and re-captures it, so the cashier confirms the new total. True means
   * refused.
   */
  const refuseIfStale = (check: NonNullable<DineInStatus["openCheck"]>): boolean => {
    if (!isPaymentSnapshotStale(paymentSnapshotRef.current, check)) return false;
    // The Check moved under the dialog: a new one opened, or another terminal
    // sent a round into this one and changed the balance. Refresh what is
    // shown and make the cashier confirm the new total instead of silently
    // charging the one captured when the dialog opened.
    if (payRequestCheckIdRef.current !== check.id) {
      payRequestIdRef.current = newRequestId();
      payRequestCheckIdRef.current = check.id ?? null;
      payMethodRef.current = null;
    }
    paymentSnapshotRef.current = { checkId: check.id ?? "", balanceVnd: check.balance_vnd ?? 0 };
    setDialogTotalVnd(check.balance_vnd ?? 0);
    setPaymentError(STALE_PAYMENT_TOTAL_MESSAGE);
    return true;
  };

  /** The pay request id for this Check and method; a new method gets a new id. */
  const payRequestIdFor = (method: PaymentMethod): string => {
    const next = nextPayRequestId({ id: payRequestIdRef.current, method: payMethodRef.current }, method, newRequestId);
    payRequestIdRef.current = next.id;
    payMethodRef.current = next.method;
    return next.id;
  };

  /** Pays the open Check in full. Never commits: rounds are sent separately. */
  const collect = async (method: PaymentMethod, tenderedVnd: number) => {
    const check = status.openCheck;
    if (!activeSessionId || !check?.id || !canCollect(status)) return;
    if (refuseIfStale(check)) return;
    setPaymentError(null);
    setIsPaying(true);
    try {
      const requestId = payRequestIdFor(method);
      const balanceVnd = check.balance_vnd ?? 0;
      if (method === "CASH") {
        const paid = await payCash(
          check.id,
          { applied_amount_vnd: balanceVnd, cash_tendered_vnd: tenderedVnd },
          requestId,
          activeSessionId,
        );
        setChangeDueVnd(latestPaymentChangeDue(findCheckById(paid, check.id)));
      } else {
        await payManualQr(check.id, balanceVnd, requestId, activeSessionId);
        setChangeDueVnd(0);
      }
      setPaidMethod(method);
      playSuccessChirp();
    } catch (err) {
      playErrorBuzz();
      setPaymentError(messageForError(err));
      if (isConflictError(err)) void refetchSession();
    } finally {
      setIsPaying(false);
    }
  };

  const confirmPayment = (tenderedVnd: number) => collect("CASH", tenderedVnd);
  const confirmQrPayment = () => collect("MANUAL_QR", 0);

  const finishPayment = () => {
    setIsPaymentOpen(false);
    setChangeDueVnd(null);
    setPaymentError(null);
    payRequestIdRef.current = null;
    payRequestCheckIdRef.current = null;
    payMethodRef.current = null;
    paymentSnapshotRef.current = null;
    setPaidMethod(null);
  };

  return {
    isSending,
    sendError,
    sendToBar,
    isPaymentOpen,
    isPaying,
    paymentError,
    changeDueVnd,
    paymentTotalVnd: dialogTotalVnd,
    openPaymentDialog,
    closePaymentDialog,
    paidMethod,
    confirmPayment,
    confirmQrPayment,
    finishPayment,
  };
}
