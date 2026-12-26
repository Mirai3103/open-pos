export const CHART_PALETTE = [
  "var(--chart-1)",
  "var(--chart-2)",
  "var(--chart-3)",
  "var(--chart-4)",
  "var(--chart-5)",
] as const;

const compactDecimal = new Intl.NumberFormat("vi-VN", {
  maximumFractionDigits: 1,
  minimumFractionDigits: 0,
});

/** Returns `value` when finite, otherwise `fallback` (defaults to `0`). */
export function safeFinite(value: number | null | undefined, fallback = 0): number {
  return value != null && Number.isFinite(value) ? value : fallback;
}

/** Formats a VND amount compactly using Vietnamese suffixes (`k`, `tr`, `tỷ`). */
export function formatCompactVND(value: number): string {
  const n = safeFinite(value);
  const abs = Math.abs(n);
  const sign = n < 0 ? "-" : "";
  if (abs === 0) return "0";
  if (abs >= 1_000_000_000) return `${sign}${compactDecimal.format(abs / 1_000_000_000)}tỷ`;
  if (abs >= 1_000_000) return `${sign}${compactDecimal.format(abs / 1_000_000)}tr`;
  if (abs >= 1_000) return `${sign}${compactDecimal.format(abs / 1_000)}k`;
  return `${sign}${Math.round(abs)}`;
}

/** Formats a numeric count compactly using `k` / `tr` suffixes when large. */
export function formatCompactNumber(value: number): string {
  const n = safeFinite(value);
  const abs = Math.abs(n);
  const sign = n < 0 ? "-" : "";
  if (abs >= 1_000_000) return `${sign}${compactDecimal.format(abs / 1_000_000)}tr`;
  if (abs >= 1_000) return `${sign}${compactDecimal.format(abs / 1_000)}k`;
  return `${sign}${compactDecimal.format(abs)}`;
}

/** Returns Recharts XAxis `interval` (how many ticks to skip between shown ticks). */
export function xAxisTickInterval(pointCount: number, maxTicks = 8): number {
  if (maxTicks <= 0 || pointCount <= maxTicks) return 0;
  return Math.max(0, Math.ceil(pointCount / maxTicks) - 1);
}

/** Disables chart entry animations for dense series (> 90 points). */
export function shouldAnimate(pointCount: number): boolean {
  return pointCount <= 90;
}

/** Trims and truncates long labels to `maxChars`, appending an ellipsis when needed. */
export function truncateLabel(label: string, maxChars = 22): string {
  const trimmed = label.trim();
  if (trimmed.length <= maxChars) return trimmed;
  return `${trimmed.slice(0, Math.max(1, maxChars - 1)).trimEnd()}…`;
}

export interface DonutSliceInput {
  key: string;
  label: string;
  value: number;
  detail?: string;
}

export interface DonutSlice extends DonutSliceInput {
  sharePct: number;
  color: string;
}

/** Filters positive slices, sorts descending, rolls tail items beyond `limit` into an "Other" slice, and computes shares and palette colors. */
export function rollupTopSlices(
  slices: readonly DonutSliceInput[],
  options: {
    limit?: number;
    otherLabel?: string;
    palette?: readonly string[];
  } = {},
): DonutSlice[] {
  const { limit = 5, otherLabel = "Khác", palette = CHART_PALETTE } = options;
  const positive = slices
    .map((s) => ({ ...s, value: safeFinite(s.value) }))
    .filter((s) => s.value > 0)
    .sort((a, b) => b.value - a.value);

  if (positive.length === 0) return [];

  const total = positive.reduce((sum, s) => sum + s.value, 0);
  if (total <= 0) return [];

  const head = positive.slice(0, limit);
  const tail = positive.slice(limit);
  const combined: DonutSliceInput[] =
    tail.length > 1
      ? [
          ...head,
          {
            key: "__other__",
            label: otherLabel,
            value: tail.reduce((sum, s) => sum + s.value, 0),
          },
        ]
      : positive;

  return combined.map((slice, index) => ({
    ...slice,
    sharePct: (slice.value / total) * 100,
    color: palette[index % palette.length] ?? "var(--chart-1)",
  }));
}

export type LineStrokeSplit =
  | { kind: "solid"; color: string }
  | { kind: "gradient"; zeroOffset: number; positiveColor: string; negativeColor: string };

/** Resolves a line series stroke color or vertical zero-split gradient from its values. */
export function resolveLineStrokeSplit(
  values: readonly number[],
  color: string,
  negativeColor?: string,
): LineStrokeSplit {
  if (!negativeColor || values.length === 0) {
    return { kind: "solid", color };
  }
  let min = Infinity;
  let max = -Infinity;
  for (const raw of values) {
    const v = safeFinite(raw);
    if (v < min) min = v;
    if (v > max) max = v;
  }
  if (!Number.isFinite(min) || !Number.isFinite(max) || min >= 0) {
    return { kind: "solid", color };
  }
  if (max <= 0) {
    return { kind: "solid", color: negativeColor };
  }
  return {
    kind: "gradient",
    zeroOffset: max / (max - min),
    positiveColor: color,
    negativeColor,
  };
}

/** Resolves the point or swatch color for a series value, honoring `negativeColor` for values `< 0`. */
export function resolveSeriesPointColor(
  value: unknown,
  color: string,
  negativeColor?: string,
): string {
  if (!negativeColor) return color;
  if (typeof value !== "number" || !Number.isFinite(value)) return color;
  return value < 0 ? negativeColor : color;
}

/** Resolves a line dot color for finite coordinates and value, or `null` when the dot should be skipped. */
export function resolveLineDotColor(
  cx: unknown,
  cy: unknown,
  value: unknown,
  color: string,
  negativeColor: string,
): string | null {
  if (
    typeof cx !== "number" ||
    typeof cy !== "number" ||
    !Number.isFinite(cx) ||
    !Number.isFinite(cy) ||
    typeof value !== "number" ||
    !Number.isFinite(value)
  ) {
    return null;
  }
  return resolveSeriesPointColor(value, color, negativeColor);
}
