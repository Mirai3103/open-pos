import { describe, expect, it } from "bun:test";
import type { PromotionsPromotionResponse } from "@/api/generated/models";
import {
  CAMPAIGN_STATUS_LABELS,
  formatCampaignDates,
  formatPromotionValue,
  promotionSummary,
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

describe("promotionSummary", () => {
  it("formats item promotion with weekday window", () => {
    expect(promotionSummary(happyHour)).toBe("Món · T4 11:00–15:00");
  });

  it("formats bill promotion with range and cap", () => {
    expect(promotionSummary(bigBill)).toBe("Bill · 150.000–500.000, tối đa 50.000");
  });

  it("groups matching windows across multiple weekdays and formats 24:00 and CN", () => {
    const promo: PromotionsPromotionResponse = {
      scope: "ITEM",
      kind: "FIXED",
      value: 10_000,
      windows: [
        { weekday: 7, start_minute: 1080, end_minute: 1440 },
        { weekday: 3, start_minute: 660, end_minute: 900 },
        { weekday: 5, start_minute: 660, end_minute: 900 },
      ],
    };
    expect(promotionSummary(promo)).toBe("Món · T4, T6 11:00–15:00, CN 18:00–24:00");
  });

  it("handles min-only, max-only, and cap-only bill rules", () => {
    expect(promotionSummary({ scope: "BILL", kind: "FIXED", value: 15_000, min_bill_vnd: 100_000 })).toBe(
      "Bill · từ 100.000",
    );
    expect(promotionSummary({ scope: "BILL", kind: "FIXED", value: 15_000, max_bill_vnd: 300_000 })).toBe(
      "Bill · đến 300.000",
    );
    expect(promotionSummary({ scope: "BILL", kind: "PERCENT", value: 10, max_discount_vnd: 30_000 })).toBe(
      "Bill · tối đa 30.000",
    );
  });

  it("includes scope only when there are no bill thresholds, cap, or windows", () => {
    expect(promotionSummary({ scope: "ITEM", kind: "PERCENT", value: 15 })).toBe("Món");
  });
});

describe("promotion helpers", () => {
  it("formats percent and fixed values", () => {
    expect(formatPromotionValue(happyHour)).toBe("-20%");
    expect(formatPromotionValue({ kind: "FIXED", value: 15_000 })).toBe("-15.000đ");
  });

  it("formats campaign date ranges", () => {
    expect(formatCampaignDates({ starts_on: "2027-01-01", ends_on: "2027-01-31" })).toBe("01/01 – 31/01");
    expect(formatCampaignDates({ starts_on: "2027-01-01" })).toBe("Từ 01/01");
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
