import * as React from "react";
import {
  createPrintFeedback,
  isBannerForSession,
  type PrintFeedback,
  type PrintFeedbackPrintPort,
  type PrintFeedbackState,
} from "./print-feedback";

export interface UsePrintFeedbackOptions {
  activeSessionId: string | null;
  isPaymentDialogOpen: boolean;
  print: PrintFeedbackPrintPort;
}

export type PrintFeedbackFlow = PrintFeedbackState &
  Omit<PrintFeedback, "getState" | "subscribe" | "sync">;

/**
 * Thin React adapter over the framework-free Print Feedback workflow: the
 * existing operational/customer-bill print controllers form the Print port,
 * state is subscribed from the core, and banners are filtered to the active
 * Session so a Session switch never flashes the previous Session's banner.
 */
export function usePrintFeedback(options: UsePrintFeedbackOptions): PrintFeedbackFlow {
  const [bridge] = React.useState(() => {
    const print: PrintFeedbackPrintPort = { ...options.print };
    const feedback = createPrintFeedback({
      context: {
        activeSessionId: options.activeSessionId,
        isPaymentDialogOpen: options.isPaymentDialogOpen,
      },
      print,
    });
    return { feedback, print };
  });

  React.useEffect(() => {
    Object.assign(bridge.print, options.print);
  });

  React.useEffect(() => {
    bridge.feedback.sync({
      activeSessionId: options.activeSessionId,
      isPaymentDialogOpen: options.isPaymentDialogOpen,
    });
  }, [bridge.feedback, options.activeSessionId, options.isPaymentDialogOpen]);

  const state = React.useSyncExternalStore(
    bridge.feedback.subscribe,
    bridge.feedback.getState,
  );
  const postSubmit = isBannerForSession(state.postSubmit, options.activeSessionId)
    ? state.postSubmit
    : null;
  const paidReceipt = isBannerForSession(state.paidReceipt, options.activeSessionId)
    ? state.paidReceipt
    : null;
  const postCancel =
    state.postCancel && state.postCancel.sessionId === options.activeSessionId
      ? state.postCancel
      : null;

  return {
    postSubmit,
    paidReceipt,
    postCancel,
    isModalOpen: state.isModalOpen,
    hasBanner: postSubmit !== null || paidReceipt !== null || postCancel !== null,
    onOrderSubmitted: bridge.feedback.onOrderSubmitted,
    onSettled: bridge.feedback.onSettled,
    showPostCancel: bridge.feedback.showPostCancel,
    dismissPostSubmit: bridge.feedback.dismissPostSubmit,
    dismissPostCancel: bridge.feedback.dismissPostCancel,
    printPostSubmitKitchen: bridge.feedback.printPostSubmitKitchen,
    printPostSubmitLabels: bridge.feedback.printPostSubmitLabels,
    printPaidReceipt: bridge.feedback.printPaidReceipt,
    printPostCancelTicket: bridge.feedback.printPostCancelTicket,
  };
}
