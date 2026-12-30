import { formatDateTime, formatVND } from "@/lib/utils";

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

export function formatSignedVND(diff: number | undefined | null): string {
  if (diff == null || !Number.isFinite(diff)) return "—";
  if (diff > 0) return `+${formatVND(diff)}`;
  return formatVND(diff);
}
