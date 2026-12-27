import { describe, expect, it } from "bun:test";
import {
  COMMIT_FAILURE_CODES,
  SUBMIT_ALREADY_DONE_CODES,
  settleAfterCheckout,
  useCommitDraft,
  usePayCash,
  usePayManualQr,
  useSubmitOrder,
  type CheckoutSettledOutcome,
} from "./use-checkout";
import type { SalesServiceSessionResponse } from "@/api/generated/models";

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
