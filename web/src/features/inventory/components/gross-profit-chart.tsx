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
    <section className="space-y-3 rounded-2xl border border-border bg-card p-4 shadow-2xs">
      <h3 className="text-sm font-bold text-foreground">Lãi gộp theo ngày</h3>
      <div className="relative h-48">
        {/* The zero line is the axis every bar reads against, so it uses a
            tone that stays visible (at least 3:1 on the card) in both themes
            instead of the near-background border. */}
        <div aria-hidden className="absolute inset-x-0 border-t border-muted-foreground/70" style={{ top: `${zeroPct}%` }} />
        <div className={cn("relative flex h-full", days.length <= 62 && "gap-[2px]")}>
          {days.map((d, i) => {
            const bar = bars[i];
            const f = d.figures;
            return (
              <div
                key={d.date}
                tabIndex={focusable ? 0 : undefined}
                aria-label={`${d.label}: lãi gộp ${formatVND(f.grossProfitVnd)}, doanh thu ${formatVND(f.revenueVnd)}, giá vốn ${formatVND(f.costVnd)}`}
                className="group relative h-full flex-1 outline-none hover:bg-muted/70 focus-visible:bg-muted"
              >
                {bar && bar.heightPct > 0 && (
                  <div
                    className={cn(
                      "absolute inset-x-0",
                      bar.positive ? "rounded-t-[4px] bg-success" : "rounded-b-[4px] bg-destructive",
                    )}
                    style={{ top: `${bar.topPct}%`, height: `${bar.heightPct}%` }}
                  />
                )}
                <div
                  role="tooltip"
                  className={cn(
                    "pointer-events-none absolute -top-2 z-10 hidden w-44 -translate-y-full rounded-xl border border-border bg-card p-2 text-2xs shadow-lg group-hover:block group-focus-visible:block",
                    tooltipAlign(i, days.length),
                  )}
                >
                  <div className="font-bold text-foreground">{d.label}</div>
                  <TipRow label="Doanh thu" value={formatVND(f.revenueVnd)} />
                  <TipRow label="Giá vốn" value={formatVND(f.costVnd)} />
                  <TipRow label="Lãi gộp" value={formatVND(f.grossProfitVnd)} strong loss={f.grossProfitVnd < 0} />
                </div>
              </div>
            );
          })}
        </div>
      </div>
      <div aria-hidden className={cn("flex text-2xs text-muted-foreground", days.length <= 62 && "gap-[2px]")}>
        {days.map((d, i) => (
          <span key={d.date} className="flex-1 overflow-visible text-center whitespace-nowrap">
            {i % step === 0 ? d.label : ""}
          </span>
        ))}
      </div>
      <details className="text-xs">
        <summary className="min-h-[48px] cursor-pointer py-3 font-semibold text-muted-foreground">Xem bảng theo ngày</summary>
        <DayTable days={days} />
      </details>
    </section>
  );
}

function TipRow({ label, value, strong, loss }: { label: string; value: string; strong?: boolean; loss?: boolean }): ReactElement {
  return (
    <div className="flex justify-between gap-2">
      <span className="text-muted-foreground">{label}</span>
      <span className={cn("font-mono", loss ? "text-destructive" : "text-foreground", strong && "font-bold")}>{value}</span>
    </div>
  );
}

function DayTable({ days }: { days: DayPoint[] }): ReactElement {
  return (
    <table className="w-full text-left">
      <thead className="text-2xs font-bold text-muted-foreground">
        <tr>
          <th className="py-1">Ngày</th>
          <th className="py-1 text-right">Doanh thu</th>
          <th className="py-1 text-right">Giá vốn</th>
          <th className="py-1 text-right">Lãi gộp</th>
          <th className="py-1 text-right">%</th>
        </tr>
      </thead>
      <tbody className="divide-y divide-border font-mono">
        {days.map((d) => {
          const loss = d.figures.grossProfitVnd < 0;
          return (
            <tr key={d.date}>
              <td className="py-1 font-sans">{d.label}</td>
              <td className="py-1 text-right">{formatVND(d.figures.revenueVnd)}</td>
              <td className="py-1 text-right">{formatVND(d.figures.costVnd)}</td>
              <td className={cn("py-1 text-right", loss && "text-destructive")}>{formatVND(d.figures.grossProfitVnd)}</td>
              <td className={cn("py-1 text-right", loss && "text-destructive")}>{formatPct(d.figures.grossMarginPct)}</td>
            </tr>
          );
        })}
      </tbody>
    </table>
  );
}
