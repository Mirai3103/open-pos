import type {
  GuestMenuCategory,
  GuestMenuItem,
  GuestMenuModifierGroup,
} from "../lib/api";
import type { AddCartItemInput, CartItem, CartModifierSummary } from "../lib/cart-store";
import {
  MAX_ITEM_QUANTITY,
  MAX_PREPARATION_NOTE_LENGTH,
  calculateLineUnitPrice,
  getDefaultSelection,
} from "../lib/pricing";

const MAX_FEATURED_ITEMS = 3;

/**
 * Picks up to 3 deduplicated items with a non-empty trimmed `badge` across categories,
 * preserving catalog order (prioritizing available items first).
 */
export function getFeaturedItems(categories: readonly GuestMenuCategory[]): GuestMenuItem[] {
  const seen = new Set<string>();
  const availablePicks: GuestMenuItem[] = [];
  const unavailablePicks: GuestMenuItem[] = [];

  for (const category of categories) {
    for (const item of category.items) {
      if (seen.has(item.id)) {
        continue;
      }
      if (!item.badge || item.badge.trim().length === 0) {
        continue;
      }
      seen.add(item.id);
      if (item.available) {
        availablePicks.push(item);
      } else {
        unavailablePicks.push(item);
      }
    }
  }

  return [...availablePicks, ...unavailablePicks].slice(0, MAX_FEATURED_ITEMS);
}

/**
 * Returns true when an item exposes multiple sizes with distinct prices,
 * signaling that the menu card price is a starting ("Từ ...") price.
 */
export function hasMultipleSizePrices(item: GuestMenuItem): boolean {
  if (item.sizes.length <= 1) {
    return false;
  }
  const availableSizes = item.sizes.filter((size) => size.available);
  const pool = availableSizes.length > 0 ? availableSizes : item.sizes;
  if (pool.length <= 1) {
    return false;
  }
  const firstPrice = pool[0].price_vnd;
  return pool.some((size) => size.price_vnd !== firstPrice);
}

/**
 * Computes a concise Vietnamese selection hint for a modifier group header
 * based on its `min_selections` and `max_selections` bounds.
 */
export function formatModifierGroupHint(group: GuestMenuModifierGroup): string {
  const min = Math.max(0, group.min_selections);
  const max = Math.max(1, group.max_selections);

  if (min > 0 && max === 1) {
    return "Bắt buộc";
  }
  if (min > 0 && min === max) {
    return `Chọn ${min}`;
  }
  if (min > 0) {
    return `Bắt buộc · Tối đa ${max}`;
  }
  if (max > 1) {
    return `Tùy chọn · Tối đa ${max}`;
  }
  return "Tùy chọn";
}

/**
 * Toggles a modifier option within its group, enforcing single-select (`max_selections === 1`)
 * and multi-select (`max_selections > 1`) rules.
 *
 * - Single-select: replaces any active selection in the group; tapping the already-selected
 *   option deselects it when `min_selections === 0` or when the option is unavailable.
 * - Multi-select: toggles the option on/off while never exceeding `max_selections`.
 */
export function toggleModifierSelection(
  currentIds: readonly string[],
  group: GuestMenuModifierGroup,
  optionId: string,
): string[] {
  const option = group.options.find((opt) => opt.id === optionId);
  if (!option) {
    return [...currentIds];
  }

  const groupOptionIds = new Set(group.options.map((opt) => opt.id));
  const isSelected = currentIds.includes(optionId);

  if (group.max_selections <= 1) {
    if (isSelected) {
      if (group.min_selections === 0 || !option.available) {
        return currentIds.filter((id) => id !== optionId);
      }
      return [...currentIds];
    }
    if (!option.available) {
      return [...currentIds];
    }
    const withoutGroup = currentIds.filter((id) => !groupOptionIds.has(id));
    return [...withoutGroup, optionId];
  }

  if (isSelected) {
    return currentIds.filter((id) => id !== optionId);
  }
  if (!option.available) {
    return [...currentIds];
  }

  const selectedInGroupCount = currentIds.reduce(
    (count, id) => (groupOptionIds.has(id) ? count + 1 : count),
    0,
  );
  if (selectedInGroupCount >= group.max_selections) {
    return [...currentIds];
  }

  return [...currentIds, optionId];
}

export interface CustomizerInitialState {
  sizeId: string | null;
  modifierOptionIds: string[];
  quantity: number;
  note: string;
}

/**
 * Computes initial customizer sheet state from an existing cart line (edit mode)
 * or catalog defaults via `getDefaultSelection(item)` (add mode).
 */
export function getInitialCustomizerState(
  item: GuestMenuItem,
  initialCartItem?: CartItem | null,
): CustomizerInitialState {
  if (initialCartItem && initialCartItem.menuItemId === item.id) {
    const validSizeIds = new Set(item.sizes.map((size) => size.id));
    const sizeId =
      initialCartItem.sizeId && validSizeIds.has(initialCartItem.sizeId)
        ? initialCartItem.sizeId
        : getDefaultSelection(item).sizeId;

    const validOptionIds = new Set<string>();
    for (const group of item.modifier_groups) {
      for (const option of group.options) {
        validOptionIds.add(option.id);
      }
    }
    const modifierOptionIds = initialCartItem.modifierOptionIds.filter((id) =>
      validOptionIds.has(id),
    );
    const quantity = Math.min(
      MAX_ITEM_QUANTITY,
      Math.max(1, Math.trunc(initialCartItem.quantity) || 1),
    );

    return {
      sizeId,
      modifierOptionIds,
      quantity,
      note: initialCartItem.preparationNote,
    };
  }

  const defaults = getDefaultSelection(item);
  return {
    sizeId: defaults.sizeId,
    modifierOptionIds: defaults.modifierOptionIds,
    quantity: 1,
    note: "",
  };
}

/** Clamps a preparation note to `MAX_PREPARATION_NOTE_LENGTH` Unicode code points. */
export function clampPreparationNote(note: string): string {
  const chars = Array.from(note);
  if (chars.length <= MAX_PREPARATION_NOTE_LENGTH) {
    return note;
  }
  return chars.slice(0, MAX_PREPARATION_NOTE_LENGTH).join("");
}

/** Builds a normalized `AddCartItemInput` from a menu item and the user's customizer choices. */
export function buildCartInputFromSelection(
  item: GuestMenuItem,
  sizeId: string | null,
  modifierOptionIds: readonly string[],
  quantity: number,
  note: string,
): AddCartItemInput {
  const selectedSize = sizeId ? item.sizes.find((size) => size.id === sizeId) ?? null : null;

  const selectedSet = new Set(modifierOptionIds);
  const modifiers: CartModifierSummary[] = [];
  const orderedOptionIds: string[] = [];

  for (const group of item.modifier_groups) {
    for (const option of group.options) {
      if (selectedSet.has(option.id)) {
        orderedOptionIds.push(option.id);
        modifiers.push({
          optionId: option.id,
          name: option.name,
          surchargeVnd: Math.trunc(option.surcharge_vnd),
        });
      }
    }
  }

  const unitPriceVnd = calculateLineUnitPrice(item, selectedSize?.id ?? null, orderedOptionIds);

  return {
    menuItemId: item.id,
    itemName: item.name,
    imageUrl: item.image_url,
    sizeId: selectedSize?.id ?? null,
    sizeName: selectedSize?.name ?? null,
    modifierOptionIds: orderedOptionIds,
    modifiers,
    unitPriceVnd,
    quantity: Math.min(MAX_ITEM_QUANTITY, Math.max(1, Math.trunc(quantity) || 1)),
    preparationNote: clampPreparationNote(note.trim()),
  };
}
