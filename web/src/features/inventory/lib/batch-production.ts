import type { InventoryBatchOption } from "@/api/generated/models";
import { displayQuantity } from "./stock";
import { formatQty, round3, toOwnUnits, toStockUnit, type OwnUnit, type StockUnit } from "./units";

/** One raw input of one batch, in its Stock Unit. */
export interface BatchInput {
  ingredientId: string;
  name: string;
  stockUnit: StockUnit;
  stockQuantity: number;
}

/** A prepared Ingredient a Barista can make (spec §6.2). It carries no cost. */
export interface BatchOptionItem {
  id: string;
  name: string;
  stockUnit: StockUnit;
  units: OwnUnit[];
  yieldStockQuantity: number;
  inputs: BatchInput[];
  stock: number | null;
}

export function toBatchOptions(list: InventoryBatchOption[] | null | undefined): BatchOptionItem[] {
  return (list ?? []).map((o) => ({
    id: o.ingredient_id ?? "",
    name: o.name ?? "",
    stockUnit: toStockUnit(o.stock_unit),
    units: toOwnUnits(o.units),
    yieldStockQuantity: o.yield_stock_quantity ?? 0,
    inputs: (o.lines ?? []).map((l) => ({
      ingredientId: l.ingredient_id ?? "",
      name: l.ingredient_name ?? "",
      stockUnit: toStockUnit(l.stock_unit),
      stockQuantity: l.stock_quantity ?? 0,
    })),
    stock: typeof o.stock === "number" ? o.stock : null,
  }));
}

/** The web offers steps of 0.5 (spec §3.3); the server takes up to 3 decimals, at most 100. */
export const BATCH_STEP = 0.5;
export const MIN_BATCHES = 0.5;
export const MAX_BATCHES = 100;

export function stepBatches(current: number, direction: 1 | -1): number {
  return Math.min(MAX_BATCHES, Math.max(MIN_BATCHES, round3(current + direction * BATCH_STEP)));
}

export interface BatchPreview {
  /** "1,5 kg Trân châu đen" */
  yieldLabel: string;
  /** "300 g bột năng, 150 g đường" */
  inputsLabel: string;
  /** "-300 g → 1,2 kg" */
  stockLabel: string;
}

/** Spec §7.2. Mirrors recipe × batches only to preview; the server stays authoritative. */
export function batchPreview(option: BatchOptionItem, batches: number): BatchPreview {
  const made = round3(option.yieldStockQuantity * batches);
  const inputsLabel = option.inputs
    .map((i) => `${displayQuantity(round3(i.stockQuantity * batches), i.stockUnit).main} ${i.name}`)
    .join(", ");
  const before = option.stock === null ? "Chưa có số dư" : displayQuantity(option.stock, option.stockUnit).main;
  const after = displayQuantity(round3((option.stock ?? 0) + made), option.stockUnit).main;
  return {
    yieldLabel: `${displayQuantity(made, option.stockUnit).main} ${option.name}`,
    inputsLabel,
    stockLabel: `${before} → ${after}`,
  };
}

export function batchSavedMessage(name: string, batches: number): string {
  return `Đã ghi ${formatQty(batches)} mẻ ${name}`;
}
