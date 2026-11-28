import type { InventoryCostEntryResponse, InventoryIngredientResponse } from "@/api/generated/models";
import { matchesSearch } from "@/lib/search";
import { formatVND } from "@/lib/utils";
import type { CostOf } from "./compose";
import { formatQty, round2, unitLabel, unitOptionsFor, type OwnUnit, type StockUnit, type UnitOption } from "./units";

export type IngredientKind = "RAW" | "PREPARED";

export const KIND_LABEL: Record<IngredientKind, string> = { RAW: "Thô", PREPARED: "Bán thành phẩm" };

export interface IngredientRow {
  id: string;
  name: string;
  kind: IngredientKind;
  stockUnit: StockUnit;
  retired: boolean;
  units: OwnUnit[];
  /** Null when the Ingredient has no cost (not zero), or the caller cannot view costs. */
  costPerStockUnit: number | null;
}

const toStockUnit = (code: string | undefined): StockUnit => (code === "ml" || code === "piece" ? code : "g");

export function toIngredientRow(r: InventoryIngredientResponse): IngredientRow {
  return {
    id: r.id ?? "",
    name: r.name ?? "",
    kind: r.kind === "PREPARED" ? "PREPARED" : "RAW",
    stockUnit: toStockUnit(r.stock_unit),
    retired: r.retired === true,
    units: (r.units ?? []).map((u) => ({ id: u.id ?? "", name: u.name ?? "", stockQuantity: u.stock_quantity ?? 0 })),
    costPerStockUnit: typeof r.cost_per_stock_unit === "number" ? r.cost_per_stock_unit : null,
  };
}

/** Keeps the server's order: active first. */
export function toIngredientRows(list: InventoryIngredientResponse[] | null | undefined): IngredientRow[] {
  return (list ?? []).map(toIngredientRow);
}

export function filterIngredients(rows: readonly IngredientRow[], query: string, showRetired: boolean): IngredientRow[] {
  return rows.filter((r) => (showRetired || !r.retired) && matchesSearch(query, r.name));
}

/** The unit shown beside the per-Stock-Unit cost: the largest, usually the one bought. */
export function primaryUnit(row: IngredientRow): OwnUnit | null {
  return row.units.reduce<OwnUnit | null>((best, u) => (best === null || u.stockQuantity > best.stockQuantity ? u : best), null);
}

export function costPerUnit(row: IngredientRow, unit: OwnUnit): number | null {
  return row.costPerStockUnit === null ? null : round2(row.costPerStockUnit * unit.stockQuantity);
}

export function optionsFor(row: IngredientRow): UnitOption[] {
  return unitOptionsFor(row.stockUnit, row.units);
}

export function indexIngredients(rows: readonly IngredientRow[]): Map<string, IngredientRow> {
  return new Map(rows.map((r) => [r.id, r]));
}

export function costLookup(rows: readonly IngredientRow[]): CostOf {
  const byId = indexIngredients(rows);
  return (id) => byId.get(id)?.costPerStockUnit ?? null;
}

const PICKER_LIMIT = 8;

/** Ingredients that may be added to a Recipe: active, not yet in it, raw only for a Batch Recipe (spec §3.3, §3.4). */
export function pickable(
  rows: readonly IngredientRow[],
  opts: { excludeIds: ReadonlySet<string>; rawOnly: boolean; query: string },
): IngredientRow[] {
  return rows
    .filter((r) => !r.retired && !opts.excludeIds.has(r.id) && (!opts.rawOnly || r.kind === "RAW") && matchesSearch(opts.query, r.name))
    .slice(0, PICKER_LIMIT);
}

export const MAX_INGREDIENT_NAME = 120;

/** Trims and collapses whitespace, as NormalizeName does on the server. */
export function normalizeName(s: string): string {
  return s.trim().replace(/\s+/g, " ");
}

export function checkIngredientName(s: string): { ok: true; value: string } | { ok: false; error: string } {
  const value = normalizeName(s);
  if (value === "") return { ok: false, error: "Nhập tên nguyên liệu." };
  if ([...value].length > MAX_INGREDIENT_NAME) return { ok: false, error: `Tên tối đa ${MAX_INGREDIENT_NAME} ký tự.` };
  return { ok: true, value };
}

export interface CreateIngredientForm {
  name: string;
  kind: IngredientKind;
  stockUnit: StockUnit;
}

export function emptyIngredientForm(): CreateIngredientForm {
  return { name: "", kind: "RAW", stockUnit: "g" };
}

/** "25.000 ₫ cho 1 lon", the spec's "Giá nhập: [amount] cho [qty] [unit]". */
export function costEntryLabel(entry: InventoryCostEntryResponse, row: IngredientRow): string {
  const unitName = entry.ingredient_unit_id
    ? (row.units.find((u) => u.id === entry.ingredient_unit_id)?.name ?? "đơn vị")
    : unitLabel(entry.unit_code ?? row.stockUnit);
  return `${formatVND(entry.amount_vnd ?? 0)} cho ${formatQty(entry.quantity ?? 0)} ${unitName}`;
}
