import { describe, expect, it } from "bun:test";
import type { InventoryCostEntryResponse, InventoryIngredientResponse } from "@/api/generated/models";
import { formatVND } from "@/lib/utils";
import { AMBIGUOUS_QUANTITY_ERROR } from "./units";
import {
  checkCostEntry,
  checkIngredientName,
  defaultCostUnitKey,
  effectiveUnitKey,
  costEntryLabel,
  costLookup,
  costSourceLabel,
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

describe("checkCostEntry (RecordCost, spec §8.2)", () => {
  const milkRow = rows[0]!;
  const entry = (amount: string, quantity: string, unitKey = "own:can") => checkCostEntry(milkRow, { amount, quantity, unitKey });

  it("previews the cost per Stock Unit the server will record", () => {
    const ok = entry("25000", "1");
    expect(ok.ok && ok.costPerStockUnit).toBe(65.7895);
    expect(ok.ok && ok.unit.ref).toEqual({ ingredient_unit_id: "can" });
    const kg = entry("25.000", "1,5", "sys:kg");
    expect(kg.ok && kg.quantity).toBe(1.5);
  });

  it("asks for input until both fields are filled in", () => {
    expect(entry("", "1")).toEqual({ ok: false, error: null });
    expect(entry("25000", " ")).toEqual({ ok: false, error: null });
  });

  it("refuses a quantity written as 1.000 instead of recording a cost 1000x off", () => {
    expect(entry("25.000", "1.000", "sys:kg")).toEqual({ ok: false, error: AMBIGUOUS_QUANTITY_ERROR });
  });

  it("refuses what the server would refuse", () => {
    expect(entry("abc", "1")).toEqual({ ok: false, error: "Số tiền phải là số nguyên dương." });
    expect(entry("25000", "0")).toEqual({ ok: false, error: "Số lượng phải lớn hơn 0." });
    expect(entry("25000", "1", "own:gone")).toEqual({ ok: false, error: "Chọn đơn vị." });
    // 1 ₫ for 100 000 kg rounds to 0 per g: INVALID_AMOUNT on the server.
    expect(entry("1", "100000", "sys:kg")).toEqual({ ok: false, error: "Giá vốn mỗi g gần bằng 0: kiểm tra lại số tiền và số lượng." });
    expect(entry("200000000", "1", "sys:g")).toEqual({
      ok: false,
      error: `Giá vốn mỗi g vượt quá ${formatVND(100_000_000)}: kiểm tra lại số tiền và số lượng.`,
    });
    expect(entry("25000", "20000000", "sys:kg")).toEqual({ ok: false, error: "Số lượng quá lớn: tối đa 10000000000 g." });
  });
});

describe("cost form unit", () => {
  it("starts on the primary unit and falls back to it once the selected unit is deleted", () => {
    const milkRow = rows[0]!;
    expect(defaultCostUnitKey(milkRow)).toBe("own:can");
    expect(defaultCostUnitKey(rows[1]!)).toBe("sys:ml");
    expect(effectiveUnitKey(milkRow, "own:tbsp")).toBe("own:tbsp");
    expect(effectiveUnitKey({ ...milkRow, units: milkRow.units.filter((u) => u.id !== "tbsp") }, "own:tbsp")).toBe("own:can");
  });
});

describe("costSourceLabel", () => {
  it("labels entries that came from a Stock Receipt, and voided ones", () => {
    expect(costSourceLabel({ id: "a", receipt_id: "r1", voided: false })).toBe("Từ phiếu nhập");
    expect(costSourceLabel({ id: "b", receipt_id: "r1", voided: true })).toBe("Từ phiếu nhập · phiếu đã hủy");
    expect(costSourceLabel({ id: "c" })).toBeNull();
  });
});
