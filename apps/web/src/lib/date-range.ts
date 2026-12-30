import { useEffect, useState } from "react";

export const DAY_MS = 86_400_000;
export const VIETNAM_UTC_OFFSET_MINUTES = 420;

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

export interface DateRange {
  from: Date;
  to: Date;
  fromKey: string;
  /** The last calendar day included (YYYY-MM-DD). */
  toKey: string;
  dayCount: number;
}

export interface ResolvedReportRange extends DateRange {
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

export interface DateKeyParts {
  year: number;
  month: number;
  day: number;
}

/**
 * Parses and validates a `YYYY-MM-DD` calendar day using UTC components, so a
 * nonexistent date (2026-02-30) is rejected regardless of the device timezone.
 */
export function parseDateKeyParts(key: string): DateKeyParts | null {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(key);
  if (!m) return null;
  const year = Number(m[1]);
  const month = Number(m[2]);
  const day = Number(m[3]);
  const probe = new Date(Date.UTC(year, month - 1, day));
  if (
    probe.getUTCFullYear() !== year ||
    probe.getUTCMonth() !== month - 1 ||
    probe.getUTCDate() !== day
  ) {
    return null;
  }
  return { year, month, day };
}

function keyFromParts(year: number, month: number, day: number): string {
  return `${year}-${pad(month)}-${pad(day)}`;
}

/** Local calendar day key (YYYY-MM-DD) for the device timezone. */
export function dateKey(d: Date): string {
  return keyFromParts(d.getFullYear(), d.getMonth() + 1, d.getDate());
}

/** Local midnight of a `YYYY-MM-DD` calendar day, or null for an invalid key. */
export function parseDateKey(key: string): Date | null {
  const parts = parseDateKeyParts(key);
  if (!parts) return null;
  return new Date(parts.year, parts.month - 1, parts.day);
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

export function localMidnight(d: Date): Date {
  return new Date(d.getFullYear(), d.getMonth(), d.getDate());
}

export function addDays(d: Date, n: number): Date {
  return new Date(d.getFullYear(), d.getMonth(), d.getDate() + n);
}

/** Inclusive count of calendar days between two `YYYY-MM-DD` keys (UTC-safe). */
export function calendarDayCountFromKeys(fromKey: string, toKey: string): number {
  const first = parseDateKeyParts(fromKey);
  const last = parseDateKeyParts(toKey);
  if (!first || !last) throw new Error("Invalid date key");
  const startUtc = Date.UTC(first.year, first.month - 1, first.day);
  const endUtc = Date.UTC(last.year, last.month - 1, last.day);
  return Math.round((endUtc - startUtc) / DAY_MS) + 1;
}

/** Inclusive count of calendar days between two local dates, independent of DST elapsed time. */
export function calendarDayCount(first: Date, last: Date): number {
  return calendarDayCountFromKeys(dateKey(first), dateKey(last));
}

/** Every `YYYY-MM-DD` calendar day from `fromKey` to `toKey`, both included (UTC-safe). */
export function dateKeysInRange(fromKey: string, toKey: string): string[] {
  const first = parseDateKeyParts(fromKey);
  const last = parseDateKeyParts(toKey);
  if (!first || !last) return [];
  const startUtc = Date.UTC(first.year, first.month - 1, first.day);
  const endUtc = Date.UTC(last.year, last.month - 1, last.day);
  if (endUtc < startUtc) return [];
  const out: string[] = [];
  for (let utc = startUtc; utc <= endUtc; utc += DAY_MS) {
    const d = new Date(utc);
    out.push(keyFromParts(d.getUTCFullYear(), d.getUTCMonth() + 1, d.getUTCDate()));
  }
  return out;
}

/** Whole local days [from, to) plus UTC-safe calendar day count. */
export function buildDateRange(firstDay: Date, lastDay: Date): DateRange {
  const from = localMidnight(firstDay);
  const last = localMidnight(lastDay);
  const fromKey = dateKey(from);
  const toKey = dateKey(last);
  return {
    from,
    to: addDays(last, 1),
    fromKey,
    toKey,
    dayCount: calendarDayCountFromKeys(fromKey, toKey),
  };
}

export function toReportApiParams(range: DateRange): {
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
  const base = buildDateRange(firstDay, lastDay);
  return { ...base, label: buildLabel(preset, base.fromKey, base.toKey) };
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
  const today = localMidnight(now);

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

/** Current instant, read on every render so midnight rollover updates presets. */
export const currentDate = (): Date => new Date();

/** Milliseconds from `now` until the next midnight in the device timezone. */
export function msUntilNextLocalMidnight(now: Date): number {
  const next = new Date(now.getFullYear(), now.getMonth(), now.getDate() + 1);
  return next.getTime() - now.getTime();
}

/** Re-renders just after local midnight so open report tabs advance their preset range. */
export function useMidnightRollover(): void {
  const [day, setDay] = useState(() => dateKey(currentDate()));
  useEffect(() => {
    const id = setTimeout(
      () => setDay(dateKey(currentDate())),
      msUntilNextLocalMidnight(currentDate()) + 1000,
    );
    return () => clearTimeout(id);
  }, [day]);
}

/** `YYYY-MM-DD` calendar key of an instant in a fixed UTC offset (minutes east of UTC). */
export function dateKeyAtOffset(instant: Date, offsetMinutes: number): string {
  const shifted = new Date(instant.getTime() + offsetMinutes * 60_000);
  return keyFromParts(
    shifted.getUTCFullYear(),
    shifted.getUTCMonth() + 1,
    shifted.getUTCDate(),
  );
}

/** UTC milliseconds of local midnight at a fixed offset for the day containing `instant`. */
export function dayStartAtOffset(instant: Date, offsetMinutes: number): number {
  const parts = parseDateKeyParts(dateKeyAtOffset(instant, offsetMinutes));
  if (!parts) throw new Error("Invalid date");
  return Date.UTC(parts.year, parts.month - 1, parts.day) - offsetMinutes * 60_000;
}

/** Milliseconds from `now` to the next midnight at a fixed UTC offset. */
export function msUntilNextDayAtOffset(now: Date, offsetMinutes: number): number {
  return dayStartAtOffset(now, offsetMinutes) + DAY_MS - now.getTime();
}

/** UTC milliseconds of local midnight for a `YYYY-MM-DD` key at a fixed UTC offset. */
export function dateKeyToOffsetMidnightMs(key: string, offsetMinutes: number): number | null {
  const parts = parseDateKeyParts(key);
  if (!parts) return null;
  return Date.UTC(parts.year, parts.month - 1, parts.day) - offsetMinutes * 60_000;
}
