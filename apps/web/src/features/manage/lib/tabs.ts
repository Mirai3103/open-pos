import { Calculator, PackageX, Settings, Store, Users, Utensils, Warehouse, Wheat, type LucideIcon } from "lucide-react";
import { INVENTORY_FEATURE } from "@/features/store-features/lib/store-features";

export type ManageGroup = "Thực đơn" | "Kho" | "Quán";

/** Sidebar order. */
const GROUPS: readonly ManageGroup[] = ["Thực đơn", "Kho", "Quán"];

export interface ManageTab {
  to: "/manage/availability" | "/manage/catalog" | "/manage/staff" | "/manage/store" | "/manage/ingredients" | "/manage/stock" | "/manage/recipes" | "/manage/settings";
  label: string;
  group: ManageGroup;
  icon: LucideIcon;
  capability: string;
  /** A Store Feature the tab needs on (spec §8.2); absent means always available. */
  feature?: string;
}

/** Pages that exist and route somewhere. The single source for guards and the sidebar. */
export const MANAGE_TABS: readonly ManageTab[] = [
  {
    to: "/manage/availability",
    label: "Món tạm hết",
    group: "Thực đơn",
    icon: PackageX,
    capability: "catalog.manage_availability",
  },
  {
    to: "/manage/catalog",
    label: "Thực đơn & Topping",
    group: "Thực đơn",
    icon: Utensils,
    capability: "catalog.administer_structure",
  },
  {
    to: "/manage/ingredients",
    label: "Nguyên liệu",
    group: "Kho",
    icon: Wheat,
    capability: "inventory.administer",
    feature: INVENTORY_FEATURE,
  },
  {
    to: "/manage/stock",
    label: "Tồn kho",
    group: "Kho",
    icon: Warehouse,
    capability: "inventory.administer",
    feature: INVENTORY_FEATURE,
  },
  {
    to: "/manage/recipes",
    label: "Công thức & Giá vốn",
    group: "Kho",
    icon: Calculator,
    capability: "inventory.view_costs",
    feature: INVENTORY_FEATURE,
  },
  {
    to: "/manage/staff",
    label: "Nhân viên",
    group: "Quán",
    icon: Users,
    capability: "staff.administer",
  },
  {
    to: "/manage/store",
    label: "Thông tin Quán & VietQR",
    group: "Quán",
    icon: Store,
    capability: "store.administer",
  },
  {
    to: "/manage/settings",
    label: "Cài đặt",
    group: "Quán",
    icon: Settings,
    capability: "features.administer",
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

/** The permitted tabs by group; a group with nothing in it is left out. */
export function groupTabs(tabs: readonly ManageTab[]): { group: ManageGroup; tabs: ManageTab[] }[] {
  return GROUPS.map((group) => ({ group, tabs: tabs.filter((t) => t.group === group) })).filter((g) => g.tabs.length > 0);
}

export function activeTabLabel(pathname: string): string {
  const tab = MANAGE_TABS.find((t) => pathname === t.to || pathname.startsWith(`${t.to}/`));
  return tab?.label ?? "Quản lý";
}

/** Where Quản lý leads out to. Without the sales header this is the only way back. */
export function manageExit(held: readonly string[]): { to: "/" | "/kds"; label: string; hotkey?: "F1" } | null {
  if (held.includes("sales.operate")) return { to: "/", label: "Về Quầy thu ngân", hotkey: "F1" };
  if (held.includes("preparation.operate")) return { to: "/kds", label: "Về Bếp KDS" };
  return null;
}
