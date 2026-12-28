import * as React from "react";
import { useQueryClient } from "@tanstack/react-query";
import { getGetSalesServiceSessionsIdQueryKey } from "@/api/generated/endpoints/sales/sales";
import type { SalesServiceSessionResponse } from "@/api/generated/models";
import { findNewlySubmittedOrderId } from "@/features/printing/use-operational-print";
import { ApiError, isConflictError } from "@/lib/unwrap";
import { newRequestId } from "@/lib/command";
import { messageForError } from "@/lib/error-messages";
import { playErrorBuzz, playSuccessChirp } from "@/lib/sound";
import {
  COMMIT_FAILURE_CODES,
  SUBMIT_ALREADY_DONE_CODES,
  isZeroDiscountUnconfirmedError,
  useCommitDraft,
  usePayCash,
  usePayManualQr,
  useSubmitOrder,
} from "./use-checkout";
import { zeroConfirmDiscountAmountVnd } from "../lib/manual-discount";
import { canCollect, planSendToBar, type DineInStatus } from "../lib/dine-in";
import { findCheckById } from "../lib/phase";
import { latestPaymentChangeDue } from "../lib/payment";
import type { PaymentMethod } from "../lib/payment-method";
import {
  EMPTY_DINE_IN_IDS,
  commitDone,
  commitId,
  finishPayment as finishPaymentIds,
  payForCheck,
  payId,
  sendFailed,
  sessionChanged,
  submitDone,
  submitId,
} from "../lib/dine-in-ids";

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

/** Invokes `onPaid` (non-blocking) when the paid Check is settled. */
export function notifyDineInPaid(
  paid: SalesServiceSessionResponse,
  checkId: string,
  onPaid?: (paidSession: SalesServiceSessionResponse, checkId: string) => void,
): void {
  if (!onPaid) return;
  const paidCheck = findCheckById(paid, checkId);
  if (paidCheck && paidCheck.state !== "SETTLED" && (paidCheck.balance_vnd ?? 0) > 0) {
    return;
  }
  try {
    onPaid(paid, checkId);
  } catch {
    // Printing hooks must never break Dine-in payment.
  }
}

export interface DineInFlowOptions {
  activeSessionId: string | null;
  session?: SalesServiceSessionResponse | null;
  status: DineInStatus;
  /** Commit revalidation failures belong on the draft, via the page toast. */
  onDraftError: (message: string) => void;
  /** Fired (non-blocking) once a fresh submit returns the updated session and new Order ID. */
  onSubmitted?: (session: SalesServiceSessionResponse, submittedOrderId: string) => void;
  /** Fired (non-blocking) once payment settles a Dine-in Check. */
  onPaid?: (paidSession: SalesServiceSessionResponse, checkId: string) => void;
}

export interface DineInFlow {
  isSending: boolean;
  sendError: string | null;
  sendToBar: () => Promise<void>;
  /** Drops the send-failure alert, e.g. once its round was withdrawn. */
  clearSendError: () => void;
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
  /** Pending zero-check confirmation when sendToBar's Commit returned DISCOUNT_ZERO_UNCONFIRMED. */
  zeroConfirm: { discountAmountVnd: number } | null;
  confirmZeroSend: () => Promise<void>;
  dismissZeroSend: () => void;
}

/**
 * Drives a seated party: each round goes to the bar before any money changes
 * hands, and the bill is collected at the end. Takeaway's useCheckoutFlow is
 * untouched; the two share only the commit, submit, and payment seams.
 */
export function useDineInFlow({
  activeSessionId,
  session,
  status,
  onDraftError,
  onSubmitted,
  onPaid,
}: DineInFlowOptions): DineInFlow {
  const sid = activeSessionId ?? "";
  const queryClient = useQueryClient();
  const { commitDraft } = useCommitDraft(sid);
  const { submitOrder } = useSubmitOrder(sid);
  const { payCash } = usePayCash(sid);
  const { payManualQr } = usePayManualQr(sid);

  // One request id per intent, kept across retries so a replay after a lost
  // response reproduces the original outcome instead of duplicating it.
  // The rules for when each id is minted, kept or dropped live in
  // ../lib/dine-in-ids; the ref only holds the current state.
  const idsRef = React.useRef(EMPTY_DINE_IN_IDS);
  // Captured when the dialog opens, so confirmPayment can catch the Check
  // drifting underneath it instead of silently charging a new total.
  const paymentSnapshotRef = React.useRef<PaymentSnapshot | null>(null);

  const [isSending, setIsSending] = React.useState(false);
  const [sendError, setSendError] = React.useState<string | null>(null);
  const [zeroConfirm, setZeroConfirm] = React.useState<{ discountAmountVnd: number } | null>(null);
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
    idsRef.current = sessionChanged();
    paymentSnapshotRef.current = null;
    // oxlint-disable-next-line react/set-state-in-effect
    setSendError(null);
    // oxlint-disable-next-line react/set-state-in-effect
    setZeroConfirm(null);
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

  const runSendToBar = async (confirmZero?: boolean) => {
    if (!activeSessionId || isSending) return;
    const plan = planSendToBar(status);
    if (!plan.submit) return;

    const previousOrderIds = new Set(
      (session?.orders ?? []).flatMap((order) => (order.id ? [order.id] : [])),
    );
    setIsSending(true);
    setSendError(null);
    try {
      if (plan.commit) {
        const commit = confirmZero
          ? { id: newRequestId(), ids: { ...idsRef.current, commit: undefined } }
          : commitId(idsRef.current, newRequestId);
        idsRef.current = { ...commit.ids, commit: commit.id };
        await commitDraft(commit.id, activeSessionId, confirmZero);
        idsRef.current = commitDone(idsRef.current);
      }
      const submit = submitId(idsRef.current, newRequestId);
      idsRef.current = submit.ids;
      let submittedSession: SalesServiceSessionResponse | null = null;
      try {
        submittedSession = await submitOrder(submit.id, activeSessionId);
      } catch (err) {
        if (classifySendFailure(err) !== "done") throw err;
        await refetchSession();
      }
      idsRef.current = submitDone(idsRef.current);
      playSuccessChirp();
      if (submittedSession) {
        const submittedOrderId = findNewlySubmittedOrderId(previousOrderIds, submittedSession);
        if (submittedOrderId) {
          try {
            onSubmitted?.(submittedSession, submittedOrderId);
          } catch {
            // Printing hooks must never break Gửi bếp.
          }
        }
      }
    } catch (err) {
      if (isZeroDiscountUnconfirmedError(err) && !confirmZero) {
        setZeroConfirm({ discountAmountVnd: zeroConfirmDiscountAmountVnd(session) });
        return;
      }
      playErrorBuzz();
      const message = messageForError(err);
      const failure = classifySendFailure(err);
      idsRef.current = sendFailed(idsRef.current, failure);
      if (failure === "draft") {
        // The draft is still editable; fixing it is a new intent.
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

  const sendToBar = async () => runSendToBar(false);

  const confirmZeroSend = async () => {
    setZeroConfirm(null);
    await runSendToBar(true);
  };

  const dismissZeroSend = () => setZeroConfirm(null);

  const openPaymentDialog = () => {
    if (!canCollect(status)) return;
    const check = status.openCheck;
    const checkId = check?.id ?? null;
    // A different Check than the one the current request id was minted for
    // needs its own id; reusing it could collide with an unrelated payment.
    idsRef.current = payForCheck(idsRef.current, checkId, newRequestId);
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
    idsRef.current = payForCheck(idsRef.current, check.id ?? null, newRequestId);
    paymentSnapshotRef.current = { checkId: check.id ?? "", balanceVnd: check.balance_vnd ?? 0 };
    setDialogTotalVnd(check.balance_vnd ?? 0);
    setPaymentError(STALE_PAYMENT_TOTAL_MESSAGE);
    return true;
  };

  /** Pays the open Check in full. Never commits: rounds are sent separately. */
  const collect = async (method: PaymentMethod, tenderedVnd: number) => {
    const check = status.openCheck;
    if (!activeSessionId || !check?.id || !canCollect(status)) return;
    if (refuseIfStale(check)) return;
    setPaymentError(null);
    setIsPaying(true);
    try {
      // A new method gets a new id; a retry of the same method keeps its.
      const pay = payId(idsRef.current, method, newRequestId);
      idsRef.current = pay.ids;
      const requestId = pay.id;
      const balanceVnd = check.balance_vnd ?? 0;
      let paid: SalesServiceSessionResponse;
      if (method === "CASH") {
        paid = await payCash(
          check.id,
          { applied_amount_vnd: balanceVnd, cash_tendered_vnd: tenderedVnd },
          requestId,
          activeSessionId,
        );
        setChangeDueVnd(latestPaymentChangeDue(findCheckById(paid, check.id)));
      } else {
        paid = await payManualQr(check.id, balanceVnd, requestId, activeSessionId);
        setChangeDueVnd(0);
      }
      setPaidMethod(method);
      playSuccessChirp();
      notifyDineInPaid(paid, check.id, onPaid);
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
    idsRef.current = finishPaymentIds(idsRef.current);
    paymentSnapshotRef.current = null;
    setPaidMethod(null);
  };

  return {
    isSending,
    sendError,
    sendToBar,
    clearSendError: () => setSendError(null),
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
    zeroConfirm,
    confirmZeroSend,
    dismissZeroSend,
  };
}
