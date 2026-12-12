import { round2, round3, round4, toStockQuantity } from "./units";

export type CostStatus = "COMPLETE" | "PARTIAL" | "NONE";

/** One recipe line already normalized to its Ingredient's Stock Unit. */
export interface StockLine {
  ingredientId: string;
  stockQty: number;
}

export interface CostedLine extends StockLine {
  /** Null when the Ingredient has no cost. */
  lineCost: number | null;
}

export interface Composition {
  lines: CostedLine[];
  totalVnd: number;
  status: CostStatus;
}

/** The current cost of one Stock Unit, or null when the Ingredient has none. */
export type CostOf = (ingredientId: string) => number | null;

function sumByIngredient(groups: readonly (readonly StockLine[])[]): StockLine[] {
  const totals = new Map<string, number>();
  for (const lines of groups) {
    for (const l of lines) totals.set(l.ingredientId, (totals.get(l.ingredientId) ?? 0) + l.stockQty);
  }
  return [...totals].map(([ingredientId, stockQty]) => ({ ingredientId, stockQty }));
}

/**
 * Spec §3.5, mirroring Book.Compose: the base Recipe plus every Option's
 * delta summed per Ingredient, clamped at zero, each line costed. For live
 * previews only. The server's figures are authoritative.
 */
export function compose(base: readonly StockLine[], deltas: readonly (readonly StockLine[])[], costOf: CostOf): Composition {
  if (base.length === 0) return { lines: [], totalVnd: 0, status: "NONE" };
  let status: CostStatus = "COMPLETE";
  let total = 0;
  const lines: CostedLine[] = [];
  for (const { ingredientId, stockQty } of sumByIngredient([base, ...deltas])) {
    const qty = round3(stockQty);
    if (qty <= 0) continue;
    const unitCost = costOf(ingredientId);
    const lineCost = unitCost === null ? null : round2(qty * unitCost);
    if (lineCost === null) status = "PARTIAL";
    else total += lineCost;
    lines.push({ ingredientId, stockQty: qty, lineCost });
  }
  return { lines, totalVnd: round2(total), status };
}

/** An Option's delta costed on its own (Book.OptionDelta). */
export function costDelta(lines: readonly StockLine[], costOf: CostOf): { costVnd: number; complete: boolean } {
  let cost = 0;
  let complete = true;
  for (const l of lines) {
    const c = costOf(l.ingredientId);
    if (c === null) {
      complete = false;
      continue;
    }
    cost += l.stockQty * c;
  }
  return { costVnd: round2(cost), complete };
}

/** A prepared Ingredient's cost per Stock Unit (spec §3.2), or null. */
export function batchUnitCost(lines: readonly StockLine[], yieldQty: number, costOf: CostOf): number | null {
  if (lines.length === 0 || yieldQty <= 0) return null;
  let total = 0;
  for (const l of lines) {
    const c = costOf(l.ingredientId);
    if (c === null) return null;
    total += l.stockQty * c;
  }
  return round4(total / yieldQty);
}

/** The cost per Stock Unit a purchase price records (RecordCost). */
export function entryUnitCost(amountVnd: number, quantity: number, factor: number): number | null {
  const stockQty = toStockQuantity(quantity, factor);
  if (amountVnd <= 0 || stockQty <= 0) return null;
  return round4(amountVnd / stockQty);
}
