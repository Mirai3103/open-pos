import { describe, expect, it } from "bun:test";
import {
  formatPreparationUnitStatus,
  formatRejectionReason,
  formatSurchargeVND,
  formatTimeHHMM,
  formatVND,
} from "./format";

describe("format helpers", () => {
  it("formats whole VND amounts cleanly without trailing non-breaking space", () => {
    expect(formatVND(45_000)).toBe("45.000đ");
    expect(formatVND(1_250_000)).toBe("1.250.000đ");
    expect(formatVND(0)).toBe("0đ");
  });

  it("formats modifier surcharges", () => {
    expect(formatSurchargeVND(8_000)).toBe("+8.000đ");
    expect(formatSurchargeVND(0)).toBe("");
  });

  it("formats HH:MM timestamps and handles invalid dates", () => {
    expect(formatTimeHHMM(new Date(2026, 11, 13, 14, 5))).toBe("14:05");
    expect(formatTimeHHMM("not-a-date")).toBe("");
  });

  it("maps preparation unit statuses to Vietnamese guest labels", () => {
    expect(formatPreparationUnitStatus("QUEUED")).toBe("Chờ pha chế");
    expect(formatPreparationUnitStatus("IN_PREPARATION")).toBe("Đang pha chế");
    expect(formatPreparationUnitStatus("READY")).toBe("Sẵn sàng");
    expect(formatPreparationUnitStatus("FULFILLED")).toBe("Đã phục vụ");
  });

  it("maps rejection reason codes to Vietnamese guest labels", () => {
    expect(formatRejectionReason("GUEST_CHANGED_MIND")).toBe("Khách đổi ý");
    expect(formatRejectionReason("ITEM_UNAVAILABLE")).toBe("Hết nguyên liệu");
    expect(formatRejectionReason("WRONG_TABLE")).toBe("Đặt nhầm bàn");
    expect(formatRejectionReason("OTHER", "Quán hết đá viên")).toBe("Quán hết đá viên");
    expect(formatRejectionReason("OTHER", "")).toBe("Khác");
  });
});
