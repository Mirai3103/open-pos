import { describe, expect, it } from "bun:test";
import type { PromotionsPromotionResponse } from "@/api/generated/models";
import {
  CAMPAIGN_STATUS_LABELS,
  formatDateRange,
  formatPromotionValue,
  formatWindowHours,
  groupWindows,
  promotionBillCondition,
  promotionCap,
  promotionTarget,
} from "./promotion-summary";

const happyHour: PromotionsPromotionResponse = {
  id: "p1",
  name: "Cà phê -20%",
  enabled: true,
  scope: "ITEM",
  kind: "PERCENT",
  value: 20,
  whole_menu: true,
  windows: [{ weekday: 3, start_minute: 660, end_minute: 900 }],
};

const bigBill: PromotionsPromotionResponse = {
  id: "p2",
  name: "Bill lớn -10%",
  enabled: true,
  scope: "BILL",
  kind: "PERCENT",
  value: 10,
  max_discount_vnd: 50_000,
  min_bill_vnd: 150_000,
  max_bill_vnd: 500_000,
};

const catalog = {
  categories: [
    { id: "cat-coffee", name: "Cà phê" },
    { id: "cat-tea", name: "Trà" },
  ],
  items: [
    { id: "i-bacxiu", name: "Bạc xỉu" },
    { id: "i-latte", name: "Latte" },
  ],
};

describe("promotionTarget", () => {
  it("names the whole bill and the whole menu", () => {
    expect(promotionTarget(bigBill, catalog)).toBe("Toàn bill");
    expect(promotionTarget(happyHour, catalog)).toBe("Toàn bộ thực đơn");
  });

  it("names up to two categories or items, then counts the rest", () => {
    expect(promotionTarget({ scope: "ITEM", category_ids: ["cat-coffee"] }, catalog)).toBe("Nhóm Cà phê");
    expect(promotionTarget({ scope: "ITEM", menu_item_ids: ["i-bacxiu", "i-latte"] }, catalog)).toBe("Bạc xỉu, Latte");
    expect(
      promotionTarget(
        { scope: "ITEM", category_ids: ["cat-coffee", "cat-tea"], menu_item_ids: ["i-bacxiu", "i-latte"] },
        catalog,
      ),
    ).toBe("Nhóm Cà phê, Nhóm Trà và 2 mục khác");
  });

  it("falls back to counts when a target is not in the catalog (loading or retired)", () => {
    expect(
      promotionTarget({ scope: "ITEM", category_ids: ["cat-coffee"], menu_item_ids: ["gone-1", "gone-2"] }, catalog),
    ).toBe("1 nhóm, 2 món");
  });
});

describe("promotionBillCondition", () => {
  const plain = (s: string | null) => s?.replace(/\u00a0/g, " ") ?? null;

  it("describes ranges, single bounds and no condition", () => {
    expect(plain(promotionBillCondition(bigBill))).toBe("Bill 150.000–500.000 ₫");
    expect(plain(promotionBillCondition({ min_bill_vnd: 100_000 }))).toBe("Bill từ 100.000 ₫");
    expect(plain(promotionBillCondition({ max_bill_vnd: 300_000 }))).toBe("Bill đến 300.000 ₫");
    expect(promotionBillCondition(happyHour)).toBe("Mọi bill");
  });

  it("describes the discount cap", () => {
    expect(plain(promotionCap(bigBill))).toBe("Giảm tối đa 50.000 ₫");
    expect(promotionCap(happyHour)).toBeNull();
  });
});

describe("groupWindows", () => {
  it("groups windows with the same hours across weekdays, earliest weekday first", () => {
    expect(
      groupWindows([
        { weekday: 7, start_minute: 1080, end_minute: 1440 },
        { weekday: 5, start_minute: 660, end_minute: 900 },
        { weekday: 3, start_minute: 660, end_minute: 900 },
      ]),
    ).toEqual([
      { weekdays: [3, 5], startMinute: 660, endMinute: 900 },
      { weekdays: [7], startMinute: 1080, endMinute: 1440 },
    ]);
  });

  it("formats hours, with a full day in words", () => {
    expect(formatWindowHours({ weekdays: [3], startMinute: 660, endMinute: 900 })).toBe("11:00–15:00");
    expect(formatWindowHours({ weekdays: [7], startMinute: 1080, endMinute: 1440 })).toBe("18:00–24:00");
    expect(formatWindowHours({ weekdays: [7], startMinute: 0, endMinute: 1440 })).toBe("Cả ngày");
  });
});

describe("promotion helpers", () => {
  it("formats percent and fixed values", () => {
    expect(formatPromotionValue(happyHour)).toBe("-20%");
    expect(formatPromotionValue({ kind: "FIXED", value: 15_000 })).toBe("-15.000\u00a0₫");
  });

  it("formats date ranges, naming the year once when both ends share it", () => {
    expect(formatDateRange({ starts_on: "2027-01-01", ends_on: "2027-01-31" })).toBe("01/01 – 31/01/2027");
    expect(formatDateRange({ starts_on: "2026-12-01", ends_on: "2027-01-31" })).toBe("01/12/2026 – 31/01/2027");
    expect(formatDateRange({ starts_on: "2027-01-01" })).toBe("Từ 01/01/2027");
    expect(formatDateRange({ ends_on: "2027-01-31" })).toBe("Đến 31/01/2027");
    expect(formatDateRange({})).toBe("");
  });

  it("maps every campaign status to Vietnamese", () => {
    expect(CAMPAIGN_STATUS_LABELS).toEqual({
      UPCOMING: "Sắp chạy",
      RUNNING: "Đang chạy",
      ENDED: "Đã kết thúc",
      DISABLED: "Đang tắt",
      ARCHIVED: "Đã lưu trữ",
    });
  });
});
