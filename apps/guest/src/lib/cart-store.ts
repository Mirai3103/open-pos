import type { SubmitGuestOrderItemInput } from "./api";
import { MAX_ITEM_QUANTITY, MAX_PREPARATION_NOTE_LENGTH } from "./pricing";

export interface StorageLike {
  getItem(key: string): string | null;
  setItem(key: string, value: string): void;
  removeItem(key: string): void;
}

export interface CartModifierSummary {
  optionId: string;
  name: string;
  surchargeVnd: number;
}

export interface CartItem {
  /** Deterministic key for `(menuItemId, sizeId, sorted modifierOptionIds, trimmed note)`. */
  key: string;
  menuItemId: string;
  itemName: string;
  imageUrl: string | null;
  sizeId: string | null;
  sizeName: string | null;
  modifierOptionIds: string[];
  modifiers: CartModifierSummary[];
  unitPriceVnd: number;
  quantity: number;
  preparationNote: string;
}

export type AddCartItemInput = Omit<CartItem, "key">;

export interface CartTotals {
  totalItems: number;
  totalVnd: number;
}

export interface CartStorage {
  readonly storageKey: string;
  load(): CartItem[];
  save(items: readonly CartItem[]): CartItem[];
  add(input: AddCartItemInput): CartItem[];
  updateQuantity(key: string, quantity: number): CartItem[];
  replace(oldKey: string, input: AddCartItemInput): CartItem[];
  remove(key: string): CartItem[];
  clear(): CartItem[];
}

function clampQuantity(quantity: number): number {
  if (!Number.isFinite(quantity)) {
    return 1;
  }
  const intQty = Math.trunc(quantity);
  if (intQty < 1) {
    return 1;
  }
  if (intQty > MAX_ITEM_QUANTITY) {
    return MAX_ITEM_QUANTITY;
  }
  return intQty;
}

function normalizeNote(note: string): string {
  const trimmed = note.trim();
  const chars = Array.from(trimmed);
  if (chars.length <= MAX_PREPARATION_NOTE_LENGTH) {
    return trimmed;
  }
  return chars.slice(0, MAX_PREPARATION_NOTE_LENGTH).join("");
}

function canonicalModifierIds(ids: readonly string[]): string[] {
  return Array.from(new Set(ids)).sort();
}

/**
 * Builds a collision-free deterministic cart key from item ID, size ID,
 * sorted deduplicated modifier option IDs, and trimmed preparation note.
 */
export function buildCartItemKey(
  menuItemId: string,
  sizeId: string | null,
  modifierOptionIds: readonly string[],
  preparationNote: string,
): string {
  return JSON.stringify([
    menuItemId,
    sizeId ?? null,
    canonicalModifierIds(modifierOptionIds),
    normalizeNote(preparationNote),
  ]);
}

function normalizeCartItem(input: AddCartItemInput): CartItem {
  const sizeId = input.sizeId || null;
  const modifierOptionIds = canonicalModifierIds(input.modifierOptionIds);
  const preparationNote = normalizeNote(input.preparationNote);
  const modifierById = new Map<string, CartModifierSummary>();
  for (const mod of input.modifiers) {
    modifierById.set(mod.optionId, {
      optionId: mod.optionId,
      name: mod.name,
      surchargeVnd: Math.trunc(mod.surchargeVnd),
    });
  }
  const modifiers: CartModifierSummary[] = [];
  for (const optionId of modifierOptionIds) {
    const found = modifierById.get(optionId);
    if (found) {
      modifiers.push(found);
    }
  }

  return {
    key: buildCartItemKey(input.menuItemId, sizeId, modifierOptionIds, preparationNote),
    menuItemId: input.menuItemId,
    itemName: input.itemName,
    imageUrl: input.imageUrl ?? null,
    sizeId,
    sizeName: sizeId ? (input.sizeName ?? null) : null,
    modifierOptionIds,
    modifiers,
    unitPriceVnd: Math.max(0, Math.trunc(input.unitPriceVnd)),
    quantity: clampQuantity(input.quantity),
    preparationNote,
  };
}

function parsePersistedItem(raw: unknown): CartItem | null {
  if (typeof raw !== "object" || raw === null) {
    return null;
  }
  const candidate = raw as Record<string, unknown>;
  if (typeof candidate.menuItemId !== "string" || candidate.menuItemId === "") {
    return null;
  }
  if (typeof candidate.itemName !== "string" || candidate.itemName === "") {
    return null;
  }
  if (typeof candidate.unitPriceVnd !== "number" || !Number.isFinite(candidate.unitPriceVnd)) {
    return null;
  }
  if (typeof candidate.quantity !== "number" || !Number.isFinite(candidate.quantity)) {
    return null;
  }
  if (Math.trunc(candidate.quantity) < 1) {
    return null;
  }

  const sizeId = typeof candidate.sizeId === "string" && candidate.sizeId !== "" ? candidate.sizeId : null;
  const sizeName = typeof candidate.sizeName === "string" ? candidate.sizeName : null;
  const imageUrl = typeof candidate.imageUrl === "string" ? candidate.imageUrl : null;
  const preparationNote = typeof candidate.preparationNote === "string" ? candidate.preparationNote : "";

  const modifierOptionIds = Array.isArray(candidate.modifierOptionIds)
    ? candidate.modifierOptionIds.filter((id): id is string => typeof id === "string" && id !== "")
    : [];

  const modifiers: CartModifierSummary[] = Array.isArray(candidate.modifiers)
    ? candidate.modifiers
        .filter((m): m is Record<string, unknown> => typeof m === "object" && m !== null)
        .filter(
          (m) =>
            typeof m.optionId === "string" &&
            typeof m.name === "string" &&
            typeof m.surchargeVnd === "number" &&
            Number.isFinite(m.surchargeVnd),
        )
        .map((m) => ({
          optionId: m.optionId as string,
          name: m.name as string,
          surchargeVnd: Math.trunc(m.surchargeVnd as number),
        }))
    : [];

  return normalizeCartItem({
    menuItemId: candidate.menuItemId,
    itemName: candidate.itemName,
    imageUrl,
    sizeId,
    sizeName,
    modifierOptionIds,
    modifiers,
    unitPriceVnd: candidate.unitPriceVnd,
    quantity: candidate.quantity,
    preparationNote,
  });
}

function getDefaultStorage(): StorageLike | null {
  try {
    if (typeof globalThis !== "undefined" && "localStorage" in globalThis && globalThis.localStorage) {
      return globalThis.localStorage;
    }
  } catch {
    return null;
  }
  return null;
}

/**
 * Creates a table-scoped cart persistence helper backed by `localStorage` under
 * `may-guest-cart:<token>`. Recovers gracefully from corrupt JSON or unavailable storage.
 */
export function createCartStorage(token: string, storage?: StorageLike | null): CartStorage {
  const storageKey = `may-guest-cart:${token}`;
  const backing = storage === undefined ? getDefaultStorage() : storage;

  function load(): CartItem[] {
    if (!backing) {
      return [];
    }
    try {
      const raw = backing.getItem(storageKey);
      if (!raw) {
        return [];
      }
      const parsed: unknown = JSON.parse(raw);
      if (!Array.isArray(parsed)) {
        return [];
      }
      const items: CartItem[] = [];
      for (const entry of parsed) {
        const normalized = parsePersistedItem(entry);
        if (normalized) {
          items.push(normalized);
        }
      }
      return items;
    } catch {
      return [];
    }
  }

  function save(items: readonly CartItem[]): CartItem[] {
    const normalized = items.map((item) => normalizeCartItem(item));
    if (backing) {
      try {
        if (normalized.length === 0) {
          backing.removeItem(storageKey);
        } else {
          backing.setItem(storageKey, JSON.stringify(normalized));
        }
      } catch {
        // Ignore storage write errors (e.g. private browsing / quota exceeded).
      }
    }
    return normalized;
  }

  function add(input: AddCartItemInput): CartItem[] {
    const incoming = normalizeCartItem(input);
    const current = load();
    const existingIndex = current.findIndex((item) => item.key === incoming.key);
    if (existingIndex >= 0) {
      const existing = current[existingIndex];
      const merged: CartItem = {
        ...incoming,
        quantity: clampQuantity(existing.quantity + incoming.quantity),
      };
      const next = [...current];
      next[existingIndex] = merged;
      return save(next);
    }
    return save([...current, incoming]);
  }

  function updateQuantity(key: string, quantity: number): CartItem[] {
    const current = load();
    if (!Number.isFinite(quantity) || Math.trunc(quantity) <= 0) {
      return save(current.filter((item) => item.key !== key));
    }
    const clamped = clampQuantity(quantity);
    const next = current.map((item) => (item.key === key ? { ...item, quantity: clamped } : item));
    return save(next);
  }

  function replace(oldKey: string, input: AddCartItemInput): CartItem[] {
    const updated = normalizeCartItem(input);
    const current = load();
    const oldIndex = current.findIndex((item) => item.key === oldKey);
    if (oldIndex < 0) {
      return add(input);
    }

    const collisionIndex = current.findIndex(
      (item, idx) => idx !== oldIndex && item.key === updated.key,
    );
    if (collisionIndex >= 0) {
      const target = current[collisionIndex];
      const merged: CartItem = {
        ...updated,
        quantity: clampQuantity(target.quantity + updated.quantity),
      };
      const next = current
        .map((item, idx) => (idx === collisionIndex ? merged : item))
        .filter((_, idx) => idx !== oldIndex);
      return save(next);
    }

    const next = [...current];
    next[oldIndex] = updated;
    return save(next);
  }

  function remove(key: string): CartItem[] {
    return save(load().filter((item) => item.key !== key));
  }

  function clear(): CartItem[] {
    if (backing) {
      try {
        backing.removeItem(storageKey);
      } catch {
        // Ignore storage errors.
      }
    }
    return [];
  }

  return {
    storageKey,
    load,
    save,
    add,
    updateQuantity,
    replace,
    remove,
    clear,
  };
}

/** Computes total unit count and whole-VND subtotal for a list of cart items. */
export function calculateCartTotals(items: readonly CartItem[]): CartTotals {
  let totalItems = 0;
  let totalVnd = 0;
  for (const item of items) {
    totalItems += item.quantity;
    totalVnd += item.unitPriceVnd * item.quantity;
  }
  return { totalItems, totalVnd };
}

/** Converts cart lines into the exact backend `SubmitGuestOrderItemInput[]` wire format. */
export function toSubmitGuestOrderItems(items: readonly CartItem[]): SubmitGuestOrderItemInput[] {
  return items.map((item) => ({
    menu_item_id: item.menuItemId,
    size_id: item.sizeId,
    modifier_option_ids: item.modifierOptionIds,
    quantity: item.quantity,
    preparation_note: item.preparationNote,
  }));
}
