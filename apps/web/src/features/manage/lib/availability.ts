import {
  CatalogUnorderableInfoReason,
  type CatalogAvailabilityChange,
  type CatalogAvailabilityMenuResponse,
  type CatalogUnorderableInfo,
} from "@/api/generated/models";
import { newRequestId } from "@/lib/command";

export type AvailabilityKind = "item" | "size" | "modifier_option";
export type UnorderableReason = CatalogUnorderableInfoReason;

export interface UnorderableView {
  reason: UnorderableReason;
  groupId: string | null;
  groupName: string | null;
}

export interface AvailabilityRef {
  kind: AvailabilityKind;
  id: string;
  name: string;
}

export interface AvailabilitySizeView {
  id: string;
  name: string;
  available: boolean;
}

export interface AvailabilityItemView {
  id: string;
  name: string;
  categoryId: string;
  categoryName: string;
  /** Stored code, or null; cards derive one from the name when null. */
  code: string | null;
  imageUrl: string | null;
  /** Item price or lowest Size price; null when the caller lacks catalog.view_prices. */
  priceVnd: number | null;
  available: boolean;
  sizes: AvailabilitySizeView[];
  /** Server-computed orderability reason from internal/orderability, or null when orderable. */
  unorderable: UnorderableView | null;
}

export interface AvailabilityOptionView {
  id: string;
  name: string;
  groupId: string;
  groupName: string;
  priceVnd: number | null;
  available: boolean;
}

export interface AvailabilityGroupView {
  id: string;
  name: string;
  options: AvailabilityOptionView[];
}

export interface AvailabilityStats {
  total: number;
  available: number;
  unavailable: number;
}

export interface AvailabilityView {
  categories: { id: string; name: string }[];
  items: AvailabilityItemView[];
  groups: AvailabilityGroupView[];
  stats: AvailabilityStats;
  unavailableRefs: AvailabilityRef[];
}

export interface AvailabilityFilter {
  query: string;
  /** ALL_SCOPE, TOPPINGS_SCOPE, or a category id. */
  scope: string;
  onlyUnavailable: boolean;
}

export const ALL_SCOPE = "all";
export const TOPPINGS_SCOPE = "toppings";
export const EMPTY_FILTER: AvailabilityFilter = { query: "", scope: ALL_SCOPE, onlyUnavailable: false };

const VALID_UNORDERABLE_REASONS = new Set<string>(Object.values(CatalogUnorderableInfoReason));

function toUnorderableView(info: CatalogUnorderableInfo | undefined): UnorderableView | null {
  if (!info?.reason || !VALID_UNORDERABLE_REASONS.has(info.reason)) return null;
  return {
    reason: info.reason,
    groupId: info.group_id ?? null,
    groupName: info.group_name ?? null,
  };
}

export function formatGroupRef(groupName: string | null): string {
  const trimmed = groupName?.trim();
  return trimmed ? `“${trimmed}”` : "nhóm tùy chọn bắt buộc";
}

export function toAvailabilityView(menu: CatalogAvailabilityMenuResponse | null | undefined): AvailabilityView {
  const categories: { id: string; name: string }[] = [];
  const items: AvailabilityItemView[] = [];
  const groups = new Map<string, AvailabilityGroupView>();
  const seenOptions = new Set<string>();

  for (const cat of menu?.categories ?? []) {
    const categoryId = cat.id ?? "";
    const categoryName = cat.name ?? "";
    categories.push({ id: categoryId, name: categoryName });

    for (const item of cat.items ?? []) {
      const sizes = (item.sizes ?? []).map((s) => ({
        id: s.id ?? "",
        name: s.name ?? "",
        available: s.available ?? false,
      }));

      for (const g of item.modifier_groups ?? []) {
        const options = g.options ?? [];
        const groupId = g.id ?? "";
        let group = groups.get(groupId);
        if (!group) {
          group = { id: groupId, name: g.name ?? "", options: [] };
          groups.set(groupId, group);
        }
        for (const o of options) {
          const optionId = o.id ?? "";
          if (seenOptions.has(optionId)) continue;
          seenOptions.add(optionId);
          group.options.push({
            id: optionId,
            name: o.name ?? "",
            groupId,
            groupName: group.name,
            priceVnd: o.surcharge_vnd ?? null,
            available: o.available ?? false,
          });
        }
      }

      items.push({
        id: item.id ?? "",
        name: item.name ?? "",
        categoryId,
        categoryName,
        code: item.code ?? null,
        imageUrl: item.image_url ?? null,
        priceVnd: item.price_vnd ?? null,
        available: item.available ?? false,
        sizes,
        unorderable: toUnorderableView(item.unorderable),
      });
    }
  }

  const groupList = [...groups.values()].filter((g) => g.options.length > 0);
  const unavailableRefs: AvailabilityRef[] = [];
  let total = 0;
  for (const item of items) {
    for (const size of item.sizes) {
      total += 1;
      if (!size.available) unavailableRefs.push({ kind: "size", id: size.id, name: `${item.name} (${size.name})` });
    }
    total += 1;
    if (!item.available) unavailableRefs.push({ kind: "item", id: item.id, name: item.name });
  }
  for (const group of groupList) {
    for (const option of group.options) {
      total += 1;
      if (!option.available) {
        unavailableRefs.push({ kind: "modifier_option", id: option.id, name: `${option.name} (${group.name})` });
      }
    }
  }

  return {
    categories,
    items,
    groups: groupList,
    stats: { total, available: total - unavailableRefs.length, unavailable: unavailableRefs.length },
    unavailableRefs,
  };
}

export function availabilityWarning(unorderable: UnorderableView | null): string | null {
  if (!unorderable) return null;
  switch (unorderable.reason) {
    case "NO_SIZE_AVAILABLE":
      return "Không bán được: tất cả kích cỡ đều đang tạm hết";
    case "PRICING_INVALID":
      return "Không bán được: chưa có kích cỡ còn hoạt động";
    case "GROUP_RETIRED":
      return `Không bán được: nhóm bắt buộc ${formatGroupRef(unorderable.groupName)} đã ngừng bán`;
    case "GROUP_UNSATISFIABLE":
      return `Không bán được: nhóm bắt buộc ${formatGroupRef(unorderable.groupName)} không đủ tùy chọn còn hàng`;
    case "ITEM_UNAVAILABLE":
    case "ITEM_RETIRED":
    case "CATEGORY_RETIRED":
      return null;
  }
}

export function hasUnavailableOptionInGroup(view: AvailabilityView, groupId: string | null): boolean {
  if (!groupId) return false;
  const group = view.groups.find((g) => g.id === groupId);
  return group ? group.options.some((o) => !o.available) : false;
}

/** Optimistic patch: sets one entity's availability everywhere it appears. */
export function applyAvailability(
  menu: CatalogAvailabilityMenuResponse,
  kind: AvailabilityKind,
  id: string,
  available: boolean,
): CatalogAvailabilityMenuResponse {
  return {
    ...menu,
    categories: menu.categories?.map((cat) => ({
      ...cat,
      items: cat.items?.map((item) => {
        const isTargetItem = kind === "item" && item.id === id;
        const clearItemUnavailable = isTargetItem && available && item.unorderable?.reason === "ITEM_UNAVAILABLE";
        return {
          ...item,
          available: isTargetItem ? available : item.available,
          unorderable: clearItemUnavailable ? undefined : item.unorderable,
          sizes: item.sizes?.map((s) => (kind === "size" && s.id === id ? { ...s, available } : s)),
          modifier_groups: item.modifier_groups?.map((g) => ({
            ...g,
            options: g.options?.map((o) => (kind === "modifier_option" && o.id === id ? { ...o, available } : o)),
          })),
        };
      }),
    })),
  };
}

export function toRestoreChanges(refs: AvailabilityRef[]): CatalogAvailabilityChange[] {
  return refs.map((r) => ({ kind: r.kind, id: r.id, available: true }));
}

export function refsKey(refs: AvailabilityRef[]): string {
  return refs.map((r) => `${r.kind}:${r.id}`).join(",");
}

export interface Intent {
  key: string;
  id: string;
}

/**
 * One request_id per restore intent: kept while the list the operator sees is
 * unchanged, renewed when it changes, because a different list is a
 * different command and would otherwise be refused as REQUEST_CONFLICT.
 */
export function nextIntent(prev: Intent | null, key: string): Intent {
  if (prev && prev.key === key) return prev;
  return { key, id: newRequestId() };
}

/**
 * The entries an open restore dialog acts on, captured when it opens. Another
 * terminal can mark an item sold out meanwhile; it must not slip into a list
 * the operator has already read.
 */
export function nextRestoreList(
  captured: AvailabilityRef[] | null,
  open: boolean,
  live: AvailabilityRef[],
): AvailabilityRef[] | null {
  if (!open) return null;
  return captured ?? live;
}
