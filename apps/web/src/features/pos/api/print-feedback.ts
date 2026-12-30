import type { SalesServiceSessionResponse } from "@/api/generated/models";
import type {
  AutoPrintAfterPaymentInput,
  AutoPrintAfterPaymentOutcome,
  CustomerBillPrintResult,
} from "@/features/printing/use-customer-bill-print";
import {
  ALL_STATIONS_PRINTED_KEY,
  isKitchenPrintReprint,
  recordKitchenPrintKey,
  type CancellationPrintInput,
  type OperationalPrintResult,
} from "@/features/printing/use-operational-print";
import type { SettlementOutcome } from "./order-settlement";

export const PRINT_BANNER_DISMISS_MS = 12_000;

export interface PostSubmitBanner {
  session: SalesServiceSessionResponse;
  orderId: string;
  printedKitchenKeys: ReadonlySet<string>;
}

export interface PaidReceiptBanner {
  session: SalesServiceSessionResponse;
  checkId: string;
  printed: boolean;
}

export interface PostCancelBanner {
  sessionId: string;
  itemName: string;
  input: CancellationPrintInput;
}

export interface PrintFeedbackState {
  postSubmit: PostSubmitBanner | null;
  paidReceipt: PaidReceiptBanner | null;
  postCancel: PostCancelBanner | null;
  isModalOpen: boolean;
  hasBanner: boolean;
}

export interface PrintFeedbackContext {
  activeSessionId: string | null;
  isPaymentDialogOpen: boolean;
}

export interface PrintFeedbackPrintPort {
  canPrintKitchen: boolean;
  canPrintLabels: boolean;
  autoPrintAfterSubmit(
    session: SalesServiceSessionResponse,
    submittedOrderId: string,
  ): Promise<OperationalPrintResult>;
  autoPrintAfterPayment(input: AutoPrintAfterPaymentInput): Promise<AutoPrintAfterPaymentOutcome>;
  printOrderKitchenTickets(
    session: SalesServiceSessionResponse,
    orderId: string,
    opts?: { isReprint?: boolean; stationFilter?: string | null },
  ): Promise<OperationalPrintResult>;
  printOrderCupLabels(
    session: SalesServiceSessionResponse,
    orderId: string,
  ): Promise<OperationalPrintResult>;
  printSessionReceipt(
    session: SalesServiceSessionResponse,
    opts?: { checkId?: string; isReprint?: boolean },
  ): Promise<CustomerBillPrintResult>;
  printCancellationTicket(input: CancellationPrintInput): Promise<OperationalPrintResult>;
}

export interface PrintFeedbackTimers {
  setTimeout(callback: () => void, ms: number): unknown;
  clearTimeout(handle: unknown): void;
}

export interface PrintFeedbackDeps {
  context: PrintFeedbackContext;
  print: PrintFeedbackPrintPort;
  timers?: PrintFeedbackTimers;
}

export interface PrintFeedback {
  getState(): PrintFeedbackState;
  subscribe(listener: () => void): () => void;
  sync(context: PrintFeedbackContext): void;
  onOrderSubmitted(session: SalesServiceSessionResponse, submittedOrderId: string): void;
  onSettled(outcome: SettlementOutcome): void;
  showPostCancel(itemName: string, input: CancellationPrintInput): void;
  dismissPostSubmit(): void;
  dismissPostCancel(): void;
  printPostSubmitKitchen(stationFilter: string | null): void;
  printPostSubmitLabels(): void;
  printPaidReceipt(): void;
  printPostCancelTicket(): void;
}

const DEFAULT_TIMERS: PrintFeedbackTimers = {
  setTimeout: (callback, ms) => globalThis.setTimeout(callback, ms),
  clearTimeout: (handle) => globalThis.clearTimeout(handle as number),
};

const EMPTY_STATE: PrintFeedbackState = {
  postSubmit: null,
  paidReceipt: null,
  postCancel: null,
  isModalOpen: false,
  hasBanner: false,
};

export function isBannerForSession(
  banner: { session: SalesServiceSessionResponse } | null | undefined,
  activeSessionId: string | null,
): boolean {
  return Boolean(banner && activeSessionId && banner.session.id === activeSessionId);
}

export function createPrintFeedback(deps: PrintFeedbackDeps): PrintFeedback {
  const { print } = deps;
  const timers = deps.timers ?? DEFAULT_TIMERS;
  let context = deps.context;
  let paymentDialogOpen = deps.context.isPaymentDialogOpen;
  let generation = 0;
  let state = EMPTY_STATE;
  let postSubmitTimer: unknown | null = null;
  let postCancelTimer: unknown | null = null;
  const listeners = new Set<() => void>();

  const emit = () => {
    for (const listener of listeners) listener();
  };

  const update = (
    patch: Partial<Pick<PrintFeedbackState, "postSubmit" | "paidReceipt" | "postCancel">>,
  ) => {
    const next = { ...state, ...patch };
    next.isModalOpen = false;
    next.hasBanner =
      next.postSubmit !== null || next.paidReceipt !== null || next.postCancel !== null;
    state = next;
    emit();
  };

  const clearPostSubmitTimer = () => {
    if (postSubmitTimer === null) return;
    timers.clearTimeout(postSubmitTimer);
    postSubmitTimer = null;
  };

  const clearPostCancelTimer = () => {
    if (postCancelTimer === null) return;
    timers.clearTimeout(postCancelTimer);
    postCancelTimer = null;
  };

  const schedulePostSubmitDismiss = () => {
    clearPostSubmitTimer();
    if (!state.postSubmit || paymentDialogOpen) return;
    const token = generation;
    postSubmitTimer = timers.setTimeout(() => {
      postSubmitTimer = null;
      if (token !== generation) return;
      update({ postSubmit: null });
    }, PRINT_BANNER_DISMISS_MS);
  };

  const schedulePostCancelDismiss = () => {
    clearPostCancelTimer();
    if (!state.postCancel) return;
    const token = generation;
    postCancelTimer = timers.setTimeout(() => {
      postCancelTimer = null;
      if (token !== generation) return;
      update({ postCancel: null });
    }, PRINT_BANNER_DISMISS_MS);
  };

  const markPaidReceiptPrinted = (sessionId: string | undefined, checkId: string) => {
    const banner = state.paidReceipt;
    if (!banner || banner.session.id !== sessionId || banner.checkId !== checkId || banner.printed) {
      return;
    }
    update({ paidReceipt: { ...banner, printed: true } });
  };

  const recordKitchenKey = (orderId: string, key: string) => {
    const banner = state.postSubmit;
    if (!banner || banner.orderId !== orderId) return;
    update({
      postSubmit: {
        ...banner,
        printedKitchenKeys: recordKitchenPrintKey(banner.printedKitchenKeys, key),
      },
    });
    schedulePostSubmitDismiss();
  };

  const onOrderSubmitted = (session: SalesServiceSessionResponse, submittedOrderId: string) => {
    if (!print.canPrintKitchen && !print.canPrintLabels) return;
    const token = generation;
    clearPostCancelTimer();
    update({
      postSubmit: {
        session,
        orderId: submittedOrderId,
        printedKitchenKeys: new Set<string>(),
      },
      postCancel: null,
    });
    schedulePostSubmitDismiss();
    void print.autoPrintAfterSubmit(session, submittedOrderId).then(
      (res) => {
        if (token !== generation) return;
        if (res.printed && res.kind === "kitchen") {
          recordKitchenKey(submittedOrderId, ALL_STATIONS_PRINTED_KEY);
        }
      },
      () => {},
    );
  };

  const onSettled = (outcome: SettlementOutcome) => {
    const token = generation;
    const patch: Partial<
      Pick<PrintFeedbackState, "postSubmit" | "paidReceipt" | "postCancel">
    > = {
      paidReceipt: {
        session: outcome.session,
        checkId: outcome.checkId,
        printed: false,
      },
    };
    let setsPostSubmit = false;
    if (
      outcome.serviceMode !== "DINE_IN" &&
      outcome.submitSucceeded &&
      outcome.submittedOrderId &&
      (print.canPrintKitchen || print.canPrintLabels)
    ) {
      clearPostCancelTimer();
      patch.postSubmit = {
        session: outcome.session,
        orderId: outcome.submittedOrderId,
        printedKitchenKeys: new Set<string>(),
      };
      patch.postCancel = null;
      setsPostSubmit = true;
    }
    update(patch);
    if (setsPostSubmit) schedulePostSubmitDismiss();

    if (outcome.serviceMode === "DINE_IN") {
      void print
        .autoPrintAfterPayment({
          session: outcome.session,
          serviceMode: "DINE_IN",
          checkId: outcome.checkId,
        })
        .then(
          (res) => {
            if (token === generation && res.printedReceipt) {
              markPaidReceiptPrinted(outcome.session.id, outcome.checkId);
            }
          },
          () => {},
        );
      return;
    }

    void print
      .autoPrintAfterPayment({
        session: outcome.session,
        serviceMode: "TAKEAWAY",
        checkId: outcome.checkId,
        submittedOrderId: outcome.submittedOrderId,
        submitSucceeded: outcome.submitSucceeded,
      })
      .then(
        (res) => {
          if (token !== generation) return;
          if (res.printedReceipt) {
            markPaidReceiptPrinted(outcome.session.id, outcome.checkId);
          }
          if (res.printedKitchen && outcome.submittedOrderId) {
            recordKitchenKey(outcome.submittedOrderId, ALL_STATIONS_PRINTED_KEY);
          }
        },
        () => {},
      );
  };

  const showPostCancel = (itemName: string, input: CancellationPrintInput) => {
    clearPostSubmitTimer();
    update({
      postSubmit: null,
      postCancel: {
        sessionId: context.activeSessionId ?? "",
        itemName,
        input,
      },
    });
    schedulePostCancelDismiss();
  };

  const dismissPostSubmit = () => {
    clearPostSubmitTimer();
    if (state.postSubmit !== null) update({ postSubmit: null });
  };

  const dismissPostCancel = () => {
    clearPostCancelTimer();
    if (state.postCancel !== null) update({ postCancel: null });
  };

  const printPostSubmitKitchen = (stationFilter: string | null) => {
    const banner = state.postSubmit;
    if (!banner) return;
    const token = generation;
    const orderId = banner.orderId;
    const isReprint = isKitchenPrintReprint(banner.printedKitchenKeys, stationFilter);
    void print
      .printOrderKitchenTickets(banner.session, orderId, { isReprint, stationFilter })
      .then(
        (res) => {
          if (token === generation && res.printed) recordKitchenKey(orderId, stationFilter ?? ALL_STATIONS_PRINTED_KEY);
        },
        () => {},
      );
  };

  const printPostSubmitLabels = () => {
    const banner = state.postSubmit;
    if (!banner) return;
    void print.printOrderCupLabels(banner.session, banner.orderId).then(
      () => {},
      () => {},
    );
  };

  const printPaidReceipt = () => {
    const banner = state.paidReceipt;
    if (!banner) return;
    const token = generation;
    void print
      .printSessionReceipt(banner.session, {
        checkId: banner.checkId,
        isReprint: banner.printed,
      })
      .then(
        (res) => {
          if (token === generation && res.printed) {
            markPaidReceiptPrinted(banner.session.id, banner.checkId);
          }
        },
        () => {},
      );
  };

  const printPostCancelTicket = () => {
    const banner = state.postCancel;
    if (!banner) return;
    void print.printCancellationTicket(banner.input).then(
      () => {},
      () => {},
    );
  };

  const sync = (next: PrintFeedbackContext) => {
    const switched = next.activeSessionId !== context.activeSessionId;
    const wasOpen = paymentDialogOpen;
    const nextOpen = next.isPaymentDialogOpen;
    context = next;
    if (switched) {
      generation += 1;
      clearPostSubmitTimer();
      clearPostCancelTimer();
      paymentDialogOpen = nextOpen;
      state = EMPTY_STATE;
      emit();
      return;
    }
    paymentDialogOpen = nextOpen;
    if (!wasOpen && nextOpen) {
      clearPostSubmitTimer();
      if (state.paidReceipt !== null) update({ paidReceipt: null });
    } else if (wasOpen && !nextOpen) {
      schedulePostSubmitDismiss();
    }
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
    onOrderSubmitted,
    onSettled,
    showPostCancel,
    dismissPostSubmit,
    dismissPostCancel,
    printPostSubmitKitchen,
    printPostSubmitLabels,
    printPaidReceipt,
    printPostCancelTicket,
  };
}
