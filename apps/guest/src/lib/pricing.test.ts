import { describe, expect, it } from "bun:test";
import type { GuestMenuItem } from "./api";
import {
  calculateItemDisplayPrice,
  calculateLineTotal,
  calculateLineUnitPrice,
  getDefaultSelection,
  itemNeedsCustomization,
  validateItemSelection,
} from "./pricing";

const saltCoffee: GuestMenuItem = {
  id: "item-salt-coffee",
  name: "Cà Phê Muối",
  description: "Cà phê phin · Kem mặn béo mịn",
  badge: "Signature",
  image_url: "/media/catalog/salt-coffee.jpg",
  available: true,
  direct_price_vnd: null,
  sizes: [
    { id: "size-s", name: "Nhỏ (S)", price_vnd: 39_000, available: false },
    { id: "size-m", name: "Vừa (M)", price_vnd: 45_000, available: true },
    { id: "size-l", name: "Lớn (L)", price_vnd: 55_000, available: true },
  ],
  modifier_groups: [
    {
      id: "grp-sugar",
      name: "Mức đường",
      min_selections: 1,
      max_selections: 1,
      default_option_ids: ["opt-sugar-100"],
      options: [
        { id: "opt-sugar-50", name: "Ít ngọt", surcharge_vnd: 0, available: true },
        { id: "opt-sugar-100", name: "Bình thường", surcharge_vnd: 0, available: true },
      ],
    },
    {
      id: "grp-topping",
      name: "Topping",
      min_selections: 0,
      max_selections: 2,
      default_option_ids: ["opt-foam-soldout", "opt-pearl"],
      options: [
        { id: "opt-pearl", name: "Trân châu trắng", surcharge_vnd: 8_000, available: true },
        { id: "opt-jelly", name: "Thạch cà phê", surcharge_vnd: 7_000, available: true },
        { id: "opt-cream", name: "Thêm kem muối", surcharge_vnd: 10_000, available: true },
        { id: "opt-foam-soldout", name: "Kem trứng", surcharge_vnd: 12_000, available: false },
      ],
    },
  ],
};

const croissant: GuestMenuItem = {
  id: "item-croissant",
  name: "Bánh Sừng Bò",
  description: "Bơ Pháp nướng giòn",
  badge: null,
  image_url: null,
  available: true,
  direct_price_vnd: 35_000,
  sizes: [],
  modifier_groups: [],
};

describe("pricing calculations", () => {
  it("computes size price plus modifier surcharges and line total in whole VND", () => {
    const unit = calculateLineUnitPrice(saltCoffee, "size-l", ["opt-sugar-50", "opt-pearl", "opt-cream"]);
    expect(unit).toBe(55_000 + 0 + 8_000 + 10_000);
    expect(calculateLineTotal(unit, 3)).toBe(219_000);
  });

  it("computes direct price for items without sizes", () => {
    const unit = calculateLineUnitPrice(croissant, null, []);
    expect(unit).toBe(35_000);
    expect(calculateLineTotal(unit, 2)).toBe(70_000);
  });

  it("deduplicates duplicate modifier option IDs when computing unit price", () => {
    const unit = calculateLineUnitPrice(saltCoffee, "size-m", ["opt-pearl", "opt-pearl"]);
    expect(unit).toBe(45_000 + 8_000);
  });

  it("returns lowest available size price as display price for sized items", () => {
    expect(calculateItemDisplayPrice(saltCoffee)).toBe(45_000);
    expect(calculateItemDisplayPrice(croissant)).toBe(35_000);
  });

  it("detects whether an item requires customization", () => {
    expect(itemNeedsCustomization(saltCoffee)).toBe(true);
    expect(itemNeedsCustomization(croissant)).toBe(false);
  });
});

describe("getDefaultSelection", () => {
  it("pre-populates first available size and available default modifier options", () => {
    const defaults = getDefaultSelection(saltCoffee);
    expect(defaults.sizeId).toBe("size-m");
    expect(defaults.modifierOptionIds).toEqual(["opt-sugar-100", "opt-pearl"]);
  });

  it("returns null sizeId and empty modifiers for direct-priced items", () => {
    expect(getDefaultSelection(croissant)).toEqual({
      sizeId: null,
      modifierOptionIds: [],
    });
  });
});

describe("validateItemSelection", () => {
  it("accepts a valid sized item with required modifier group satisfied", () => {
    const result = validateItemSelection(saltCoffee, "size-m", ["opt-sugar-100", "opt-pearl"]);
    expect(result.valid).toBe(true);
    expect(result.errors).toEqual([]);
    expect(result.missingSize).toBe(false);
    expect(result.missingGroupIds).toEqual([]);
  });

  it("marks missing required size as invalid", () => {
    const result = validateItemSelection(saltCoffee, null, ["opt-sugar-100"]);
    expect(result.valid).toBe(false);
    expect(result.missingSize).toBe(true);
    expect(result.errors.some((e) => e.kind === "SIZE_REQUIRED")).toBe(true);
  });

  it("marks unavailable size as invalid", () => {
    const result = validateItemSelection(saltCoffee, "size-s", ["opt-sugar-100"]);
    expect(result.valid).toBe(false);
    expect(result.errors.some((e) => e.kind === "SIZE_UNAVAILABLE")).toBe(true);
  });

  it("marks size passed on direct-priced item as invalid", () => {
    const result = validateItemSelection(croissant, "size-m", []);
    expect(result.valid).toBe(false);
    expect(result.errors.some((e) => e.kind === "SIZE_NOT_ALLOWED")).toBe(true);
  });

  it("marks unsatisfied required modifier group (min_selections = 1) as invalid", () => {
    const result = validateItemSelection(saltCoffee, "size-m", []);
    expect(result.valid).toBe(false);
    expect(result.missingGroupIds).toEqual(["grp-sugar"]);
    expect(result.errors.some((e) => e.kind === "MODIFIER_MIN" && e.groupId === "grp-sugar")).toBe(true);
  });

  it("marks exceeding max_selections as invalid", () => {
    const result = validateItemSelection(saltCoffee, "size-m", [
      "opt-sugar-100",
      "opt-pearl",
      "opt-jelly",
      "opt-cream",
    ]);
    expect(result.valid).toBe(false);
    expect(result.errors.some((e) => e.kind === "MODIFIER_MAX" && e.groupId === "grp-topping")).toBe(true);
  });

  it("marks unavailable modifier option or unavailable item as invalid", () => {
    const withUnavailableMod = validateItemSelection(saltCoffee, "size-m", [
      "opt-sugar-100",
      "opt-foam-soldout",
    ]);
    expect(withUnavailableMod.valid).toBe(false);
    expect(withUnavailableMod.errors.some((e) => e.kind === "MODIFIER_UNAVAILABLE")).toBe(true);

    const unavailableItem: GuestMenuItem = { ...croissant, available: false };
    const soldOut = validateItemSelection(unavailableItem, null, []);
    expect(soldOut.valid).toBe(false);
    expect(soldOut.errors.some((e) => e.kind === "ITEM_UNAVAILABLE")).toBe(true);
  });
});
