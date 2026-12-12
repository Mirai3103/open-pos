import type { GetInventoryIngredientsIngredientIdStockCardParams, InventoryStockCardResponse } from "@/api/generated/models";
import { reasonLabel } from "./adjustment-draft";
import type { ReportRange } from "./report-range";
import { NO_STOCK_LABEL, displayQuantity, formatStock } from "./stock";
import { formatQty, toOwnUnits, toStockUnit, type OwnUnit, type StockUnit } from "./units";

/** Whole local days, and the offset the server buckets sales days by (spec §6.2). */
export function cardParams(range: ReportRange): GetInventoryIngredientsIngredientIdStockCardParams {
  return { from: range.from.toISOString(), to: range.to.toISOString(), tz_offset_minutes: -range.from.getTimezoneOffset() };
}

/** The receipt and production lists take the period only. */
export function listParams(range: ReportRange): { from: string; to: string } {
  return { from: range.from.toISOString(), to: range.to.toISOString() };
}

export type CardEntryKind = "RECEIPT" | "PRODUCTION_IN" | "PRODUCTION_OUT" | "ADJUSTMENT_DELTA" | "ADJUSTMENT_SET" | "SALES_DAY";

/** Read from the storeroom's side (spec §6.2). */
export const ENTRY_LABEL: Record<CardEntryKind, string> = {
  RECEIPT: "Nhập hàng",
  PRODUCTION_IN: "Nấu mẻ",
  PRODUCTION_OUT: "Dùng nấu mẻ",
  ADJUSTMENT_DELTA: "Điều chỉnh",
  ADJUSTMENT_SET: "Chốt tồn",
  SALES_DAY: "Bán hàng",
};

const KINDS = Object.keys(ENTRY_LABEL) as CardEntryKind[];
const toKind = (k: string | undefined): CardEntryKind => (KINDS.includes(k as CardEntryKind) ? (k as CardEntryKind) : "ADJUSTMENT_DELTA");

/**
 * The server's display text (InventoryListStockEntries): the void reason when
 * voided, else the receipt note, the produced Ingredient's name, the batch
 * count, or "REASON" / "REASON: note".
 */
export function entryDetail(kind: CardEntryKind, note: string | null, voided: boolean): string {
  const text = note ?? "";
  if (voided) return text ? `Đã hủy: ${text}` : "Đã hủy";
  if (kind === "ADJUSTMENT_DELTA" || kind === "ADJUSTMENT_SET") {
    const at = text.indexOf(":");
    const code = at < 0 ? text : text.slice(0, at);
    const rest = at < 0 ? "" : text.slice(at + 1).trim();
    return rest ? `${reasonLabel(code)}: ${rest}` : reasonLabel(code);
  }
  if (kind === "PRODUCTION_IN") {
    const n = Number(text);
    return text !== "" && Number.isFinite(n) ? `${formatQty(n)} mẻ` : text;
  }
  if (kind === "PRODUCTION_OUT") return text ? `Nấu ${text}` : "";
  return text;
}

export interface CardRow {
  key: string;
  /** "02/12 08:00", or "02/12" for a day's sales. */
  when: string;
  kind: CardEntryKind;
  label: string;
  quantityLabel: string;
  tone: "in" | "out" | "set";
  /** Listed struck through and not counted. */
  voided: boolean;
  /** "—" while the Ingredient has no stock. */
  balanceLabel: string;
  detail: string;
  actor: string;
}

export interface StockCardModel {
  name: string;
  stockUnit: StockUnit;
  units: OwnUnit[];
  opening: string;
  closing: string;
  rows: CardRow[];
}

const pad = (n: number) => String(n).padStart(2, "0");

function whenLabel(at: string, kind: CardEntryKind): string {
  if (!at) return "";
  const d = new Date(at);
  const day = `${pad(d.getDate())}/${pad(d.getMonth() + 1)}`;
  return kind === "SALES_DAY" ? day : `${day} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

export function toStockCard(res: InventoryStockCardResponse): StockCardModel {
  const stockUnit = toStockUnit(res.stock_unit);
  const units = toOwnUnits(res.units);
  const total = (v: number | null | undefined) => (typeof v === "number" ? formatStock(v, stockUnit, units) : NO_STOCK_LABEL);
  const rows = (res.entries ?? []).map((e, i): CardRow => {
    const kind = toKind(e.kind);
    const q = e.quantity ?? 0;
    const main = displayQuantity(q, stockUnit).main;
    const signed =
      kind === "ADJUSTMENT_SET"
        ? { label: `= ${main}`, tone: "set" as const }
        : q < 0
          ? { label: main, tone: "out" as const }
          : { label: `+${main}`, tone: "in" as const };
    const voided = e.voided === true;
    return {
      key: `${i}:${kind}:${e.ref_id ?? ""}`,
      when: whenLabel(e.at ?? "", kind),
      kind,
      label: ENTRY_LABEL[kind],
      quantityLabel: signed.label,
      tone: signed.tone,
      voided,
      balanceLabel: typeof e.balance === "number" ? displayQuantity(e.balance, stockUnit).main : "—",
      detail: entryDetail(kind, e.note ?? null, voided),
      actor: e.actor_name ?? "",
    };
  });
  return { name: res.name ?? "", stockUnit, units, opening: total(res.opening), closing: total(res.closing), rows };
}
