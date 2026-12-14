import type { GuestMenuItem, GuestMenuModifierOption } from "./api";

/** Mirrors `apps/server/internal/guestorder/domain.go` bounds. */
export const MAX_ITEM_QUANTITY = 20;
export const MAX_UNITS_PER_ROUND = 30;
export const MAX_PREPARATION_NOTE_LENGTH = 200;

export type SelectionValidationErrorKind =
  | "ITEM_UNAVAILABLE"
  | "SIZE_REQUIRED"
  | "SIZE_INVALID"
  | "SIZE_UNAVAILABLE"
  | "SIZE_NOT_ALLOWED"
  | "MODIFIER_MIN"
  | "MODIFIER_MAX"
  | "MODIFIER_UNAVAILABLE"
  | "MODIFIER_INVALID";

export interface SelectionValidationError {
  kind: SelectionValidationErrorKind;
  groupId?: string;
  groupName?: string;
  min?: number;
  max?: number;
  message: string;
}

export interface SelectionValidation {
  valid: boolean;
  errors: SelectionValidationError[];
  missingSize: boolean;
  missingGroupIds: string[];
}

export interface DefaultSelection {
  sizeId: string | null;
  modifierOptionIds: string[];
}

/** Returns true when an item exposes sizes or modifier groups to customize. */
export function itemNeedsCustomization(item: GuestMenuItem): boolean {
  return item.sizes.length > 0 || item.modifier_groups.length > 0;
}

/**
 * Computes the representative base price shown on menu cards in whole VND:
 * direct price for unsized items, or lowest available size price for sized items.
 */
export function calculateItemDisplayPrice(item: GuestMenuItem): number | null {
  if (item.sizes.length === 0) {
    return item.direct_price_vnd;
  }
  const availableSizes = item.sizes.filter((size) => size.available);
  const pool = availableSizes.length > 0 ? availableSizes : item.sizes;
  let lowest = pool[0].price_vnd;
  for (let i = 1; i < pool.length; i += 1) {
    if (pool[i].price_vnd < lowest) {
      lowest = pool[i].price_vnd;
    }
  }
  return lowest;
}

/**
 * Pre-populates default selections for an item: first available size (when sized)
 * and available `default_option_ids` for each modifier group capped at `max_selections`.
 */
export function getDefaultSelection(item: GuestMenuItem): DefaultSelection {
  const sizeId =
    item.sizes.length > 0 ? (item.sizes.find((size) => size.available)?.id ?? null) : null;

  const modifierOptionIds: string[] = [];
  for (const group of item.modifier_groups) {
    const optionMap = new Map<string, GuestMenuModifierOption>();
    for (const option of group.options) {
      optionMap.set(option.id, option);
    }

    const picked = new Set<string>();
    for (const defaultId of group.default_option_ids) {
      if (picked.size >= group.max_selections) {
        break;
      }
      const option = optionMap.get(defaultId);
      if (option && option.available && !picked.has(option.id)) {
        picked.add(option.id);
        modifierOptionIds.push(option.id);
      }
    }
  }

  return { sizeId, modifierOptionIds };
}

/**
 * Calculates the whole-VND unit price for a configured menu item:
 * `(selected Size price || direct_price_vnd) + sum(unique selected Modifier Option surcharges)`.
 */
export function calculateLineUnitPrice(
  item: GuestMenuItem,
  sizeId: string | null,
  modifierOptionIds: readonly string[],
): number {
  let basePrice = 0;
  if (item.sizes.length > 0) {
    const selectedSize = sizeId ? item.sizes.find((size) => size.id === sizeId) : undefined;
    basePrice = selectedSize ? Math.trunc(selectedSize.price_vnd) : 0;
  } else if (item.direct_price_vnd !== null) {
    basePrice = Math.trunc(item.direct_price_vnd);
  }

  if (modifierOptionIds.length === 0) {
    return basePrice;
  }

  const surchargeByOptionId = new Map<string, number>();
  for (const group of item.modifier_groups) {
    for (const option of group.options) {
      surchargeByOptionId.set(option.id, Math.trunc(option.surcharge_vnd));
    }
  }

  let surchargeTotal = 0;
  const seen = new Set<string>();
  for (const optionId of modifierOptionIds) {
    if (seen.has(optionId)) {
      continue;
    }
    seen.add(optionId);
    const surcharge = surchargeByOptionId.get(optionId);
    if (surcharge !== undefined) {
      surchargeTotal += surcharge;
    }
  }

  return basePrice + surchargeTotal;
}

/** Calculates whole-VND line total (`unitPriceVnd * quantity`). */
export function calculateLineTotal(unitPriceVnd: number, quantity: number): number {
  if (!Number.isInteger(quantity) || quantity <= 0) {
    return 0;
  }
  return Math.trunc(unitPriceVnd) * quantity;
}

/**
 * Validates size and modifier group selections against live catalog rules,
 * mirroring `apps/server/internal/guestorder/guest_writes.go`.
 */
export function validateItemSelection(
  item: GuestMenuItem,
  sizeId: string | null,
  modifierOptionIds: readonly string[],
): SelectionValidation {
  const errors: SelectionValidationError[] = [];
  const missingGroupIds: string[] = [];
  let missingSize = false;

  if (!item.available) {
    errors.push({
      kind: "ITEM_UNAVAILABLE",
      message: "Món này hiện tạm hết.",
    });
  }

  // Size rules
  if (item.sizes.length > 0) {
    if (sizeId === null || sizeId === "") {
      missingSize = true;
      errors.push({
        kind: "SIZE_REQUIRED",
        message: "Vui lòng chọn kích cỡ.",
      });
    } else {
      const selectedSize = item.sizes.find((size) => size.id === sizeId);
      if (!selectedSize) {
        errors.push({
          kind: "SIZE_INVALID",
          message: "Kích cỡ đã chọn không hợp lệ.",
        });
      } else if (!selectedSize.available) {
        errors.push({
          kind: "SIZE_UNAVAILABLE",
          message: `Kích cỡ ${selectedSize.name} hiện tạm hết.`,
        });
      }
    }
  } else if (sizeId !== null && sizeId !== "") {
    errors.push({
      kind: "SIZE_NOT_ALLOWED",
      message: "Món này không hỗ trợ chọn kích cỡ.",
    });
  }

  // Modifier option lookup + group counts
  const optionLookup = new Map<
    string,
    { groupId: string; groupName: string; option: GuestMenuModifierOption }
  >();
  for (const group of item.modifier_groups) {
    for (const option of group.options) {
      optionLookup.set(option.id, {
        groupId: group.id,
        groupName: group.name,
        option,
      });
    }
  }

  const countsByGroup = new Map<string, number>();
  const seenOptionIds = new Set<string>();
  for (const optionId of modifierOptionIds) {
    if (seenOptionIds.has(optionId)) {
      continue;
    }
    seenOptionIds.add(optionId);

    const found = optionLookup.get(optionId);
    if (!found) {
      errors.push({
        kind: "MODIFIER_INVALID",
        message: "Tùy chọn không hợp lệ cho món này.",
      });
      continue;
    }
    if (!found.option.available) {
      errors.push({
        kind: "MODIFIER_UNAVAILABLE",
        groupId: found.groupId,
        groupName: found.groupName,
        message: `Tùy chọn "${found.option.name}" hiện tạm hết.`,
      });
      continue;
    }
    countsByGroup.set(found.groupId, (countsByGroup.get(found.groupId) ?? 0) + 1);
  }

  for (const group of item.modifier_groups) {
    const count = countsByGroup.get(group.id) ?? 0;
    if (count < group.min_selections) {
      missingGroupIds.push(group.id);
      errors.push({
        kind: "MODIFIER_MIN",
        groupId: group.id,
        groupName: group.name,
        min: group.min_selections,
        max: group.max_selections,
        message: `Vui lòng chọn ít nhất ${group.min_selections} mục cho ${group.name}.`,
      });
    } else if (count > group.max_selections) {
      errors.push({
        kind: "MODIFIER_MAX",
        groupId: group.id,
        groupName: group.name,
        min: group.min_selections,
        max: group.max_selections,
        message: `Chỉ được chọn tối đa ${group.max_selections} mục cho ${group.name}.`,
      });
    }
  }

  return {
    valid: errors.length === 0,
    errors,
    missingSize,
    missingGroupIds,
  };
}
