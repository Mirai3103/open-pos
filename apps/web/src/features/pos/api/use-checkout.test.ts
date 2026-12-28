import { describe, expect, it, mock } from "bun:test";
import type { SalesPayCashCommand, SalesServiceSessionResponse } from "@/api/generated/models";
import { ApiError } from "@/lib/unwrap";
import {
  COMMIT_FAILURE_CODES,
  COMMITTED_TOTAL_CHANGED_MESSAGE,
  SUBMIT_ALREADY_DONE_CODES,
  isZeroDiscountUnconfirmedError,
  runCheckoutCashPayment,
  runCheckoutPrepareQr,
  settleAfterCheckout,
  useCommitDraft,
  usePayCash,
  usePayManualQr,
  useSubmitOrder,
  type CheckoutSettledOutcome,
  type SubmitRunResult,
} from "./use-checkout";

describe("use-checkout API seam exports", () => {
  it("exports the commit and cash payment hooks", () => {
    expect(typeof useCommitDraft).toBe("function");
    expect(typeof usePayCash).toBe("function");
    expect(typeof usePayManualQr).toBe("function");
  });
});

describe("COMMIT_FAILURE_CODES", () => {
  /**
   * Pinned against internal/sales/errors.go: a commit-time revalidation code
   * added or renamed on the backend without updating this set would silently
   * route the cashier down the generic error path instead of back to the draft.
   */
  const EXPECTED = [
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

  it("contains exactly the twelve commit revalidation codes", () => {
    expect(COMMIT_FAILURE_CODES.size).toBe(12);
    expect([...COMMIT_FAILURE_CODES].sort()).toEqual([...EXPECTED].sort());
  });
});

describe("submit seam", () => {
  it("exports the submit hook", () => {
    expect(typeof useSubmitOrder).toBe("function");
  });

  /**
   * NOTHING_TO_SUBMIT means another tab, or an attempt whose response was
   * lost, already submitted. Treating it as failure would strand the cashier
   * on a retry button that can never succeed.
   */
  it("treats exactly NOTHING_TO_SUBMIT as already done", () => {
    expect([...SUBMIT_ALREADY_DONE_CODES]).toEqual(["NOTHING_TO_SUBMIT"]);
  });
});

const submitResult = (ok: boolean): SubmitRunResult => ({ ok, session: null, orderId: ok ? "o1" : null });

const noopEffects = { onSettledZero: () => {}, onPaid: () => {}, onSuccess: () => {} };

const zeroBillProjection: SalesServiceSessionResponse = {
  id: "s1",
  checks: [{ id: "c1", state: "SETTLED", charge_vnd: 0, balance_vnd: 0, allocations: [{ id: "a1", submitted: false }] }],
};

describe("paid state is set before the kitchen submit", () => {
  it("has bill 162.000, tendered 200.000, change 38.000 while submit is still pending", async () => {
    const events: unknown[] = [];
    let finishSubmit: (result: SubmitRunResult) => void = () => {};
    const pending = runCheckoutCashPayment({
      session: { id: "s1" },
      phase: "DRAFTING",
      tenderedVnd: 200_000,
      expectedTotalVnd: 162_000,
      commitDraft: async () => ({ id: "s1", checks: [{ id: "c1", state: "OPEN", balance_vnd: 162_000 }] }),
      payCash: async () => ({
        id: "s1",
        checks: [
          {
            id: "c1",
            state: "SETTLED",
            allocations: [{ id: "a1", submitted: false }],
            payments: [{ change_due_vnd: 38_000, received_at: "2026-12-27T04:00:00Z" }],
          },
        ],
      }),
      onSettledZero: () => events.push("zero"),
      onPaid: (paid) => events.push(paid),
      onSuccess: () => events.push("chirp"),
      runSubmit: () => {
        events.push("submit");
        return new Promise<SubmitRunResult>((resolve) => {
          finishSubmit = resolve;
        });
      },
    });
    await new Promise((resolve) => setTimeout(resolve, 0));

    expect(events).toEqual([{ appliedVnd: 162_000, changeDueVnd: 38_000 }, "chirp", "submit"]);

    // A failed submit keeps the paid state: nothing undoes it.
    finishSubmit(submitResult(false));
    expect((await pending).outcome).toBe("paid");
    expect(events).toHaveLength(3);
  });
});

describe("0 ₫ bill chirps only when the submit succeeded", () => {
  for (const submitted of [true, false]) {
    const expected = submitted ? ["zero", "submit", "chirp"] : ["zero", "submit"];
    const effects = (events: string[]) => ({
      onSettledZero: () => events.push("zero"),
      onSuccess: () => events.push("chirp"),
      runSubmit: async () => {
        events.push("submit");
        return submitResult(submitted);
      },
    });

    it(`cash path, submit ${submitted ? "succeeds" : "fails"}`, async () => {
      const events: string[] = [];
      await runCheckoutCashPayment({
        ...effects(events),
        session: { id: "s1" },
        phase: "DRAFTING",
        tenderedVnd: 0,
        expectedTotalVnd: 0,
        commitDraft: async () => zeroBillProjection,
        payCash: async () => ({ id: "s1" }),
        onPaid: () => events.push("paid"),
      });
      expect(events).toEqual(expected);
    });

    it(`QR path, submit ${submitted ? "succeeds" : "fails"}`, async () => {
      const events: string[] = [];
      await runCheckoutPrepareQr({ ...effects(events), commitDraft: async () => zeroBillProjection });
      expect(events).toEqual(expected);
    });
  }
});

describe("runCheckoutCashPayment", () => {
  it("estimate 80.000, committed 100.000: shows 100.000 and does not post the old cash amount", async () => {
    const commitDraft = mock(async (): Promise<SalesServiceSessionResponse> => ({
      id: "s1",
      checks: [{ id: "c1", state: "OPEN", balance_vnd: 100_000, charge_vnd: 100_000 }],
    }));
    const payCash = mock(async (_checkId: string, _cmd: SalesPayCashCommand): Promise<SalesServiceSessionResponse> => ({
      id: "s1",
    }));
    const runSubmit = mock(async () => submitResult(true));

    const result = await runCheckoutCashPayment({
      ...noopEffects,
      session: {
        id: "s1",
        draft: {
          items: [{ id: "i1", price_vnd: 100_000, quantity: 1 }],
          estimate: {
            draft_subtotal_vnd: 100_000,
            discounts: [{ promotion_name: "Window", scope: "ITEM", amount_vnd: 20_000 }],
            added_charge_vnd: 80_000,
            check_charge_vnd: 80_000,
          },
        },
      },
      phase: "DRAFTING",
      tenderedVnd: 80_000,
      expectedTotalVnd: 80_000,
      commitDraft,
      payCash,
      runSubmit,
    });

    expect(result).toEqual({
      outcome: "total-changed",
      committedBalanceVnd: 100_000,
      message: COMMITTED_TOTAL_CHANGED_MESSAGE,
    });
    expect(commitDraft).toHaveBeenCalledTimes(1);
    expect(payCash).not.toHaveBeenCalled();
    expect(runSubmit).not.toHaveBeenCalled();
  });

  it("zero-balance Commit submits without a payment call", async () => {
    const commitDraft = mock(async (): Promise<SalesServiceSessionResponse> => ({
      id: "s1",
      checks: [
        {
          id: "c1",
          state: "SETTLED",
          base_charge_vnd: 50_000,
          discount_vnd: 50_000,
          charge_vnd: 0,
          balance_vnd: 0,
          allocations: [{ id: "a1", submitted: false, withdrawn: false }],
        },
      ],
    }));
    const payCash = mock(async (): Promise<SalesServiceSessionResponse> => ({ id: "s1" }));
    const runSubmit = mock(async () => submitResult(true));

    const result = await runCheckoutCashPayment({
      ...noopEffects,
      session: {
        id: "s1",
        draft: {
          items: [{ id: "i1", price_vnd: 50_000, quantity: 1 }],
          estimate: {
            draft_subtotal_vnd: 50_000,
            discounts: [{ promotion_name: "Free", scope: "BILL", amount_vnd: 50_000 }],
            added_charge_vnd: 0,
            check_charge_vnd: 0,
          },
        },
      },
      phase: "DRAFTING",
      tenderedVnd: 0,
      expectedTotalVnd: 0,
      commitDraft,
      payCash,
      runSubmit,
    });

    expect(result).toEqual({ outcome: "settled-zero" });
    expect(commitDraft).toHaveBeenCalledTimes(1);
    expect(payCash).not.toHaveBeenCalled();
    expect(runSubmit).toHaveBeenCalledTimes(1);
  });

  it("estimate 0, committed 100.000: returns total-changed without calling payCash or runSubmit", async () => {
    const commitDraft = mock(async (): Promise<SalesServiceSessionResponse> => ({
      id: "s1",
      checks: [{ id: "c1", state: "OPEN", balance_vnd: 100_000, charge_vnd: 100_000 }],
    }));
    const payCash = mock(async (): Promise<SalesServiceSessionResponse> => ({ id: "s1" }));
    const runSubmit = mock(async () => submitResult(true));

    const result = await runCheckoutCashPayment({
      ...noopEffects,
      session: {
        id: "s1",
        draft: {
          items: [{ id: "i1", price_vnd: 100_000, quantity: 1 }],
          estimate: {
            draft_subtotal_vnd: 100_000,
            discounts: [{ promotion_name: "Free", scope: "BILL", amount_vnd: 100_000 }],
            added_charge_vnd: 0,
            check_charge_vnd: 0,
          },
        },
      },
      phase: "DRAFTING",
      tenderedVnd: 0,
      expectedTotalVnd: 0,
      commitDraft,
      payCash,
      runSubmit,
    });

    expect(result).toEqual({
      outcome: "total-changed",
      committedBalanceVnd: 100_000,
      message: COMMITTED_TOTAL_CHANGED_MESSAGE,
    });
    expect(commitDraft).toHaveBeenCalledTimes(1);
    expect(payCash).not.toHaveBeenCalled();
    expect(runSubmit).not.toHaveBeenCalled();
  });

  it("records cash using committed balance_vnd when it matches the estimate", async () => {
    const commitDraft = mock(async (): Promise<SalesServiceSessionResponse> => ({
      id: "s1",
      checks: [{ id: "c1", state: "OPEN", balance_vnd: 162_000, charge_vnd: 162_000 }],
    }));
    const payCash = mock(async (_checkId: string, _cmd: SalesPayCashCommand): Promise<SalesServiceSessionResponse> => ({
      id: "s1",
      checks: [
        {
          id: "c1",
          state: "SETTLED",
          balance_vnd: 0,
          charge_vnd: 162_000,
          allocations: [{ id: "a1", submitted: false, withdrawn: false }],
          payments: [{ change_due_vnd: 38_000, received_at: "2026-12-27T04:00:00Z" }],
        },
      ],
    }));
    const runSubmit = mock(async () => submitResult(true));

    const result = await runCheckoutCashPayment({
      ...noopEffects,
      session: { id: "s1" },
      phase: "DRAFTING",
      tenderedVnd: 200_000,
      expectedTotalVnd: 162_000,
      commitDraft,
      payCash,
      runSubmit,
    });

    expect(result).toEqual({
      outcome: "paid",
      checkId: "c1",
      appliedVnd: 162_000,
      changeDueVnd: 38_000,
      needsSubmit: true,
    });
    expect(payCash).toHaveBeenCalledWith("c1", {
      applied_amount_vnd: 162_000,
      cash_tendered_vnd: 200_000,
    });
    expect(runSubmit).toHaveBeenCalledTimes(1);
  });
});

describe("settleAfterCheckout", () => {
  const paidWithUnsubmitted: SalesServiceSessionResponse = {
    id: "s1",
    checks: [
      {
        id: "c1",
        state: "SETTLED",
        balance_vnd: 0,
        allocations: [{ id: "a1", submitted: false }],
      },
    ],
  };

  it("does nothing when an open check remains", async () => {
    let submitted = false;
    let settled = false;
    await settleAfterCheckout({
      paid: { id: "s1", checks: [{ id: "c1", state: "OPEN", balance_vnd: 10_000 }] },
      checkId: "c1",
      runSubmit: async () => {
        submitted = true;
        return { ok: true, session: null, orderId: null };
      },
      onCheckoutSettled: () => {
        settled = true;
      },
    });
    expect(submitted).toBe(false);
    expect(settled).toBe(false);
  });

  it("suppresses onSubmitted when onCheckoutSettled is provided and forwards the submit outcome", async () => {
    let receivedSuppress: boolean | undefined;
    const submittedSession: SalesServiceSessionResponse = { ...paidWithUnsubmitted, orders: [{ id: "o1" }] };
    const outcomes: CheckoutSettledOutcome[] = [];

    await settleAfterCheckout({
      paid: paidWithUnsubmitted,
      checkId: "c1",
      runSubmit: async (opts) => {
        receivedSuppress = opts?.suppressOnSubmitted;
        return { ok: true, session: submittedSession, orderId: "o1" };
      },
      onCheckoutSettled: (outcome) => outcomes.push(outcome),
    });

    expect(receivedSuppress).toBe(true);
    expect(outcomes).toEqual([
      {
        session: submittedSession,
        checkId: "c1",
        submittedOrderId: "o1",
        submitSucceeded: true,
      },
    ]);
  });

  it("does not suppress onSubmitted when onCheckoutSettled is omitted", async () => {
    let receivedSuppress: boolean | undefined;
    await settleAfterCheckout({
      paid: paidWithUnsubmitted,
      checkId: "c1",
      runSubmit: async (opts) => {
        receivedSuppress = opts?.suppressOnSubmitted;
        return { ok: true, session: paidWithUnsubmitted, orderId: "o1" };
      },
    });
    expect(receivedSuppress).toBe(false);
  });

  it("falls back to paid session when submit fails and swallows callback errors", async () => {
    const outcomes: CheckoutSettledOutcome[] = [];
    await settleAfterCheckout({
      paid: paidWithUnsubmitted,
      checkId: "c1",
      runSubmit: async () => ({ ok: false, session: null, orderId: null }),
      onCheckoutSettled: (outcome) => {
        outcomes.push(outcome);
        throw new Error("print exploded");
      },
    });
    expect(outcomes).toEqual([
      {
        session: paidWithUnsubmitted,
        checkId: "c1",
        submittedOrderId: null,
        submitSucceeded: false,
      },
    ]);
  });

  it("notifies onCheckoutSettled with submitSucceeded false when there is no unsubmitted work", async () => {
    const paidNoWork: SalesServiceSessionResponse = {
      id: "s1",
      checks: [
        {
          id: "c1",
          state: "SETTLED",
          balance_vnd: 0,
          allocations: [{ id: "a1", submitted: true }],
        },
      ],
    };
    let submitCalled = false;
    const outcomes: CheckoutSettledOutcome[] = [];
    await settleAfterCheckout({
      paid: paidNoWork,
      checkId: "c1",
      runSubmit: async () => {
        submitCalled = true;
        return { ok: true, session: null, orderId: null };
      },
      onCheckoutSettled: (outcome) => outcomes.push(outcome),
    });
    expect(submitCalled).toBe(false);
    expect(outcomes).toEqual([
      {
        session: paidNoWork,
        checkId: "c1",
        submittedOrderId: null,
        submitSucceeded: false,
      },
    ]);
  });
});

describe("one coordinated settle per takeaway checkout", () => {
  for (const submitted of [true, false]) {
    const label = submitted ? "succeeds" : "fails";
    const harness = () => {
      const outcomes: CheckoutSettledOutcome[] = [];
      const suppressed: (boolean | undefined)[] = [];
      return {
        outcomes,
        suppressed,
        deps: {
          ...noopEffects,
          onCheckoutSettled: (outcome: CheckoutSettledOutcome) => void outcomes.push(outcome),
          runSubmit: async (options?: { suppressOnSubmitted?: boolean }) => {
            suppressed.push(options?.suppressOnSubmitted);
            return submitResult(submitted);
          },
        },
      };
    };
    const expectOneSettle = (h: ReturnType<typeof harness>) => {
      expect(h.suppressed).toEqual([true]);
      expect(h.outcomes).toHaveLength(1);
      expect(h.outcomes[0]).toMatchObject({ checkId: "c1", submitSucceeded: submitted });
    };

    it(`0 ₫ cash path, submit ${label}`, async () => {
      const h = harness();
      await runCheckoutCashPayment({
        ...h.deps,
        session: { id: "s1" },
        phase: "DRAFTING",
        tenderedVnd: 0,
        expectedTotalVnd: 0,
        commitDraft: async () => zeroBillProjection,
        payCash: async () => ({ id: "s1" }),
      });
      expectOneSettle(h);
    });

    it(`0 ₫ QR path, submit ${label}`, async () => {
      const h = harness();
      await runCheckoutPrepareQr({ ...h.deps, commitDraft: async () => zeroBillProjection });
      expectOneSettle(h);
    });

    it(`paid cash, submit ${label}`, async () => {
      const h = harness();
      await runCheckoutCashPayment({
        ...h.deps,
        session: { id: "s1", checks: [{ id: "c1", state: "OPEN", balance_vnd: 162_000 }] },
        phase: "AWAITING_PAYMENT",
        tenderedVnd: 200_000,
        expectedTotalVnd: null,
        commitDraft: async () => ({ id: "s1" }),
        payCash: async () => ({ id: "s1", checks: [{ ...zeroBillProjection.checks![0]! }] }),
      });
      expectOneSettle(h);
    });
  }
});

describe("isZeroDiscountUnconfirmedError", () => {
  it("recognizes DISCOUNT_ZERO_UNCONFIRMED ApiError only", () => {
    expect(isZeroDiscountUnconfirmedError(new ApiError(409, "DISCOUNT_ZERO_UNCONFIRMED", "confirm"))).toBe(true);
    expect(isZeroDiscountUnconfirmedError(new ApiError(409, "CHECK_DISCOUNTS_LOCKED", "locked"))).toBe(false);
    expect(isZeroDiscountUnconfirmedError(new Error("DISCOUNT_ZERO_UNCONFIRMED"))).toBe(false);
  });
});
