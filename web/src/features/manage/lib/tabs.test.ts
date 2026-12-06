import { describe, expect, it } from "bun:test";
import { MANAGE_CAPABILITIES, firstPermittedTab, permittedTabs, visiblePlannedTabs } from "./tabs";

const MANAGER = ["catalog.manage_availability", "catalog.administer_structure", "staff.administer", "sales.operate"];

describe("manage tabs", () => {
  it("lists availability for anyone who manages availability", () => {
    expect(firstPermittedTab(["catalog.manage_availability"])?.to).toBe("/manage/availability");
    expect(permittedTabs(["catalog.manage_availability"]).map((t) => t.label)).toEqual(["Kho & Món Tạm Hết"]);
  });

  it("gives a manager the three routable tabs", () => {
    expect(permittedTabs(MANAGER).map((t) => t.to)).toEqual(["/manage/availability", "/manage/catalog", "/manage/staff"]);
  });

  it("gives a cashier or barista no staff tab", () => {
    expect(permittedTabs(["catalog.manage_availability", "sales.operate"]).map((t) => t.to)).not.toContain("/manage/staff");
  });

  it("has no tab for a session without a manage capability", () => {
    expect(firstPermittedTab(["sales.operate"])).toBeNull();
  });

  it("exposes every routable tab capability for the layout guard", () => {
    expect(MANAGE_CAPABILITIES).toEqual(["catalog.manage_availability", "catalog.administer_structure", "staff.administer"]);
  });
});

describe("planned tabs", () => {
  it("shows a manager the tab still to come", () => {
    expect(visiblePlannedTabs(MANAGER).map((t) => t.label)).toEqual(["Thông tin Quán & VietQR"]);
  });

  it("shows a barista or cashier none of them", () => {
    expect(visiblePlannedTabs(["catalog.manage_availability", "preparation.operate"])).toEqual([]);
    expect(visiblePlannedTabs(["catalog.manage_availability", "sales.operate", "sales_shift.operate"])).toEqual([]);
  });
});

describe("feature-gated tabs", () => {
  const INVENTORY = ["inventory.administer", "inventory.view_costs"];

  it("hides Nguyên liệu while the inventory Store Feature is off", () => {
    expect(permittedTabs([...MANAGER, ...INVENTORY]).map((t) => t.to)).not.toContain("/manage/ingredients");
    expect(permittedTabs([...MANAGER, ...INVENTORY], ["inventory"]).map((t) => t.label)).toContain("Nguyên liệu");
  });

  it("shows Công thức & Giá vốn to whoever can view costs while the feature is on", () => {
    const tabs = permittedTabs([...MANAGER, ...INVENTORY], ["inventory"]);
    expect(tabs.map((t) => t.to)).toEqual([
      "/manage/availability",
      "/manage/catalog",
      "/manage/staff",
      "/manage/ingredients",
      "/manage/stock",
      "/manage/recipes",
    ]);
    expect(permittedTabs([...MANAGER, "inventory.view_costs"]).map((t) => t.to)).not.toContain("/manage/recipes");
  });

  it("shows Kho with inventory.administer while the feature is on", () => {
    expect(permittedTabs([...MANAGER, ...INVENTORY]).map((t) => t.to)).not.toContain("/manage/stock");
    expect(permittedTabs([...MANAGER, ...INVENTORY], ["inventory"]).find((t) => t.to === "/manage/stock")?.label).toBe("Kho");
    expect(permittedTabs([...MANAGER, "inventory.view_costs"], ["inventory"]).map((t) => t.to)).not.toContain("/manage/stock");
  });

  it("needs the capability as well as the feature", () => {
    expect(permittedTabs(MANAGER, ["inventory"]).map((t) => t.to)).not.toContain("/manage/ingredients");
  });

  it("never lets the Manage index or the nav depend on a gated tab", () => {
    expect(firstPermittedTab(INVENTORY)).toBeNull();
    expect(MANAGE_CAPABILITIES).not.toContain("inventory.administer");
  });
});
