// apps/web/src/features/catalog/lib/catalog-model.ts
import {
  CatalogUnorderableInfoReason,
  type CatalogManagementItemResponse,
  type CatalogManagementMenuResponse,
  type CatalogManagementModifierGroupResponse,
  type CatalogUnorderableInfo,
} from "@/api/generated/models";
import { getAcronym, normalizeVietnamese } from "@/lib/search";
import { formatVND } from "@/lib/utils";
import { effectiveGroupIds, inheritedGroupIds } from "./item-editor-model";

export type Badge = "BEST_SELLER" | "HOT" | "NEW" | "SIGNATURE" | "CHEF_PICK";

/** Labels from settings.html's badge selector. */
export const BADGE_LABELS: Record<Badge, string> = {
  BEST_SELLER: "Bán chạy",
  HOT: "Món hot",
  NEW: "Mới",
  SIGNATURE: "Đặc trưng",
  CHEF_PICK: "Chef Pick",
};

export const BADGES = Object.keys(BADGE_LABELS) as Badge[];

export type RetireReason = "NO_LONGER_OFFERED" | "MENU_RESTRUCTURE" | "OTHER";

export const RETIRE_REASON_LABELS: Record<RetireReason, string> = {
  NO_LONGER_OFFERED: "Không bán nữa",
  MENU_RESTRUCTURE: "Sắp xếp lại thực đơn",
  OTHER: "Khác",
};

export const RETIRE_REASONS = Object.keys(RETIRE_REASON_LABELS) as RetireReason[];

export interface Retirement {
  reason: RetireReason;
  note: string;
}

export interface CatRetiredGroup {
  id: string;
  name: string;
  min: number;
  max: number;
}

export interface CatItemUnorderable {
  reason: CatalogUnorderableInfoReason;
  groupId: string | null;
  groupName: string | null;
}

export interface CatSize {
  id: string;
  name: string;
  priceVnd: number;
  available: boolean;
}

export interface CatItem {
  id: string;
  categoryId: string;
  name: string;
  code: string | null;
  badge: Badge | null;
  description: string | null;
  imageUrl: string | null;
  /** Set for a single-price item; null when the item is priced by Sizes (ADR-060). */
  priceVnd: number | null;
  available: boolean;
  unorderable: CatItemUnorderable | null;
  sizes: CatSize[];
  directGroupIds: string[];
  excludedGroupIds: string[];
  /** Retired group attachments preserved separately from active picker lists so managers can see and detach them. */
  retiredDirectGroupIds: string[];
  retiredExcludedGroupIds: string[];
}

export interface CatCategory {
  id: string;
  name: string;
  icon: string | null;
  displayOrder: number;
  groupIds: string[];
  /** Retired group attachments preserved separately from active picker lists so managers can see and detach them. */
  retiredGroupIds: string[];
  preparationStationId: string | null;
  stationName: string | null;
  skipKitchenTicket: boolean;
  printLabel: boolean;
}

export interface CatOption {
  id: string;
  name: string;
  surchargeVnd: number;
  available: boolean;
}

export interface CatGroup {
  id: string;
  name: string;
  min: number;
  max: number;
  options: CatOption[];
  defaultOptionIds: string[];
}

export interface CatalogModel {
  categories: CatCategory[];
  items: CatItem[];
  groups: CatGroup[];
  retiredGroups: CatRetiredGroup[];
}

/** A modifier group's direct attachments: what the Batch Linker edits. */
export interface Assignment {
  itemIds: string[];
  categoryIds: string[];
}

export const EMPTY_CATALOG: CatalogModel = { categories: [], items: [], groups: [], retiredGroups: [] };

const VALID_UNORDERABLE_REASONS = new Set<string>(Object.values(CatalogUnorderableInfoReason));

function toBadge(value: string | undefined): Badge | null {
  return value !== undefined && value in BADGE_LABELS ? (value as Badge) : null;
}

function toUnorderable(info: CatalogUnorderableInfo | undefined): CatItemUnorderable | null {
  if (!info?.reason || !VALID_UNORDERABLE_REASONS.has(info.reason)) return null;
  return {
    reason: info.reason,
    groupId: info.group_id ?? null,
    groupName: info.group_name ?? null,
  };
}

function toGroup(g: CatalogManagementModifierGroupResponse): CatGroup {
  const options = (g.options ?? [])
    .filter((o) => !o.retired)
    .map((o) => ({
      id: o.id ?? "",
      name: o.name ?? "",
      surchargeVnd: o.surcharge_vnd ?? 0,
      available: o.available ?? false,
    }));
  const live = new Set(options.map((o) => o.id));
  return {
    id: g.id ?? "",
    name: g.name ?? "",
    min: g.min_selections ?? 0,
    max: g.max_selections ?? 1,
    options,
    defaultOptionIds: (g.default_option_ids ?? []).filter((id) => live.has(id)),
  };
}

function toRetiredGroup(g: CatalogManagementModifierGroupResponse): CatRetiredGroup {
  return {
    id: g.id ?? "",
    name: g.name ?? "",
    min: g.min_selections ?? 0,
    max: g.max_selections ?? 1,
  };
}

function toItem(
  i: CatalogManagementItemResponse,
  keepLive: (ids?: string[]) => string[],
  keepRetired: (ids?: string[]) => string[],
): CatItem {
  return {
    id: i.id ?? "",
    categoryId: i.category_id ?? "",
    name: i.name ?? "",
    code: i.code ?? null,
    badge: toBadge(i.badge),
    description: i.description ?? null,
    imageUrl: i.image_url ?? null,
    priceVnd: i.price_vnd ?? null,
    available: i.available ?? true,
    unorderable: toUnorderable(i.unorderable),
    sizes: (i.sizes ?? [])
      .filter((s) => !s.retired)
      .map((s) => ({ id: s.id ?? "", name: s.name ?? "", priceVnd: s.price_vnd ?? 0, available: s.available ?? false })),
    directGroupIds: keepLive(i.direct_modifier_group_ids),
    excludedGroupIds: keepLive(i.excluded_modifier_group_ids),
    retiredDirectGroupIds: keepRetired(i.direct_modifier_group_ids),
    retiredExcludedGroupIds: keepRetired(i.excluded_modifier_group_ids),
  };
}

/**
 * Flattens the management projection into the non-retired catalog the admin
 * screens edit. Retired categories, items, sizes, and options are dropped,
 * while retired modifier groups and their existing attachments are preserved
 * separately so managers can inspect and detach them without polluting pickers.
 */
export function toCatalogModel(
  menu: CatalogManagementMenuResponse | undefined,
  groups: CatalogManagementModifierGroupResponse[] | undefined,
): CatalogModel {
  const liveGroups = (groups ?? []).filter((g) => !g.retired).map(toGroup);
  const retiredGroupMap = new Map<string, CatRetiredGroup>();
  for (const g of groups ?? []) {
    if (g.retired && g.id) retiredGroupMap.set(g.id, toRetiredGroup(g));
  }
  // Fallback in case a retired group is present on an item projection but omitted from the groups list.
  for (const cat of menu?.categories ?? []) {
    for (const item of cat.items ?? []) {
      for (const g of item.modifier_groups ?? []) {
        if (g.retired && g.id && !retiredGroupMap.has(g.id)) {
          retiredGroupMap.set(g.id, toRetiredGroup(g));
        }
      }
    }
  }
  const retiredGroups = [...retiredGroupMap.values()];
  const liveIds = new Set(liveGroups.map((g) => g.id));
  const retiredIds = new Set(retiredGroupMap.keys());
  const keepLive = (ids?: string[]) => (ids ?? []).filter((id) => liveIds.has(id));
  const keepRetired = (ids?: string[]) => (ids ?? []).filter((id) => retiredIds.has(id));

  const live = (menu?.categories ?? [])
    .filter((c) => !c.retired)
    .map((raw) => ({
      raw,
      category: {
        id: raw.id ?? "",
        name: raw.name ?? "",
        icon: raw.icon ?? null,
        displayOrder: raw.display_order ?? 0,
        groupIds: keepLive(raw.modifier_group_ids),
        retiredGroupIds: keepRetired(raw.modifier_group_ids),
        preparationStationId: raw.preparation_station_id ?? null,
        stationName: raw.station_name ?? null,
        skipKitchenTicket: raw.skip_kitchen_ticket ?? false,
        printLabel: raw.print_label ?? true,
      },
    }));
  live.sort(
    (a, b) =>
      a.category.displayOrder - b.category.displayOrder || a.category.name.localeCompare(b.category.name, "vi"),
  );

  return {
    categories: live.map((l) => l.category),
    items: live.flatMap((l) => (l.raw.items ?? []).filter((i) => !i.retired).map((i) => toItem(i, keepLive, keepRetired))),
    groups: liveGroups,
    retiredGroups,
  };
}

export function displayCode(item: Pick<CatItem, "code" | "name">): string {
  return item.code ?? getAcronym(item.name);
}

export function priceLabel(item: Pick<CatItem, "priceVnd" | "sizes">): string {
  if (item.priceVnd !== null) return formatVND(item.priceVnd);
  const prices = item.sizes.map((s) => s.priceVnd);
  if (prices.length === 0) return "—";
  const lo = Math.min(...prices);
  const hi = Math.max(...prices);
  return lo === hi ? formatVND(lo) : `${formatVND(lo)} – ${formatVND(hi)}`;
}

export function ruleLabel(group: Pick<CatGroup, "min" | "max">): string {
  if (group.max === 1) return group.min >= 1 ? "Chọn 1 · bắt buộc" : "Chọn 1";
  return group.min > 0 ? `Chọn ${group.min}–${group.max}` : `Tối đa ${group.max}`;
}

/** Name matches ignore diacritics; code matches are prefix matches on the shown code. */
export function filterItems(model: CatalogModel, query: string, categoryId: string): CatItem[] {
  const q = normalizeVietnamese(query);
  const compact = q.replace(/\s/g, "");
  return model.items.filter((item) => {
    if (categoryId !== "all" && item.categoryId !== categoryId) return false;
    if (!q) return true;
    return normalizeVietnamese(item.name).includes(q) || displayCode(item).toLowerCase().startsWith(compact);
  });
}

export function currentAssignment(model: CatalogModel, groupId: string): Assignment {
  return {
    itemIds: model.items.filter((i) => i.directGroupIds.includes(groupId)).map((i) => i.id),
    categoryIds: model.categories.filter((c) => c.groupIds.includes(groupId)).map((c) => c.id),
  };
}

/**
 * Active items (in active categories) that would become unorderable if a
 * required Modifier Group were retired, resolved by effective-group rules.
 */
export function requiredItemsAffectedByRetiringGroup(
  model: CatalogModel,
  group: Pick<CatGroup, "id" | "min">,
): CatItem[] {
  if (group.min <= 0) return [];
  return model.items
    .filter((item) =>
      effectiveGroupIds(
        inheritedGroupIds(model.categories, item.categoryId),
        item.directGroupIds,
        item.excludedGroupIds,
      ).includes(group.id),
    )
    .sort((a, b) => a.name.localeCompare(b.name, "vi"));
}

const MAX_SAMPLE_ITEMS = 3;

export function formatGroupRetireWarning(items: readonly Pick<CatItem, "name">[]): string | null {
  const count = items.length;
  if (count === 0) return null;
  if (count <= MAX_SAMPLE_ITEMS) {
    const names = items.map((i) => i.name).join(", ");
    return `Ngừng bán nhóm bắt buộc này sẽ làm ẩn ${count} món khỏi thực đơn bán hàng: ${names}. Bạn vẫn có thể tiếp tục và gỡ nhóm khỏi các món sau.`;
  }
  const sample = items
    .slice(0, MAX_SAMPLE_ITEMS)
    .map((i) => i.name)
    .join(", ");
  return `Ngừng bán nhóm bắt buộc này sẽ làm ẩn ${count} món khỏi thực đơn bán hàng: ${sample} và ${count - MAX_SAMPLE_ITEMS} món khác. Bạn vẫn có thể tiếp tục và gỡ nhóm khỏi các món sau.`;
}

export function itemUnorderableBadgeLabel(u: CatItemUnorderable): string | null {
  const groupName = u.groupName?.trim() || "";
  switch (u.reason) {
    case "ITEM_UNAVAILABLE":
      return "Tạm hết hàng";
    case "NO_SIZE_AVAILABLE":
      return "Hết kích cỡ";
    case "PRICING_INVALID":
      return "Chưa có kích cỡ";
    case "GROUP_RETIRED":
      return groupName ? `Nhóm “${groupName}” đã ngừng bán` : "Nhóm bắt buộc đã ngừng bán";
    case "GROUP_UNSATISFIABLE":
      return groupName ? `Thiếu tùy chọn: ${groupName}` : "Thiếu tùy chọn bắt buộc";
    case "ITEM_RETIRED":
    case "CATEGORY_RETIRED":
      return null;
  }
}

/** Id lists never hold duplicates, so equal length plus containment is set equality. */
export function sameSet(a: readonly string[], b: readonly string[]): boolean {
  return a.length === b.length && a.every((id) => b.includes(id));
}
