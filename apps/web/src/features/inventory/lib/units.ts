import type { InventoryIngredientUnitResponse, InventoryUnitRef } from "@/api/generated/models";

export type StockUnit = "g" | "ml" | "piece";

export const STOCK_UNITS: readonly StockUnit[] = ["g", "ml", "piece"];

interface SystemUnitDef {
  code: string;
  base: StockUnit;
  factor: number;
  label: string;
}

/** Mirrors internal/inventory/units.go. The server stays authoritative. */
export const SYSTEM_UNITS: readonly SystemUnitDef[] = [
  { code: "g", base: "g", factor: 1, label: "g" },
  { code: "kg", base: "g", factor: 1000, label: "kg" },
  { code: "ml", base: "ml", factor: 1, label: "ml" },
  { code: "l", base: "ml", factor: 1000, label: "l" },
  { code: "piece", base: "piece", factor: 1, label: "cái" },
];

export function unitLabel(code: string): string {
  return SYSTEM_UNITS.find((u) => u.code === code)?.label ?? code;
}

/** One Ingredient Unit: a named number of Stock Units. */
export interface OwnUnit {
  id: string;
  name: string;
  stockQuantity: number;
}

/** The Ingredient Unit with the most Stock Units, usually the one bought (spec INV-1 §8.2). */
export function largestUnit(units: readonly OwnUnit[]): OwnUnit | null {
  return units.reduce<OwnUnit | null>((best, u) => (best === null || u.stockQuantity > best.stockQuantity ? u : best), null);
}

/** Anything but ml or piece reads as g, as the Ingredient list always has. */
export function toStockUnit(code: string | null | undefined): StockUnit {
  return code === "ml" || code === "piece" ? code : "g";
}

export function toOwnUnits(list: InventoryIngredientUnitResponse[] | null | undefined): OwnUnit[] {
  return (list ?? []).map((u) => ({ id: u.id ?? "", name: u.name ?? "", stockQuantity: u.stock_quantity ?? 0 }));
}

/** A unit a quantity of one Ingredient may be entered in. */
export interface UnitOption {
  key: string;
  label: string;
  /** Stock Units in one of this unit. */
  factor: number;
  ref: InventoryUnitRef;
}

export function systemUnitKey(code: string): string {
  return `sys:${code}`;
}

export function ownUnitKey(id: string): string {
  return `own:${id}`;
}

/**
 * No thousands grouping: in vi-VN "1.000" would read as one thousand here but
 * parseDecimal reads a dot as the decimal point. Quantities never show a
 * grouping dot, so what is displayed can be typed back unchanged.
 */
const qtyFormat = new Intl.NumberFormat("vi-VN", { maximumFractionDigits: 3, useGrouping: false });
const unitCostFormat = new Intl.NumberFormat("vi-VN", { maximumFractionDigits: 2 });

export function formatQty(n: number): string {
  return qtyFormat.format(n);
}

/** A cost per Stock Unit, such as "65,79 ₫". Totals use formatVND instead. */
export function formatUnitCost(n: number): string {
  return `${unitCostFormat.format(n)} ₫`;
}

/**
 * Same-dimension system units, then the Ingredient's own units (spec §3.1).
 * Nothing else is ever offered, so the picker cannot produce UNIT_NOT_CONVERTIBLE.
 */
export function unitOptionsFor(stockUnit: string, units: readonly OwnUnit[]): UnitOption[] {
  const system: UnitOption[] = SYSTEM_UNITS.filter((u) => u.base === stockUnit).map((u) => ({
    key: systemUnitKey(u.code),
    label: u.label,
    factor: u.factor,
    ref: { unit_code: u.code },
  }));
  const own: UnitOption[] = units.map((u) => ({
    key: ownUnitKey(u.id),
    label: `${u.name} (${formatQty(u.stockQuantity)} ${unitLabel(stockUnit)})`,
    factor: u.stockQuantity,
    ref: { ingredient_unit_id: u.id },
  }));
  return [...system, ...own];
}

/** The option key of a stored line or cost entry. */
export function unitKeyOf(ref: { unit_code?: string | null; ingredient_unit_id?: string | null }): string {
  if (ref.ingredient_unit_id) return ownUnitKey(ref.ingredient_unit_id);
  return systemUnitKey(ref.unit_code ?? "");
}

/** Half away from zero, as Go's math.Round. */
function roundTo(v: number, places: number): number {
  const p = 10 ** places;
  return (Math.sign(v) * Math.round(Math.abs(v) * p)) / p;
}

export const round2 = (v: number): number => roundTo(v, 2);
export const round3 = (v: number): number => roundTo(v, 3);
export const round4 = (v: number): number => roundTo(v, 4);

/** Server bounds (internal/inventory/domain.go). */
export const MAX_STOCK_QUANTITY = 10_000_000_000;
export const MAX_COST_PER_STOCK_UNIT = 100_000_000;

/** Rounds twice like the server: the entered quantity to 3 decimals, then the product. */
export function toStockQuantity(quantity: number, factor: number): number {
  return round3(round3(quantity) * factor);
}

/**
 * "1.000" or "12.500": a dot before exactly three digits. In vi-VN, as in every
 * VND amount on screen, that dot groups thousands; read as a decimal point it
 * silently scales a cost by 1000, so the input is refused. A comma is always
 * the decimal mark ("1,500" is one and a half), and a leading zero ("0.500")
 * is never a thousands group.
 */
export function isAmbiguousDecimal(input: string): boolean {
  return /^-?[1-9]\d{0,2}(\.\d{3})+$/.test(input.replace(/\s/g, ""));
}

export const AMBIGUOUS_QUANTITY_ERROR = "Không rõ là số nghìn hay số lẻ: viết 1000 cho một nghìn, 1,5 cho một phẩy năm.";

/** "0,5" or "0.5". Thousands separators are not accepted in quantities, and "1.000" is refused as ambiguous. Saved values come back through formatQty. */
export function parseDecimal(input: string): number | null {
  if (isAmbiguousDecimal(input)) return null;
  const s = input.replace(/\s/g, "").replace(",", ".");
  if (!/^-?(\d+(\.\d*)?|\.\d+)$/.test(s)) return null;
  const n = Number(s);
  return Number.isFinite(n) ? n : null;
}

/**
 * A whole, non-negative VND amount: plain digits, or digits grouped in 3-digit blocks
 * with ".", "," or spaces. A trailing "₫" is ignored. Anything else (e.g. "25,5") is rejected
 * rather than silently read as a different price.
 */
export function parseAmount(input: string): number | null {
  const t = input.replace(/₫/g, "").trim();
  if (!/^\d+$/.test(t) && !/^\d{1,3}([.,\s  ]\d{3})+$/.test(t)) return null;
  const s = t.replace(/\D/g, "");
  const n = Number(s);
  return Number.isSafeInteger(n) ? n : null;
}
