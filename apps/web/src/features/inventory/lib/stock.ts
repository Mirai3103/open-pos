import type { InventoryStockResponse, InventoryStockRow } from "@/api/generated/models";
import { matchesSearch } from "@/lib/search";
import type { IngredientKind } from "./ingredients";
import { dateKey } from "@/lib/date-range";
import { largestUnit, toOwnUnits, toStockUnit, type OwnUnit, type StockUnit } from "./units";

/** One Ingredient's Current Stock (spec §3.1). quantity is null when it has no stock entry yet, which is not zero. */
export interface StockItem {
  id: string;
  name: string;
  kind: IngredientKind;
  stockUnit: StockUnit;
  retired: boolean;
  units: OwnUnit[];
  quantity: number | null;
  negative: boolean;
  lastMovementAt: string | null;
  /** The latest "Tồn đúng là"; entries dated before it do not move stock. */
  lastSetAt: string | null;
  featureGap: boolean;
  /** Null without inventory.view_costs, without a cost, or unless the quantity is positive. */
  valueVnd: number | null;
}

export interface StockSnapshot {
  items: StockItem[];
  totalValueVnd: number | null;
}

const num = (v: number | null | undefined): number | null => (typeof v === "number" ? v : null);
const str = (v: string | null | undefined): string | null => (typeof v === "string" && v !== "" ? v : null);

function toStockItem(r: InventoryStockRow): StockItem {
  return {
    id: r.ingredient_id ?? "",
    name: r.name ?? "",
    kind: r.kind === "PREPARED" ? "PREPARED" : "RAW",
    stockUnit: toStockUnit(r.stock_unit),
    retired: r.retired === true,
    units: toOwnUnits(r.units),
    quantity: num(r.quantity),
    negative: r.negative === true,
    lastMovementAt: str(r.last_movement_at),
    lastSetAt: str(r.last_set_at),
    featureGap: r.feature_gap === true,
    valueVnd: num(r.value_vnd),
  };
}

/** Keeps the server's order: active Ingredients first. */
export function toStockSnapshot(res: InventoryStockResponse | null | undefined): StockSnapshot {
  return { items: (res?.rows ?? []).map(toStockItem), totalValueVnd: num(res?.total_value_vnd) };
}

export interface DisplayQuantity {
  /** "1,52 kg", "-300 g", "12 cái". */
  main: string;
  /** "≈ 4 lon" in the largest Ingredient Unit, or null when it has none. */
  approx: string | null;
}

/** Half away from zero, then never "-0". */
function roundDigits(v: number, digits: number): number {
  const p = 10 ** digits;
  const r = (Math.sign(v) * Math.round(Math.abs(v) * p)) / p;
  return r === 0 ? 0 : r;
}

const formatters = [0, 1, 2].map((d) => new Intl.NumberFormat("vi-VN", { maximumFractionDigits: d, useGrouping: false }));
const fmt = (v: number, digits: 0 | 1 | 2): string => formatters[digits].format(roundDigits(v, digits));

/** Spec §7.3. */
export function displayQuantity(qty: number, stockUnit: string, units: readonly OwnUnit[] = []): DisplayQuantity {
  let main: string;
  if (stockUnit === "piece") main = `${fmt(qty, 0)} cái`;
  else if (Math.abs(qty) >= 1000) main = `${fmt(qty / 1000, 2)} ${stockUnit === "ml" ? "l" : "kg"}`;
  else main = `${fmt(qty, 0)} ${stockUnit}`;
  const unit = largestUnit(units);
  const approx = unit && unit.stockQuantity > 0 ? `≈ ${fmt(qty / unit.stockQuantity, 1)} ${unit.name}` : null;
  return { main, approx };
}

export function formatStock(qty: number, stockUnit: string, units: readonly OwnUnit[] = []): string {
  const d = displayQuantity(qty, stockUnit, units);
  return d.approx ? `${d.main} ${d.approx}` : d.main;
}

export type KindFilter = "all" | IngredientKind;

export const KIND_FILTERS: readonly { key: KindFilter; label: string }[] = [
  { key: "all", label: "Tất cả" },
  { key: "RAW", label: "Thô" },
  { key: "PREPARED", label: "Bán thành phẩm" },
];

export function filterStock(items: readonly StockItem[], f: { query: string; kind: KindFilter; showRetired: boolean }): StockItem[] {
  return items.filter((i) => (f.showRetired || !i.retired) && (f.kind === "all" || i.kind === f.kind) && matchesSearch(f.query, i.name));
}

export const FEATURE_GAP_NOTICE = "Kho từng bị tắt; tồn kho có thể cao hơn thực tế.";
export const NO_STOCK_LABEL = "Chưa có số dư đầu kỳ";
export const OPENING_ACTION_LABEL = "Nhập số dư";

export function hasFeatureGap(items: readonly StockItem[]): boolean {
  return items.some((i) => i.featureGap);
}

const pad = (n: number) => String(n).padStart(2, "0");

/** "hôm nay 09:12", "hôm qua 21:40", else "01/12 08:05", in local time. */
export function movedLabel(at: string | null, now: Date): string {
  if (!at) return "";
  const d = new Date(at);
  const time = `${pad(d.getHours())}:${pad(d.getMinutes())}`;
  const key = dateKey(d);
  if (key === dateKey(now)) return `hôm nay ${time}`;
  if (key === dateKey(new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1))) return `hôm qua ${time}`;
  return `${pad(d.getDate())}/${pad(d.getMonth() + 1)} ${time}`;
}

export function indexStock(items: readonly StockItem[]): Map<string, StockItem> {
  return new Map(items.map((i) => [i.id, i]));
}

/**
 * The Ingredients whose latest "Tồn đúng là" falls after a record dated `at`.
 * Voiding that record leaves their Current Stock unchanged (spec §3.4).
 */
export function namesSetAfter(ingredientIds: readonly string[], at: string, byId: ReadonlyMap<string, StockItem>): string[] {
  const when = new Date(at).getTime();
  return ingredientIds.flatMap((id) => {
    const item = byId.get(id);
    return item?.lastSetAt && new Date(item.lastSetAt).getTime() > when ? [item.name] : [];
  });
}

export function voidKeepsStockNotice(names: readonly string[]): string | null {
  return names.length === 0 ? null : `Đã chốt tồn sau phiếu này; tồn hiện tại của ${names.join(", ")} không đổi.`;
}

/** As MaxNoteLength on the server: receipt notes, void reasons and adjustment notes. */
export const MAX_NOTE_LENGTH = 200;

/** Trims as the server's btrim does. `missing` is the error for an empty note, or null when it is optional. */
export function checkNote(input: string, missing: string | null): { ok: true; value: string | undefined } | { ok: false; error: string } {
  const value = input.trim();
  if (value === "") return missing === null ? { ok: true, value: undefined } : { ok: false, error: missing };
  if ([...value].length > MAX_NOTE_LENGTH) return { ok: false, error: `Tối đa ${MAX_NOTE_LENGTH} ký tự.` };
  return { ok: true, value };
}
