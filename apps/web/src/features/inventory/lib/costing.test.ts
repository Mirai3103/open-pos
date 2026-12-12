import { describe, expect, it } from "bun:test";
import type { InventoryItemCosting, InventoryOptionCosting } from "@/api/generated/models";
import { formatVND } from "@/lib/utils";
import {
  bareSizeName,
  filterCosting,
  formatPct,
  formatSignedVND,
  marginPct,
  optionBadge,
  statusBadge,
  summarizeCosting,
  targetForOption,
  targetForRow,
  toCostingCategories,
  toOptionGroups,
  toPreparedRows,
} from "./costing";

const items = [
  { menu_item_id: "cf", item_name: "Cà phê sữa", category_id: "c1", category_name: "Cà phê", size_id: null, size_name: null, price_vnd: 25000, cost_vnd: 6200.5, margin_vnd: 18799.5, margin_pct: 75.2, cost_status: "COMPLETE", item_recipe_ignored: false },
  { menu_item_id: "ts", item_name: "Trà sữa", category_id: "c2", category_name: "Trà sữa", size_id: "m", size_name: "M", price_vnd: 30000, cost_vnd: 9000, margin_vnd: 21000, margin_pct: 70, cost_status: "PARTIAL", item_recipe_ignored: true },
  { menu_item_id: "ts", item_name: "Trà sữa", category_id: "c2", category_name: "Trà sữa", size_id: "l", size_name: "L", price_vnd: 35000, cost_vnd: 0, margin_vnd: 35000, margin_pct: 100, cost_status: "NONE", item_recipe_ignored: true },
] as unknown as InventoryItemCosting[];

const options: InventoryOptionCosting[] = [
  { modifier_option_id: "pearl", option_name: "Trân châu", group_id: "g1", group_name: "Topping", surcharge_vnd: 5000, has_recipe: false, cost_delta_vnd: 0, complete: true, priced_without_recipe: true },
  { modifier_option_id: "less", option_name: "Ít đường", group_id: "g2", group_name: "Độ ngọt", surcharge_vnd: 0, has_recipe: true, cost_delta_vnd: -120, complete: true, priced_without_recipe: false },
];

describe("menu costing rows", () => {
  const categories = toCostingCategories(items);

  it("groups rows by Category, then Menu Item, keeping the server's order", () => {
    expect(categories.map((c) => c.name)).toEqual(["Cà phê", "Trà sữa"]);
    expect(categories[1]?.items).toHaveLength(1);
    expect(categories[1]?.items[0]?.rows.map((r) => r.sizeName)).toEqual(["M", "L"]);
    expect(categories[1]?.items[0]?.itemRecipeIgnored).toBe(true);
  });

  it("owns a Size row by the Size and an unsized row by the item", () => {
    expect(categories[0]?.items[0]?.rows[0]).toMatchObject({ ownerKind: "menu-item", ownerId: "cf", sizeName: null, marginPct: 75.2 });
    expect(categories[1]?.items[0]?.rows[0]).toMatchObject({ ownerKind: "size", ownerId: "m", status: "PARTIAL" });
  });

  it("searches items and categories without diacritics", () => {
    expect(filterCosting(categories, "tra sua").map((c) => c.name)).toEqual(["Trà sữa"]);
    expect(filterCosting(categories, "").length).toBe(2);
  });

  it("labels the two incomplete states", () => {
    expect(statusBadge("NONE")).toEqual({ label: "Chưa có công thức", tone: "destructive" });
    expect(statusBadge("PARTIAL")).toEqual({ label: "Thiếu giá NL", tone: "warning" });
    expect(statusBadge("COMPLETE")).toBeNull();
  });

  it("summarizes what still needs work", () => {
    expect(summarizeCosting(categories, toOptionGroups(options))).toEqual({ rows: 3, noRecipe: 1, missingCost: 1, pricedWithoutRecipe: 1 });
  });
});

describe("options and prepared Ingredients", () => {
  it("groups Options and flags a priced Option with no Recipe", () => {
    const groups = toOptionGroups(options);
    expect(groups.map((g) => g.name)).toEqual(["Topping", "Độ ngọt"]);
    expect(optionBadge(groups[0]!.options[0]!)).toEqual({ label: "Có phụ thu nhưng chưa có công thức", tone: "warning" });
    expect(optionBadge(groups[1]!.options[0]!)).toBeNull();
  });

  it("keeps a prepared Ingredient's missing cost as null", () => {
    expect(toPreparedRows([{ ingredient_id: "b", name: "Cốt cà phê", stock_unit: "ml" }])).toEqual([
      { id: "b", name: "Cốt cà phê", stockUnit: "ml", costPerStockUnit: null },
    ]);
  });
});

describe("recipe targets", () => {
  const categories = toCostingCategories(items);

  it("offers sibling Sizes that have a Recipe, and the ignored item Recipe, as copy sources", () => {
    const item = categories[1]!.items[0]!;
    const target = targetForRow(item, item.rows[1]!);
    expect(target).toMatchObject({ ownerKind: "size", ownerId: "l", title: "Trà sữa · L", mode: "base", priceVnd: 35000 });
    expect(target.copySources).toEqual([
      { label: "Sao chép từ size M", ownerKind: "size", ownerId: "m" },
      { label: "Sao chép từ công thức cũ của món", ownerKind: "menu-item", ownerId: "ts" },
    ]);
  });

  it("names a copy source once for Sizes whose name already starts with 'Size'", () => {
    const seeded = [
      { menu_item_id: "cf", item_name: "Cà phê đen đá", category_id: "c1", category_name: "Cà phê", size_id: "s", size_name: "Size S", price_vnd: 25000, cost_vnd: 8000, margin_vnd: 17000, margin_pct: 68, cost_status: "COMPLETE", item_recipe_ignored: false },
      { menu_item_id: "cf", item_name: "Cà phê đen đá", category_id: "c1", category_name: "Cà phê", size_id: "l", size_name: "Size L", price_vnd: 35000, cost_vnd: 0, margin_vnd: 35000, margin_pct: 100, cost_status: "NONE", item_recipe_ignored: false },
    ] as unknown as InventoryItemCosting[];
    const item = toCostingCategories(seeded)[0]!.items[0]!;
    expect(targetForRow(item, item.rows[1]!).copySources).toEqual([
      { label: "Sao chép từ size S", ownerKind: "size", ownerId: "s" },
    ]);
  });

  it("edits an Option as a delta", () => {
    expect(targetForOption(toOptionGroups(options)[0]!.options[0]!)).toMatchObject({
      ownerKind: "modifier-option",
      ownerId: "pearl",
      title: "Trân châu",
      mode: "delta",
      priceVnd: 5000,
      copySources: [],
    });
  });
});

describe("number formatting", () => {
  it("computes and formats margins and signed deltas", () => {
    expect(marginPct(25000, 6250)).toBe(75);
    expect(marginPct(0, 100)).toBeNull();
    expect(formatPct(75.25)).toBe("75,3%");
    expect(formatPct(null)).toBe("—");
    expect(formatSignedVND(1200)).toBe(`+${formatVND(1200)}`);
    expect(formatSignedVND(-120)).toBe(formatVND(-120));
  });
});

describe("size display names", () => {
  it("never doubles a 'Size' prefix", () => {
    expect(bareSizeName("Size S")).toBe("S");
    expect(bareSizeName("size xl")).toBe("xl");
    expect(bareSizeName("M")).toBe("M");
  });
});
