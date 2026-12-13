import { describe, expect, it } from "bun:test";
import type { GuestMenuCategory, GuestMenuItem, GuestMenuModifierGroup } from "../lib/api";
import type { CartItem } from "../lib/cart-store";
import {
  buildCartInputFromSelection,
  clampPreparationNote,
  formatModifierGroupHint,
  getFeaturedItems,
  getInitialCustomizerState,
  hasMultipleSizePrices,
  toggleModifierSelection,
} from "./menu-helpers";

const sugarGroup: GuestMenuModifierGroup = {
  id: "grp-sugar",
  name: "Độ ngọt",
  min_selections: 1,
  max_selections: 1,
  default_option_ids: ["opt-sugar-100"],
  options: [
    { id: "opt-sugar-50", name: "Ít ngọt", surcharge_vnd: 0, available: true },
    { id: "opt-sugar-100", name: "Vừa ngọt", surcharge_vnd: 0, available: true },
    { id: "opt-sugar-120", name: "Ngọt đậm", surcharge_vnd: 0, available: false },
  ],
};

const optionalSingleGroup: GuestMenuModifierGroup = {
  id: "grp-milk",
  name: "Loại sữa",
  min_selections: 0,
  max_selections: 1,
  default_option_ids: [],
  options: [
    { id: "opt-oat", name: "Sữa yến mạch", surcharge_vnd: 12_000, available: true },
    { id: "opt-almond", name: "Sữa hạnh nhân", surcharge_vnd: 12_000, available: true },
  ],
};

const toppingGroup: GuestMenuModifierGroup = {
  id: "grp-topping",
  name: "Thêm topping",
  min_selections: 0,
  max_selections: 2,
  default_option_ids: [],
  options: [
    { id: "opt-cream", name: "Kem trứng muối", surcharge_vnd: 12_000, available: true },
    { id: "opt-pearl", name: "Trân châu trắng", surcharge_vnd: 10_000, available: true },
    { id: "opt-shot", name: "Thêm shot Espresso", surcharge_vnd: 15_000, available: true },
    { id: "opt-jelly", name: "Thạch cà phê", surcharge_vnd: 8_000, available: false },
  ],
};

const saltCoffee: GuestMenuItem = {
  id: "item-salt-coffee",
  name: "Cà Phê Muối",
  description: "Cà phê phin · Kem mặn béo mịn",
  badge: "Best seller",
  image_url: "/media/salt-coffee.jpg",
  available: true,
  direct_price_vnd: null,
  sizes: [
    { id: "size-m", name: "Size M", price_vnd: 45_000, available: true },
    { id: "size-l", name: "Size L", price_vnd: 53_000, available: true },
  ],
  modifier_groups: [sugarGroup, optionalSingleGroup, toppingGroup],
};

describe("getFeaturedItems", () => {
  it("picks up to 3 badged items, prioritizing available items and omitting blank badges", () => {
    const mkItem = (id: string, badge: string | null, available = true): GuestMenuItem => ({
      ...saltCoffee,
      id,
      name: id,
      badge,
      available,
    });

    const categories: GuestMenuCategory[] = [
      {
        id: "cat-1",
        name: "Cà phê",
        icon: null,
        items: [
          mkItem("a", "   ", true),
          mkItem("b", "Tạm hết đặc biệt", false),
          mkItem("c", "Signature", true),
          mkItem("d", "Mới", true),
        ],
      },
      {
        id: "cat-2",
        name: "Trà",
        icon: null,
        items: [
          mkItem("c", "Signature", true), // duplicate id
          mkItem("e", "Yêu thích", true),
          mkItem("f", "Đặc biệt", true),
        ],
      },
    ];

    const featured = getFeaturedItems(categories);
    expect(featured.map((i) => i.id)).toEqual(["c", "d", "e"]);
  });

  it("returns empty array when no items carry a badge", () => {
    const categories: GuestMenuCategory[] = [
      {
        id: "cat-1",
        name: "Cà phê",
        icon: null,
        items: [{ ...saltCoffee, badge: null }],
      },
    ];
    expect(getFeaturedItems(categories)).toEqual([]);
  });
});

describe("hasMultipleSizePrices", () => {
  it("returns true when available sizes have distinct prices", () => {
    expect(hasMultipleSizePrices(saltCoffee)).toBe(true);
  });

  it("returns false for unsized items or single-price sizes", () => {
    expect(hasMultipleSizePrices({ ...saltCoffee, sizes: [], direct_price_vnd: 39_000 })).toBe(
      false,
    );
    expect(
      hasMultipleSizePrices({
        ...saltCoffee,
        sizes: [
          { id: "m", name: "M", price_vnd: 45_000, available: true },
          { id: "l", name: "L", price_vnd: 45_000, available: true },
        ],
      }),
    ).toBe(false);
  });
});

describe("formatModifierGroupHint", () => {
  it("formats required and optional bounds cleanly in Vietnamese", () => {
    expect(formatModifierGroupHint(sugarGroup)).toBe("Bắt buộc");
    expect(formatModifierGroupHint(optionalSingleGroup)).toBe("Tùy chọn");
    expect(formatModifierGroupHint(toppingGroup)).toBe("Tùy chọn · Tối đa 2");
    expect(
      formatModifierGroupHint({ ...toppingGroup, min_selections: 2, max_selections: 2 }),
    ).toBe("Chọn 2");
    expect(
      formatModifierGroupHint({ ...toppingGroup, min_selections: 1, max_selections: 3 }),
    ).toBe("Bắt buộc · Tối đa 3");
  });
});

describe("toggleModifierSelection", () => {
  it("replaces previous choice in required single-select and refuses to clear when min=1", () => {
    const afterSwitch = toggleModifierSelection(["opt-sugar-100"], sugarGroup, "opt-sugar-50");
    expect(afterSwitch).toEqual(["opt-sugar-50"]);

    const afterTapAgain = toggleModifierSelection(afterSwitch, sugarGroup, "opt-sugar-50");
    expect(afterTapAgain).toEqual(["opt-sugar-50"]);
  });

  it("allows toggling off optional single-select (min=0, max=1)", () => {
    const selected = toggleModifierSelection([], optionalSingleGroup, "opt-oat");
    expect(selected).toEqual(["opt-oat"]);

    const cleared = toggleModifierSelection(selected, optionalSingleGroup, "opt-oat");
    expect(cleared).toEqual([]);
  });

  it("enforces max_selections in multi-select and ignores unavailable options", () => {
    let ids = toggleModifierSelection([], toppingGroup, "opt-cream");
    ids = toggleModifierSelection(ids, toppingGroup, "opt-pearl");
    expect(ids).toEqual(["opt-cream", "opt-pearl"]);

    // Third choice ignored because max_selections === 2
    const capped = toggleModifierSelection(ids, toppingGroup, "opt-shot");
    expect(capped).toEqual(["opt-cream", "opt-pearl"]);

    // Deselect works and frees slot
    const removed = toggleModifierSelection(capped, toppingGroup, "opt-cream");
    expect(removed).toEqual(["opt-pearl"]);

    // Unavailable option cannot be selected
    const withUnavailable = toggleModifierSelection(removed, toppingGroup, "opt-jelly");
    expect(withUnavailable).toEqual(["opt-pearl"]);
  });

  it("allows deselecting a stale unavailable option during edit", () => {
    const cleared = toggleModifierSelection(["opt-sugar-120"], sugarGroup, "opt-sugar-120");
    expect(cleared).toEqual([]);
  });
});

describe("getInitialCustomizerState & buildCartInputFromSelection", () => {
  it("pre-fills defaults for new item and preserves cart line when editing", () => {
    const fresh = getInitialCustomizerState(saltCoffee);
    expect(fresh).toEqual({
      sizeId: "size-m",
      modifierOptionIds: ["opt-sugar-100"],
      quantity: 1,
      note: "",
    });

    const existing: CartItem = {
      key: "existing-key",
      menuItemId: saltCoffee.id,
      itemName: saltCoffee.name,
      imageUrl: saltCoffee.image_url,
      sizeId: "size-l",
      sizeName: "Size L",
      modifierOptionIds: ["opt-cream", "opt-sugar-50"],
      modifiers: [],
      unitPriceVnd: 65_000,
      quantity: 2,
      preparationNote: "Ít đá",
    };

    const editing = getInitialCustomizerState(saltCoffee, existing);
    expect(editing).toEqual({
      sizeId: "size-l",
      modifierOptionIds: ["opt-cream", "opt-sugar-50"],
      quantity: 2,
      note: "Ít đá",
    });

    const payload = buildCartInputFromSelection(
      saltCoffee,
      editing.sizeId,
      editing.modifierOptionIds,
      editing.quantity,
      "  Ít đá thôi  ",
    );
    expect(payload.unitPriceVnd).toBe(65_000);
    expect(payload.sizeName).toBe("Size L");
    expect(payload.modifiers).toEqual([
      { optionId: "opt-sugar-50", name: "Ít ngọt", surchargeVnd: 0 },
      { optionId: "opt-cream", name: "Kem trứng muối", surchargeVnd: 12_000 },
    ]);
    expect(payload.preparationNote).toBe("Ít đá thôi");
  });

  it("clamps preparation note to 200 code points", () => {
    const longNote = "á".repeat(250);
    expect(Array.from(clampPreparationNote(longNote)).length).toBe(200);
  });
});
