import { describe, expect, it } from "bun:test";
import type { InventoryCostEntryResponse, InventoryIngredientResponse } from "@/api/generated/models";
import { formatVND } from "@/lib/utils";
import {
  checkIngredientName,
  costEntryLabel,
  costLookup,
  costPerUnit,
  filterIngredients,
  pickable,
  primaryUnit,
  toIngredientRow,
  toIngredientRows,
} from "./ingredients";

const milk: InventoryIngredientResponse = {
  id: "milk",
  name: "Sữa đặc",
  kind: "RAW",
  stock_unit: "g",
  retired: false,
  units: [
    { id: "tbsp", name: "muỗng", stock_quantity: 15 },
    { id: "can", name: "lon", stock_quantity: 380 },
  ],
  cost_per_stock_unit: 0.05,
};
const base: InventoryIngredientResponse = { id: "base", name: "Cốt cà phê", kind: "PREPARED", stock_unit: "ml", retired: false, units: [] };
const old: InventoryIngredientResponse = { id: "old", name: "Đường cũ", kind: "RAW", stock_unit: "g", retired: true, units: [], cost_per_stock_unit: 0.02 };
const rows = toIngredientRows([milk, base, old]);

describe("ingredient rows", () => {
  it("maps the response and keeps no cost as null, never zero", () => {
    expect(rows[0]).toEqual({
      id: "milk",
      name: "Sữa đặc",
      kind: "RAW",
      stockUnit: "g",
      retired: false,
      units: [
        { id: "tbsp", name: "muỗng", stockQuantity: 15 },
        { id: "can", name: "lon", stockQuantity: 380 },
      ],
      costPerStockUnit: 0.05,
    });
    expect(rows[1]?.costPerStockUnit).toBeNull();
    const nulled = toIngredientRow({ ...milk, cost_per_stock_unit: null } as unknown as InventoryIngredientResponse);
    expect(nulled.costPerStockUnit).toBeNull();
    expect(toIngredientRows(null)).toEqual([]);
  });

  it("hides retired Ingredients unless asked, and searches without diacritics", () => {
    expect(filterIngredients(rows, "", false).map((r) => r.id)).toEqual(["milk", "base"]);
    expect(filterIngredients(rows, "", true).map((r) => r.id)).toEqual(["milk", "base", "old"]);
    expect(filterIngredients(rows, "sua dac", false).map((r) => r.id)).toEqual(["milk"]);
  });

  it("shows cost per the largest Ingredient Unit", () => {
    const row = rows[0]!;
    expect(primaryUnit(row)?.name).toBe("lon");
    expect(costPerUnit(row, primaryUnit(row)!)).toBe(19);
    expect(primaryUnit(rows[1]!)).toBeNull();
    expect(costPerUnit(rows[1]!, { id: "x", name: "x", stockQuantity: 10 })).toBeNull();
  });

  it("looks up costs by id", () => {
    const costOf = costLookup(rows);
    expect(costOf("milk")).toBe(0.05);
    expect(costOf("base")).toBeNull();
    expect(costOf("missing")).toBeNull();
  });

  it("offers active, unused Ingredients to the picker, raw only for a Batch Recipe", () => {
    expect(pickable(rows, { excludeIds: new Set(), rawOnly: false, query: "" }).map((r) => r.id)).toEqual(["milk", "base"]);
    expect(pickable(rows, { excludeIds: new Set(["milk"]), rawOnly: false, query: "" }).map((r) => r.id)).toEqual(["base"]);
    expect(pickable(rows, { excludeIds: new Set(), rawOnly: true, query: "" }).map((r) => r.id)).toEqual(["milk"]);
    expect(pickable(rows, { excludeIds: new Set(), rawOnly: false, query: "cot" }).map((r) => r.id)).toEqual(["base"]);
  });

  it("normalizes and bounds an Ingredient name", () => {
    expect(checkIngredientName("  Sữa   đặc ")).toEqual({ ok: true, value: "Sữa đặc" });
    expect(checkIngredientName("   ")).toEqual({ ok: false, error: "Nhập tên nguyên liệu." });
    expect(checkIngredientName("a".repeat(121))).toEqual({ ok: false, error: "Tên tối đa 120 ký tự." });
  });

  it("labels a cost entry as amount for quantity and unit", () => {
    const row = rows[0]!;
    const own: InventoryCostEntryResponse = { amount_vnd: 25000, quantity: 1, ingredient_unit_id: "can" };
    const system: InventoryCostEntryResponse = { amount_vnd: 180000, quantity: 2, unit_code: "kg" };
    expect(costEntryLabel(own, row)).toBe(`${formatVND(25000)} cho 1 lon`);
    expect(costEntryLabel(system, row)).toBe(`${formatVND(180000)} cho 2 kg`);
  });
});
