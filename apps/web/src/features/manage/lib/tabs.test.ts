import { describe, expect, it } from "bun:test";
import { MANAGE_CAPABILITIES, activeTabLabel, firstPermittedTab, groupTabs, manageExit, permittedTabs } from "./tabs";

const MANAGER = ["reports.view", "catalog.manage_availability", "catalog.administer_structure", "staff.administer", "sales.operate"];

describe("manage tabs", () => {
  it("lists availability for anyone who manages availability", () => {
    expect(firstPermittedTab(["catalog.manage_availability"])?.to).toBe("/manage/availability");
    expect(permittedTabs(["catalog.manage_availability"]).map((t) => t.label)).toEqual(["Món tạm hết"]);
  });

  it("gives reports.view all five report tabs and lands on /manage/reports first", () => {
    const tabs = permittedTabs(["reports.view"]);
    expect(tabs.map((t) => ({ to: t.to, label: t.label, group: t.group }))).toEqual([
      { to: "/manage/reports", label: "Tổng quan & Doanh thu", group: "Báo cáo" },
      { to: "/manage/reports/products", label: "Thực đơn & Món bán", group: "Báo cáo" },
      { to: "/manage/reports/shifts", label: "Ca làm việc & Đối soát", group: "Báo cáo" },
      { to: "/manage/reports/operations", label: "Vận hành & Thất thoát", group: "Báo cáo" },
      { to: "/manage/reports/promotions", label: "Khuyến mãi", group: "Báo cáo" },
    ]);
    expect(firstPermittedTab(["reports.view"])?.to).toBe("/manage/reports");
  });

  it("gives a manager the report tabs plus the three core manage tabs", () => {
    expect(permittedTabs(MANAGER).map((t) => t.to)).toEqual([
      "/manage/reports",
      "/manage/reports/products",
      "/manage/reports/shifts",
      "/manage/reports/operations",
      "/manage/reports/promotions",
      "/manage/availability",
      "/manage/catalog",
      "/manage/staff",
    ]);
    expect(firstPermittedTab(MANAGER)?.to).toBe("/manage/reports");
  });

  it("gives a cashier or barista no report or staff tab", () => {
    const tabs = permittedTabs(["catalog.manage_availability", "sales.operate"]).map((t) => t.to);
    expect(tabs).not.toContain("/manage/staff");
    expect(tabs).not.toContain("/manage/reports");
  });

  it("has no tab for a session without a manage capability", () => {
    expect(firstPermittedTab(["sales.operate"])).toBeNull();
  });

  it("exposes every unique routable tab capability for the layout guard", () => {
    expect(MANAGE_CAPABILITIES).toEqual([
      "reports.view",
      "catalog.manage_availability",
      "catalog.administer_structure",
      "promotions.administer",
      "staff.administer",
      "store.administer",
      "features.administer",
    ]);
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
      "/manage/reports",
      "/manage/reports/products",
      "/manage/reports/shifts",
      "/manage/reports/operations",
      "/manage/reports/promotions",
      "/manage/reports/stock-movement",
      "/manage/reports/gross-profit",
      "/manage/reports/purchasing",
      "/manage/reports/shrinkage",
      "/manage/availability",
      "/manage/catalog",
      "/manage/ingredients",
      "/manage/stock",
      "/manage/recipes",
      "/manage/staff",
    ]);
    expect(permittedTabs([...MANAGER, "inventory.view_costs"]).map((t) => t.to)).not.toContain("/manage/recipes");
  });

  it("hides all inventory report tabs when the inventory feature is off and groups them under Báo cáo when on", () => {
    const offTabs = permittedTabs(["reports.view", "inventory.view_costs"], []).map((t) => t.to);
    expect(offTabs).not.toContain("/manage/reports/stock-movement");
    expect(offTabs).not.toContain("/manage/reports/gross-profit");
    expect(offTabs).not.toContain("/manage/reports/purchasing");
    expect(offTabs).not.toContain("/manage/reports/shrinkage");

    const groups = groupTabs(permittedTabs(["reports.view", "inventory.view_costs"], ["inventory"]));
    const reportsGroup = groups.find((g) => g.group === "Báo cáo");
    expect(reportsGroup?.tabs.map((t) => t.to)).toEqual([
      "/manage/reports",
      "/manage/reports/products",
      "/manage/reports/shifts",
      "/manage/reports/operations",
      "/manage/reports/promotions",
      "/manage/reports/stock-movement",
      "/manage/reports/gross-profit",
      "/manage/reports/purchasing",
      "/manage/reports/shrinkage",
    ]);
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
    expect(groupTabs(permittedTabs(MANAGER)).map((g) => g.group)).toEqual(["Thực đơn", "Báo cáo", "Quán"]);
    expect(groupTabs(permittedTabs(["catalog.manage_availability"])).map((g) => g.group)).toEqual(["Thực đơn"]);
    expect(groupTabs(permittedTabs(["reports.view"])).map((g) => g.group)).toEqual(["Báo cáo"]);
  });

  it("puts Báo cáo right below Kho when the feature is on", () => {
    const groups = groupTabs(permittedTabs([...MANAGER, "inventory.administer"], ["inventory"]));
    expect(groups.map((g) => g.group)).toEqual(["Thực đơn", "Kho", "Báo cáo", "Quán"]);
  });
});

describe("page title", () => {
  it("names the current page with exact-match priority over parent prefixes", () => {
    expect(activeTabLabel("/manage/reports")).toBe("Tổng quan & Doanh thu");
    expect(activeTabLabel("/manage/reports/products")).toBe("Thực đơn & Món bán");
    expect(activeTabLabel("/manage/reports/shifts")).toBe("Ca làm việc & Đối soát");
    expect(activeTabLabel("/manage/reports/shifts/shift-123")).toBe("Ca làm việc & Đối soát");
    expect(activeTabLabel("/manage/reports/operations")).toBe("Vận hành & Thất thoát");
    expect(activeTabLabel("/manage/reports/promotions")).toBe("Khuyến mãi");
    expect(activeTabLabel("/manage/reports/stock-movement")).toBe("Nhập – Xuất – Tồn");
    expect(activeTabLabel("/manage/reports/gross-profit")).toBe("Lãi gộp & Giá vốn");
    expect(activeTabLabel("/manage/reports/purchasing")).toBe("Chi phí nhập hàng");
    expect(activeTabLabel("/manage/reports/shrinkage")).toBe("Hao hụt & Kiểm kê");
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

describe("promotions tab", () => {
  it("shows Khuyến mãi under Thực đơn to whoever administers promotions", () => {
    const groups = groupTabs(permittedTabs([...MANAGER, "promotions.administer"]));
    expect(groups.find((g) => g.group === "Thực đơn")?.tabs.map((t) => ({ to: t.to, label: t.label }))).toEqual([
      { to: "/manage/availability", label: "Món tạm hết" },
      { to: "/manage/catalog", label: "Thực đơn & Topping" },
      { to: "/manage/promotions", label: "Khuyến mãi" },
    ]);
    expect(activeTabLabel("/manage/promotions")).toBe("Khuyến mãi");
  });

  it("hides Khuyến mãi from staff without promotions.administer", () => {
    expect(permittedTabs(MANAGER).map((t) => t.to)).not.toContain("/manage/promotions");
  });
});
