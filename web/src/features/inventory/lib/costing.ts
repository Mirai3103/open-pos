import type { InventoryItemCosting, InventoryOptionCosting, InventoryPreparedCosting } from "@/api/generated/models";
import { matchesSearch } from "@/lib/search";
import { formatVND } from "@/lib/utils";
import type { CostStatus } from "./compose";
import type { RecipeOwnerKind } from "./recipe-draft";
import { round2 } from "./units";

/** One costed Menu Item without Sizes, or one Size (spec §7.1). */
export interface CostingRow {
  key: string;
  ownerKind: "menu-item" | "size";
  ownerId: string;
  menuItemId: string;
  itemName: string;
  sizeName: string | null;
  categoryId: string;
  categoryName: string;
  priceVnd: number;
  costVnd: number;
  marginVnd: number;
  marginPct: number | null;
  status: CostStatus;
  itemRecipeIgnored: boolean;
}

export interface CostingItem {
  menuItemId: string;
  itemName: string;
  itemRecipeIgnored: boolean;
  rows: CostingRow[];
}

export interface CostingCategory {
  id: string;
  name: string;
  items: CostingItem[];
}

const toStatus = (s: string | undefined): CostStatus => (s === "COMPLETE" || s === "PARTIAL" ? s : "NONE");

function toCostingRow(r: InventoryItemCosting): CostingRow {
  const sizeId = r.size_id ?? null;
  const menuItemId = r.menu_item_id ?? "";
  return {
    key: sizeId ?? menuItemId,
    ownerKind: sizeId ? "size" : "menu-item",
    ownerId: sizeId ?? menuItemId,
    menuItemId,
    itemName: r.item_name ?? "",
    sizeName: r.size_name ?? null,
    categoryId: r.category_id ?? "",
    categoryName: r.category_name ?? "",
    priceVnd: r.price_vnd ?? 0,
    costVnd: r.cost_vnd ?? 0,
    marginVnd: r.margin_vnd ?? 0,
    marginPct: typeof r.margin_pct === "number" ? r.margin_pct : null,
    status: toStatus(r.cost_status),
    itemRecipeIgnored: r.item_recipe_ignored === true,
  };
}

/** Category → Menu Item → rows, in the order the server lists them. */
export function toCostingCategories(items: InventoryItemCosting[] | null | undefined): CostingCategory[] {
  const categories: CostingCategory[] = [];
  const byCategory = new Map<string, CostingCategory>();
  const byItem = new Map<string, CostingItem>();
  for (const raw of items ?? []) {
    const row = toCostingRow(raw);
    let category = byCategory.get(row.categoryId);
    if (!category) {
      category = { id: row.categoryId, name: row.categoryName, items: [] };
      byCategory.set(row.categoryId, category);
      categories.push(category);
    }
    let item = byItem.get(row.menuItemId);
    if (!item) {
      item = { menuItemId: row.menuItemId, itemName: row.itemName, itemRecipeIgnored: false, rows: [] };
      byItem.set(row.menuItemId, item);
      category.items.push(item);
    }
    item.itemRecipeIgnored ||= row.itemRecipeIgnored;
    item.rows.push(row);
  }
  return categories;
}

export function filterCosting(categories: readonly CostingCategory[], query: string): CostingCategory[] {
  return categories
    .map((c) => ({ ...c, items: c.items.filter((i) => matchesSearch(query, i.itemName, c.name)) }))
    .filter((c) => c.items.length > 0);
}

export interface StatusBadge {
  label: string;
  tone: "destructive" | "warning";
}

export function statusBadge(status: CostStatus): StatusBadge | null {
  if (status === "NONE") return { label: "Chưa có công thức", tone: "destructive" };
  if (status === "PARTIAL") return { label: "Thiếu giá NL", tone: "warning" };
  return null;
}

export interface OptionRow {
  id: string;
  name: string;
  groupId: string;
  groupName: string;
  surchargeVnd: number;
  hasRecipe: boolean;
  costDeltaVnd: number;
  complete: boolean;
  pricedWithoutRecipe: boolean;
}

export interface OptionGroup {
  id: string;
  name: string;
  options: OptionRow[];
}

export function toOptionGroups(options: InventoryOptionCosting[] | null | undefined): OptionGroup[] {
  const groups: OptionGroup[] = [];
  const byId = new Map<string, OptionGroup>();
  for (const o of options ?? []) {
    const groupId = o.group_id ?? "";
    let group = byId.get(groupId);
    if (!group) {
      group = { id: groupId, name: o.group_name ?? "", options: [] };
      byId.set(groupId, group);
      groups.push(group);
    }
    group.options.push({
      id: o.modifier_option_id ?? "",
      name: o.option_name ?? "",
      groupId,
      groupName: group.name,
      surchargeVnd: o.surcharge_vnd ?? 0,
      hasRecipe: o.has_recipe === true,
      costDeltaVnd: o.cost_delta_vnd ?? 0,
      complete: o.complete !== false,
      pricedWithoutRecipe: o.priced_without_recipe === true,
    });
  }
  return groups;
}

/** An Option's state: a priced Option with no Recipe is flagged (spec §7.1). */
export function optionBadge(o: OptionRow): StatusBadge | null {
  if (o.pricedWithoutRecipe) return { label: "Có phụ thu nhưng chưa có công thức", tone: "warning" };
  if (o.hasRecipe && !o.complete) return { label: "Thiếu giá NL", tone: "warning" };
  return null;
}

export interface PreparedRow {
  id: string;
  name: string;
  stockUnit: string;
  costPerStockUnit: number | null;
}

export function toPreparedRows(list: InventoryPreparedCosting[] | null | undefined): PreparedRow[] {
  return (list ?? []).map((p) => ({
    id: p.ingredient_id ?? "",
    name: p.name ?? "",
    stockUnit: p.stock_unit ?? "g",
    costPerStockUnit: typeof p.cost_per_stock_unit === "number" ? p.cost_per_stock_unit : null,
  }));
}

export interface CostingSummary {
  rows: number;
  noRecipe: number;
  missingCost: number;
  pricedWithoutRecipe: number;
}

export function summarizeCosting(categories: readonly CostingCategory[], groups: readonly OptionGroup[]): CostingSummary {
  const rows = categories.flatMap((c) => c.items.flatMap((i) => i.rows));
  return {
    rows: rows.length,
    noRecipe: rows.filter((r) => r.status === "NONE").length,
    missingCost: rows.filter((r) => r.status === "PARTIAL").length,
    pricedWithoutRecipe: groups.flatMap((g) => g.options).filter((o) => o.pricedWithoutRecipe).length,
  };
}

/** As marginPct on the server: null when there is no price. */
export function marginPct(price: number, cost: number): number | null {
  if (price <= 0) return null;
  return round2(((price - cost) / price) * 100);
}

const pctFormat = new Intl.NumberFormat("vi-VN", { maximumFractionDigits: 1 });

export function formatPct(pct: number | null): string {
  return pct === null ? "—" : `${pctFormat.format(pct)}%`;
}

export function formatSignedVND(n: number): string {
  return n > 0 ? `+${formatVND(n)}` : formatVND(n);
}

export interface CopySource {
  label: string;
  ownerKind: RecipeOwnerKind;
  ownerId: string;
}

/** What the recipe editor opens on. */
export interface RecipeTarget {
  ownerKind: RecipeOwnerKind;
  ownerId: string;
  title: string;
  subtitle: string;
  mode: "base" | "delta";
  /** The selling price, or an Option's surcharge. */
  priceVnd: number;
  copySources: CopySource[];
}

/**
 * A Size's own name without a leading "Size ". Seeded Sizes are already named
 * "Size S", so prefixing one again would read "Size Size S" (spec §7.1).
 */
export function bareSizeName(sizeName: string): string {
  return sizeName.replace(/^size\s+/i, "");
}

/**
 * The "Sao chép từ size …" sources (spec §8.2): sibling Sizes that already
 * have a Recipe, plus the item's ignored Recipe so it can be moved to its
 * Sizes (spec §3.4).
 */
export function targetForRow(item: CostingItem, row: CostingRow): RecipeTarget {
  const copySources: CopySource[] = item.rows
    .filter((r) => r.ownerId !== row.ownerId && r.ownerKind === "size" && r.status !== "NONE")
    .map((r) => ({ label: `Sao chép từ size ${bareSizeName(r.sizeName ?? "")}`, ownerKind: "size" as const, ownerId: r.ownerId }));
  if (row.ownerKind === "size" && item.itemRecipeIgnored) {
    copySources.push({ label: "Sao chép từ công thức cũ của món", ownerKind: "menu-item", ownerId: item.menuItemId });
  }
  return {
    ownerKind: row.ownerKind,
    ownerId: row.ownerId,
    title: row.sizeName ? `${item.itemName} · ${row.sizeName}` : item.itemName,
    subtitle: row.categoryName,
    mode: "base",
    priceVnd: row.priceVnd,
    copySources,
  };
}

export function targetForOption(o: OptionRow): RecipeTarget {
  return {
    ownerKind: "modifier-option",
    ownerId: o.id,
    title: o.name,
    subtitle: `Nhóm ${o.groupName}: cộng hoặc bớt so với công thức của món, áp dụng cho mọi size.`,
    mode: "delta",
    priceVnd: o.surchargeVnd,
    copySources: [],
  };
}
