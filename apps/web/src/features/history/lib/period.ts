export type PeriodPreset = "today" | "yesterday" | "last7" | "custom";

export const PERIOD_PRESETS: readonly { value: PeriodPreset; label: string }[] = [
  { value: "today", label: "Hôm nay" },
  { value: "yesterday", label: "Hôm qua" },
  { value: "last7", label: "7 ngày" },
  { value: "custom", label: "Chọn ngày" },
];

export interface PeriodRange {
  /** Inclusive lower bound, an ISO instant. */
  from: string;
  /** Exclusive upper bound, an ISO instant. */
  to: string;
}

/**
 * Vietnam keeps UTC+7 all year (no DST), so a fixed offset is exact. Windows
 * are cut at local midnight and sent as instants; the server compares instants
 * against a half-open window and never guesses a timezone.
 */
const VN_OFFSET_MS = 7 * 60 * 60 * 1000;
const DAY_MS = 24 * 60 * 60 * 1000;

/** The server rejects a window longer than 31 days; the picker must not build one. */
export const MAX_PERIOD_DAYS = 31;

function isoInstant(ms: number): string {
  return new Date(ms).toISOString();
}

/** The instant of local midnight for the local day that contains `now`. */
function localMidnight(now: Date): number {
  const shifted = new Date(now.getTime() + VN_OFFSET_MS);
  return Date.UTC(shifted.getUTCFullYear(), shifted.getUTCMonth(), shifted.getUTCDate()) - VN_OFFSET_MS;
}

/** Milliseconds from `now` until the next local midnight, when "Hôm nay" moves on. */
export function msUntilNextLocalDay(now: Date): number {
  return localMidnight(now) + DAY_MS - now.getTime();
}

/** Parses a `YYYY-MM-DD` local date (what `<input type="date">` yields) into its local midnight. */
function localDateMidnight(value: string): number {
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value);
  if (!match) throw new Error("Ngày không hợp lệ");
  const year = Number(match[1]);
  const month = Number(match[2]);
  const day = Number(match[3]);
  const utcMidnight = Date.UTC(year, month - 1, day);
  const roundTrip = new Date(utcMidnight);
  // Date.UTC rolls 2026-02-31 into March; a real date round-trips unchanged.
  if (roundTrip.getUTCFullYear() !== year || roundTrip.getUTCMonth() !== month - 1 || roundTrip.getUTCDate() !== day) {
    throw new Error("Ngày không hợp lệ");
  }
  return utcMidnight - VN_OFFSET_MS;
}

/**
 * The half-open `[from, to)` window for a preset, in `Asia/Ho_Chi_Minh` local
 * days. A custom range is inclusive of both chosen dates and may not exceed 31
 * days; anything the server would reject throws instead of being sent.
 */
export function periodRange(preset: PeriodPreset, now: Date, custom?: { from: string; to: string }): PeriodRange {
  const today = localMidnight(now);
  switch (preset) {
    case "today":
      return { from: isoInstant(today), to: isoInstant(today + DAY_MS) };
    case "yesterday":
      return { from: isoInstant(today - DAY_MS), to: isoInstant(today) };
    case "last7":
      return { from: isoInstant(today - 6 * DAY_MS), to: isoInstant(today + DAY_MS) };
    case "custom": {
      if (!custom) throw new Error("Chọn ngày bắt đầu và ngày kết thúc");
      const from = localDateMidnight(custom.from);
      const to = localDateMidnight(custom.to) + DAY_MS;
      const days = Math.round((to - from) / DAY_MS);
      if (days < 1) throw new Error("Ngày kết thúc phải sau ngày bắt đầu");
      if (days > MAX_PERIOD_DAYS) throw new Error(`Khoảng thời gian tối đa ${MAX_PERIOD_DAYS} ngày`);
      return { from: isoInstant(from), to: isoInstant(to) };
    }
  }
}

/** The `YYYY-MM-DD` local date of an instant, for the custom date inputs. */
export function localDateValue(instant: Date): string {
  const shifted = new Date(instant.getTime() + VN_OFFSET_MS);
  const month = String(shifted.getUTCMonth() + 1).padStart(2, "0");
  const day = String(shifted.getUTCDate()).padStart(2, "0");
  return `${shifted.getUTCFullYear()}-${month}-${day}`;
}

/** HH:mm in `Asia/Ho_Chi_Minh`, whatever the device timezone. */
export function formatSaleTime(iso: string | undefined): string {
  if (!iso) return "";
  const at = new Date(iso);
  if (Number.isNaN(at.getTime())) return "";
  return at.toLocaleTimeString("vi-VN", { hour: "2-digit", minute: "2-digit", timeZone: "Asia/Ho_Chi_Minh" });
}
