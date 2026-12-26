import { describe, expect, it } from "bun:test";
import { MANAGE_CAPABILITIES, activeTabLabel, firstPermittedTab, groupTabs, manageExit, permittedTabs } from "./tabs";

const MANAGER = ["catalog.manage_availability", "catalog.administer_structure", "staff.administer", "sales.operate"];

describe("manage tabs", () => {
  it("lists availability for anyone who manages availability", () => {
    expect(firstPermittedTab(["catalog.manage_availability"])?.to).toBe("/manage/availability");
    expect(permittedTabs(["catalog.manage_availability"]).map((t) => t.label)).toEqual(["Món tạm hết"]);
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
    expect(MANAGE_CAPABILITIES).toEqual(["catalog.manage_availability", "catalog.administer_structure", "staff.administer", "store.administer", "features.administer"]);
  });
});

describe("store tab", () => {
  it("shows Thông tin Quán & VietQR to whoever administers the store", () => {
    expect(permittedTabs([...MANAGER, "store.administer"]).map((t) => t.to)).toContain("/manage/store");
  });

  it("shows a barista or cashier no store tab", () => {
    expect(permittedTabs(["catalog.manage_availability", "sales.operate"]).map((t) => t.to)).not.toContain("/manage/store");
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
      "/manage/ingredients",
      "/manage/stock",
      "/manage/recipes",
      "/manage/staff",
    ]);
    expect(permittedTabs([...MANAGER, "inventory.view_costs"]).map((t) => t.to)).not.toContain("/manage/recipes");
  });

  it("shows Kho with inventory.administer while the feature is on", () => {
    expect(permittedTabs([...MANAGER, ...INVENTORY]).map((t) => t.to)).not.toContain("/manage/stock");
    expect(permittedTabs([...MANAGER, ...INVENTORY], ["inventory"]).find((t) => t.to === "/manage/stock")?.label).toBe("Tồn kho");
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

describe("sidebar groups", () => {
  it("leaves out a group with nothing in it", () => {
    expect(groupTabs(permittedTabs(MANAGER)).map((g) => g.group)).toEqual(["Thực đơn", "Quán"]);
    expect(groupTabs(permittedTabs(["catalog.manage_availability"])).map((g) => g.group)).toEqual(["Thực đơn"]);
  });

  it("puts Kho between Thực đơn and Quán when the feature is on", () => {
    const groups = groupTabs(permittedTabs([...MANAGER, "inventory.administer"], ["inventory"]));
    expect(groups.map((g) => g.group)).toEqual(["Thực đơn", "Kho", "Quán"]);
  });
});

describe("page title", () => {
  it("names the current page, sub-paths included", () => {
    expect(activeTabLabel("/manage/stock")).toBe("Tồn kho");
    expect(activeTabLabel("/manage/stock/abc")).toBe("Tồn kho");
    expect(activeTabLabel("/manage")).toBe("Quản lý");
  });
});

describe("way out of Quản lý", () => {
  it("sends a seller to the counter with F1", () => {
    expect(manageExit(["sales.operate", "preparation.operate"])).toEqual({ to: "/", label: "Về Quầy thu ngân", hotkey: "F1" });
  });

  it("sends a barista to the KDS", () => {
    expect(manageExit(["catalog.manage_availability", "preparation.operate"])).toEqual({ to: "/kds", label: "Về Bếp KDS" });
  });

  it("offers nothing to a session with neither", () => {
    expect(manageExit(["catalog.manage_availability"])).toBeNull();
  });
});

describe("settings tab", () => {
  it("shows Cài đặt under Quán to whoever administers features", () => {
    const groups = groupTabs(permittedTabs([...MANAGER, "features.administer"]));
    expect(groups.find((g) => g.group === "Quán")?.tabs.map((t) => t.label)).toContain("Cài đặt");
    expect(activeTabLabel("/manage/settings")).toBe("Cài đặt");
  });

  it("shows a barista or cashier no settings tab", () => {
    expect(permittedTabs(["catalog.manage_availability", "sales.operate"]).map((t) => t.to)).not.toContain("/manage/settings");
  });
});
