import { describe, expect, it, mock } from "bun:test";
import type { SalesPayCashCommand, SalesServiceSessionResponse } from "@/api/generated/models";
import {
  COMMIT_FAILURE_CODES,
  COMMITTED_TOTAL_CHANGED_MESSAGE,
  SUBMIT_ALREADY_DONE_CODES,
  runCheckoutCashPayment,
  useCommitDraft,
  usePayCash,
  usePayManualQr,
  useSubmitOrder,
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

describe("runCheckoutCashPayment", () => {
  it("estimate 80.000, committed 100.000: shows 100.000 and does not post the old cash amount", async () => {
    const commitDraft = mock(async (): Promise<SalesServiceSessionResponse> => ({
      id: "s1",
      checks: [{ id: "c1", state: "OPEN", balance_vnd: 100_000, charge_vnd: 100_000 }],
    }));
    const payCash = mock(async (_checkId: string, _cmd: SalesPayCashCommand): Promise<SalesServiceSessionResponse> => ({
      id: "s1",
    }));
    const runSubmit = mock(async () => true);

    const result = await runCheckoutCashPayment({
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
    const runSubmit = mock(async () => true);

    const result = await runCheckoutCashPayment({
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
    const runSubmit = mock(async () => true);

    const result = await runCheckoutCashPayment({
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
    const runSubmit = mock(async () => true);

    const result = await runCheckoutCashPayment({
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
