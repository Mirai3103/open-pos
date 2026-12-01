import { describe, expect, it } from "bun:test";
import type { InventoryRecipeResponse } from "@/api/generated/models";
import { costLookup, indexIngredients, toIngredientRows } from "./ingredients";
import { AMBIGUOUS_QUANTITY_ERROR } from "./units";
import { addLine, batchPreviewCost, batchYieldError, checkDraft, draftFromRecipe, draftLineCost, isDraftValid, removeLine, updateLine, type DraftLine } from "./recipe-draft";

const rows = toIngredientRows([
  {
    id: "milk",
    name: "Sữa đặc",
    kind: "RAW",
    stock_unit: "g",
    retired: false,
    units: [
      { id: "tbsp", name: "muỗng", stock_quantity: 15 },
      { id: "silo", name: "silo", stock_quantity: 1_000_000 },
    ],
    cost_per_stock_unit: 0.05,
  },
  { id: "base", name: "Cốt cà phê", kind: "PREPARED", stock_unit: "ml", retired: false, units: [] },
]);
const byId = indexIngredients(rows);

describe("draft lines", () => {
  it("loads a stored Recipe in its entered units", () => {
    const recipe: InventoryRecipeResponse = {
      lines: [
        { ingredient_id: "milk", quantity: 2, ingredient_unit_id: "tbsp" },
        { ingredient_id: "base", quantity: 40, unit_code: "ml" },
      ],
    };
    expect(draftFromRecipe(recipe)).toEqual([
      { ingredientId: "milk", quantity: "2", unitKey: "own:tbsp" },
      { ingredientId: "base", quantity: "40", unitKey: "sys:ml" },
    ]);
    expect(draftFromRecipe(null)).toEqual([]);
    // A saved 1.125 must not come back as "1.125", which the editor would refuse as ambiguous.
    expect(draftFromRecipe({ lines: [{ ingredient_id: "milk", quantity: 1.125, unit_code: "kg" }] })[0]?.quantity).toBe("1,125");
  });

  it("adds an Ingredient once, in its Stock Unit", () => {
    const one = addLine([], rows[0]!);
    expect(one).toEqual([{ ingredientId: "milk", quantity: "", unitKey: "sys:g" }]);
    expect(addLine(one, rows[0]!)).toBe(one);
    expect(updateLine(one, "milk", { quantity: "3" })[0]?.quantity).toBe("3");
    expect(removeLine(one, "milk")).toEqual([]);
  });
});

describe("checkDraft", () => {
  const line = (quantity: string, unitKey = "sys:g", ingredientId = "milk"): DraftLine => ({ ingredientId, quantity, unitKey });

  it("normalizes valid lines to Stock Units and builds the request lines", () => {
    const check = checkDraft([line("2", "own:tbsp"), line("0,5", "sys:kg")].slice(0, 1), "base", byId);
    expect(isDraftValid(check)).toBe(true);
    expect(check.inputs).toEqual([{ ingredient_id: "milk", quantity: 2, unit: { ingredient_unit_id: "tbsp" } }]);
    expect(check.stockLines).toEqual([{ ingredientId: "milk", stockQty: 30 }]);
    const kg = checkDraft([line("0,5", "sys:kg")], "base", byId);
    expect(kg.stockLines).toEqual([{ ingredientId: "milk", stockQty: 500 }]);
  });

  it("needs positive quantities for a base Recipe and non-zero ones for an Option", () => {
    expect(checkDraft([line("0")], "base", byId).errors.milk).toBe("Số lượng phải lớn hơn 0.");
    expect(checkDraft([line("-5")], "base", byId).errors.milk).toBe("Số lượng phải lớn hơn 0.");
    expect(isDraftValid(checkDraft([line("-5")], "delta", byId))).toBe(true);
    expect(checkDraft([line("0")], "delta", byId).errors.milk).toBe("Số lượng phải khác 0 (số âm để bớt).");
    expect(checkDraft([line("")], "base", byId).errors.milk).toBe("Nhập số lượng.");
    expect(checkDraft([line("100001")], "base", byId).errors.milk).toBe("Số lượng tối đa 100000.");
    expect(checkDraft([line("1.000")], "base", byId).errors.milk).toBe(AMBIGUOUS_QUANTITY_ERROR);
  });

  it("refuses a line whose Stock Units would pass the server's MaxStockQuantity", () => {
    expect(isDraftValid(checkDraft([line("10000", "own:silo")], "base", byId))).toBe(true);
    expect(checkDraft([line("10001", "own:silo")], "base", byId).errors.milk).toBe("Số lượng quá lớn với đơn vị này.");
    expect(checkDraft([line("-10001", "own:silo")], "delta", byId).errors.milk).toBe("Số lượng quá lớn với đơn vị này.");
  });

  it("refuses a unit that does not convert, a prepared line in a Batch Recipe, and a vanished Ingredient", () => {
    expect(checkDraft([line("5", "sys:ml")], "base", byId).errors.milk).toBe("Đơn vị không quy đổi được.");
    expect(checkDraft([line("5", "sys:ml", "base")], "batch", byId).errors.base).toBe("Mẻ chế biến chỉ dùng nguyên liệu thô.");
    expect(checkDraft([line("5", "sys:g", "gone")], "base", byId).errors.gone).toBe("Nguyên liệu không còn tồn tại.");
  });

  it("limits a Recipe to 50 lines", () => {
    const many = Array.from({ length: 51 }, (_, i) => line("1", "sys:g", `x${i}`));
    expect(checkDraft(many, "base", byId).formError).toBe("Tối đa 50 nguyên liệu.");
  });

  it("costs a line live, or not at all when the Ingredient has no cost", () => {
    expect(draftLineCost(line("2", "own:tbsp"), "base", byId)).toBe(1.5);
    expect(draftLineCost(line("40", "sys:ml", "base"), "base", byId)).toBeNull();
    expect(draftLineCost(line(""), "base", byId)).toBeNull();
  });
});

describe("batchPreviewCost", () => {
  const raws = toIngredientRows([
    { id: "milk", name: "Sữa đặc", kind: "RAW", stock_unit: "g", retired: false, units: [], cost_per_stock_unit: 0.05 },
    { id: "sugar", name: "Đường", kind: "RAW", stock_unit: "g", retired: false, units: [], cost_per_stock_unit: 0.02 },
    { id: "free", name: "Nước", kind: "RAW", stock_unit: "ml", retired: false, units: [] },
  ]);
  const rawById = indexIngredients(raws);
  const costOf = costLookup(raws);
  const milk: DraftLine = { ingredientId: "milk", quantity: "100", unitKey: "sys:g" };
  const sugar: DraftLine = { ingredientId: "sugar", quantity: "50", unitKey: "sys:g" };

  it("costs a valid draft with a valid yield", () => {
    // (100 x 0.05 + 50 x 0.02) / 200 = 0.03
    expect(batchPreviewCost(checkDraft([milk, sugar], "batch", rawById), 200, costOf)).toBe(0.03);
  });

  it("has no cost when a line is invalid and would be dropped", () => {
    const empty: DraftLine = { ingredientId: "sugar", quantity: "", unitKey: "sys:g" };
    expect(batchPreviewCost(checkDraft([milk, empty], "batch", rawById), 200, costOf)).toBeNull();
  });

  it("has no cost without a positive yield", () => {
    const check = checkDraft([milk], "batch", rawById);
    expect(batchPreviewCost(check, 0, costOf)).toBeNull();
    expect(batchPreviewCost(check, -5, costOf)).toBeNull();
  });

  it("has no cost when a line's Ingredient has no cost", () => {
    const water: DraftLine = { ingredientId: "free", quantity: "30", unitKey: "sys:ml" };
    expect(batchPreviewCost(checkDraft([milk, water], "batch", rawById), 200, costOf)).toBeNull();
  });
});

describe("batchYieldError", () => {
  it("needs a yield above 0 and within MaxStockQuantity, written unambiguously", () => {
    expect(batchYieldError("1000", 1000)).toBeNull();
    expect(batchYieldError("0", 0)).toBe("Sản lượng mẻ phải lớn hơn 0.");
    expect(batchYieldError("1.000", 0)).toBe(AMBIGUOUS_QUANTITY_ERROR);
    expect(batchYieldError("10000000001", 10_000_000_001)).toBe("Sản lượng mẻ tối đa 10000000000.");
  });
});
