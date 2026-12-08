import { Calculator, PackageX, Store, Users, Utensils, Warehouse, Wheat, type LucideIcon } from "lucide-react";
import { INVENTORY_FEATURE } from "@/features/store-features/lib/store-features";

export interface ManageTab {
  to: "/manage/availability" | "/manage/catalog" | "/manage/staff" | "/manage/ingredients" | "/manage/stock" | "/manage/recipes";
  label: string;
  icon: LucideIcon;
  capability: string;
  /** A Store Feature the tab needs on (spec §8.2); absent means always available. */
  feature?: string;
}

/** Tabs that exist and route somewhere. The single source for guards and the tab bar. */
export const MANAGE_TABS: readonly ManageTab[] = [
  {
    to: "/manage/availability",
    label: "Kho & Món Tạm Hết",
    icon: PackageX,
    capability: "catalog.manage_availability",
  },
  {
    to: "/manage/catalog",
    label: "Quản lý Thực đơn & Topping",
    icon: Utensils,
    capability: "catalog.administer_structure",
  },
  {
    to: "/manage/staff",
    label: "Nhân viên",
    icon: Users,
    capability: "staff.administer",
  },
  {
    to: "/manage/ingredients",
    label: "Nguyên liệu",
    icon: Wheat,
    capability: "inventory.administer",
    feature: INVENTORY_FEATURE,
  },
  {
    to: "/manage/stock",
    label: "Kho",
    icon: Warehouse,
    capability: "inventory.administer",
    feature: INVENTORY_FEATURE,
  },
  {
    to: "/manage/recipes",
    label: "Công thức & Giá vốn",
    icon: Calculator,
    capability: "inventory.view_costs",
    feature: INVENTORY_FEATURE,
  },
];

/**
 * Capabilities that open Quản lý. Feature-gated tabs are left out, so neither
 * the nav nor the Manage index ever depends on a switch that may be off.
 */
export const MANAGE_CAPABILITIES: readonly string[] = MANAGE_TABS.filter((t) => !t.feature).map((t) => t.capability);

export function permittedTabs(held: readonly string[], enabledFeatures: readonly string[] = []): ManageTab[] {
  return MANAGE_TABS.filter((t) => held.includes(t.capability) && (!t.feature || enabledFeatures.includes(t.feature)));
}

/** The Manage index target; gated tabs are never chosen. */
export function firstPermittedTab(held: readonly string[]): ManageTab | null {
  return permittedTabs(held)[0] ?? null;
}

/**
 * Tabs the design shows that later work builds (the store profile, which has
 * no endpoint yet, BA-2). They render disabled so the bar matches the
 * design; they never route and never grant access. Each is shown only to a
 * session that will be able to open it.
 */
export interface PlannedManageTab {
  key: "store";
  label: string;
  icon: LucideIcon;
  capability: string;
}

export const PLANNED_MANAGE_TABS: readonly PlannedManageTab[] = [
  { key: "store", label: "Thông tin Quán & VietQR", icon: Store, capability: "staff.administer" },
];

export function visiblePlannedTabs(held: readonly string[]): PlannedManageTab[] {
  return PLANNED_MANAGE_TABS.filter((t) => held.includes(t.capability));
}

/** Shown on a planned tab's tooltip. */
export const PLANNED_TAB_HINT = "Sắp ra mắt trong bản cập nhật tới";
