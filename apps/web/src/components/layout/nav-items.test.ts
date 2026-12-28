import { describe, expect, it } from "bun:test";
import { visibleNavItems } from "./nav-items";

const MANAGER = [
  "catalog.view_prices", "catalog.manage_availability", "catalog.administer_structure", "catalog.change_price",
  "sales.operate", "sales_shift.operate", "preparation.operate", "staff.administer", "audit.inspect", "tables.administer",
];
const CASHIER = ["catalog.view_prices", "catalog.manage_availability", "sales.operate", "sales_shift.operate"];
const BARISTA = ["catalog.manage_availability", "preparation.operate"];

const labels = (held: string[]) => visibleNavItems(held).map((i) => i.label);

describe("visibleNavItems", () => {
  it("shows everything to a manager", () => {
    expect(labels(MANAGER)).toEqual([
      "Bán hàng",
      "Sơ đồ bàn",
      "Đơn đang chờ",
      "Bếp KDS",
      "Ca làm việc",
      "Lịch sử",
      "Quản lý",
      "Cài đặt",
    ]);
  });

  it("hides the kitchen from a cashier", () => {
    expect(labels(CASHIER)).toEqual([
      "Bán hàng",
      "Sơ đồ bàn",
      "Đơn đang chờ",
      "Ca làm việc",
      "Lịch sử",
      "Quản lý",
      "Cài đặt",
    ]);
  });

  it("gives a barista the kitchen, manage, and settings, and no history", () => {
    expect(labels(BARISTA)).toEqual(["Bếp KDS", "Quản lý", "Cài đặt"]);
  });

  it("includes both /orders and /kds when kds is true or undefined, and hides /kds when kds is false", () => {
    const both = ["sales.operate", "preparation.operate"];
    expect(visibleNavItems(both, { kds: true }).map((i) => i.to)).toContain("/orders");
    expect(visibleNavItems(both, { kds: true }).map((i) => i.to)).toContain("/kds");
    expect(visibleNavItems(both, { kds: false }).map((i) => i.to)).toContain("/orders");
    expect(visibleNavItems(both, { kds: false }).map((i) => i.to)).not.toContain("/kds");
    expect(visibleNavItems(both, undefined).map((i) => i.to)).toContain("/orders");
    expect(visibleNavItems(both, undefined).map((i) => i.to)).toContain("/kds");
  });
});
