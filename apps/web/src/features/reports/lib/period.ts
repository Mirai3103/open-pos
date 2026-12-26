import { formatDateTime } from "@/lib/utils";

export type ReportPreset =
  | "today"
  | "yesterday"
  | "7d"
  | "30d"
  | "month"
  | "last_month"
  | "custom";

export type ReportViewMode = "chart" | "table";

export interface ReportSearchParams {
  preset?: ReportPreset;
  from?: string;
  to?: string;
  view?: ReportViewMode;
}

export interface ResolvedReportRange {
  from: Date;
  to: Date;
  fromKey: string;
  /** The last calendar day included (YYYY-MM-DD). */
  toKey: string;
  dayCount: number;
  label: string;
}

export const REPORT_PRESETS: readonly { key: ReportPreset; label: string }[] = [
  { key: "today", label: "Hôm nay" },
  { key: "yesterday", label: "Hôm qua" },
  { key: "7d", label: "7 ngày" },
  { key: "30d", label: "30 ngày" },
  { key: "month", label: "Tháng này" },
  { key: "last_month", label: "Tháng trước" },
  { key: "custom", label: "Tùy chọn" },
];

const VALID_PRESETS = new Set<string>(REPORT_PRESETS.map((p) => p.key));

/** Matches reports.MaxReportDays on the server. */
export const MAX_REPORT_DAYS = 366;

const pad = (n: number): string => String(n).padStart(2, "0");

const midnight = (d: Date): Date => new Date(d.getFullYear(), d.getMonth(), d.getDate());
const addDays = (d: Date, n: number): Date => new Date(d.getFullYear(), d.getMonth(), d.getDate() + n);

export function dateKey(d: Date): string {
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

export function parseDateKey(key: string): Date | null {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(key);
  if (!m) return null;
  const year = Number(m[1]);
  const month = Number(m[2]) - 1;
  const day = Number(m[3]);
  const date = new Date(year, month, day);
  return date.getFullYear() === year && date.getMonth() === month && date.getDate() === day
    ? date
    : null;
}

/** DD/MM short label for chart ticks and tables. */
export function dayLabel(key: string): string {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(key)) return key || "—";
  return `${key.slice(8, 10)}/${key.slice(5, 7)}`;
}

/** DD/MM/YYYY full label for report headings, tables, and print metadata. */
export function formatFullDateKey(key: string): string {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(key)) return key || "—";
  return `${key.slice(8, 10)}/${key.slice(5, 7)}/${key.slice(0, 4)}`;
}

const calendarDayCount = (first: Date, last: Date): number => {
  const startUtc = Date.UTC(first.getFullYear(), first.getMonth(), first.getDate());
  const endUtc = Date.UTC(last.getFullYear(), last.getMonth(), last.getDate());
  return Math.round((endUtc - startUtc) / 86_400_000) + 1;
};

function buildLabel(preset: ReportPreset, fromKey: string, toKey: string): string {
  const fromFull = formatFullDateKey(fromKey);
  const toFull = formatFullDateKey(toKey);
  const span = fromKey === toKey ? fromFull : `${fromFull} – ${toFull}`;
  switch (preset) {
    case "today":
      return `Hôm nay (${fromFull})`;
    case "yesterday":
      return `Hôm qua (${fromFull})`;
    case "7d":
      return `7 ngày (${span})`;
    case "30d":
      return `30 ngày (${span})`;
    case "month":
      return `Tháng này (${span})`;
    case "last_month":
      return `Tháng trước (${span})`;
    case "custom":
      return span;
  }
}

function buildResolvedRange(preset: ReportPreset, firstDay: Date, lastDay: Date): ResolvedReportRange {
  const from = midnight(firstDay);
  const last = midnight(lastDay);
  const fromKey = dateKey(from);
  const toKey = dateKey(last);
  return {
    from,
    to: addDays(last, 1),
    fromKey,
    toKey,
    dayCount: calendarDayCount(from, last),
    label: buildLabel(preset, fromKey, toKey),
  };
}

export function validateReportSearch(search: Record<string, unknown>): ReportSearchParams {
  const out: ReportSearchParams = {};
  if (typeof search.preset === "string" && VALID_PRESETS.has(search.preset)) {
    out.preset = search.preset as ReportPreset;
  }
  if (typeof search.from === "string" && parseDateKey(search.from)) {
    out.from = search.from;
  }
  if (typeof search.to === "string" && parseDateKey(search.to)) {
    out.to = search.to;
  }
  if (search.view === "chart" || search.view === "table") {
    out.view = search.view;
  }
  return out;
}

export function resolveReportView(search: ReportSearchParams): ReportViewMode {
  return search.view === "table" ? "table" : "chart";
}

export function resolveReportRange(
  search: ReportSearchParams,
  now: Date,
): { ok: true; range: ResolvedReportRange } | { ok: false; error: string } {
  const preset: ReportPreset = search.preset ?? "today";
  const today = midnight(now);

  if (preset === "custom") {
    const first = search.from ? parseDateKey(search.from) : null;
    const last = search.to ? parseDateKey(search.to) : null;
    if (!first || !last) {
      return { ok: false, error: "Chọn ngày bắt đầu và ngày kết thúc." };
    }
    if (first > last) {
      return { ok: false, error: "Ngày bắt đầu phải trước hoặc bằng ngày kết thúc." };
    }
    if (calendarDayCount(first, last) > MAX_REPORT_DAYS) {
      return { ok: false, error: `Khoảng thời gian tối đa ${MAX_REPORT_DAYS} ngày.` };
    }
    return { ok: true, range: buildResolvedRange("custom", first, last) };
  }

  switch (preset) {
    case "yesterday": {
      const yesterday = addDays(today, -1);
      return { ok: true, range: buildResolvedRange("yesterday", yesterday, yesterday) };
    }
    case "7d":
      return { ok: true, range: buildResolvedRange("7d", addDays(today, -6), today) };
    case "30d":
      return { ok: true, range: buildResolvedRange("30d", addDays(today, -29), today) };
    case "month":
      return {
        ok: true,
        range: buildResolvedRange("month", new Date(today.getFullYear(), today.getMonth(), 1), today),
      };
    case "last_month": {
      const firstOfLastMonth = new Date(today.getFullYear(), today.getMonth() - 1, 1);
      const lastOfLastMonth = new Date(today.getFullYear(), today.getMonth(), 0);
      return { ok: true, range: buildResolvedRange("last_month", firstOfLastMonth, lastOfLastMonth) };
    }
    case "today":
      return { ok: true, range: buildResolvedRange("today", today, today) };
  }
}

export function toReportApiParams(range: ResolvedReportRange): {
  from: string;
  to: string;
  tz_offset_minutes: number;
} {
  return {
    from: range.from.toISOString(),
    to: range.to.toISOString(),
    tz_offset_minutes: -range.from.getTimezoneOffset(),
  };
}

const pctFormat = new Intl.NumberFormat("vi-VN", { maximumFractionDigits: 1 });

export function formatDeltaPct(
  current: number,
  previous: number,
): { text: string; direction: "up" | "down" | "flat" } | null {
  if (!Number.isFinite(current) || !Number.isFinite(previous) || previous <= 0) {
    return null;
  }
  const rounded = Math.round(((current - previous) / previous) * 1000) / 10;
  if (rounded === 0) return { text: "0%", direction: "flat" };
  if (rounded > 0) return { text: `+${pctFormat.format(rounded)}%`, direction: "up" };
  return { text: `${pctFormat.format(rounded)}%`, direction: "down" };
}

export function formatPercent(pct: number | null | undefined): string {
  if (pct == null || !Number.isFinite(pct)) return "—";
  return `${pctFormat.format(pct)}%`;
}

export function formatReportTimestamp(value: string | Date | undefined): string {
  if (!value) return "—";
  return formatDateTime(value);
}

/** Format a duration in seconds cleanly as `mm:ss` or `XX giây`, with em-dash for null/invalid. */
export function formatDurationSeconds(seconds: number | null | undefined): string {
  if (seconds == null || !Number.isFinite(seconds) || seconds < 0) return "—";
  const rounded = Math.round(seconds);
  if (rounded < 60) return `${rounded} giây`;
  const mins = Math.floor(rounded / 60);
  const secs = rounded % 60;
  return `${String(mins).padStart(2, "0")}:${String(secs).padStart(2, "0")}`;
}

/** Current instant, read on every render so midnight rollover updates presets. */
export const currentDate = (): Date => new Date();
