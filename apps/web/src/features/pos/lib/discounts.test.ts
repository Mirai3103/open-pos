import { describe, expect, it } from "bun:test";
import type { SalesCheckResponse, SalesOrderDraftResponse } from "@/api/generated/models";
import { checkHasDiscounts, itemDiscounts, summaryDeductions } from "@/lib/discounts";
import { draftExpectedChargeVnd } from "./discounts";

// Spec §5.2 & §6 example:
// 2 x 50.000 coffee (-20% = -20.000) + 1 x 100.000 cake, then -10% bill (-18.000, split 8.000 / 10.000).
const SPEC_CHECK: SalesCheckResponse = {
  id: "check-spec",
  base_charge_vnd: 200_000,
  discount_vnd: 38_000,
  charge_vnd: 162_000,
  balance_vnd: 162_000,
  allocations: [
    { id: "alloc-coffee", name: "Cà phê sữa", allocated_quantity: 2, amount_vnd: 100_000 },
    { id: "alloc-cake", name: "Bánh", allocated_quantity: 1, amount_vnd: 100_000 },
  ],
  discounts: [
    {
      id: "disc-item",
      scope: "ITEM",
      promotion_name: "Cà phê -20%",
      amount_vnd: 20_000,
      allocations: [{ charge_allocation_id: "alloc-coffee", amount_vnd: 20_000 }],
    },
    {
      id: "disc-bill",
      scope: "BILL",
      promotion_name: "Bill lớn -10%",
      amount_vnd: 18_000,
      allocations: [
        { charge_allocation_id: "alloc-coffee", amount_vnd: 8_000 },
        { charge_allocation_id: "alloc-cake", amount_vnd: 10_000 },
      ],
    },
  ],
};

describe("itemDiscounts", () => {
  it("returns only ITEM-scope discounts matching the allocation id", () => {
    expect(itemDiscounts(SPEC_CHECK, "alloc-coffee")).toEqual([
      { name: "Cà phê -20%", amountVnd: 20_000 },
    ]);
    expect(itemDiscounts(SPEC_CHECK, "alloc-cake")).toEqual([]);
  });

  it("returns empty array for null check or empty allocation id", () => {
    expect(itemDiscounts(null, "alloc-coffee")).toEqual([]);
    expect(itemDiscounts(SPEC_CHECK, "")).toEqual([]);
  });

  it("ignores zero-amount shares", () => {
    const check: SalesCheckResponse = {
      discounts: [
        {
          scope: "ITEM",
          promotion_name: "Zero",
          amount_vnd: 0,
          allocations: [{ charge_allocation_id: "alloc-1", amount_vnd: 0 }],
        },
      ],
    };
    expect(itemDiscounts(check, "alloc-1")).toEqual([]);
  });
});

describe("summaryDeductions", () => {
  it("lists the item total then each bill discount", () => {
    expect(summaryDeductions([SPEC_CHECK])).toEqual([
      { name: "Giảm giá món", amountVnd: 20_000 },
      { name: "Bill lớn -10%", amountVnd: 18_000 },
    ]);
  });

  it("separates manual ITEM discounts under Giảm giá from automatic promotions under Giảm giá món", () => {
    const check: SalesCheckResponse = {
      id: "c-manual",
      discounts: [
        { scope: "ITEM", source: "PROMOTION", promotion_name: "Cà phê -20%", amount_vnd: 20_000 },
        { scope: "ITEM", source: "MANUAL", promotion_name: "Giảm giá", amount_vnd: 10_000 },
        { scope: "ITEM", source: "MANUAL", promotion_name: "Giảm giá", amount_vnd: 5_000 },
        { scope: "BILL", source: "MANUAL", promotion_name: "Chiết khấu đơn", amount_vnd: 13_000 },
      ],
    };
    expect(summaryDeductions([check])).toEqual([
      { name: "Giảm giá món", amountVnd: 20_000 },
      { name: "Giảm giá", amountVnd: 15_000 },
      { name: "Chiết khấu đơn", amountVnd: 13_000 },
    ]);
  });

  it("returns no rows for null or plain checks", () => {
    expect(summaryDeductions([null])).toEqual([]);
    expect(summaryDeductions([{ id: "c1", discounts: [], charge_adjustments: [] }])).toEqual([]);
  });
});

describe("checkHasDiscounts", () => {
  it("detects checks with positive discount rows", () => {
    expect(checkHasDiscounts(SPEC_CHECK)).toBe(true);
    expect(checkHasDiscounts({ id: "c1", discounts: [] })).toBe(false);
    expect(checkHasDiscounts(null)).toBe(false);
  });
});

describe("draftExpectedChargeVnd", () => {
  it("uses server estimate added_charge_vnd instead of local subtotal when present", () => {
    const draft: SalesOrderDraftResponse = {
      items: [{ id: "i1", price_vnd: 100_000, quantity: 1 }],
      estimate: {
        draft_subtotal_vnd: 100_000,
        discounts: [{ promotion_name: "Khuyến mãi", scope: "ITEM", amount_vnd: 20_000 }],
        added_charge_vnd: 80_000,
        check_charge_vnd: 180_000,
      },
    };
    expect(draftExpectedChargeVnd(draft)).toBe(80_000);
  });

  it("accepts a zero added_charge_vnd estimate without falling back", () => {
    const draft: SalesOrderDraftResponse = {
      items: [{ id: "i1", price_vnd: 50_000, quantity: 1 }],
      estimate: {
        draft_subtotal_vnd: 50_000,
        discounts: [{ promotion_name: "Miễn phí 100%", scope: "BILL", amount_vnd: 50_000 }],
        added_charge_vnd: 0,
        check_charge_vnd: 0,
      },
    };
    expect(draftExpectedChargeVnd(draft)).toBe(0);
  });

  it("falls back to menu subtotal when estimate is absent", () => {
    const draft: SalesOrderDraftResponse = {
      items: [{ id: "i1", price_vnd: 50_000, quantity: 2 }],
      estimate: null,
    };
    expect(draftExpectedChargeVnd(draft)).toBe(100_000);
  });
});
