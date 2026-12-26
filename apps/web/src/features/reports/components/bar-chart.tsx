import type { ReactElement } from "react";
import { cn, formatVND } from "@/lib/utils";

/**
 * Up to two months each bar is a keyboard tab stop. Past that, tabbing across
 * hundreds of bars slows keyboard navigation; the collapsible table below lists
 * the exact same rows.
 */
export const MAX_FOCUSABLE_BARS = 62;

export interface ReportBarTooltipRow {
  label: string;
  value: string;
  tone?: "default" | "positive" | "negative";
  strong?: boolean;
}

export interface ReportBarPoint {
  key: string;
  label: string;
  value: number;
  secondaryValue?: number;
  ariaLabel?: string;
  tooltipRows?: ReportBarTooltipRow[];
}

export interface ReportBarGeometry {
  zeroPct: number;
  bars: { key: string; topPct: number; heightPct: number; positive: boolean }[];
}

function computeBarGeometry(points: readonly ReportBarPoint[]): ReportBarGeometry {
  const maxPositive = Math.max(0, ...points.map((p) => p.value));
  const maxNegative = Math.max(0, ...points.map((p) => -p.value));
  const scale = maxPositive + maxNegative;
  if (scale === 0) {
    return {
      zeroPct: 100,
      bars: points.map((p) => ({ key: p.key, topPct: 100, heightPct: 0, positive: true })),
    };
  }
  const zeroPct = (maxPositive / scale) * 100;
  return {
    zeroPct,
    bars: points.map((p) => {
      const heightPct = (Math.abs(p.value) / scale) * 100;
      return {
        key: p.key,
        topPct: p.value >= 0 ? zeroPct - heightPct : zeroPct,
        heightPct,
        positive: p.value >= 0,
      };
    }),
  };
}

function tickEvery(count: number): number {
  return Math.max(1, Math.ceil(count / 8));
}

function tooltipAlign(index: number, count: number): string {
  if (index < count / 3) return "left-0";
  if (index >= (2 * count) / 3) return "right-0";
  return "left-1/2 -translate-x-1/2";
}

export interface ReportBarChartProps {
  title: string;
  subtitle?: string;
  points: ReportBarPoint[];
  valueLabel: string;
  secondaryLabel?: string;
  emptyMessage?: string;
  formatValue?: (value: number) => string;
  formatSecondary?: (value: number) => string;
  positiveTone?: "primary" | "success";
  tableSummary?: string;
}

export function ReportBarChart({
  title,
  subtitle,
  points,
  valueLabel,
  secondaryLabel,
  emptyMessage = "Không có dữ liệu trong khoảng thời gian này.",
  formatValue = formatVND,
  formatSecondary = (v) => String(v),
  positiveTone = "primary",
  tableSummary = "Xem bảng số liệu",
}: ReportBarChartProps): ReactElement {
  const hasAnyData =
    points.length > 0 && points.some((p) => p.value !== 0 || (p.secondaryValue ?? 0) !== 0);

  if (!hasAnyData) {
    return (
      <section className="space-y-2 rounded-2xl border border-border bg-card p-4 shadow-2xs">
        <div className="space-y-0.5">
          <h3 className="text-sm font-bold text-foreground">{title}</h3>
          {subtitle && <p className="text-xs text-muted-foreground">{subtitle}</p>}
        </div>
        <p className="rounded-xl border border-dashed border-border p-8 text-center text-sm text-muted-foreground">
          {emptyMessage}
        </p>
      </section>
    );
  }

  const { zeroPct, bars } = computeBarGeometry(points);
  const step = tickEvery(points.length);
  const focusable = points.length <= MAX_FOCUSABLE_BARS;
  const positiveClass = positiveTone === "success" ? "bg-success" : "bg-primary";

  return (
    <section className="space-y-3 rounded-2xl border border-border bg-card p-4 shadow-2xs">
      <div className="space-y-0.5">
        <h3 className="text-sm font-bold text-foreground">{title}</h3>
        {subtitle && <p className="text-xs text-muted-foreground">{subtitle}</p>}
      </div>

      <div className="relative h-48">
        <div
          aria-hidden
          className="absolute inset-x-0 border-t border-muted-foreground/70"
          style={{ top: `${zeroPct}%` }}
        />
        <div className={cn("relative flex h-full", points.length <= 62 && "gap-[2px]")}>
          {points.map((point, index) => {
            const bar = bars[index];
            const ariaLabel =
              point.ariaLabel ??
              [
                `${point.label}: ${valueLabel} ${formatValue(point.value)}`,
                secondaryLabel && point.secondaryValue !== undefined
                  ? `${secondaryLabel} ${formatSecondary(point.secondaryValue)}`
                  : null,
              ]
                .filter(Boolean)
                .join(", ");

            const tooltipRows: ReportBarTooltipRow[] = point.tooltipRows ?? [
              {
                label: valueLabel,
                value: formatValue(point.value),
                tone: point.value < 0 ? "negative" : "default",
                strong: true,
              },
              ...(secondaryLabel && point.secondaryValue !== undefined
                ? [{ label: secondaryLabel, value: formatSecondary(point.secondaryValue) }]
                : []),
            ];

            return (
              <div
                key={point.key}
                tabIndex={focusable ? 0 : undefined}
                aria-label={ariaLabel}
                className="group relative h-full flex-1 outline-none hover:bg-muted/70 focus-visible:bg-muted focus-visible:ring-1 focus-visible:ring-ring"
              >
                {bar && bar.heightPct > 0 && (
                  <div
                    className={cn(
                      "absolute inset-x-0",
                      bar.positive ? cn("rounded-t-[4px]", positiveClass) : "rounded-b-[4px] bg-destructive",
                    )}
                    style={{ top: `${bar.topPct}%`, height: `${bar.heightPct}%` }}
                  />
                )}
                <div
                  role="tooltip"
                  className={cn(
                    "pointer-events-none absolute -top-2 z-10 hidden w-48 -translate-y-full rounded-xl border border-border bg-card p-2.5 text-2xs shadow-lg group-hover:block group-focus-visible:block",
                    tooltipAlign(index, points.length),
                  )}
                >
                  <div className="mb-1 font-bold text-foreground">{point.label}</div>
                  {tooltipRows.map((row) => (
                    <div key={row.label} className="flex justify-between gap-2">
                      <span className="text-muted-foreground">{row.label}</span>
                      <span
                        className={cn(
                          "font-mono",
                          row.tone === "negative"
                            ? "text-destructive"
                            : row.tone === "positive"
                              ? "text-success"
                              : "text-foreground",
                          row.strong && "font-bold",
                        )}
                      >
                        {row.value}
                      </span>
                    </div>
                  ))}
                </div>
              </div>
            );
          })}
        </div>
      </div>

      <div aria-hidden className={cn("flex text-2xs text-muted-foreground", points.length <= 62 && "gap-[2px]")}>
        {points.map((point, index) => (
          <span key={point.key} className="flex-1 overflow-visible text-center whitespace-nowrap">
            {index % step === 0 ? point.label : ""}
          </span>
        ))}
      </div>

      <details className="text-xs">
        <summary className="min-h-[48px] cursor-pointer py-3 font-semibold text-muted-foreground">
          {tableSummary}
        </summary>
        <div className="overflow-x-auto">
          <table className="w-full text-left">
            <thead className="text-2xs font-bold text-muted-foreground">
              <tr>
                <th className="py-1.5 pr-3">Mốc</th>
                <th className="py-1.5 px-3 text-right">{valueLabel}</th>
                {secondaryLabel && <th className="py-1.5 pl-3 text-right">{secondaryLabel}</th>}
              </tr>
            </thead>
            <tbody className="divide-y divide-border font-mono">
              {points.map((point) => (
                <tr key={point.key}>
                  <td className="py-1.5 pr-3 font-sans text-foreground">{point.label}</td>
                  <td
                    className={cn(
                      "py-1.5 px-3 text-right",
                      point.value < 0 ? "text-destructive" : "text-foreground",
                    )}
                  >
                    {formatValue(point.value)}
                  </td>
                  {secondaryLabel && (
                    <td className="py-1.5 pl-3 text-right text-foreground">
                      {point.secondaryValue !== undefined ? formatSecondary(point.secondaryValue) : "—"}
                    </td>
                  )}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </details>
    </section>
  );
}
