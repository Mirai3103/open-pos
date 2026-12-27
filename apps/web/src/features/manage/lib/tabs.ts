import {
  AlertTriangle,
  ArrowLeftRight,
  BarChart3,
  Calculator,
  Clock,
  Coffee,
  PackageX,
  Percent,
  Settings,
  ShieldAlert,
  ShoppingCart,
  Store,
  TrendingUp,
  Users,
  Utensils,
  Warehouse,
  Wheat,
  type LucideIcon,
} from "lucide-react";
import { INVENTORY_FEATURE } from "@/features/store-features/lib/store-features";

export type ManageGroup = "Báo cáo" | "Thực đơn" | "Kho" | "Quán";

/** Sidebar order. */
const GROUPS: readonly ManageGroup[] = ["Thực đơn", "Kho", "Báo cáo", "Quán"];

export interface ManageTab {
  to:
    | "/manage/reports"
    | "/manage/reports/products"
    | "/manage/reports/shifts"
    | "/manage/reports/operations"
    | "/manage/reports/promotions"
    | "/manage/reports/stock-movement"
    | "/manage/reports/gross-profit"
    | "/manage/reports/purchasing"
    | "/manage/reports/shrinkage"
    | "/manage/availability"
    | "/manage/catalog"
    | "/manage/promotions"
    | "/manage/staff"
    | "/manage/store"
    | "/manage/ingredients"
    | "/manage/stock"
    | "/manage/recipes"
    | "/manage/settings";
  label: string;
  group: ManageGroup;
  icon: LucideIcon;
  capability: string;
  /** Match only the exact path when highlighting sidebar active state. */
  exact?: boolean;
  /** A Store Feature the tab needs on (spec §8.2); absent means always available. */
  feature?: string;
}

/** Pages that exist and route somewhere. The single source for guards and the sidebar. */
export const MANAGE_TABS: readonly ManageTab[] = [
  {
    to: "/manage/reports",
    label: "Tổng quan & Doanh thu",
    group: "Báo cáo",
    icon: BarChart3,
    capability: "reports.view",
    exact: true,
  },
  {
    to: "/manage/reports/products",
    label: "Thực đơn & Món bán",
    group: "Báo cáo",
    icon: Coffee,
    capability: "reports.view",
  },
  {
    to: "/manage/reports/shifts",
    label: "Ca làm việc & Đối soát",
    group: "Báo cáo",
    icon: Clock,
    capability: "reports.view",
  },
  {
    to: "/manage/reports/operations",
    label: "Vận hành & Thất thoát",
    group: "Báo cáo",
    icon: ShieldAlert,
    capability: "reports.view",
  },
  {
    to: "/manage/reports/promotions",
    label: "Khuyến mãi",
    group: "Báo cáo",
    icon: Percent,
    capability: "reports.view",
  },
  {
    to: "/manage/reports/stock-movement",
    label: "Nhập – Xuất – Tồn",
    group: "Báo cáo",
    icon: ArrowLeftRight,
    capability: "inventory.view_costs",
    feature: INVENTORY_FEATURE,
  },
  {
    to: "/manage/reports/gross-profit",
    label: "Lãi gộp & Giá vốn",
    group: "Báo cáo",
    icon: TrendingUp,
    capability: "inventory.view_costs",
    feature: INVENTORY_FEATURE,
  },
  {
    to: "/manage/reports/purchasing",
    label: "Chi phí nhập hàng",
    group: "Báo cáo",
    icon: ShoppingCart,
    capability: "inventory.view_costs",
    feature: INVENTORY_FEATURE,
  },
  {
    to: "/manage/reports/shrinkage",
    label: "Hao hụt & Kiểm kê",
    group: "Báo cáo",
    icon: AlertTriangle,
    capability: "inventory.view_costs",
    feature: INVENTORY_FEATURE,
  },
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
    to: "/manage/promotions",
    label: "Khuyến mãi",
    group: "Thực đơn",
    icon: Percent,
    capability: "promotions.administer",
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
export const MANAGE_CAPABILITIES: readonly string[] = Array.from(
  new Set(MANAGE_TABS.filter((t) => !t.feature).map((t) => t.capability)),
);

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
  const exact = MANAGE_TABS.find((t) => pathname === t.to);
  if (exact) return exact.label;
  const prefix = MANAGE_TABS.filter((t) => pathname.startsWith(`${t.to}/`)).sort(
    (a, b) => b.to.length - a.to.length,
  )[0];
  return prefix?.label ?? "Quản lý";
}

/** Where Quản lý leads out to. Without the sales header this is the only way back. */
export function manageExit(held: readonly string[]): { to: "/" | "/kds"; label: string; hotkey?: "F1" } | null {
  if (held.includes("sales.operate")) return { to: "/", label: "Về Quầy thu ngân", hotkey: "F1" };
  if (held.includes("preparation.operate")) return { to: "/kds", label: "Về Bếp KDS" };
  return null;
}
