import type { InventoryCostEntryResponse, InventoryIngredientResponse } from "@/api/generated/models";
import { matchesSearch } from "@/lib/search";
import { formatVND } from "@/lib/utils";
import { entryUnitCost, type CostOf } from "./compose";
import {
  AMBIGUOUS_QUANTITY_ERROR,
  MAX_COST_PER_STOCK_UNIT,
  MAX_STOCK_QUANTITY,
  formatQty,
  isAmbiguousDecimal,
  largestUnit,
  ownUnitKey,
  parseAmount,
  parseDecimal,
  round2,
  round3,
  systemUnitKey,
  toOwnUnits,
  toStockQuantity,
  toStockUnit,
  unitLabel,
  unitOptionsFor,
  type OwnUnit,
  type StockUnit,
  type UnitOption,
} from "./units";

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

export function toIngredientRow(r: InventoryIngredientResponse): IngredientRow {
  return {
    id: r.id ?? "",
    name: r.name ?? "",
    kind: r.kind === "PREPARED" ? "PREPARED" : "RAW",
    stockUnit: toStockUnit(r.stock_unit),
    retired: r.retired === true,
    units: toOwnUnits(r.units),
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
  return largestUnit(row.units);
}

export function costPerUnit(row: IngredientRow, unit: OwnUnit): number | null {
  return row.costPerStockUnit === null ? null : round2(row.costPerStockUnit * unit.stockQuantity);
}

export function optionsFor(row: IngredientRow): UnitOption[] {
  return unitOptionsFor(row.stockUnit, row.units);
}

/** The cost form's starting unit: the primary unit, else the Stock Unit. */
export function defaultCostUnitKey(row: IngredientRow): string {
  const primary = primaryUnit(row);
  return primary ? ownUnitKey(primary.id) : systemUnitKey(row.stockUnit);
}

/** The selected unit while it still exists; after a units save removed it, the default unit. */
export function effectiveUnitKey(row: IngredientRow, unitKey: string): string {
  return optionsFor(row).some((o) => o.key === unitKey) ? unitKey : defaultCostUnitKey(row);
}

export type CostEntryCheck =
  | { ok: true; amountVnd: number; quantity: number; unit: UnitOption; costPerStockUnit: number }
  /** error is null while the form is not filled in yet. */
  | { ok: false; error: string | null };

/** "Giá nhập: [amount] cho [qty] [unit]", checked as RecordCost will check it (spec §8.2). */
export function checkCostEntry(row: IngredientRow, form: { amount: string; quantity: string; unitKey: string }): CostEntryCheck {
  if (form.amount.trim() === "" || form.quantity.trim() === "") return { ok: false, error: null };
  const amountVnd = parseAmount(form.amount);
  if (amountVnd === null || amountVnd <= 0) return { ok: false, error: "Số tiền phải là số nguyên dương." };
  if (isAmbiguousDecimal(form.quantity)) return { ok: false, error: AMBIGUOUS_QUANTITY_ERROR };
  const parsed = parseDecimal(form.quantity);
  const quantity = parsed === null ? 0 : round3(parsed);
  if (quantity <= 0) return { ok: false, error: "Số lượng phải lớn hơn 0." };
  const unit = optionsFor(row).find((o) => o.key === form.unitKey);
  if (!unit) return { ok: false, error: "Chọn đơn vị." };
  const stock = unitLabel(row.stockUnit);
  if (quantity > MAX_STOCK_QUANTITY || toStockQuantity(quantity, unit.factor) > MAX_STOCK_QUANTITY) {
    return { ok: false, error: `Số lượng quá lớn: tối đa ${formatQty(MAX_STOCK_QUANTITY)} ${stock}.` };
  }
  const costPerStockUnit = entryUnitCost(amountVnd, quantity, unit.factor);
  if (costPerStockUnit === null) return { ok: false, error: "Số lượng phải lớn hơn 0." };
  if (costPerStockUnit <= 0) return { ok: false, error: `Giá vốn mỗi ${stock} gần bằng 0: kiểm tra lại số tiền và số lượng.` };
  if (costPerStockUnit > MAX_COST_PER_STOCK_UNIT) {
    return { ok: false, error: `Giá vốn mỗi ${stock} vượt quá ${formatVND(MAX_COST_PER_STOCK_UNIT)}: kiểm tra lại số tiền và số lượng.` };
  }
  return { ok: true, amountVnd, quantity, unit, costPerStockUnit };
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

/** Where a cost entry came from (spec §7.4); null for one entered by hand. */
export function costSourceLabel(entry: InventoryCostEntryResponse): string | null {
  if (!entry.receipt_id) return null;
  return entry.voided ? "Từ phiếu nhập · phiếu đã hủy" : "Từ phiếu nhập";
}
