import { describe, expect, it } from "bun:test";
import { MAX_BATCHES, MIN_BATCHES, batchPreview, batchSavedMessage, stepBatches, toBatchOptions } from "./batch-production";

const [pearls, syrup] = toBatchOptions([
  {
    ingredient_id: "pearl",
    name: "Trân châu đen",
    stock_unit: "g",
    units: [],
    yield_stock_quantity: 1000,
    lines: [
      { ingredient_id: "tapioca", ingredient_name: "bột năng", stock_unit: "g", stock_quantity: 200 },
      { ingredient_id: "sugar", ingredient_name: "đường", stock_unit: "g", stock_quantity: 100 },
    ],
    stock: -300,
  },
  { ingredient_id: "syrup", name: "Syrup", stock_unit: "ml", yield_stock_quantity: 500, lines: [] },
]);

describe("toBatchOptions", () => {
  it("maps options and keeps no stock apart from zero", () => {
    expect(pearls).toMatchObject({ id: "pearl", stockUnit: "g", yieldStockQuantity: 1000, stock: -300 });
    expect(pearls.inputs).toEqual([
      { ingredientId: "tapioca", name: "bột năng", stockUnit: "g", stockQuantity: 200 },
      { ingredientId: "sugar", name: "đường", stockUnit: "g", stockQuantity: 100 },
    ]);
    expect(syrup).toMatchObject({ stockUnit: "ml", inputs: [], units: [], stock: null });
    expect(toBatchOptions(null)).toEqual([]);
  });
});

describe("stepBatches", () => {
  it("moves by 0.5 between 0.5 and 100", () => {
    expect(stepBatches(1, 1)).toBe(1.5);
    expect(stepBatches(1.5, -1)).toBe(1);
    expect(stepBatches(MIN_BATCHES, -1)).toBe(0.5);
    expect(stepBatches(MAX_BATCHES, 1)).toBe(100);
  });
});

describe("batchPreview", () => {
  it("shows the yield, the inputs and the stock change, without costs", () => {
    expect(batchPreview(pearls, 1.5)).toEqual({
      yieldLabel: "1,5 kg Trân châu đen",
      inputsLabel: "300 g bột năng, 150 g đường",
      stockLabel: "-300 g → 1,2 kg",
    });
  });

  it("starts from no stock as from zero, and says so", () => {
    expect(batchPreview(syrup, 1).stockLabel).toBe("Chưa có số dư → 500 ml");
    expect(batchPreview(syrup, 1).inputsLabel).toBe("");
  });

  it("confirms with the batch count in vi-VN", () => {
    expect(batchSavedMessage("Trân châu đen", 1.5)).toBe("Đã ghi 1,5 mẻ Trân châu đen");
  });
});
