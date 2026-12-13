import { describe, expect, it } from "bun:test";
import {
  buildCartItemKey,
  calculateCartTotals,
  createCartStorage,
  toSubmitGuestOrderItems,
  type AddCartItemInput,
  type StorageLike,
} from "./cart-store";

function makeMemoryStorage(): StorageLike & { raw: Map<string, string> } {
  const raw = new Map<string, string>();
  return {
    raw,
    getItem(key: string) {
      return raw.get(key) ?? null;
    },
    setItem(key: string, value: string) {
      raw.set(key, value);
    },
    removeItem(key: string) {
      raw.delete(key);
    },
  };
}

const baseSaltCoffee: AddCartItemInput = {
  menuItemId: "item-1",
  itemName: "Cà Phê Muối",
  imageUrl: "/media/catalog/salt.jpg",
  sizeId: "size-m",
  sizeName: "Vừa (M)",
  modifierOptionIds: ["opt-b", "opt-a"],
  modifiers: [
    { optionId: "opt-b", name: "Trân châu trắng", surchargeVnd: 8_000 },
    { optionId: "opt-a", name: "Ít ngọt", surchargeVnd: 0 },
  ],
  unitPriceVnd: 53_000,
  quantity: 1,
  preparationNote: "Ít đá",
};

describe("createCartStorage", () => {
  it("persists under may-guest-cart:<token> and isolates tables", () => {
    const mem = makeMemoryStorage();
    const tableA = createCartStorage("tokA123456789012", mem);
    const tableB = createCartStorage("tokB123456789012", mem);

    expect(tableA.storageKey).toBe("may-guest-cart:tokA123456789012");
    tableA.add(baseSaltCoffee);

    expect(mem.raw.has("may-guest-cart:tokA123456789012")).toBe(true);
    expect(tableB.load()).toEqual([]);

    const reloadedA = createCartStorage("tokA123456789012", mem);
    expect(reloadedA.load()).toHaveLength(1);
    expect(reloadedA.load()[0].itemName).toBe("Cà Phê Muối");
  });

  it("merges identical item + size + sorted modifiers + trimmed note and clamps to 20", () => {
    const mem = makeMemoryStorage();
    const cart = createCartStorage("tok-merge", mem);

    cart.add(baseSaltCoffee);
    const afterMerge = cart.add({
      ...baseSaltCoffee,
      modifierOptionIds: ["opt-a", "opt-b"],
      preparationNote: "  Ít đá  ",
      quantity: 2,
    });

    expect(afterMerge).toHaveLength(1);
    expect(afterMerge[0].quantity).toBe(3);
    expect(afterMerge[0].preparationNote).toBe("Ít đá");
    expect(afterMerge[0].modifierOptionIds).toEqual(["opt-a", "opt-b"]);

    const clamped = cart.add({ ...baseSaltCoffee, quantity: 25 });
    expect(clamped[0].quantity).toBe(20);
  });

  it("keeps items with distinct preparation notes separate", () => {
    const mem = makeMemoryStorage();
    const cart = createCartStorage("tok-notes", mem);

    cart.add({ ...baseSaltCoffee, preparationNote: "Ít đá" });
    const items = cart.add({ ...baseSaltCoffee, preparationNote: "Đá riêng" });

    expect(items).toHaveLength(2);
    expect(items[0].preparationNote).toBe("Ít đá");
    expect(items[1].preparationNote).toBe("Đá riêng");
  });

  it("updates quantity, removes when quantity <= 0, supports replace/merge, and clears", () => {
    const mem = makeMemoryStorage();
    const cart = createCartStorage("tok-ops", mem);

    const [first] = cart.add(baseSaltCoffee);
    const [updated] = cart.updateQuantity(first.key, 4);
    expect(updated.quantity).toBe(4);

    // Add a second distinct note row then edit the first to match the second.
    const twoRows = cart.add({ ...baseSaltCoffee, preparationNote: "Không đá", quantity: 2 });
    expect(twoRows).toHaveLength(2);

    const mergedOnEdit = cart.replace(first.key, {
      ...baseSaltCoffee,
      preparationNote: "Không đá",
      quantity: 3,
    });
    expect(mergedOnEdit).toHaveLength(1);
    expect(mergedOnEdit[0].quantity).toBe(5);

    expect(cart.updateQuantity(mergedOnEdit[0].key, 0)).toEqual([]);
    expect(mem.raw.has(cart.storageKey)).toBe(false);

    cart.add(baseSaltCoffee);
    expect(cart.clear()).toEqual([]);
    expect(mem.raw.has(cart.storageKey)).toBe(false);
  });

  it("recovers gracefully from corrupt JSON and unavailable storage", () => {
    const mem = makeMemoryStorage();
    mem.raw.set("may-guest-cart:tok-bad", "{not-valid-json");
    const cart = createCartStorage("tok-bad", mem);
    expect(cart.load()).toEqual([]);

    const brokenStorage: StorageLike = {
      getItem() {
        throw new Error("SecurityError");
      },
      setItem() {
        throw new Error("QuotaExceededError");
      },
      removeItem() {
        throw new Error("SecurityError");
      },
    };
    const fallbackCart = createCartStorage("tok-broken", brokenStorage);
    expect(fallbackCart.load()).toEqual([]);
    expect(fallbackCart.add(baseSaltCoffee)).toHaveLength(1);
    expect(fallbackCart.clear()).toEqual([]);
  });

  it("computes cart totals and maps cleanly to SubmitGuestOrderItemInput[]", () => {
    const mem = makeMemoryStorage();
    const cart = createCartStorage("tok-wire", mem);

    cart.add({ ...baseSaltCoffee, quantity: 2 });
    const items = cart.add({
      menuItemId: "item-2",
      itemName: "Bánh Sừng Bò",
      imageUrl: null,
      sizeId: null,
      sizeName: null,
      modifierOptionIds: [],
      modifiers: [],
      unitPriceVnd: 35_000,
      quantity: 1,
      preparationNote: "",
    });

    expect(calculateCartTotals(items)).toEqual({
      totalItems: 3,
      totalVnd: 2 * 53_000 + 35_000,
    });

    expect(toSubmitGuestOrderItems(items)).toEqual([
      {
        menu_item_id: "item-1",
        size_id: "size-m",
        modifier_option_ids: ["opt-a", "opt-b"],
        quantity: 2,
        preparation_note: "Ít đá",
      },
      {
        menu_item_id: "item-2",
        size_id: null,
        modifier_option_ids: [],
        quantity: 1,
        preparation_note: "",
      },
    ]);
  });

  it("builds deterministic keys immune to modifier order and whitespace", () => {
    expect(buildCartItemKey("i1", "s1", ["m2", "m1", "m2"], "  ít đá ")).toBe(
      buildCartItemKey("i1", "s1", ["m1", "m2"], "ít đá"),
    );
  });
});
