import type {
  FeaturesInterval,
  GetInventoryReportsGrossProfitParams,
  InventoryGrossProfitDay,
  InventoryGrossProfitFigures,
  InventoryGrossProfitItem,
} from "@/api/generated/models";
import { formatDateTime } from "@/lib/utils";

export type RangePreset = "today" | "7d" | "month" | "custom";

export const RANGE_PRESETS: readonly { key: RangePreset; label: string }[] = [
  { key: "today", label: "Hôm nay" },
  { key: "7d", label: "7 ngày" },
  { key: "month", label: "Tháng này" },
  { key: "custom", label: "Tuỳ chọn" },
];

/** As inventory.MaxReportDays on the server. */
export const MAX_REPORT_DAYS = 366;

const pad = (n: number) => String(n).padStart(2, "0");

export function dateKey(d: Date): string {
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

export function parseDateKey(key: string): Date | null {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(key);
  if (!m) return null;
  const [y, mo, d] = [Number(m[1]), Number(m[2]) - 1, Number(m[3])];
  const date = new Date(y, mo, d);
  return date.getFullYear() === y && date.getMonth() === mo && date.getDate() === d ? date : null;
}

export function dayLabel(key: string): string {
  return `${key.slice(8, 10)}/${key.slice(5, 7)}`;
}

export interface ReportRange {
  from: Date;
  to: Date;
  fromKey: string;
  /** The last day included. */
  toKey: string;
}

const midnight = (d: Date) => new Date(d.getFullYear(), d.getMonth(), d.getDate());
const addDays = (d: Date, n: number) => new Date(d.getFullYear(), d.getMonth(), d.getDate() + n);

/** Whole local days: the client owns the day boundaries (spec §6.4). */
export function buildRange(firstDay: Date, lastDay: Date): ReportRange {
  const from = midnight(firstDay);
  const last = midnight(lastDay);
  return { from, to: addDays(last, 1), fromKey: dateKey(from), toKey: dateKey(last) };
}

export function rangeForPreset(preset: Exclude<RangePreset, "custom">, now: Date): ReportRange {
  if (preset === "7d") return buildRange(addDays(now, -6), now);
  if (preset === "month") return buildRange(new Date(now.getFullYear(), now.getMonth(), 1), now);
  return buildRange(now, now);
}

/** Calendar days from first to last, both included. */
const dayCount = (first: Date, last: Date) => Math.round((last.getTime() - first.getTime()) / 86_400_000) + 1;

export function rangeForDates(fromKey: string, toKey: string): { ok: true; range: ReportRange } | { ok: false; error: string } {
  const first = parseDateKey(fromKey);
  const last = parseDateKey(toKey);
  if (!first || !last) return { ok: false, error: "Chọn ngày bắt đầu và ngày kết thúc." };
  if (first > last) return { ok: false, error: "Ngày bắt đầu phải trước ngày kết thúc." };
  if (dayCount(first, last) > MAX_REPORT_DAYS) return { ok: false, error: `Khoảng thời gian tối đa ${MAX_REPORT_DAYS} ngày.` };
  return { ok: true, range: buildRange(first, last) };
}

export function reportParams(range: ReportRange): GetInventoryReportsGrossProfitParams {
  return {
    from: range.from.toISOString(),
    to: range.to.toISOString(),
    tz_offset_minutes: -range.from.getTimezoneOffset(),
  };
}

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
export function fillDays(range: ReportRange, days: InventoryGrossProfitDay[] | null | undefined): DayPoint[] {
  const byDate = new Map((days ?? []).map((d) => [d.date ?? "", toFigures(d.figures)]));
  const out: DayPoint[] = [];
  for (let d = range.from; d < range.to; d = addDays(d, 1)) {
    const key = dateKey(d);
    out.push({ date: key, label: dayLabel(key), figures: byDate.get(key) ?? EMPTY_FIGURES });
  }
  return out;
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

/** The current moment, read on every render; GrossProfitReport re-renders at midnight so its presets roll over. */
export const currentDate = (): Date => new Date();
