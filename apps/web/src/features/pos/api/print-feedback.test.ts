import { describe, expect, it } from "bun:test";
import type { SalesServiceSessionResponse } from "@/api/generated/models";
import type {
  AutoPrintAfterPaymentOutcome,
  CustomerBillPrintResult,
} from "@/features/printing/use-customer-bill-print";
import {
  ALL_STATIONS_PRINTED_KEY,
  type CancellationPrintInput,
  type OperationalPrintResult,
} from "@/features/printing/use-operational-print";
import type { SettlementOutcome } from "./order-settlement";
import {
  createPrintFeedback,
  isBannerForSession,
  PRINT_BANNER_DISMISS_MS,
  type PrintFeedbackContext,
  type PrintFeedbackPrintPort,
  type PrintFeedbackTimers,
} from "./print-feedback";

const session = (id = "s1"): SalesServiceSessionResponse => ({
  id,
  service_number: "012",
  state: "ACTIVE",
});

const outcome = (over: Partial<SettlementOutcome> = {}): SettlementOutcome => ({
  session: session(),
  checkId: "c1",
  submittedOrderId: "o1",
  submitSucceeded: true,
  serviceMode: "TAKEAWAY",
  ...over,
});

const cancelInput: CancellationPrintInput = {
  serviceNumber: "012",
  serviceMode: "DINE_IN",
  units: [],
};

interface PrintCall {
  method: string;
  args: unknown[];
}

function createPrintPort(overrides: Partial<PrintFeedbackPrintPort> = {}) {
  const calls: PrintCall[] = [];
  const port: PrintFeedbackPrintPort = {
    canPrintKitchen: true,
    canPrintLabels: true,
    autoPrintAfterSubmit: (targetSession, orderId) => {
      calls.push({ method: "autoPrintAfterSubmit", args: [targetSession, orderId] });
      return overrides.autoPrintAfterSubmit
        ? overrides.autoPrintAfterSubmit(targetSession, orderId)
        : Promise.resolve({ printed: true, count: 1, kind: "kitchen" });
    },
    autoPrintAfterPayment: (input) => {
      calls.push({ method: "autoPrintAfterPayment", args: [input] });
      return overrides.autoPrintAfterPayment
        ? overrides.autoPrintAfterPayment(input)
        : Promise.resolve({ printedReceipt: true, printedKitchen: false, printedLabels: false });
    },
    printOrderKitchenTickets: (targetSession, orderId, opts) => {
      calls.push({ method: "printOrderKitchenTickets", args: [targetSession, orderId, opts] });
      return overrides.printOrderKitchenTickets
        ? overrides.printOrderKitchenTickets(targetSession, orderId, opts)
        : Promise.resolve({ printed: true, count: 1, kind: "kitchen" });
    },
    printOrderCupLabels: (targetSession, orderId) => {
      calls.push({ method: "printOrderCupLabels", args: [targetSession, orderId] });
      return overrides.printOrderCupLabels
        ? overrides.printOrderCupLabels(targetSession, orderId)
        : Promise.resolve({ printed: true, count: 1, kind: "label" });
    },
    printSessionReceipt: (targetSession, opts) => {
      calls.push({ method: "printSessionReceipt", args: [targetSession, opts] });
      return overrides.printSessionReceipt
        ? overrides.printSessionReceipt(targetSession, opts)
        : Promise.resolve({ printed: true, count: 1 });
    },
    printCancellationTicket: (input) => {
      calls.push({ method: "printCancellationTicket", args: [input] });
      return overrides.printCancellationTicket
        ? overrides.printCancellationTicket(input)
        : Promise.resolve({ printed: true, count: 1, kind: "kitchen" });
    },
  };
  return { port, calls };
}

function createTimers() {
  let now = 0;
  let nextId = 1;
  const scheduled = new Map<number, { at: number; callback: () => void }>();
  const timers: PrintFeedbackTimers = {
    setTimeout: (callback, ms) => {
      const id = nextId++;
      scheduled.set(id, { at: now + ms, callback });
      return id;
    },
    clearTimeout: (handle) => {
      scheduled.delete(handle as number);
    },
  };
  return {
    timers,
    advance(ms: number) {
      const target = now + ms;
      for (;;) {
        const due = [...scheduled.entries()]
          .filter(([, timer]) => timer.at <= target)
          .sort((a, b) => a[1].at - b[1].at)[0];
        if (!due) break;
        scheduled.delete(due[0]);
        now = due[1].at;
        due[1].callback();
      }
      now = target;
    },
    pending: () => scheduled.size,
  };
}

async function flush() {
  await Promise.resolve();
  await Promise.resolve();
  await Promise.resolve();
}

function setup(overrides: {
  context?: Partial<PrintFeedbackContext>;
  port?: Partial<PrintFeedbackPrintPort>;
} = {}) {
  const print = createPrintPort(overrides.port);
  const clock = createTimers();
  const context: PrintFeedbackContext = {
    activeSessionId: "s1",
    isPaymentDialogOpen: false,
    ...overrides.context,
  };
  const feedback = createPrintFeedback({
    context,
    print: print.port,
    timers: clock.timers,
  });
  return {
    feedback,
    port: print.port,
    calls: print.calls,
    clock,
    sync: (next: PrintFeedbackContext) => feedback.sync(next),
  };
}

describe("Print Feedback workflow", () => {
  it("does nothing on order submission when kitchen and label printing are off", () => {
    const h = setup();
    h.port.canPrintKitchen = false;
    h.port.canPrintLabels = false;
    h.feedback.onOrderSubmitted(session(), "o1");
    expect(h.feedback.getState().postSubmit).toBeNull();
    expect(h.calls).toEqual([]);
  });

  it("shows the post-submit banner and records all-stations when kitchen printing succeeds", async () => {
    const h = setup();
    h.feedback.onOrderSubmitted(session(), "o1");
    expect(h.feedback.getState().postSubmit).toMatchObject({
      orderId: "o1",
      session: session(),
    });
    expect(h.feedback.getState().hasBanner).toBe(true);
    expect(h.calls).toEqual([
      { method: "autoPrintAfterSubmit", args: [session(), "o1"] },
    ]);
    await flush();
    expect(
      h.feedback.getState().postSubmit?.printedKitchenKeys.has(ALL_STATIONS_PRINTED_KEY),
    ).toBe(true);
  });

  it("does not record all-stations for non-kitchen or unprinted auto-print results", async () => {
    const h = setup({
      port: {
        autoPrintAfterSubmit: async () => ({ printed: true, count: 1, kind: "label" }),
      },
    });
    h.feedback.onOrderSubmitted(session(), "o1");
    await flush();
    expect(h.feedback.getState().postSubmit?.printedKitchenKeys.size).toBe(0);

    const h2 = setup({
      port: {
        autoPrintAfterSubmit: async () => ({ printed: false, count: 0 }),
      },
    });
    h2.feedback.onOrderSubmitted(session(), "o1");
    await flush();
    expect(h2.feedback.getState().postSubmit?.printedKitchenKeys.size).toBe(0);
  });

  it("sets the paid receipt for a dine-in settle and marks it printed from auto-print", async () => {
    const h = setup();
    h.feedback.onSettled(outcome({ serviceMode: "DINE_IN", submittedOrderId: null, submitSucceeded: false }));
    expect(h.feedback.getState().paidReceipt).toEqual({
      session: session(),
      checkId: "c1",
      printed: false,
    });
    expect(h.feedback.getState().postSubmit).toBeNull();
    expect(h.calls).toEqual([
      {
        method: "autoPrintAfterPayment",
        args: [{ session: session(), serviceMode: "DINE_IN", checkId: "c1" }],
      },
    ]);
    await flush();
    expect(h.feedback.getState().paidReceipt?.printed).toBe(true);
  });

  it("sets post-submit + paid receipt for a submitted takeaway settle and clears post-cancel", async () => {
    const h = setup({
      port: {
        autoPrintAfterPayment: async () => ({
          printedReceipt: true,
          printedKitchen: true,
          printedLabels: false,
        }),
      },
    });
    h.feedback.showPostCancel("Trà đào", cancelInput);
    h.feedback.onSettled(outcome());
    expect(h.feedback.getState().paidReceipt).toEqual({
      session: session(),
      checkId: "c1",
      printed: false,
    });
    expect(h.feedback.getState().postCancel).toBeNull();
    expect(h.feedback.getState().postSubmit).toMatchObject({ orderId: "o1" });
    expect(h.calls.at(-1)).toEqual({
      method: "autoPrintAfterPayment",
      args: [
        {
          session: session(),
          serviceMode: "TAKEAWAY",
          checkId: "c1",
          submittedOrderId: "o1",
          submitSucceeded: true,
        },
      ],
    });
    await flush();
    expect(h.feedback.getState().paidReceipt?.printed).toBe(true);
    expect(
      h.feedback.getState().postSubmit?.printedKitchenKeys.has(ALL_STATIONS_PRINTED_KEY),
    ).toBe(true);
  });

  it("does not show a post-submit banner for unsubmitted takeaway settle", () => {
    const h = setup({
      port: {
        autoPrintAfterPayment: async () => ({
          printedReceipt: true,
          printedKitchen: true,
          printedLabels: false,
        }),
      },
    });
    h.feedback.onSettled(outcome({ submitSucceeded: false, submittedOrderId: null }));
    expect(h.feedback.getState().postSubmit).toBeNull();
    expect(h.feedback.getState().paidReceipt).not.toBeNull();
    expect(h.calls[0]?.method).toBe("autoPrintAfterPayment");
  });

  it("shows post-cancel, clears post-submit, and auto-dismisses after 12s", () => {
    const h = setup();
    h.feedback.onOrderSubmitted(session(), "o1");
    expect(h.feedback.getState().postSubmit).not.toBeNull();

    h.feedback.showPostCancel("Trà đào", cancelInput);
    expect(h.feedback.getState().postSubmit).toBeNull();
    expect(h.feedback.getState().postCancel).toEqual({
      sessionId: "s1",
      itemName: "Trà đào",
      input: cancelInput,
    });
    h.clock.advance(PRINT_BANNER_DISMISS_MS - 1);
    expect(h.feedback.getState().postCancel).not.toBeNull();
    h.clock.advance(1);
    expect(h.feedback.getState().postCancel).toBeNull();
  });

  it("dismisses post-cancel and cancels its timer", () => {
    const h = setup();
    h.feedback.showPostCancel("Trà đào", cancelInput);
    h.feedback.dismissPostCancel();
    expect(h.feedback.getState().postCancel).toBeNull();
    expect(h.clock.pending()).toBe(0);
    h.clock.advance(PRINT_BANNER_DISMISS_MS * 2);
    expect(h.feedback.getState().hasBanner).toBe(false);
  });

  it("auto-dismisses post-submit after 12s and restarts its timer when printed keys change", async () => {
    const h = setup();
    h.feedback.onOrderSubmitted(session(), "o1");
    h.clock.advance(6_000);
    await flush();
    h.clock.advance(6_000);
    // Restarted at t=6000 after the auto-print result recorded the kitchen key.
    expect(h.feedback.getState().postSubmit).not.toBeNull();
    h.clock.advance(6_000);
    expect(h.feedback.getState().postSubmit).toBeNull();
  });

  it("dismisses post-submit immediately and cancels its timer", () => {
    const h = setup();
    h.feedback.onOrderSubmitted(session(), "o1");
    h.feedback.dismissPostSubmit();
    expect(h.feedback.getState().postSubmit).toBeNull();
    expect(h.clock.pending()).toBe(0);
  });

  it("pauses the post-submit timer while the payment dialog is open and resumes fresh on close", () => {
    const h = setup();
    h.feedback.onOrderSubmitted(session(), "o1");
    h.sync({ activeSessionId: "s1", isPaymentDialogOpen: true });
    h.clock.advance(PRINT_BANNER_DISMISS_MS * 2);
    expect(h.feedback.getState().postSubmit).not.toBeNull();
    expect(h.clock.pending()).toBe(0);

    h.sync({ activeSessionId: "s1", isPaymentDialogOpen: false });
    h.clock.advance(PRINT_BANNER_DISMISS_MS - 1);
    expect(h.feedback.getState().postSubmit).not.toBeNull();
    h.clock.advance(1);
    expect(h.feedback.getState().postSubmit).toBeNull();
  });

  it("clears the paid receipt when the payment dialog opens, but not on an initial open sync", async () => {
    const h = setup();
    h.feedback.onSettled(outcome({ serviceMode: "DINE_IN", submittedOrderId: null, submitSucceeded: false }));
    await flush();
    h.clock.advance(PRINT_BANNER_DISMISS_MS * 5);
    expect(h.feedback.getState().paidReceipt).not.toBeNull();

    h.sync({ activeSessionId: "s1", isPaymentDialogOpen: true });
    expect(h.feedback.getState().paidReceipt).toBeNull();

    const initiallyOpen = setup({
      context: { isPaymentDialogOpen: true },
      port: {
        autoPrintAfterPayment: async () => ({
          printedReceipt: false,
          printedKitchen: false,
          printedLabels: false,
        }),
      },
    });
    initiallyOpen.feedback.onSettled(
      outcome({ serviceMode: "DINE_IN", submittedOrderId: null, submitSucceeded: false }),
    );
    initiallyOpen.sync({ activeSessionId: "s1", isPaymentDialogOpen: true });
    expect(initiallyOpen.feedback.getState().paidReceipt).not.toBeNull();
  });

  it("resets banners, timers and generation on a session switch and drops late print results", async () => {
    const autoPayment = Promise.withResolvers<AutoPrintAfterPaymentOutcome>();
    const h = setup({
      port: {
        autoPrintAfterPayment: () => autoPayment.promise,
      },
    });
    h.feedback.onSettled(outcome());
    expect(h.feedback.getState().paidReceipt).not.toBeNull();
    expect(h.feedback.getState().postSubmit).not.toBeNull();
    expect(h.clock.pending()).toBe(1);

    h.sync({ activeSessionId: "s2", isPaymentDialogOpen: false });
    expect(h.feedback.getState()).toEqual({
      postSubmit: null,
      paidReceipt: null,
      postCancel: null,
      isModalOpen: false,
      hasBanner: false,
    });
    expect(h.clock.pending()).toBe(0);

    autoPayment.resolve({
      printedReceipt: true,
      printedKitchen: false,
      printedLabels: false,
    });
    await flush();
    expect(h.feedback.getState().paidReceipt).toBeNull();
    expect(h.feedback.getState().postSubmit).toBeNull();
  });

  it("print actions use reprint flags and record printed keys", async () => {
    const h = setup({
      port: {
        autoPrintAfterSubmit: async () => ({ printed: false, count: 0 }),
      },
    });
    h.feedback.onOrderSubmitted(session(), "o1");

    h.feedback.printPostSubmitKitchen(null);
    expect(h.calls.at(-1)).toEqual({
      method: "printOrderKitchenTickets",
      args: [session(), "o1", { isReprint: false, stationFilter: null }],
    });
    await flush();
    expect(
      h.feedback.getState().postSubmit?.printedKitchenKeys.has(ALL_STATIONS_PRINTED_KEY),
    ).toBe(true);

    h.feedback.printPostSubmitKitchen(null);
    expect(h.calls.at(-1)).toEqual({
      method: "printOrderKitchenTickets",
      args: [session(), "o1", { isReprint: true, stationFilter: null }],
    });

    h.feedback.printPostSubmitLabels();
    expect(h.calls.at(-1)).toEqual({
      method: "printOrderCupLabels",
      args: [session(), "o1"],
    });
  });

  it("records per-station keys and computes reprint per filter", async () => {
    const h = setup({
      port: {
        autoPrintAfterSubmit: async () => ({ printed: false, count: 0 }),
      },
    });
    h.feedback.onOrderSubmitted(session(), "o1");
    h.feedback.printPostSubmitKitchen("Bar");
    expect(h.calls.at(-1)).toEqual({
      method: "printOrderKitchenTickets",
      args: [session(), "o1", { isReprint: false, stationFilter: "Bar" }],
    });
    await flush();
    expect(
      h.feedback.getState().postSubmit?.printedKitchenKeys.has("Bar") &&
        h.feedback.getState().postSubmit?.printedKitchenKeys.has(ALL_STATIONS_PRINTED_KEY) === false,
    ).toBe(true);
    h.feedback.printPostSubmitKitchen("Bar");
    expect(h.calls.at(-1)).toEqual({
      method: "printOrderKitchenTickets",
      args: [session(), "o1", { isReprint: true, stationFilter: "Bar" }],
    });
    h.feedback.printPostSubmitKitchen(null);
    expect(h.calls.at(-1)).toEqual({
      method: "printOrderKitchenTickets",
      args: [session(), "o1", { isReprint: true, stationFilter: null }],
    });
  });

  it("prints the paid receipt with isReprint matching its printed state and marks it printed", async () => {
    const receipt: CustomerBillPrintResult = { printed: true, count: 1 };
    const h = setup({
      port: {
        autoPrintAfterPayment: async () => ({
          printedReceipt: false,
          printedKitchen: false,
          printedLabels: false,
        }),
        printSessionReceipt: async () => receipt,
      },
    });
    h.feedback.onSettled(outcome({ serviceMode: "DINE_IN", submittedOrderId: null, submitSucceeded: false }));
    h.feedback.printPaidReceipt();
    expect(h.calls.at(-1)).toEqual({
      method: "printSessionReceipt",
      args: [session(), { checkId: "c1", isReprint: false }],
    });
    await flush();
    expect(h.feedback.getState().paidReceipt?.printed).toBe(true);
    h.feedback.printPaidReceipt();
    expect(h.calls.at(-1)).toEqual({
      method: "printSessionReceipt",
      args: [session(), { checkId: "c1", isReprint: true }],
    });
  });

  it("prints the cancellation ticket from the post-cancel banner", () => {
    const h = setup();
    h.feedback.showPostCancel("Trà đào", cancelInput);
    h.feedback.printPostCancelTicket();
    expect(h.calls.at(-1)).toEqual({
      method: "printCancellationTicket",
      args: [cancelInput],
    });
  });

  it("reports no modal and banner visibility", () => {
    const h = setup();
    expect(h.feedback.getState().isModalOpen).toBe(false);
    expect(h.feedback.getState().hasBanner).toBe(false);
    h.feedback.onOrderSubmitted(session(), "o1");
    expect(h.feedback.getState().isModalOpen).toBe(false);
    expect(h.feedback.getState().hasBanner).toBe(true);
  });
});

describe("isBannerForSession", () => {
  it("matches only when the banner belongs to the active session", () => {
    const banner = { session: session("session-1") };
    expect(isBannerForSession(banner, "session-1")).toBe(true);
    expect(isBannerForSession(banner, "session-2")).toBe(false);
    expect(isBannerForSession(banner, null)).toBe(false);
    expect(isBannerForSession(null, "session-1")).toBe(false);
  });
});
