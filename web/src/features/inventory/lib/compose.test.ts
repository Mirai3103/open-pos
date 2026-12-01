import { describe, expect, it } from "bun:test";
import { batchUnitCost, compose, costDelta, entryUnitCost } from "./compose";

const COSTS: Record<string, number | null> = { milk: 0.05, coffee: 0.4, sugar: 0.02, cup: 1200, pearl: null };
const costOf = (id: string) => COSTS[id] ?? null;

describe("compose (spec §3.5)", () => {
  it("is NONE without a base Recipe, whatever the Options add", () => {
    expect(compose([], [[{ ingredientId: "sugar", stockQty: 10 }]], costOf)).toEqual({ lines: [], totalVnd: 0, status: "NONE" });
  });

  it("adds Option deltas per Ingredient, clamps at zero and drops empty lines", () => {
    const result = compose(
      [
        { ingredientId: "coffee", stockQty: 18 },
        { ingredientId: "sugar", stockQty: 20 },
        { ingredientId: "cup", stockQty: 1 },
      ],
      [[{ ingredientId: "sugar", stockQty: -30 }], [{ ingredientId: "milk", stockQty: 40 }]],
      costOf,
    );
    expect(result.lines).toEqual([
      { ingredientId: "coffee", stockQty: 18, lineCost: 7.2 },
      { ingredientId: "cup", stockQty: 1, lineCost: 1200 },
      { ingredientId: "milk", stockQty: 40, lineCost: 2 },
    ]);
    expect(result.totalVnd).toBe(1209.2);
    expect(result.status).toBe("COMPLETE");
  });

  it("is PARTIAL when a resulting line has no cost, and leaves it out of the total", () => {
    const result = compose([{ ingredientId: "pearl", stockQty: 50 }, { ingredientId: "cup", stockQty: 1 }], [], costOf);
    expect(result.status).toBe("PARTIAL");
    expect(result.lines[0]).toEqual({ ingredientId: "pearl", stockQty: 50, lineCost: null });
    expect(result.totalVnd).toBe(1200);
  });

  it("is COMPLETE when an Option removes the uncosted Ingredient entirely", () => {
    const result = compose(
      [{ ingredientId: "pearl", stockQty: 50 }, { ingredientId: "cup", stockQty: 1 }],
      [[{ ingredientId: "pearl", stockQty: -50 }]],
      costOf,
    );
    expect(result.status).toBe("COMPLETE");
    expect(result.lines.map((l) => l.ingredientId)).toEqual(["cup"]);
  });
});

describe("costDelta", () => {
  it("costs an Option's own lines, negative where it removes", () => {
    expect(
      costDelta([{ ingredientId: "sugar", stockQty: -10 }, { ingredientId: "milk", stockQty: 20 }], costOf),
    ).toEqual({ costVnd: 0.8, complete: true });
  });

  it("is incomplete when a line has no cost", () => {
    expect(costDelta([{ ingredientId: "pearl", stockQty: 10 }], costOf)).toEqual({ costVnd: 0, complete: false });
  });

  it("is zero and complete with no lines", () => {
    expect(costDelta([], costOf)).toEqual({ costVnd: 0, complete: true });
  });
});

describe("batchUnitCost (spec §3.2)", () => {
  it("divides the batch's raw cost by its yield", () => {
    expect(batchUnitCost([{ ingredientId: "coffee", stockQty: 100 }, { ingredientId: "sugar", stockQty: 500 }], 1000, costOf)).toBe(0.05);
  });

  it("has no cost without lines, without a yield, or with an uncosted raw input", () => {
    expect(batchUnitCost([], 1000, costOf)).toBeNull();
    expect(batchUnitCost([{ ingredientId: "coffee", stockQty: 100 }], 0, costOf)).toBeNull();
    expect(batchUnitCost([{ ingredientId: "pearl", stockQty: 100 }], 1000, costOf)).toBeNull();
  });
});

describe("entryUnitCost", () => {
  it("derives the cost per Stock Unit from a purchase price", () => {
    expect(entryUnitCost(25000, 1, 380)).toBe(65.7895);
    expect(entryUnitCost(180000, 1, 1000)).toBe(180);
    expect(entryUnitCost(25000, 0.3333, 1000)).toBe(75.0751);
  });

  it("refuses a non-positive amount or quantity", () => {
    expect(entryUnitCost(0, 1, 380)).toBeNull();
    expect(entryUnitCost(25000, 0, 380)).toBeNull();
  });
});
