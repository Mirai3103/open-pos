import {
  addDays,
  buildDateRange,
  calendarDayCountFromKeys,
  parseDateKey,
  type DateRange,
} from "@/lib/date-range";

export type RangePreset = "today" | "7d" | "month" | "custom";

export const RANGE_PRESETS: readonly { key: RangePreset; label: string }[] = [
  { key: "today", label: "Hôm nay" },
  { key: "7d", label: "7 ngày" },
  { key: "month", label: "Tháng này" },
  { key: "custom", label: "Tuỳ chọn" },
];

/** As inventory.MaxReportDays on the server. */
export const MAX_REPORT_DAYS = 366;

export function rangeForPreset(preset: Exclude<RangePreset, "custom">, now: Date): DateRange {
  if (preset === "7d") return buildDateRange(addDays(now, -6), now);
  if (preset === "month") return buildDateRange(new Date(now.getFullYear(), now.getMonth(), 1), now);
  return buildDateRange(now, now);
}

export function rangeForDates(
  fromKey: string,
  toKey: string,
): { ok: true; range: DateRange } | { ok: false; error: string } {
  const first = parseDateKey(fromKey);
  const last = parseDateKey(toKey);
  if (!first || !last) return { ok: false, error: "Chọn ngày bắt đầu và ngày kết thúc." };
  if (first > last) return { ok: false, error: "Ngày bắt đầu phải trước ngày kết thúc." };
  if (calendarDayCountFromKeys(fromKey, toKey) > MAX_REPORT_DAYS) {
    return { ok: false, error: `Khoảng thời gian tối đa ${MAX_REPORT_DAYS} ngày.` };
  }
  return { ok: true, range: buildDateRange(first, last) };
}
