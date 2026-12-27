import { describe, expect, it } from "bun:test";
import type { PromotionsPromotionResponse } from "@/api/generated/models";
import {
  buildToggleCampaignBody,
  buildTogglePromotionBody,
  fromCampaign,
  fromPromotion,
  switchPromotionKind,
  switchPromotionScope,
  toCampaignInput,
  toPromotionInput,
  type PromotionFormState,
} from "./promotion-form";

const baseForm: PromotionFormState = {
  name: "Happy hour",
  enabled: true,
  scope: "ITEM",
  kind: "PERCENT",
  value: "20",
  maxDiscount: "",
  wholeMenu: false,
  categoryIds: ["cat-1"],
  menuItemIds: [],
  minBill: "",
  maxBill: "",
  startsOn: "",
  endsOn: "",
  windows: [{ weekdays: [3, 5], start: "11:00", end: "15:00" }],
};

describe("toPromotionInput", () => {
  it("expands multi-weekday window into separate entries and supports 24:00", () => {
    const res = toPromotionInput({
      ...baseForm,
      windows: [
        { weekdays: [3, 5], start: "11:00", end: "15:00" },
        { weekdays: [7], start: "18:00", end: "24:00" },
      ],
    });
    expect(res.ok).toBe(true);
    if (!res.ok) return;
    expect(res.input.windows).toEqual([
      { weekday: 3, start_minute: 660, end_minute: 900 },
      { weekday: 5, start_minute: 660, end_minute: 900 },
      { weekday: 7, start_minute: 1080, end_minute: 1440 },
    ]);
  });

  it("rejects end time before or equal to start time", () => {
    const res = toPromotionInput({
      ...baseForm,
      windows: [{ weekdays: [3], start: "15:00", end: "11:00" }],
    });
    expect(res.ok).toBe(false);
    if (res.ok) return;
    expect(res.errors.windows).toBe("Giờ kết thúc phải sau giờ bắt đầu");
  });

  it("rejects overlapping windows on the same weekday", () => {
    const res = toPromotionInput({
      ...baseForm,
      windows: [
        { weekdays: [3], start: "11:00", end: "15:00" },
        { weekdays: [3], start: "14:00", end: "16:00" },
      ],
    });
    expect(res.ok).toBe(false);
    if (res.ok) return;
    expect(res.errors.windows).toBeDefined();
  });

  it("requires a target for ITEM promotions", () => {
    const res = toPromotionInput({
      ...baseForm,
      wholeMenu: false,
      categoryIds: [],
      menuItemIds: [],
    });
    expect(res.ok).toBe(false);
    if (res.ok) return;
    expect(res.errors.categoryIds).toBeDefined();
  });

  it("validates percent bounds 1..100 and rejects decimals", () => {
    for (const bad of ["0", "101", "10.5", "-5", ""]) {
      const res = toPromotionInput({ ...baseForm, kind: "PERCENT", value: bad });
      expect(res.ok).toBe(false);
      if (!res.ok) expect(res.errors.value).toBeDefined();
    }
  });

  it("accepts vi-VN dot-grouped VND numbers", () => {
    const res = toPromotionInput({
      ...baseForm,
      scope: "BILL",
      kind: "PERCENT",
      value: "10",
      maxDiscount: "50.000",
      minBill: "150.000",
      maxBill: "500.000",
      categoryIds: [],
    });
    expect(res.ok).toBe(true);
    if (!res.ok) return;
    expect(res.input.max_discount_vnd).toBe(50_000);
    expect(res.input.min_bill_vnd).toBe(150_000);
    expect(res.input.max_bill_vnd).toBe(500_000);
  });

  it("drops targets when switching ITEM to BILL and drops maxDiscount when switching to FIXED", () => {
    const asBill = switchPromotionScope(
      { ...baseForm, wholeMenu: true, categoryIds: ["cat-1"], menuItemIds: ["item-1"] },
      "BILL",
    );
    expect(asBill.scope).toBe("BILL");
    expect(asBill.wholeMenu).toBe(false);
    expect(asBill.categoryIds).toEqual([]);
    expect(asBill.menuItemIds).toEqual([]);

    const asFixed = switchPromotionKind({ ...asBill, maxDiscount: "50000" }, "FIXED");
    expect(asFixed.kind).toBe("FIXED");
    expect(asFixed.maxDiscount).toBe("");

    const res = toPromotionInput({ ...baseForm, scope: "BILL", kind: "FIXED", value: "10000", maxDiscount: "50000" });
    expect(res.ok).toBe(true);
    if (!res.ok) return;
    expect(res.input.whole_menu).toBe(false);
    expect(res.input.category_ids).toEqual([]);
    expect(res.input.menu_item_ids).toEqual([]);
    expect(res.input.max_discount_vnd).toBeUndefined();
  });

  it("round-trips fromPromotion(toPromotionInput(x).input)", () => {
    const original: PromotionFormState = {
      name: "Khung giờ vàng",
      enabled: true,
      scope: "ITEM",
      kind: "PERCENT",
      value: "20",
      maxDiscount: "",
      wholeMenu: false,
      categoryIds: ["cat-a", "cat-b"],
      menuItemIds: ["item-1"],
      minBill: "100000",
      maxBill: "500000",
      startsOn: "2027-01-01",
      endsOn: "2027-01-31",
      windows: [{ weekdays: [3, 5], start: "11:00", end: "15:00" }],
    };
    const encoded = toPromotionInput(original);
    expect(encoded.ok).toBe(true);
    if (!encoded.ok) return;
    expect(fromPromotion(encoded.input)).toEqual(original);
  });

  it("round-trips a BILL percent promotion with max discount", () => {
    const original: PromotionFormState = {
      name: "Bill lớn",
      enabled: false,
      scope: "BILL",
      kind: "PERCENT",
      value: "10",
      maxDiscount: "50000",
      wholeMenu: false,
      categoryIds: [],
      menuItemIds: [],
      minBill: "150000",
      maxBill: "500000",
      startsOn: "",
      endsOn: "",
      windows: [],
    };
    const encoded = toPromotionInput(original);
    expect(encoded.ok).toBe(true);
    if (!encoded.ok) return;
    expect(fromPromotion(encoded.input)).toEqual(original);
  });

  it("builds full toggle bodies preserving existing definitions", () => {
    const promo: PromotionsPromotionResponse = {
      id: "p1",
      name: "Bill lớn",
      enabled: true,
      scope: "BILL",
      kind: "PERCENT",
      value: 10,
      max_discount_vnd: 50_000,
      whole_menu: false,
      category_ids: [],
      menu_item_ids: [],
      min_bill_vnd: 150_000,
      max_bill_vnd: 500_000,
      starts_on: "2027-01-02",
      ends_on: "2027-01-20",
      windows: [{ weekday: 3, start_minute: 660, end_minute: 900 }],
    };
    expect(buildTogglePromotionBody(promo)).toEqual({
      name: "Bill lớn",
      enabled: false,
      scope: "BILL",
      kind: "PERCENT",
      value: 10,
      max_discount_vnd: 50_000,
      whole_menu: false,
      category_ids: [],
      menu_item_ids: [],
      min_bill_vnd: 150_000,
      max_bill_vnd: 500_000,
      starts_on: "2027-01-02",
      ends_on: "2027-01-20",
      windows: [{ weekday: 3, start_minute: 660, end_minute: 900 }],
    });

    expect(
      buildToggleCampaignBody({ id: "c1", name: "Mừng khai trương", starts_on: "2027-01-01", ends_on: "2027-01-31", enabled: true }),
    ).toEqual({
      name: "Mừng khai trương",
      starts_on: "2027-01-01",
      ends_on: "2027-01-31",
      enabled: false,
    });
  });

  it("validates campaign dates", () => {
    expect(toCampaignInput(fromCampaign({ name: "Tết", starts_on: "2027-01-31", ends_on: "2027-01-01", enabled: true })).ok).toBe(
      false,
    );
    const valid = toCampaignInput({ name: "  Tết  ", startsOn: "2027-01-01", endsOn: "", enabled: true });
    expect(valid).toEqual({ ok: true, input: { name: "Tết", starts_on: "2027-01-01", enabled: true } });
  });
});
