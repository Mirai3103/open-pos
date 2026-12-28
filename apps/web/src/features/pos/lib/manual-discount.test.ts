import { describe, expect, it } from "bun:test";
import type { SalesServiceSessionResponse } from "@/api/generated/models";
import {
  formatManualDiscountSummary,
  isCheckDiscountsLocked,
  resolveBillDiscountTarget,
  strandedDraftDiscount,
  validateManualDiscount,
  zeroConfirmCheckForItem,
  zeroConfirmDiscountAmountVnd,
} from "./manual-discount";

describe("validateManualDiscount", () => {
  it("accepts a valid PERCENT discount and trims reason", () => {
    expect(validateManualDiscount("PERCENT", "20", " bạn chủ quán ")).toEqual({
      ok: true,
      value: 20,
      reason: "bạn chủ quán",
    });
  });

  it("accepts boundary PERCENT values 1 and 100", () => {
    expect(validateManualDiscount("PERCENT", "1", "Khách quen")).toEqual({
      ok: true,
      value: 1,
      reason: "Khách quen",
    });
    expect(validateManualDiscount("PERCENT", "100", "Mời bạn")).toEqual({
      ok: true,
      value: 100,
      reason: "Mời bạn",
    });
  });

  it("accepts a valid FIXED whole VND discount", () => {
    expect(validateManualDiscount("FIXED", "15000", "Giảm voucher")).toEqual({
      ok: true,
      value: 15000,
      reason: "Giảm voucher",
    });
  });

  it("rejects empty and whitespace-only reason", () => {
    expect(validateManualDiscount("PERCENT", "10", "").ok).toBe(false);
    expect(validateManualDiscount("PERCENT", "10", "   \t\n  ").ok).toBe(false);
  });

  it("accepts 200-char reason and rejects 201-char reason", () => {
    expect(validateManualDiscount("PERCENT", "10", "a".repeat(200)).ok).toBe(true);
    expect(validateManualDiscount("PERCENT", "10", "a".repeat(201)).ok).toBe(false);
    // Trimmed 200 chars with surrounding whitespace is accepted
    expect(validateManualDiscount("PERCENT", "10", `  ${"é".repeat(200)}  `).ok).toBe(true);
    expect(validateManualDiscount("PERCENT", "10", "é".repeat(201)).ok).toBe(false);
  });

  it("rejects PERCENT > 100", () => {
    expect(validateManualDiscount("PERCENT", "101", "Lý do").ok).toBe(false);
  });

  it("rejects zero and negative values", () => {
    expect(validateManualDiscount("PERCENT", "0", "Lý do").ok).toBe(false);
    expect(validateManualDiscount("FIXED", "0", "Lý do").ok).toBe(false);
    expect(validateManualDiscount("PERCENT", "-10", "Lý do").ok).toBe(false);
    expect(validateManualDiscount("FIXED", "-5000", "Lý do").ok).toBe(false);
  });

  it("rejects decimals and non-numeric strings", () => {
    expect(validateManualDiscount("PERCENT", "10.5", "Lý do").ok).toBe(false);
    expect(validateManualDiscount("PERCENT", "10,5", "Lý do").ok).toBe(false);
    expect(validateManualDiscount("FIXED", "15000.5", "Lý do").ok).toBe(false);
    expect(validateManualDiscount("FIXED", "15000,5", "Lý do").ok).toBe(false);
    expect(validateManualDiscount("FIXED", "abc", "Lý do").ok).toBe(false);
    expect(validateManualDiscount("PERCENT", "", "Lý do").ok).toBe(false);
  });
});

describe("formatManualDiscountSummary", () => {
  it("formats PERCENT and FIXED discounts", () => {
    expect(formatManualDiscountSummary({ kind: "PERCENT", value: 20 })).toBe("20%");
    expect(formatManualDiscountSummary({ kind: "FIXED", value: 15_000 })).toContain("15.000");
  });
});

describe("isCheckDiscountsLocked", () => {
  it("locks null/undefined, non-OPEN, paid, or payment-bearing checks", () => {
    expect(isCheckDiscountsLocked(null)).toBe(true);
    expect(isCheckDiscountsLocked({ id: "c1", state: "SETTLED" })).toBe(true);
    expect(isCheckDiscountsLocked({ id: "c1", state: "OPEN", effective_received_vnd: 10_000 })).toBe(true);
    expect(isCheckDiscountsLocked({ id: "c1", state: "OPEN", payments: [{ id: "p1" }] })).toBe(true);
  });

  it("leaves an unpaid OPEN check unlocked", () => {
    expect(
      isCheckDiscountsLocked({ id: "c1", state: "OPEN", effective_received_vnd: 0, payments: [] }),
    ).toBe(false);
  });
});

describe("resolveBillDiscountTarget", () => {
  it("targets DRAFT when there is an editable draft and no open check", () => {
    const session: SalesServiceSessionResponse = {
      id: "s1",
      draft: {
        state: "EDITABLE",
        check_target: "CURRENT_UNPAID",
        items: [{ id: "i1", price_vnd: 30_000, quantity: 1 }],
        manual_discount: { kind: "PERCENT", value: 10, reason: "Khách quen" },
      },
      checks: [],
    };
    expect(resolveBillDiscountTarget(session)).toEqual({
      kind: "DRAFT",
      sessionId: "s1",
      current: { kind: "PERCENT", value: 10, reason: "Khách quen" },
    });
  });

  it("targets the latest open CHECK when draft check_target is CURRENT_UNPAID", () => {
    const session: SalesServiceSessionResponse = {
      id: "s1",
      draft: {
        state: "EDITABLE",
        check_target: "CURRENT_UNPAID",
        items: [{ id: "i1", price_vnd: 30_000, quantity: 1 }],
      },
      checks: [
        { id: "c1", state: "OPEN", created_at: "2026-12-28T01:00:00Z", payments: [] },
        {
          id: "c2",
          state: "OPEN",
          created_at: "2026-12-28T02:00:00Z",
          payments: [],
          manual_discount: { kind: "FIXED", value: 5_000, reason: "Voucher" },
        },
      ],
    };
    expect(resolveBillDiscountTarget(session)).toEqual({
      kind: "CHECK",
      checkId: "c2",
      current: { kind: "FIXED", value: 5_000, reason: "Voucher" },
    });
  });

  it("returns LOCKED when the target open CHECK has a payment", () => {
    const session: SalesServiceSessionResponse = {
      id: "s1",
      draft: {
        state: "EDITABLE",
        check_target: "CURRENT_UNPAID",
        items: [{ id: "i1", price_vnd: 30_000, quantity: 1 }],
      },
      checks: [{ id: "c1", state: "OPEN", created_at: "2026-12-28T01:00:00Z", effective_received_vnd: 10_000 }],
    };
    expect(resolveBillDiscountTarget(session)).toEqual({ kind: "LOCKED" });
  });

  it("targets DRAFT when check_target is NEW_CHECK even if an open locked check exists", () => {
    const session: SalesServiceSessionResponse = {
      id: "s1",
      draft: {
        state: "EDITABLE",
        check_target: "NEW_CHECK",
        items: [{ id: "i1", price_vnd: 30_000, quantity: 1 }],
      },
      checks: [{ id: "c1", state: "OPEN", effective_received_vnd: 10_000 }],
    };
    expect(resolveBillDiscountTarget(session)).toEqual({
      kind: "DRAFT",
      sessionId: "s1",
      current: null,
    });
  });
});

describe("zeroConfirmDiscountAmountVnd", () => {
  it("uses charge_vnd + discount_vnd when base_charge_vnd is omitted on a Check", () => {
    expect(
      zeroConfirmDiscountAmountVnd(null, { id: "c1", charge_vnd: 65_000 }),
    ).toBe(65_000);
  });

  it("uses post-adjustment amount (charge_vnd + discount_vnd) when a Check has charge adjustments", () => {
    expect(
      zeroConfirmDiscountAmountVnd(null, {
        id: "c1",
        base_charge_vnd: 200_000,
        charge_vnd: 120_000,
        discount_vnd: 30_000,
        charge_adjustments: [{ id: "j1", kind: "CANCELLATION", amount_vnd: 50_000 }],
      }),
    ).toBe(150_000);
  });

  it("falls back to base_charge_vnd or discount_vnd when charge_vnd is absent", () => {
    expect(
      zeroConfirmDiscountAmountVnd(null, { id: "c1", base_charge_vnd: 80_000 }),
    ).toBe(80_000);
    expect(
      zeroConfirmDiscountAmountVnd(null, { id: "c1", discount_vnd: 40_000 }),
    ).toBe(40_000);
  });

  it("derives amount from draft estimate when no target Check is provided", () => {
    expect(
      zeroConfirmDiscountAmountVnd({
        draft: { estimate: { draft_subtotal_vnd: 90_000, added_charge_vnd: 0 } },
      }),
    ).toBe(90_000);
  });
});

describe("strandedDraftDiscount", () => {
  const draftDiscount = { kind: "PERCENT", value: 20, reason: "Bàn 1" };
  const sessionWith = (check: object | null, state = "EDITABLE") =>
    ({
      id: "s1",
      checks: check ? [{ id: "c1", state: "OPEN", created_at: "2026-12-28T00:00:00Z", ...check }] : [],
      draft: { state, check_target: "CURRENT_UNPAID", manual_discount: draftDiscount, items: [] },
    }) as unknown as SalesServiceSessionResponse;

  it("is the draft discount when the bill control points at an open or locked Check", () => {
    expect(strandedDraftDiscount(sessionWith({}))).toEqual(draftDiscount);
    expect(strandedDraftDiscount(sessionWith({ effective_received_vnd: 1_000 }))).toEqual(draftDiscount);
  });

  it("is nothing when the bill control already edits the draft, or the draft is gone", () => {
    expect(strandedDraftDiscount(sessionWith(null))).toBeNull();
    expect(strandedDraftDiscount(sessionWith({}, "COMMITTED"))).toBeNull();
  });
});

describe("locked and split Checks", () => {
  it("treats a Check the server locked as locked even with no payment of its own", () => {
    expect(isCheckDiscountsLocked({ state: "OPEN", discounts_locked: true })).toBe(true);
  });

  it("picks the Check a split line can bring to zero", () => {
    const session = {
      checks: [
        { id: "mixed", state: "OPEN", allocations: [{ committed_item_id: "ci1" }, { committed_item_id: "ci2" }] },
        { id: "alone", state: "OPEN", allocations: [{ committed_item_id: "ci1" }] },
      ],
    } as SalesServiceSessionResponse;
    expect(zeroConfirmCheckForItem(session, "ci1")?.id).toBe("alone");
    expect(zeroConfirmCheckForItem(session, "ci2")?.id).toBe("mixed");
  });
});
