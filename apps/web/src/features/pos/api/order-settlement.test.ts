import { describe, expect, it } from "bun:test";
import type {
  SalesCheckResponse,
  SalesOrderDraftResponse,
  SalesServiceSessionResponse,
} from "@/api/generated/models";
import { ApiError } from "@/lib/unwrap";
import { messageForError } from "@/lib/error-messages";
import { createPosPrintController } from "@/features/printing/pos-print";
import { createPrintService } from "@/lib/printing/service";
import type { PrintDocument, PrintTransport } from "@/lib/printing/types";
import { deriveDineInStatus } from "../lib/dine-in";
import { derivePosPhase } from "../lib/phase";
import {
  COMMIT_FAILURE_CODES,
  COMMITTED_TOTAL_CHANGED_MESSAGE,
  STALE_PAYMENT_TOTAL_MESSAGE,
  SUBMIT_ALREADY_DONE_CODES,
  classifySendFailure,
  createOrderSettlement,
  isPaymentSnapshotStale,
  isZeroDiscountUnconfirmedError,
  type OrderSettlementCommands,
  type OrderSettlementContext,
  type OrderSettlementEffects,
  type OrderSettlementState,
  type SettlementMode,
  type SettlementOutcome,
} from "./order-settlement";

// ---------------------------------------------------------------------------
// In-memory Sales adapter: the command port over a mutable Session projection.
// ---------------------------------------------------------------------------

type CommandKind = "commit" | "cash" | "qr" | "submit" | "invalidate";

interface RecordedCall {
  kind: CommandKind;
  sessionId?: string;
  checkId?: string;
  requestId?: string;
  body?: Record<string, unknown>;
}

interface InMemorySalesAdapter {
  commands: OrderSettlementCommands;
  calls: RecordedCall[];
  session(): SalesServiceSessionResponse;
  mutate(fn: (draft: SalesServiceSessionResponse) => void): void;
  failNext(kind: CommandKind, error: unknown): void;
  overrideNextCommitCharge(amountVnd: number): void;
}

function createInMemorySales(
  initial: SalesServiceSessionResponse,
  options: { requireZeroConfirm?: boolean } = {},
): InMemorySalesAdapter {
  let session = structuredClone(initial);
  const calls: RecordedCall[] = [];
  const failures = new Map<CommandKind, unknown>();
  let overrideCommitChargeVnd: number | null = null;
  let checkSeq = initial.checks?.length ?? 0;
  let orderSeq = initial.orders?.length ?? 0;
  let paymentSeq = 0;
  let unitSeq = 0;
  let orderItemSeq = 0;

  const clone = <T,>(value: T): T => structuredClone(value);
  const failIfConfigured = (kind: CommandKind) => {
    const error = failures.get(kind);
    if (error === undefined) return;
    failures.delete(kind);
    throw error;
  };
  const requireSession = (sessionId: string) => {
    if (!session.id || session.id !== sessionId) {
      throw new ApiError(404, "SERVICE_SESSION_NOT_FOUND", "Session not found");
    }
    return session;
  };
  const requireOpenCheck = (checkId: string) => {
    const check = (session.checks ?? []).find((candidate) => candidate.id === checkId);
    if (!check || check.state !== "OPEN") {
      throw new ApiError(409, "CHECK_NOT_OPEN", "Check is not open");
    }
    return check;
  };
  const draftCharge = (draft: SalesOrderDraftResponse): number => {
    if (draft.estimate?.added_charge_vnd !== undefined) return draft.estimate.added_charge_vnd;
    return (draft.items ?? []).reduce(
      (sum, item) => sum + (item.price_vnd ?? 0) * (item.quantity ?? 1),
      0,
    );
  };

  const commands: OrderSettlementCommands = {
    async commitDraft(sessionId, command) {
      calls.push({
        kind: "commit",
        sessionId,
        requestId: command.request_id,
        body: { ...command },
      });
      failIfConfigured("commit");
      const current = requireSession(sessionId);
      const draft = current.draft;
      if (!draft || draft.state !== "EDITABLE" || (draft.items ?? []).length === 0) {
        throw new ApiError(422, "EMPTY_DRAFT", "Draft is empty");
      }
      const computed = overrideCommitChargeVnd ?? draftCharge(draft);
      overrideCommitChargeVnd = null;
      if (computed === 0 && options.requireZeroConfirm && !command.confirm_zero) {
        throw new ApiError(409, "DISCOUNT_ZERO_UNCONFIRMED", "confirm zero");
      }
      const subtotal =
        draft.estimate?.draft_subtotal_vnd ??
        (draft.items ?? []).reduce(
          (sum, item) => sum + (item.price_vnd ?? 0) * (item.quantity ?? 1),
          0,
        );
      const settled = computed === 0;
      const checkId = `c${++checkSeq}`;
      const check: SalesCheckResponse = {
        id: checkId,
        state: settled ? "SETTLED" : "OPEN",
        base_charge_vnd: subtotal,
        discount_vnd: Math.max(0, subtotal - computed),
        charge_vnd: computed,
        balance_vnd: settled ? 0 : computed,
        allocations: (draft.items ?? []).map((item, index) => ({
          id: `a${index + 1}`,
          committed_item_id: `ci${index + 1}`,
          name: item.name ?? "Món",
          menu_item_id: item.menu_item_id,
          allocated_quantity: item.quantity ?? 1,
          committed_quantity: item.quantity ?? 1,
          committed_total_vnd: (item.price_vnd ?? 0) * (item.quantity ?? 1),
          amount_vnd: (item.price_vnd ?? 0) * (item.quantity ?? 1),
          submitted: false,
          withdrawn: false,
        })),
        payments: [],
      };
      current.draft = undefined;
      current.checks = [...(current.checks ?? []), check];
      return clone(current);
    },

    async payCash(checkId, command) {
      calls.push({
        kind: "cash",
        checkId,
        requestId: command.request_id,
        body: { ...command },
      });
      failIfConfigured("cash");
      const check = requireOpenCheck(checkId);
      const balance = check.balance_vnd ?? 0;
      const applied = command.applied_amount_vnd ?? balance;
      if (applied !== balance) {
        throw new ApiError(422, "PAYMENT_AMOUNT_MISMATCH", "Applied amount must equal balance");
      }
      const tendered = command.cash_tendered_vnd ?? applied;
      if (tendered < applied) {
        throw new ApiError(422, "INSUFFICIENT_CASH", "Tendered is insufficient");
      }
      const payment = {
        id: `p${++paymentSeq}`,
        method: "CASH",
        applied_amount_vnd: applied,
        cash_tendered_vnd: tendered,
        change_due_vnd: tendered - applied,
        received_at: new Date(1_700_000_000_000 + paymentSeq * 1000).toISOString(),
      };
      check.payments = [...(check.payments ?? []), payment];
      check.balance_vnd = 0;
      check.state = "SETTLED";
      return clone(session);
    },

    async payManualQr(checkId, command) {
      calls.push({
        kind: "qr",
        checkId,
        requestId: command.request_id,
        body: { ...command },
      });
      failIfConfigured("qr");
      const check = requireOpenCheck(checkId);
      const balance = check.balance_vnd ?? 0;
      const applied = command.applied_amount_vnd ?? balance;
      if (applied !== balance) {
        throw new ApiError(422, "PAYMENT_AMOUNT_MISMATCH", "Applied amount must equal balance");
      }
      if (command.receipt_observed_in_bank_app !== true) {
        throw new ApiError(422, "BAD_REQUEST", "receipt_observed_in_bank_app must be true");
      }
      const payment = {
        id: `p${++paymentSeq}`,
        method: "MANUAL_QR",
        applied_amount_vnd: applied,
        change_due_vnd: 0,
        received_at: new Date(1_700_000_000_000 + paymentSeq * 1000).toISOString(),
      };
      check.payments = [...(check.payments ?? []), payment];
      check.balance_vnd = 0;
      check.state = "SETTLED";
      return clone(session);
    },

    async submitOrder(sessionId, command) {
      calls.push({
        kind: "submit",
        sessionId,
        requestId: command.request_id,
        body: { ...command },
      });
      failIfConfigured("submit");
      const current = requireSession(sessionId);
      const pairs: Array<{ check: SalesCheckResponse; allocation: NonNullable<SalesCheckResponse["allocations"]>[number] }> = [];
      for (const check of current.checks ?? []) {
        for (const allocation of check.allocations ?? []) {
          if (allocation.submitted !== true && allocation.withdrawn !== true) {
            pairs.push({ check, allocation });
          }
        }
      }
      if (pairs.length === 0) {
        throw new ApiError(409, "NOTHING_TO_SUBMIT", "Nothing to submit");
      }
      const orderId = `o${++orderSeq}`;
      const items = pairs.map(() => ({ id: `oi${++orderItemSeq}` }));
      pairs.forEach(({ allocation }, index) => {
        allocation.submitted = true;
        current.preparation_units = [
          ...(current.preparation_units ?? []),
          {
            id: `u${++unitSeq}`,
            order_item_id: items[index]!.id,
            item_name: allocation.name ?? "Món",
            state: "QUEUED",
          },
        ];
      });
      current.orders = [...(current.orders ?? []), { id: orderId, items }];
      return clone(current);
    },

    invalidateSession(sessionId) {
      calls.push({ kind: "invalidate", sessionId });
    },
  };

  return {
    commands,
    calls,
    session: () => clone(session),
    mutate: (fn: (draft: SalesServiceSessionResponse) => void) => {
      fn(session);
    },
    failNext: (kind: CommandKind, error: unknown) => {
      failures.set(kind, error);
    },
    overrideNextCommitCharge: (amountVnd: number) => {
      overrideCommitChargeVnd = amountVnd;
    },
  };
}

// ---------------------------------------------------------------------------
// Fixtures and harness.
// ---------------------------------------------------------------------------

function draftSession(
  opts: {
    id?: string;
    mode?: SettlementMode;
    subtotal?: number;
    charge?: number;
  } = {},
): SalesServiceSessionResponse {
  const subtotal = opts.subtotal ?? 100_000;
  const charge = opts.charge ?? subtotal;
  return {
    id: opts.id ?? "s1",
    service_number: "001",
    service_mode: opts.mode ?? "TAKEAWAY",
    state: "ACTIVE",
    tables: opts.mode === "DINE_IN" ? [{ id: "t1", name: "Bàn 1" }] : [],
    draft: {
      state: "EDITABLE",
      items: [{ id: "i1", name: "Cà phê", price_vnd: subtotal, quantity: 1 }],
      estimate: {
        draft_subtotal_vnd: subtotal,
        added_charge_vnd: charge,
        check_charge_vnd: charge,
      },
    },
    checks: [],
    orders: [],
    preparation_units: [],
  };
}

function committedSession(
  opts: {
    id?: string;
    mode?: SettlementMode;
    balance?: number;
    submitted?: boolean;
    checkId?: string;
  } = {},
): SalesServiceSessionResponse {
  const balance = opts.balance ?? 50_000;
  return {
    id: opts.id ?? "s1",
    service_number: "001",
    service_mode: opts.mode ?? "TAKEAWAY",
    state: "ACTIVE",
    checks: [
      {
        id: opts.checkId ?? "c1",
        state: "OPEN",
        base_charge_vnd: balance,
        charge_vnd: balance,
        balance_vnd: balance,
        allocations: [
          {
            id: "a1",
            committed_item_id: "ci1",
            name: "Cà phê",
            allocated_quantity: 1,
            committed_quantity: 1,
            committed_total_vnd: balance,
            amount_vnd: balance,
            submitted: opts.submitted ?? false,
            withdrawn: false,
          },
        ],
        payments: [],
      },
    ],
    orders: [],
    preparation_units: [],
  };
}

function awaitingSubmitSession(): SalesServiceSessionResponse {
  const base = committedSession({ balance: 50_000, submitted: false });
  const check = base.checks![0]!;
  check.state = "SETTLED";
  check.balance_vnd = 0;
  check.payments = [
    {
      id: "p0",
      method: "CASH",
      applied_amount_vnd: 50_000,
      change_due_vnd: 0,
      received_at: "2026-12-30T00:00:00.000Z",
    },
  ];
  return base;
}

function blankSession(id: string, mode: SettlementMode = "TAKEAWAY"): SalesServiceSessionResponse {
  return {
    id,
    service_number: "009",
    service_mode: mode,
    state: "ACTIVE",
    checks: [],
    orders: [],
    preparation_units: [],
  };
}

const RESET_STATE: OrderSettlementState = {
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

interface HarnessOptions {
  mode?: SettlementMode;
  activeSessionId?: string | null;
  isShiftOpen?: boolean;
  adapterOptions?: { requireZeroConfirm?: boolean };
  effects?: Partial<OrderSettlementEffects>;
  mint?: () => string;
  wrapCommands?: (
    commands: OrderSettlementCommands,
    adapter: InMemorySalesAdapter,
  ) => OrderSettlementCommands;
}

function createHarness(initial: SalesServiceSessionResponse, opts: HarnessOptions = {}) {
  const adapter = createInMemorySales(initial, opts.adapterOptions);
  const log = {
    success: 0,
    error: 0,
    draftErrors: [] as string[],
    submitted: [] as Array<{ sessionId?: string; orderId: string }>,
    settled: [] as SettlementOutcome[],
    cleared: 0,
  };
  const effects: OrderSettlementEffects = {
    success: () => {
      log.success += 1;
    },
    error: () => {
      log.error += 1;
    },
    onDraftError: (message) => {
      log.draftErrors.push(message);
    },
    onSubmitted: (session, orderId) => {
      log.submitted.push({ sessionId: session.id, orderId });
    },
    onSettled: (outcome) => {
      log.settled.push(outcome);
    },
    clearSession: () => {
      log.cleared += 1;
    },
    ...opts.effects,
  };
  let context: OrderSettlementContext = {
    activeSessionId:
      opts.activeSessionId !== undefined ? opts.activeSessionId : (initial.id ?? null),
    session: adapter.session(),
    isShiftOpen: opts.isShiftOpen ?? true,
    mode: opts.mode ?? (initial.service_mode === "DINE_IN" ? "DINE_IN" : "TAKEAWAY"),
  };
  const commands = opts.wrapCommands ? opts.wrapCommands(adapter.commands, adapter) : adapter.commands;
  const settlement = createOrderSettlement({
    context,
    commands,
    effects,
    ...(opts.mint ? { mint: opts.mint } : {}),
  });
  const sync = (patch: Partial<OrderSettlementContext> = {}) => {
    context = {
      ...context,
      ...patch,
      session: patch.session !== undefined ? patch.session : adapter.session(),
    };
    settlement.sync(context);
  };
  return { adapter, settlement, effects, log, sync };
}

const kinds = (calls: RecordedCall[]) => calls.map((call) => call.kind);

async function flush(until: () => boolean): Promise<void> {
  for (let i = 0; i < 100 && !until(); i += 1) {
    await Promise.resolve();
  }
  expect(until()).toBe(true);
}

// ---------------------------------------------------------------------------
// Pure guards and constants.
// ---------------------------------------------------------------------------

describe("pure guards and constants", () => {
  it("pins exactly the twelve Commit revalidation codes", () => {
    const expected = [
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
    ];
    expect(Object.keys(COMMIT_FAILURE_CODES).sort()).toEqual([...expected].sort());
  });

  it("treats exactly NOTHING_TO_SUBMIT as submit already done", () => {
    expect(Object.keys(SUBMIT_ALREADY_DONE_CODES)).toEqual(["NOTHING_TO_SUBMIT"]);
  });

  it("recognizes DISCOUNT_ZERO_UNCONFIRMED only as an ApiError code", () => {
    expect(isZeroDiscountUnconfirmedError(new ApiError(409, "DISCOUNT_ZERO_UNCONFIRMED", "x"))).toBe(true);
    expect(isZeroDiscountUnconfirmedError(new ApiError(409, "CHECK_DISCOUNTS_LOCKED", "x"))).toBe(false);
    expect(isZeroDiscountUnconfirmedError(new Error("DISCOUNT_ZERO_UNCONFIRMED"))).toBe(false);
  });

  it("classifies send failures as draft, done, or retry", () => {
    expect(classifySendFailure(new ApiError(409, "COMMIT_SIZE_REQUIRED", "x"))).toBe("draft");
    expect(classifySendFailure(new ApiError(422, "EMPTY_DRAFT", "x"))).toBe("draft");
    expect(classifySendFailure(new ApiError(409, "NOTHING_TO_SUBMIT", "x"))).toBe("done");
    expect(classifySendFailure(new ApiError(500, "INTERNAL_ERROR", "x"))).toBe("retry");
    expect(classifySendFailure(new Error("network"))).toBe("retry");
  });

  it("STALE_PAYMENT_TOTAL_MESSAGE is a user-facing Vietnamese message", () => {
    expect(STALE_PAYMENT_TOTAL_MESSAGE.length).toBeGreaterThan(0);
    expect(STALE_PAYMENT_TOTAL_MESSAGE).not.toMatch(/^[A-Z_]+$/);
  });

  describe("isPaymentSnapshotStale", () => {
    const captured = { checkId: "c1", balanceVnd: 30_000 };
    it("is false without a capture or with the same Check and balance", () => {
      expect(isPaymentSnapshotStale(null, { id: "c1", balance_vnd: 30_000 })).toBe(false);
      expect(isPaymentSnapshotStale(captured, { id: "c1", balance_vnd: 30_000 })).toBe(false);
    });
    it("is true when the balance, Check id, or Check presence moved", () => {
      expect(isPaymentSnapshotStale(captured, { id: "c1", balance_vnd: 45_000 })).toBe(true);
      expect(isPaymentSnapshotStale(captured, { id: "c2", balance_vnd: 30_000 })).toBe(true);
      expect(isPaymentSnapshotStale(captured, null)).toBe(true);
      expect(isPaymentSnapshotStale(captured, { id: null, balance_vnd: 0 })).toBe(true);
    });
  });
});

// ---------------------------------------------------------------------------
// Request-id rules.
// ---------------------------------------------------------------------------

describe("request-id rules", () => {
  it("reuses the commit id after a network failure and clears it after a Commit revalidation failure", async () => {
    const h = createHarness(draftSession({ subtotal: 50_000 }));
    h.adapter.failNext("commit", new ApiError(500, "INTERNAL_ERROR", "network"));
    h.settlement.openPaymentDialog();
    await h.settlement.confirmPayment(50_000);

    expect(h.settlement.getState().isPaymentOpen).toBe(true);
    expect(h.settlement.getState().paymentError).toBe(
      messageForError(new ApiError(500, "INTERNAL_ERROR", "network")),
    );
    expect(h.log.error).toBe(1);

    await h.settlement.confirmPayment(50_000);
    const commits = h.adapter.calls.filter((call) => call.kind === "commit");
    expect(commits).toHaveLength(2);
    expect(commits[1]?.requestId).toBe(commits[0]?.requestId);
    expect(h.settlement.getState().paidMethod).toBe("CASH");

    // A fresh draft Session whose Commit fails revalidation must mint a new id.
    const draftFailure = createHarness(draftSession({ subtotal: 50_000 }));
    draftFailure.adapter.failNext(
      "commit",
      new ApiError(409, "COMMIT_SIZE_REQUIRED", "missing size"),
    );
    draftFailure.settlement.openPaymentDialog();
    await draftFailure.settlement.confirmPayment(50_000);
    expect(draftFailure.log.draftErrors).toHaveLength(1);
    expect(draftFailure.settlement.getState().isPaymentOpen).toBe(false);
    draftFailure.adapter.failNext("commit", new ApiError(500, "INTERNAL_ERROR", "network"));
    draftFailure.settlement.openPaymentDialog();
    await draftFailure.settlement.confirmPayment(50_000);
    await draftFailure.settlement.confirmPayment(50_000);
    const failureCommits = draftFailure.adapter.calls.filter((call) => call.kind === "commit");
    expect(failureCommits[1]?.requestId).not.toBe(failureCommits[0]?.requestId);
  });

  it("reuses the pay id only for the same Check, balance, and method", async () => {
    const h = createHarness(committedSession({ balance: 50_000 }));
    const network = new ApiError(500, "INTERNAL_ERROR", "network");
    h.adapter.failNext("cash", network);
    h.settlement.openPaymentDialog();
    await h.settlement.confirmPayment(50_000);
    h.adapter.failNext("cash", network);
    await h.settlement.confirmPayment(50_000);

    const cashCalls = h.adapter.calls.filter((call) => call.kind === "cash");
    expect(cashCalls).toHaveLength(2);
    expect(cashCalls[1]?.requestId).toBe(cashCalls[0]?.requestId);

    await h.settlement.confirmQrPayment();
    const qrCalls = h.adapter.calls.filter((call) => call.kind === "qr");
    expect(qrCalls).toHaveLength(1);
    expect(qrCalls[0]?.requestId).not.toBe(cashCalls[0]?.requestId);
    expect(h.settlement.getState().paidMethod).toBe("MANUAL_QR");
  });

  it("keeps the submit id across retries and clears it after success", async () => {
    const h = createHarness(draftSession({ subtotal: 50_000 }));
    const network = new ApiError(500, "INTERNAL_ERROR", "network");
    h.adapter.failNext("submit", network);
    h.settlement.openPaymentDialog();
    await h.settlement.confirmPayment(50_000);

    expect(h.settlement.getState().submitStatus).toBe("failed");
    expect(h.settlement.getState().submitError).toBe(messageForError(network));
    expect(h.log.success).toBe(1);
    expect(h.log.error).toBe(1);
    expect(h.log.settled[0]).toMatchObject({
      serviceMode: "TAKEAWAY",
      checkId: "c1",
      submittedOrderId: null,
      submitSucceeded: false,
    });
    expect(h.log.settled[0]?.session.checks?.[0]?.state).toBe("SETTLED");
    expect(h.log.settled[0]?.session.orders ?? []).toEqual([]);

    h.sync();
    expect(derivePosPhase(h.adapter.session())).toBe("AWAITING_SUBMIT");
    h.settlement.finishPayment();
    expect(h.settlement.getState().isPaymentOpen).toBe(false);
    await h.settlement.submitOrder();

    const submits = h.adapter.calls.filter((call) => call.kind === "submit");
    expect(submits).toHaveLength(2);
    expect(submits[1]?.requestId).toBe(submits[0]?.requestId);
    expect(h.settlement.getState().submitStatus).toBe("submitted");
    expect(h.log.submitted).toHaveLength(1);
    expect(h.log.submitted[0]?.orderId).toBe("o1");
    expect(h.log.success).toBe(2);
  });

  it("treats NOTHING_TO_SUBMIT as submitted, invalidates the Session, and mints a new submit id next time", async () => {
    const h = createHarness(awaitingSubmitSession());
    h.adapter.failNext("submit", new ApiError(409, "NOTHING_TO_SUBMIT", "nothing"));
    await h.settlement.submitOrder();

    expect(h.settlement.getState().submitStatus).toBe("submitted");
    expect(h.settlement.getState().submitError).toBeNull();
    expect(h.log.error).toBe(0);
    expect(h.log.submitted).toHaveLength(0);
    expect(h.adapter.calls.filter((call) => call.kind === "invalidate")).toEqual([
      { kind: "invalidate", sessionId: "s1" },
    ]);

    h.sync();
    await h.settlement.submitOrder();
    const submits = h.adapter.calls.filter((call) => call.kind === "submit");
    expect(submits).toHaveLength(2);
    expect(submits[1]?.requestId).not.toBe(submits[0]?.requestId);
    expect(h.log.submitted).toHaveLength(1);
    expect(h.log.submitted[0]?.orderId).toBe("o1");
  });
});

// ---------------------------------------------------------------------------
// Takeaway settlement.
// ---------------------------------------------------------------------------

describe("takeaway settlement", () => {
  it("commits, takes cash, shows change, then auto-submits and settles once", async () => {
    const h = createHarness(draftSession({ subtotal: 162_000 }));
    h.settlement.openPaymentDialog();
    expect(h.settlement.getState().isPaymentOpen).toBe(true);
    expect(h.settlement.getState().paymentTotalVnd).toBe(162_000);

    await h.settlement.confirmPayment(200_000);

    expect(kinds(h.adapter.calls)).toEqual(["commit", "cash", "submit"]);
    const cash = h.adapter.calls.find((call) => call.kind === "cash");
    expect(cash?.body).toMatchObject({
      applied_amount_vnd: 162_000,
      cash_tendered_vnd: 200_000,
    });
    expect(h.settlement.getState()).toMatchObject({
      isPaymentOpen: true,
      isPaying: false,
      paymentError: null,
      paidMethod: "CASH",
      paidAmountVnd: 162_000,
      changeDueVnd: 38_000,
      paymentTotalVnd: 162_000,
      submitStatus: "submitted",
      submitError: null,
    });
    expect(h.log.success).toBe(1);
    expect(h.log.error).toBe(0);
    // onSettled present → the separate onSubmitted is suppressed.
    expect(h.log.submitted).toHaveLength(0);
    expect(h.log.settled).toHaveLength(1);
    expect(h.log.settled[0]).toMatchObject({
      serviceMode: "TAKEAWAY",
      checkId: "c1",
      submittedOrderId: "o1",
      submitSucceeded: true,
    });

    h.settlement.finishPayment();
    expect(h.settlement.getState()).toMatchObject({
      isPaymentOpen: false,
      changeDueVnd: null,
      paidMethod: null,
      paidAmountVnd: null,
      paymentError: null,
    });
  });

  it("calls onSubmitted when no onSettled callback is attached", async () => {
    const h = createHarness(draftSession({ subtotal: 50_000 }), {
      effects: { onSettled: undefined },
    });
    h.settlement.openPaymentDialog();
    await h.settlement.confirmPayment(50_000);
    expect(h.log.settled).toHaveLength(0);
    expect(h.log.submitted).toHaveLength(1);
    expect(h.log.submitted[0]?.orderId).toBe("o1");
  });

  it("refuses to open the dialog with no draft items, a closed shift, or ambiguous open Checks", () => {
    const empty = draftSession({ subtotal: 50_000 });
    empty.draft!.items = [];
    const hEmpty = createHarness(empty);
    hEmpty.settlement.openPaymentDialog();
    expect(hEmpty.settlement.getState().isPaymentOpen).toBe(false);

    const hClosed = createHarness(draftSession({ subtotal: 50_000 }), { isShiftOpen: false });
    hClosed.settlement.openPaymentDialog();
    expect(hClosed.settlement.getState().isPaymentOpen).toBe(false);

    const twoChecks = committedSession({ balance: 30_000 });
    const second = structuredClone(twoChecks.checks![0]!);
    second.id = "c2";
    twoChecks.checks = [...twoChecks.checks!, second];
    const hAmbiguous = createHarness(twoChecks);
    hAmbiguous.settlement.openPaymentDialog();
    expect(hAmbiguous.settlement.getState().isPaymentOpen).toBe(false);
  });

  it("does not submit or settle when another open Check remains after payment", async () => {
    const h = createHarness(committedSession({ balance: 50_000 }), {
      wrapCommands: (base) => ({
        ...base,
        payCash: async (checkId, command) => {
          const paid = await base.payCash(checkId, command);
          const original = paid.checks![0]!;
          return {
            ...paid,
            checks: [original, { ...original, id: "c2", state: "OPEN", balance_vnd: 10_000 }],
          };
        },
      }),
    });
    h.settlement.openPaymentDialog();
    await h.settlement.confirmPayment(50_000);
    expect(kinds(h.adapter.calls)).toEqual(["cash"]);
    expect(h.log.settled).toHaveLength(0);
    expect(h.settlement.getState()).toMatchObject({
      paidMethod: "CASH",
      paidAmountVnd: 50_000,
    });
  });

  it("reports a settled Check with no unsubmitted work without submitting", async () => {
    const h = createHarness(committedSession({ balance: 50_000, submitted: true }));
    h.settlement.openPaymentDialog();
    await h.settlement.confirmPayment(50_000);
    expect(kinds(h.adapter.calls)).toEqual(["cash"]);
    expect(h.log.settled).toHaveLength(1);
    expect(h.log.settled[0]).toMatchObject({
      serviceMode: "TAKEAWAY",
      checkId: "c1",
      submittedOrderId: null,
      submitSucceeded: false,
    });
  });

  it("pays cash against an already committed Check without committing again", async () => {
    const h = createHarness(committedSession({ balance: 50_000 }));
    h.settlement.openPaymentDialog();
    expect(h.settlement.getState().paymentTotalVnd).toBe(50_000);
    await h.settlement.confirmPayment(50_000);
    expect(kinds(h.adapter.calls)).toEqual(["cash", "submit"]);
    expect(h.settlement.getState()).toMatchObject({
      paidMethod: "CASH",
      paidAmountVnd: 50_000,
      changeDueVnd: 0,
      submitStatus: "submitted",
    });
    expect(h.log.settled[0]).toMatchObject({
      checkId: "c1",
      submittedOrderId: "o1",
      submitSucceeded: true,
    });
  });

  it("prepares the QR by committing, then records the Manual QR payment and submits", async () => {
    const h = createHarness(draftSession({ subtotal: 162_000 }));
    h.settlement.openPaymentDialog();
    await h.settlement.prepareQr();
    expect(kinds(h.adapter.calls)).toEqual(["commit"]);
    expect(h.settlement.getState()).toMatchObject({
      isPaymentOpen: true,
      isPaying: false,
      paymentError: null,
      paymentTotalVnd: 162_000,
      paidMethod: null,
    });

    h.sync();
    expect(derivePosPhase(h.adapter.session())).toBe("AWAITING_PAYMENT");
    await h.settlement.confirmQrPayment();
    expect(kinds(h.adapter.calls)).toEqual(["commit", "qr", "submit"]);
    const qr = h.adapter.calls.find((call) => call.kind === "qr");
    expect(qr?.body).toMatchObject({
      applied_amount_vnd: 162_000,
      receipt_observed_in_bank_app: true,
    });
    expect(h.settlement.getState()).toMatchObject({
      paidMethod: "MANUAL_QR",
      paidAmountVnd: 162_000,
      changeDueVnd: 0,
      submitStatus: "submitted",
    });
    expect(h.log.success).toBe(1);
    expect(h.log.settled[0]).toMatchObject({
      serviceMode: "TAKEAWAY",
      checkId: "c1",
      submittedOrderId: "o1",
      submitSucceeded: true,
    });
  });

  it("ignores confirmQrPayment while the takeaway draft is still editing", async () => {
    const h = createHarness(draftSession({ subtotal: 50_000 }));
    h.settlement.openPaymentDialog();
    await h.settlement.confirmQrPayment();
    expect(h.adapter.calls).toHaveLength(0);
    expect(h.settlement.getState().paidMethod).toBeNull();
  });

  it("sets the paid state before the submit and keeps it while submit is pending or failed", async () => {
    const gate = Promise.withResolvers<void>();
    const h = createHarness(draftSession({ subtotal: 162_000 }), {
      wrapCommands: (base) => ({
        ...base,
        submitOrder: async (sessionId, command) => {
          await gate.promise;
          return base.submitOrder(sessionId, command);
        },
      }),
    });
    h.settlement.openPaymentDialog();
    const pending = h.settlement.confirmPayment(200_000);
    await flush(() => h.settlement.getState().submitStatus === "submitting");

    expect(h.settlement.getState()).toMatchObject({
      isPaying: true,
      paidMethod: "CASH",
      paidAmountVnd: 162_000,
      changeDueVnd: 38_000,
      submitStatus: "submitting",
    });

    gate.resolve();
    await pending;
    expect(h.settlement.getState().submitStatus).toBe("submitted");
  });

  it("shows the committed balance and posts no payment when Commit lands a different total", async () => {
    const h = createHarness(draftSession({ subtotal: 100_000, charge: 80_000 }));
    h.adapter.overrideNextCommitCharge(100_000);
    h.settlement.openPaymentDialog();
    await h.settlement.confirmPayment(80_000);

    expect(h.settlement.getState()).toMatchObject({
      paymentError: COMMITTED_TOTAL_CHANGED_MESSAGE,
      paymentTotalVnd: 100_000,
      paidMethod: null,
      changeDueVnd: null,
      isPaying: false,
    });
    expect(kinds(h.adapter.calls)).toEqual(["commit"]);
    expect(h.log.error).toBe(0);

    h.sync();
    await h.settlement.confirmPayment(100_000);
    expect(kinds(h.adapter.calls)).toEqual(["commit", "cash", "submit"]);
    expect(h.settlement.getState()).toMatchObject({
      paymentError: null,
      paidMethod: "CASH",
      paidAmountVnd: 100_000,
      changeDueVnd: 0,
    });
  });

  it("routes a Commit revalidation failure back to the draft dialog and toast", async () => {
    const h = createHarness(draftSession({ subtotal: 50_000 }));
    const error = new ApiError(409, "COMMIT_SIZE_REQUIRED", "missing size");
    h.adapter.failNext("commit", error);
    h.settlement.openPaymentDialog();
    await h.settlement.confirmPayment(50_000);

    expect(h.settlement.getState()).toMatchObject({
      isPaymentOpen: false,
      isPaying: false,
      paymentError: null,
    });
    expect(h.log.error).toBe(1);
    expect(h.log.draftErrors).toEqual([messageForError(error)]);
    expect(kinds(h.adapter.calls)).toEqual(["commit"]);
  });
});

// ---------------------------------------------------------------------------
// Zero-bill (takeaway).
// ---------------------------------------------------------------------------

describe("takeaway 0 ₫ bills", () => {
  for (const method of ["CASH", "QR"] as const) {
    for (const submitOk of [true, false]) {
      it(`${method === "CASH" ? "cash" : "QR"} tab, submit ${submitOk ? "succeeds" : "fails"}`, async () => {
        const h = createHarness(draftSession({ subtotal: 50_000, charge: 0 }));
        if (!submitOk) {
          h.adapter.failNext("submit", new ApiError(500, "INTERNAL_ERROR", "boom"));
        }
        h.settlement.openPaymentDialog();
        if (method === "CASH") {
          await h.settlement.confirmPayment(0);
        } else {
          await h.settlement.prepareQr();
        }

        expect(kinds(h.adapter.calls)).toEqual(["commit", "submit"]);
        expect(h.adapter.calls.some((call) => call.kind === "cash" || call.kind === "qr")).toBe(false);
        expect(h.settlement.getState()).toMatchObject({
          paidMethod: method === "CASH" ? "CASH" : "MANUAL_QR",
          paidAmountVnd: 0,
          changeDueVnd: 0,
        });
        expect(h.log.success).toBe(submitOk ? 1 : 0);
        expect(h.log.error).toBe(submitOk ? 0 : 1);
        expect(h.log.settled).toHaveLength(1);
        expect(h.log.settled[0]).toMatchObject({
          serviceMode: "TAKEAWAY",
          checkId: "c1",
          submittedOrderId: submitOk ? "o1" : null,
          submitSucceeded: submitOk,
        });
        if (!submitOk) {
          expect(h.settlement.getState().submitStatus).toBe("failed");
          expect(h.settlement.getState().submitError).not.toBeNull();
        }
      });
    }
  }
});

// ---------------------------------------------------------------------------
// Dine-in.
// ---------------------------------------------------------------------------

describe("dine-in send to bar", () => {
  it("commits the round, submits it, chirps, and reports the submitted order", async () => {
    const h = createHarness(draftSession({ mode: "DINE_IN", subtotal: 50_000 }));
    await h.settlement.sendToBar();

    expect(kinds(h.adapter.calls)).toEqual(["commit", "submit"]);
    expect(h.settlement.getState()).toMatchObject({
      isSending: false,
      sendError: null,
      submitStatus: "idle",
    });
    expect(h.log.success).toBe(1);
    expect(h.log.error).toBe(0);
    expect(h.log.submitted).toHaveLength(1);
    expect(h.log.submitted[0]).toMatchObject({ sessionId: "s1", orderId: "o1" });
    h.sync();
    expect(deriveDineInStatus(h.adapter.session()).openCheck?.id).toBe("c1");
  });

  it("retries a failed submit with the same submit id and clears sendError", async () => {
    const h = createHarness(draftSession({ mode: "DINE_IN", subtotal: 50_000 }));
    const network = new ApiError(500, "INTERNAL_ERROR", "network");
    h.adapter.failNext("submit", network);
    await h.settlement.sendToBar();

    expect(h.settlement.getState().sendError).toBe(messageForError(network));
    expect(h.settlement.getState().isSending).toBe(false);
    expect(h.log.error).toBe(1);
    expect(h.log.draftErrors).toHaveLength(0);

    h.sync();
    expect(deriveDineInStatus(h.adapter.session())).toMatchObject({
      hasEditableDraft: false,
      hasUnsubmittedWork: true,
    });
    await h.settlement.sendToBar();
    const submits = h.adapter.calls.filter((call) => call.kind === "submit");
    expect(submits).toHaveLength(2);
    expect(submits[1]?.requestId).toBe(submits[0]?.requestId);
    expect(h.settlement.getState().sendError).toBeNull();
    expect(h.log.success).toBe(1);
    expect(h.log.submitted).toHaveLength(1);
    expect(h.log.submitted[0]?.orderId).toBe("o1");
  });

  it("routes a Commit revalidation failure to the draft toast and mints a fresh commit id on retry", async () => {
    const h = createHarness(draftSession({ mode: "DINE_IN", subtotal: 50_000 }));
    const error = new ApiError(422, "EMPTY_DRAFT", "empty");
    h.adapter.failNext("commit", error);
    await h.settlement.sendToBar();

    expect(h.log.error).toBe(1);
    expect(h.log.draftErrors).toEqual([messageForError(error)]);
    expect(h.settlement.getState().sendError).toBeNull();
    expect(h.log.success).toBe(0);

    await h.settlement.sendToBar();
    const commits = h.adapter.calls.filter((call) => call.kind === "commit");
    expect(commits).toHaveLength(2);
    expect(commits[1]?.requestId).not.toBe(commits[0]?.requestId);
    expect(h.log.success).toBe(1);
    expect(h.log.submitted).toHaveLength(1);
  });

  it("refuses to open the payment dialog while a round is still editable or Checks are ambiguous", async () => {
    const editable = draftSession({ mode: "DINE_IN", subtotal: 50_000 });
    editable.checks = committedSession({ mode: "DINE_IN", balance: 30_000 }).checks;
    const h1 = createHarness(editable);
    h1.settlement.openPaymentDialog();
    expect(h1.settlement.getState().isPaymentOpen).toBe(false);

    const ambiguous = committedSession({ mode: "DINE_IN", balance: 30_000, submitted: true });
    const second = structuredClone(ambiguous.checks![0]!);
    second.id = "c2";
    ambiguous.checks = [...ambiguous.checks!, second];
    const h2 = createHarness(ambiguous);
    h2.settlement.openPaymentDialog();
    expect(h2.settlement.getState().isPaymentOpen).toBe(false);
  });
});

describe("dine-in payment collection", () => {
  it("collects cash against the open Check without committing or submitting", async () => {
    const h = createHarness(
      committedSession({ mode: "DINE_IN", balance: 30_000, submitted: true }),
    );
    h.settlement.openPaymentDialog();
    expect(h.settlement.getState()).toMatchObject({
      isPaymentOpen: true,
      paymentTotalVnd: 30_000,
    });
    await h.settlement.confirmPayment(50_000);

    expect(kinds(h.adapter.calls)).toEqual(["cash"]);
    expect(h.adapter.calls[0]?.body).toMatchObject({
      applied_amount_vnd: 30_000,
      cash_tendered_vnd: 50_000,
    });
    expect(h.settlement.getState()).toMatchObject({
      paidMethod: "CASH",
      paidAmountVnd: 30_000,
      changeDueVnd: 20_000,
      isPaying: false,
    });
    expect(h.log.success).toBe(1);
    expect(h.log.error).toBe(0);
    expect(h.log.settled).toHaveLength(1);
    expect(h.log.settled[0]).toMatchObject({
      serviceMode: "DINE_IN",
      checkId: "c1",
      submittedOrderId: null,
      submitSucceeded: false,
    });
  });

  it("collects Manual QR against the open Check and reports the settled Check", async () => {
    const h = createHarness(
      committedSession({ mode: "DINE_IN", balance: 30_000, submitted: true }),
    );
    h.settlement.openPaymentDialog();
    await h.settlement.confirmQrPayment();

    expect(kinds(h.adapter.calls)).toEqual(["qr"]);
    expect(h.adapter.calls[0]?.body).toMatchObject({
      applied_amount_vnd: 30_000,
      receipt_observed_in_bank_app: true,
    });
    expect(h.settlement.getState()).toMatchObject({
      paidMethod: "MANUAL_QR",
      paidAmountVnd: 30_000,
      changeDueVnd: 0,
    });
    expect(h.log.success).toBe(1);
    expect(h.log.settled[0]).toMatchObject({
      serviceMode: "DINE_IN",
      checkId: "c1",
      submittedOrderId: null,
      submitSucceeded: false,
    });
  });

  it("does not call onSettled when the paid Check is still OPEN with a positive balance", async () => {
    const h = createHarness(
      committedSession({ mode: "DINE_IN", balance: 30_000, submitted: true }),
      {
        wrapCommands: (base) => ({
          ...base,
          payManualQr: async (checkId, command) => {
            await base.payManualQr(checkId, command);
            return {
              id: "s1",
              service_mode: "DINE_IN",
              checks: [{ id: checkId, state: "OPEN", balance_vnd: 10_000 }],
            };
          },
        }),
      },
    );
    h.settlement.openPaymentDialog();
    await h.settlement.confirmQrPayment();
    expect(h.settlement.getState().paidMethod).toBe("MANUAL_QR");
    expect(h.log.success).toBe(1);
    expect(h.log.settled).toHaveLength(0);
  });
});

// ---------------------------------------------------------------------------
// Zero-discount confirmation retry.
// ---------------------------------------------------------------------------

describe("DISCOUNT_ZERO_UNCONFIRMED confirmation", () => {
  it("takeaway cash: pauses without a buzz, then confirms with a new commit id", async () => {
    const h = createHarness(draftSession({ subtotal: 50_000, charge: 0 }), {
      adapterOptions: { requireZeroConfirm: true },
    });
    h.settlement.openPaymentDialog();
    await h.settlement.confirmPayment(0);

    expect(h.settlement.getState()).toMatchObject({
      zeroConfirm: { discountAmountVnd: 50_000 },
      paymentError: null,
      isPaying: false,
    });
    expect(h.log.error).toBe(0);
    expect(kinds(h.adapter.calls)).toEqual(["commit"]);
    expect(h.adapter.calls[0]?.body?.confirm_zero).toBeUndefined();

    await h.settlement.confirmZero();
    const commits = h.adapter.calls.filter((call) => call.kind === "commit");
    expect(commits).toHaveLength(2);
    expect(commits[1]?.body?.confirm_zero).toBe(true);
    expect(commits[1]?.requestId).not.toBe(commits[0]?.requestId);
    expect(h.settlement.getState()).toMatchObject({
      zeroConfirm: null,
      paidMethod: "CASH",
      paidAmountVnd: 0,
      changeDueVnd: 0,
    });
    expect(kinds(h.adapter.calls)).toEqual(["commit", "commit", "submit"]);
    expect(h.log.success).toBe(1);
  });

  it("takeaway QR prepare: pauses without a buzz, then confirms with a new commit id", async () => {
    const h = createHarness(draftSession({ subtotal: 50_000, charge: 0 }), {
      adapterOptions: { requireZeroConfirm: true },
    });
    h.settlement.openPaymentDialog();
    await h.settlement.prepareQr();

    expect(h.settlement.getState().zeroConfirm).toEqual({ discountAmountVnd: 50_000 });
    expect(h.log.error).toBe(0);
    expect(kinds(h.adapter.calls)).toEqual(["commit"]);

    await h.settlement.confirmZero();
    const commits = h.adapter.calls.filter((call) => call.kind === "commit");
    expect(commits).toHaveLength(2);
    expect(commits[1]?.body?.confirm_zero).toBe(true);
    expect(commits[1]?.requestId).not.toBe(commits[0]?.requestId);
    expect(kinds(h.adapter.calls)).toEqual(["commit", "commit", "submit"]);
    expect(h.settlement.getState()).toMatchObject({
      zeroConfirm: null,
      paidMethod: "MANUAL_QR",
      paidAmountVnd: 0,
      changeDueVnd: 0,
    });
    expect(h.log.success).toBe(1);
  });

  it("dismissing clears the prompt but keeps the retained commit intent", async () => {
    const h = createHarness(draftSession({ subtotal: 50_000, charge: 0 }), {
      adapterOptions: { requireZeroConfirm: true },
    });
    h.settlement.openPaymentDialog();
    await h.settlement.confirmPayment(0);
    h.settlement.dismissZero();
    expect(h.settlement.getState().zeroConfirm).toBeNull();

    await h.settlement.confirmPayment(0);
    const commits = h.adapter.calls.filter((call) => call.kind === "commit");
    expect(commits).toHaveLength(2);
    expect(commits[1]?.requestId).toBe(commits[0]?.requestId);
    expect(h.settlement.getState().zeroConfirm).toEqual({ discountAmountVnd: 50_000 });
  });

  it("dine-in send: pauses without a buzz, then commits with confirm_zero and submits", async () => {
    const h = createHarness(draftSession({ mode: "DINE_IN", subtotal: 50_000, charge: 0 }), {
      adapterOptions: { requireZeroConfirm: true },
    });
    await h.settlement.sendToBar();

    expect(h.settlement.getState()).toMatchObject({
      zeroConfirm: { discountAmountVnd: 50_000 },
      isSending: false,
      sendError: null,
    });
    expect(h.log.error).toBe(0);
    expect(kinds(h.adapter.calls)).toEqual(["commit"]);

    await h.settlement.confirmZero();
    const commits = h.adapter.calls.filter((call) => call.kind === "commit");
    expect(commits).toHaveLength(2);
    expect(commits[1]?.body?.confirm_zero).toBe(true);
    expect(commits[1]?.requestId).not.toBe(commits[0]?.requestId);
    expect(kinds(h.adapter.calls)).toEqual(["commit", "commit", "submit"]);
    expect(h.settlement.getState().zeroConfirm).toBeNull();
    expect(h.log.success).toBe(1);
    expect(h.log.submitted).toHaveLength(1);
  });

  it("confirmZero is a no-op when nothing is pending", async () => {
    const h = createHarness(draftSession({ subtotal: 50_000 }));
    await h.settlement.confirmZero();
    expect(h.adapter.calls).toHaveLength(0);
  });
});

// ---------------------------------------------------------------------------
// Stale-Check recovery.
// ---------------------------------------------------------------------------

describe("stale-Check recovery", () => {
  it("takeaway: refuses a drifted committed Check, re-captures the total, and uses a fresh pay id", async () => {
    const h = createHarness(committedSession({ balance: 30_000 }));
    h.adapter.failNext("cash", new ApiError(500, "INTERNAL_ERROR", "network"));
    h.settlement.openPaymentDialog();
    await h.settlement.confirmPayment(30_000);
    const firstCash = h.adapter.calls.filter((call) => call.kind === "cash");
    expect(firstCash).toHaveLength(1);
    const failedId = firstCash[0]!.requestId;

    h.adapter.mutate((session) => {
      const check = session.checks![0]!;
      check.balance_vnd = 45_000;
      check.charge_vnd = 45_000;
      check.base_charge_vnd = 45_000;
    });
    h.sync();
    await h.settlement.confirmPayment(45_000);

    expect(h.settlement.getState()).toMatchObject({
      paymentError: STALE_PAYMENT_TOTAL_MESSAGE,
      paymentTotalVnd: 45_000,
      isPaying: false,
    });
    expect(h.adapter.calls.filter((call) => call.kind === "cash")).toHaveLength(1);

    await h.settlement.confirmPayment(45_000);
    const cashCalls = h.adapter.calls.filter((call) => call.kind === "cash");
    expect(cashCalls).toHaveLength(2);
    expect(cashCalls[1]?.requestId).not.toBe(failedId);
    expect(cashCalls[1]?.body?.applied_amount_vnd).toBe(45_000);
    expect(h.settlement.getState()).toMatchObject({
      paymentError: null,
      paidMethod: "CASH",
      paidAmountVnd: 45_000,
      changeDueVnd: 0,
    });
    expect(h.log.settled[0]).toMatchObject({ checkId: "c1", submitSucceeded: true });
  });

  it("dine-in: refuses a drifted Check, shows the new total, then pays it", async () => {
    const h = createHarness(
      committedSession({ mode: "DINE_IN", balance: 30_000, submitted: true }),
    );
    h.settlement.openPaymentDialog();
    h.adapter.mutate((session) => {
      session.checks![0]!.balance_vnd = 45_000;
    });
    h.sync();
    await h.settlement.confirmPayment(50_000);

    expect(h.settlement.getState()).toMatchObject({
      paymentError: STALE_PAYMENT_TOTAL_MESSAGE,
      paymentTotalVnd: 45_000,
    });
    expect(h.adapter.calls.filter((call) => call.kind === "cash")).toHaveLength(0);

    await h.settlement.confirmQrPayment();
    const qr = h.adapter.calls.filter((call) => call.kind === "qr");
    expect(qr).toHaveLength(1);
    expect(qr[0]?.body?.applied_amount_vnd).toBe(45_000);
    expect(h.settlement.getState()).toMatchObject({
      paymentError: null,
      paidMethod: "MANUAL_QR",
      paidAmountVnd: 45_000,
    });
    expect(h.log.settled[0]).toMatchObject({ serviceMode: "DINE_IN", checkId: "c1" });
  });

  it("dine-in: a different Check id is stale and the new Check is captured and paid", async () => {
    const h = createHarness(
      committedSession({ mode: "DINE_IN", balance: 30_000, submitted: true }),
    );
    h.settlement.openPaymentDialog();
    h.adapter.mutate((session) => {
      session.checks![0]!.id = "c9";
    });
    h.sync();
    await h.settlement.confirmQrPayment();

    expect(h.settlement.getState().paymentError).toBe(STALE_PAYMENT_TOTAL_MESSAGE);
    expect(h.adapter.calls.filter((call) => call.kind === "qr")).toHaveLength(0);

    await h.settlement.confirmQrPayment();
    const qr = h.adapter.calls.filter((call) => call.kind === "qr");
    expect(qr).toHaveLength(1);
    expect(qr[0]?.checkId).toBe("c9");
    expect(h.settlement.getState().paidMethod).toBe("MANUAL_QR");
  });

  it("refuses when a captured Check disappears before confirm", async () => {
    const h = createHarness(
      committedSession({ mode: "DINE_IN", balance: 30_000, submitted: false }),
    );
    h.settlement.openPaymentDialog();
    h.adapter.mutate((session) => {
      session.checks![0]!.state = "SETTLED";
      session.checks![0]!.balance_vnd = 0;
    });
    h.sync();
    await h.settlement.confirmQrPayment();

    expect(h.settlement.getState()).toMatchObject({
      paymentError: STALE_PAYMENT_TOTAL_MESSAGE,
      paymentTotalVnd: 0,
    });
    expect(h.adapter.calls.filter((call) => call.kind === "qr")).toHaveLength(0);
  });
});

// ---------------------------------------------------------------------------
// Session switch resets transient state.
// ---------------------------------------------------------------------------

describe("Session switch", () => {
  it("resets an open, in-flight payment dialog and drops the old generation's result", async () => {
    const gate = Promise.withResolvers<void>();
    let payStarted = false;
    const h = createHarness(committedSession({ balance: 50_000 }), {
      wrapCommands: (base) => ({
        ...base,
        payCash: async (checkId, command) => {
          payStarted = true;
          await gate.promise;
          return base.payCash(checkId, command);
        },
      }),
    });
    h.settlement.openPaymentDialog();
    const pending = h.settlement.confirmPayment(50_000);
    await flush(() => payStarted);
    expect(h.settlement.getState().isPaying).toBe(true);

    h.sync({ activeSessionId: "s2", session: blankSession("s2") });
    expect(h.settlement.getState()).toEqual(RESET_STATE);

    gate.resolve();
    await pending;
    expect(h.settlement.getState()).toEqual(RESET_STATE);
    expect(h.log.settled).toHaveLength(0);
    expect(h.log.success).toBe(0);
  });

  it("resets paid result and submit failure state from the previous Session", async () => {
    const h = createHarness(draftSession({ subtotal: 162_000 }));
    h.adapter.failNext("submit", new ApiError(500, "INTERNAL_ERROR", "boom"));
    h.settlement.openPaymentDialog();
    await h.settlement.confirmPayment(200_000);
    expect(h.settlement.getState()).toMatchObject({
      isPaymentOpen: true,
      paidMethod: "CASH",
      paidAmountVnd: 162_000,
      changeDueVnd: 38_000,
      submitStatus: "failed",
    });

    h.sync({ activeSessionId: "s2", session: blankSession("s2") });
    expect(h.settlement.getState()).toEqual(RESET_STATE);
  });

  it("resets paymentError and paymentTotalVnd from the previous Session", async () => {
    const h = createHarness(draftSession({ subtotal: 100_000, charge: 80_000 }));
    h.adapter.overrideNextCommitCharge(100_000);
    h.settlement.openPaymentDialog();
    await h.settlement.confirmPayment(80_000);
    expect(h.settlement.getState().paymentError).toBe(COMMITTED_TOTAL_CHANGED_MESSAGE);
    expect(h.settlement.getState().paymentTotalVnd).toBe(100_000);

    h.sync({ activeSessionId: "s2", session: blankSession("s2") });
    expect(h.settlement.getState()).toEqual(RESET_STATE);
  });

  it("resets a pending zero-confirm prompt on Session or mode change", async () => {
    const h = createHarness(draftSession({ subtotal: 50_000, charge: 0 }), {
      adapterOptions: { requireZeroConfirm: true },
    });
    h.settlement.openPaymentDialog();
    await h.settlement.confirmPayment(0);
    expect(h.settlement.getState().zeroConfirm).not.toBeNull();

    h.sync({ mode: "DINE_IN" });
    expect(h.settlement.getState()).toEqual(RESET_STATE);

    const h2 = createHarness(draftSession({ subtotal: 50_000, charge: 0 }), {
      adapterOptions: { requireZeroConfirm: true },
    });
    h2.settlement.openPaymentDialog();
    await h2.settlement.confirmPayment(0);
    h2.sync({ activeSessionId: "s2", session: blankSession("s2") });
    expect(h2.settlement.getState()).toEqual(RESET_STATE);
  });

  it("resets dine-in sendError and isSending from the previous Session", async () => {
    const h = createHarness(draftSession({ mode: "DINE_IN", subtotal: 50_000 }));
    h.adapter.failNext("submit", new ApiError(500, "INTERNAL_ERROR", "boom"));
    await h.settlement.sendToBar();
    expect(h.settlement.getState().sendError).not.toBeNull();

    h.sync({ activeSessionId: "s2", session: blankSession("s2", "DINE_IN") });
    expect(h.settlement.getState()).toEqual(RESET_STATE);
  });

  it("nextCustomer resets ids and paid/submit state and clears the Session", async () => {
    const h = createHarness(committedSession({ balance: 50_000 }));
    h.settlement.openPaymentDialog();
    await h.settlement.confirmPayment(50_000);
    expect(h.settlement.getState().paidMethod).toBe("CASH");

    h.settlement.nextCustomer();
    expect(h.log.cleared).toBe(1);
    expect(h.settlement.getState()).toMatchObject({
      paidMethod: null,
      paidAmountVnd: null,
      submitStatus: "idle",
      submitError: null,
    });
  });
});

// ---------------------------------------------------------------------------
// Effects: audio, printing coordination.
// ---------------------------------------------------------------------------

describe("effects and printing coordination", () => {
  it("swallows a throwing onSettled callback without undoing the paid state", async () => {
    const h = createHarness(draftSession({ subtotal: 50_000 }), {
      effects: {
        onSettled: () => {
          throw new Error("print exploded");
        },
      },
    });
    h.settlement.openPaymentDialog();
    await h.settlement.confirmPayment(50_000);
    expect(h.settlement.getState()).toMatchObject({
      paidMethod: "CASH",
      paidAmountVnd: 50_000,
      submitStatus: "submitted",
    });
  });

  it("swallows a throwing onSubmitted callback when no onSettled is attached", async () => {
    const h = createHarness(draftSession({ subtotal: 50_000 }), {
      effects: {
        onSettled: undefined,
        onSubmitted: () => {
          throw new Error("print exploded");
        },
      },
    });
    h.settlement.openPaymentDialog();
    await h.settlement.confirmPayment(50_000);
    expect(h.settlement.getState()).toMatchObject({
      paidMethod: "CASH",
      paidAmountVnd: 50_000,
      submitStatus: "submitted",
    });
  });

  type PrintScenario = {
    name: string;
    kind: "cash" | "qr-confirm" | "zero-cash" | "zero-qr";
    totalVnd: number;
    expectedCalls: CommandKind[];
  };

  const printScenarios: PrintScenario[] = [
    { name: "cash", kind: "cash", totalVnd: 162_000, expectedCalls: ["commit", "cash", "submit"] },
    { name: "QR confirm", kind: "qr-confirm", totalVnd: 162_000, expectedCalls: ["qr", "submit"] },
    { name: "0 ₫ cash tab", kind: "zero-cash", totalVnd: 0, expectedCalls: ["commit", "submit"] },
    { name: "0 ₫ QR tab", kind: "zero-qr", totalVnd: 0, expectedCalls: ["commit", "submit"] },
  ];

  async function runPrintScenario(scenario: PrintScenario, submitOk: boolean, autoPrint: boolean) {
    const { kind, totalVnd } = scenario;
    const initial =
      kind === "qr-confirm"
        ? committedSession({ balance: totalVnd })
        : draftSession({ subtotal: totalVnd, charge: totalVnd });
    const batches: PrintDocument["kind"][][] = [];
    const printing: Promise<unknown>[] = [];
    const printSubmitted = async () => {
      batches.push(["kitchen_ticket"]);
      return { printed: true, count: 1, kind: "kitchen" as const };
    };
    const transport: PrintTransport = {
      id: "memory",
      supportedPapers: ["80mm", "58mm"],
      async print() {},
      async printBatch(docs) {
        batches.push(docs.map((doc) => doc.kind));
      },
    };
    const controller = createPosPrintController({
      storeProfile: null,
      receiptAutoPrint: autoPrint,
      receiptPaper: "80mm",
      receiptShowQr: false,
      canPrintKitchen: true,
      canPrintLabels: true,
      splitByStation: false,
      stationOrder: [],
      kitchenAutoPrint: "kitchen",
      kitchenPaper: "80mm",
      labelPaper: "label_50x30",
      labelShowPrice: false,
      defaultActorName: "Thu ngân",
      printService: createPrintService(transport),
    });
    const h = createHarness(initial, {
      effects: {
        onSubmitted: () => {
          printing.push(printSubmitted());
        },
        onSettled: (outcome) => {
          printing.push(controller.autoPrintAfterPayment(outcome));
        },
      },
    });
    if (!submitOk) {
      h.adapter.failNext("submit", new ApiError(500, "INTERNAL_ERROR", "boom"));
    }
    h.settlement.openPaymentDialog();
    if (kind === "cash") await h.settlement.confirmPayment(totalVnd);
    else if (kind === "qr-confirm") await h.settlement.confirmQrPayment();
    else if (kind === "zero-cash") await h.settlement.confirmPayment(0);
    else await h.settlement.prepareQr();
    await Promise.all(printing);
    return { calls: kinds(h.adapter.calls), batches };
  }

  for (const scenario of printScenarios) {
    for (const submitOk of [true, false]) {
      for (const autoPrint of [true, false]) {
        it(`${scenario.name}, submit ${submitOk ? "succeeds" : "fails"}, auto-print ${autoPrint ? "on" : "off"}`, async () => {
          const { calls, batches } = await runPrintScenario(scenario, submitOk, autoPrint);
          expect(calls).toEqual(scenario.expectedCalls);
          const expected = autoPrint
            ? [submitOk ? ["payment_receipt", "kitchen_ticket"] : ["payment_receipt"]]
            : submitOk
              ? [["kitchen_ticket"]]
              : [];
          expect(batches).toEqual(expected);
        });
      }
    }
  }

  it("dine-in payment prints the receipt only and never kitchen tickets", async () => {
    const batches: PrintDocument["kind"][][] = [];
    const printing: Promise<unknown>[] = [];
    const transport: PrintTransport = {
      id: "memory",
      supportedPapers: ["80mm", "58mm"],
      async print() {},
      async printBatch(docs) {
        batches.push(docs.map((doc) => doc.kind));
      },
    };
    const controller = createPosPrintController({
      storeProfile: null,
      receiptAutoPrint: true,
      receiptPaper: "80mm",
      receiptShowQr: false,
      canPrintKitchen: true,
      canPrintLabels: true,
      splitByStation: false,
      stationOrder: [],
      kitchenAutoPrint: "kitchen",
      kitchenPaper: "80mm",
      labelPaper: "label_50x30",
      labelShowPrice: false,
      defaultActorName: "Thu ngân",
      printService: createPrintService(transport),
    });
    const h = createHarness(
      committedSession({ mode: "DINE_IN", balance: 30_000, submitted: true }),
      {
        effects: {
          onSettled: (outcome) => {
            printing.push(controller.autoPrintAfterPayment(outcome));
          },
        },
      },
    );
    h.settlement.openPaymentDialog();
    await h.settlement.confirmPayment(30_000);
    await Promise.all(printing);
    expect(batches).toEqual([["payment_receipt"]]);
    expect(h.log.submitted).toHaveLength(0);
  });
});
