import type {
  FeaturesInterval,
  InventoryGrossProfitDay,
  InventoryGrossProfitFigures,
  InventoryGrossProfitItem,
} from "@/api/generated/models";
import { dateKeysInRange, dayLabel, type DateRange } from "@/lib/date-range";
import { formatDateTime } from "@/lib/utils";

export interface Figures {
  revenueVnd: number;
  costVnd: number;
  grossProfitVnd: number;
  /** Null when there is no revenue. */
  grossMarginPct: number | null;
  wasteCostVnd: number;
  units: number;
  unitsCostNone: number;
  unitsCostPartial: number;
}

export const EMPTY_FIGURES: Figures = {
  revenueVnd: 0,
  costVnd: 0,
  grossProfitVnd: 0,
  grossMarginPct: null,
  wasteCostVnd: 0,
  units: 0,
  unitsCostNone: 0,
  unitsCostPartial: 0,
};

export function toFigures(f: InventoryGrossProfitFigures | undefined): Figures {
  if (!f) return EMPTY_FIGURES;
  return {
    revenueVnd: f.revenue_vnd ?? 0,
    costVnd: f.cost_vnd ?? 0,
    grossProfitVnd: f.gross_profit_vnd ?? 0,
    grossMarginPct: typeof f.gross_margin_pct === "number" ? f.gross_margin_pct : null,
    wasteCostVnd: f.waste_cost_vnd ?? 0,
    units: f.units ?? 0,
    unitsCostNone: f.units_cost_none ?? 0,
    unitsCostPartial: f.units_cost_partial ?? 0,
  };
}

export interface DayPoint {
  date: string;
  label: string;
  figures: Figures;
}

/** The server lists only days with sales; the chart needs every day. */
export function fillDays(range: DateRange, days: InventoryGrossProfitDay[] | null | undefined): DayPoint[] {
  const byDate = new Map((days ?? []).map((d) => [d.date ?? "", toFigures(d.figures)]));
  return dateKeysInRange(range.fromKey, range.toKey).map((key) => ({
    date: key,
    label: dayLabel(key),
    figures: byDate.get(key) ?? EMPTY_FIGURES,
  }));
}

export function completenessWarning(f: Figures): string | null {
  const parts: string[] = [];
  if (f.unitsCostNone > 0) parts.push(`${f.unitsCostNone} phần chưa có công thức`);
  if (f.unitsCostPartial > 0) parts.push(`${f.unitsCostPartial} phần thiếu giá nguyên liệu`);
  if (parts.length === 0) return null;
  return `Trong ${f.units} phần đã bán: ${parts.join(", ")}. Giá vốn đang thấp hơn và lãi gộp đang cao hơn thực tế.`;
}

/** Spec §7.2: units sold while the switch was off have no record. */
export function disabledNotices(intervals: FeaturesInterval[] | null | undefined): string[] {
  return (intervals ?? []).map(
    (i) => `Kho tắt từ ${formatDateTime(i.from ?? "")} đến ${formatDateTime(i.to ?? "")}, số liệu không đầy đủ`,
  );
}

export const REFUND_NOTE =
  "Lãi gộp là số liệu quản trị, chưa trừ hoàn tiền. Tiền thực thu xem ở đối soát ca và thanh toán.";

export interface ReportItemRow {
  id: string;
  name: string;
  figures: Figures;
  sizes: { name: string; figures: Figures }[];
}

export function toReportItems(items: InventoryGrossProfitItem[] | null | undefined): ReportItemRow[] {
  return (items ?? [])
    .map((i) => ({
      id: i.menu_item_id ?? "",
      name: i.item_name ?? "",
      figures: toFigures(i.figures),
      sizes: (i.sizes ?? []).filter((s) => (s.size_name ?? "") !== "").map((s) => ({ name: s.size_name ?? "", figures: toFigures(s.figures) })),
    }))
    .sort((a, b) => b.figures.grossProfitVnd - a.figures.grossProfitVnd);
}
