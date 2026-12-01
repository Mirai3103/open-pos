import type { ReactElement } from "react";
import { cn, formatVND } from "@/lib/utils";
import { barGeometry, tickEvery } from "../lib/bar-geometry";
import type { DayPoint } from "../lib/report-range";
import { formatPct } from "../lib/costing";

function tooltipAlign(i: number, n: number): string {
  if (i < n / 3) return "left-0";
  if (i >= (2 * n) / 3) return "right-0";
  return "left-1/2 -translate-x-1/2";
}

/**
 * Up to two months each day is a tab stop. Past that a keyboard user would tab
 * through hundreds of bars; "Xem bảng theo ngày" below lists the same figures.
 */
export const MAX_FOCUSABLE_DAYS = 62;

export function GrossProfitChart({ days }: { days: DayPoint[] }): ReactElement {
  const { zeroPct, bars } = barGeometry(days);
  const step = tickEvery(days.length);
  const focusable = days.length <= MAX_FOCUSABLE_DAYS;
  return (
    <section className="space-y-3 rounded-2xl border border-slate-200 bg-card p-4 shadow-2xs dark:border-border">
      <h3 className="text-sm font-bold text-slate-900 dark:text-foreground">Lãi gộp theo ngày</h3>
      <div className="relative h-48">
        {/* The zero line is the axis every bar reads against, so it keeps a
            visible tone in dark mode instead of the near-background border. */}
        <div aria-hidden className="absolute inset-x-0 border-t border-slate-300 dark:border-slate-600" style={{ top: `${zeroPct}%` }} />
        <div className={cn("relative flex h-full", days.length <= 62 && "gap-[2px]")}>
          {days.map((d, i) => {
            const bar = bars[i];
            const f = d.figures;
            return (
              <div
                key={d.date}
                tabIndex={focusable ? 0 : undefined}
                aria-label={`${d.label}: lãi gộp ${formatVND(f.grossProfitVnd)}, doanh thu ${formatVND(f.revenueVnd)}, giá vốn ${formatVND(f.costVnd)}`}
                className="group relative h-full flex-1 outline-none hover:bg-slate-100/70 focus-visible:bg-slate-100 dark:hover:bg-muted/40 dark:focus-visible:bg-muted/60"
              >
                {bar && bar.heightPct > 0 && (
                  <div
                    className={cn(
                      "absolute inset-x-0",
                      bar.positive ? "rounded-t-[4px] bg-emerald-500 dark:bg-emerald-400" : "rounded-b-[4px] bg-rose-500 dark:bg-rose-400",
                    )}
                    style={{ top: `${bar.topPct}%`, height: `${bar.heightPct}%` }}
                  />
                )}
                <div
                  role="tooltip"
                  className={cn(
                    "pointer-events-none absolute -top-2 z-10 hidden w-44 -translate-y-full rounded-xl border border-slate-200 bg-card p-2 text-2xs shadow-lg group-hover:block group-focus-visible:block dark:border-border",
                    tooltipAlign(i, days.length),
                  )}
                >
                  <div className="font-bold text-slate-900 dark:text-foreground">{d.label}</div>
                  <TipRow label="Doanh thu" value={formatVND(f.revenueVnd)} />
                  <TipRow label="Giá vốn" value={formatVND(f.costVnd)} />
                  <TipRow label="Lãi gộp" value={formatVND(f.grossProfitVnd)} strong />
                </div>
              </div>
            );
          })}
        </div>
      </div>
      <div aria-hidden className={cn("flex text-2xs text-slate-500", days.length <= 62 && "gap-[2px]")}>
        {days.map((d, i) => (
          <span key={d.date} className="flex-1 overflow-visible text-center whitespace-nowrap">
            {i % step === 0 ? d.label : ""}
          </span>
        ))}
      </div>
      <details className="text-xs">
        <summary className="min-h-[48px] cursor-pointer py-3 font-semibold text-slate-600 dark:text-muted-foreground">Xem bảng theo ngày</summary>
        <DayTable days={days} />
      </details>
    </section>
  );
}

function TipRow({ label, value, strong }: { label: string; value: string; strong?: boolean }): ReactElement {
  return (
    <div className="flex justify-between gap-2">
      <span className="text-slate-500 dark:text-muted-foreground">{label}</span>
      <span className={cn("font-mono text-slate-800 dark:text-foreground", strong && "font-bold")}>{value}</span>
    </div>
  );
}

function DayTable({ days }: { days: DayPoint[] }): ReactElement {
  return (
    <table className="w-full text-left">
      <thead className="text-2xs font-bold text-slate-500">
        <tr>
          <th className="py-1">Ngày</th>
          <th className="py-1 text-right">Doanh thu</th>
          <th className="py-1 text-right">Giá vốn</th>
          <th className="py-1 text-right">Lãi gộp</th>
          <th className="py-1 text-right">%</th>
        </tr>
      </thead>
      <tbody className="divide-y divide-slate-100 font-mono dark:divide-border">
        {days.map((d) => (
          <tr key={d.date}>
            <td className="py-1 font-sans">{d.label}</td>
            <td className="py-1 text-right">{formatVND(d.figures.revenueVnd)}</td>
            <td className="py-1 text-right">{formatVND(d.figures.costVnd)}</td>
            <td className="py-1 text-right">{formatVND(d.figures.grossProfitVnd)}</td>
            <td className="py-1 text-right">{formatPct(d.figures.grossMarginPct)}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}
