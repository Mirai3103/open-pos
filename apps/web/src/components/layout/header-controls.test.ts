import { describe, expect, it } from "bun:test";
import { collapsesInactiveTabs, initialsOf, salesHeaderControls, shiftStatusLabel } from "./header-controls";

describe("header controls", () => {
  it("offers sales controls only to sessions that can sell, and Đơn chờ only on the sales screen", () => {
    expect(salesHeaderControls(["sales.operate"], "/")).toEqual({ showShift: true, showPendingOrders: true });
    expect(salesHeaderControls(["sales.operate"], "/tables")).toEqual({ showShift: true, showPendingOrders: false });
    expect(salesHeaderControls(["preparation.operate"], "/")).toEqual({ showShift: false, showPendingOrders: false });
  });

  it("names the shift state and stays silent when it is unknown", () => {
    expect(shiftStatusLabel({ state: "OPEN" }, false, false)).toBe("Đã mở ca");
    expect(shiftStatusLabel(null, false, false)).toBe("Chưa mở ca");
    expect(shiftStatusLabel({ state: "CLOSED" }, false, false)).toBe("Chưa mở ca");
    expect(shiftStatusLabel({ state: "RECONCILING" }, false, false)).toBe("Đang chốt ca");
    expect(shiftStatusLabel(undefined, true, false)).toBeNull();
    expect(shiftStatusLabel(undefined, false, true)).toBeNull();
  });

  it("takes initials from the first and last word", () => {
    expect(initialsOf("Quản lý Demo")).toBe("QD");
    expect(initialsOf("  lan ")).toBe("L");
    expect(initialsOf(null)).toBe("?");
  });

  it("collapses inactive tabs only when there are more than four", () => {
    expect(collapsesInactiveTabs(4)).toBe(false);
    expect(collapsesInactiveTabs(5)).toBe(true);
  });
});
