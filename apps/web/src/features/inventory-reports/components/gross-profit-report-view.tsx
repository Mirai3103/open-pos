import { useMemo, useState, type ReactElement } from "react";
import type { InventoryGrossProfitResponse } from "@/api/generated/models";
import {
  ReportPageShell,
  useReportPage,
  useReportShell,
} from "@/components/reports/report-page-shell";
import { formatPct } from "@/features/inventory/lib/costing";
import {
  ChartMetricSwitch,
  HorizontalRankChart,
  TimeSeriesChart,
  type HorizontalRankItem,
  type TimeSeriesDatum,
} from "@/features/reports/components/charts";
import { formatFullDateKey, type ReportViewMode, type ResolvedReportRange } from "@/lib/date-range";
import { buildGrossProfitPrintDocument } from "@/lib/printing/builders/inventory-report";
import { cn, formatVND } from "@/lib/utils";
import {
  inventoryReportErrorMessage,
  inventoryReportExportConfig,
  useGrossProfitReport,
} from "../api/use-inventory-reports";
import { fillDays, toFigures, toReportItems, type DayPoint } from "../lib/report-data";
import { GrossProfitKpis, ReportItemsTable, ReportWarnings } from "./gross-profit-sections";

const NUM_CELL = "px-4 py-2.5 text-right font-mono tabular-nums text-foreground whitespace-nowrap";

function safeFormatPct(pct: number | null): string {
  return pct != null && Number.isFinite(pct) ? formatPct(pct) : "—";
}

function DailyGrossProfitTable({ days }: { days: readonly DayPoint[] }): ReactElement {
  return (
    <section className="space-y-3 rounded-2xl border border-border bg-card p-4 shadow-2xs">
      <h2 className="text-sm font-bold text-foreground">Lãi gộp theo ngày</h2>
      {days.length === 0 ? (
        <p className="rounded-xl border border-dashed border-border p-8 text-center text-sm text-muted-foreground">
          Chưa có dữ liệu theo ngày trong khoảng thời gian này.
        </p>
      ) : (
        <div className="overflow-x-auto rounded-xl border border-border">
          <table className="w-full text-left text-sm">
            <thead className="border-b border-border bg-muted text-xs font-bold text-muted-foreground">
              <tr>
                <th className="px-4 py-3">Ngày</th>
                <th className="px-4 py-3 text-right whitespace-nowrap">Doanh thu</th>
                <th className="px-4 py-3 text-right whitespace-nowrap">Giá vốn</th>
                <th className="px-4 py-3 text-right whitespace-nowrap">Lãi gộp</th>
                <th className="px-4 py-3 text-right whitespace-nowrap">%</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-border">
              {days.map((d) => {
                const loss = d.figures.grossProfitVnd < 0;
                return (
                  <tr key={d.date}>
                    <td className="px-4 py-2.5 font-semibold whitespace-nowrap text-foreground">
                      {formatFullDateKey(d.date)}
                    </td>
                    <td className={NUM_CELL}>{formatVND(d.figures.revenueVnd)}</td>
                    <td className={NUM_CELL}>{formatVND(d.figures.costVnd)}</td>
                    <td className={cn(NUM_CELL, "font-semibold", loss && "text-destructive")}>
                      {formatVND(d.figures.grossProfitVnd)}
                    </td>
                    <td className={cn(NUM_CELL, loss && "text-destructive")}>
                      {safeFormatPct(d.figures.grossMarginPct)}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}

export interface GrossProfitReportPanelProps {
  range: ResolvedReportRange;
  report: InventoryGrossProfitResponse;
  isFetching?: boolean;
  view?: ReportViewMode;
}

/** Pure presentational gross-profit panel reusing existing inventory report widgets. */
export function GrossProfitReportPanel({
  range,
  report,
  isFetching = false,
  view = "chart",
}: GrossProfitReportPanelProps): ReactElement {
  const [itemMode, setItemMode] = useState<"top" | "low">("top");
  const totals = toFigures(report.totals);
  const days = useMemo(() => fillDays(range, report.days), [range, report.days]);
  const items = useMemo(() => toReportItems(report.items), [report.items]);

  const dailySeriesData = useMemo<TimeSeriesDatum[]>(
    () =>
      days.map((d) => {
        const margin = d.figures.grossMarginPct;
        return {
          key: d.date,
          label: d.label,
          tooltipTitle: formatFullDateKey(d.date),
          revenue: d.figures.revenueVnd,
          cost: d.figures.costVnd,
          grossProfit: d.figures.grossProfitVnd,
          tooltipExtras: [
            {
              label: "Biên lãi gộp",
              value: safeFormatPct(margin),
              tone: margin != null && Number.isFinite(margin) && margin < 0 ? "negative" : "default",
            },
          ],
        };
      }),
    [days],
  );

  const rankedItems = useMemo<HorizontalRankItem[]>(() => {
    const sorted = [...items].sort((a, b) => {
      const diff =
        itemMode === "top"
          ? b.figures.grossProfitVnd - a.figures.grossProfitVnd
          : a.figures.grossProfitVnd - b.figures.grossProfitVnd;
      return diff || b.figures.revenueVnd - a.figures.revenueVnd || a.name.localeCompare(b.name, "vi");
    });

    return sorted.slice(0, 10).map((item, index) => ({
      key: `item-${index}`,
      label: item.name || "—",
      value: item.figures.grossProfitVnd,
      tooltipExtras: [
        { label: "Doanh thu", value: formatVND(item.figures.revenueVnd) },
        { label: "Giá vốn", value: formatVND(item.figures.costVnd) },
        { label: "Biên lãi gộp", value: safeFormatPct(item.figures.grossMarginPct) },
      ],
    }));
  }, [items, itemMode]);

  return (
    <div className={cn("space-y-4 transition-opacity", isFetching && "opacity-60")}>
      <GrossProfitKpis totals={totals} />
      <ReportWarnings totals={totals} intervals={report.disabled_intervals ?? []} />

      {view === "chart" ? (
        <>
          <TimeSeriesChart
            title="Doanh thu, giá vốn & lãi gộp theo ngày"
            data={dailySeriesData}
            series={[
              {
                dataKey: "revenue",
                label: "Doanh thu",
                kind: "bar",
                color: "var(--chart-1)",
              },
              {
                dataKey: "cost",
                label: "Giá vốn",
                kind: "bar",
                color: "var(--chart-4)",
              },
              {
                dataKey: "grossProfit",
                label: "Lãi gộp",
                kind: "line",
                color: "var(--chart-2)",
                negativeColor: "var(--chart-5)",
              },
            ]}
            emptyMessage="Không có dữ liệu doanh thu, giá vốn và lãi gộp trong khoảng thời gian này."
          />

          <HorizontalRankChart
            title="Top 10 món theo lãi gộp"
            diverging
            action={
              <ChartMetricSwitch
                ariaLabel="Chế độ xếp hạng món theo lãi gộp"
                options={[
                  { key: "top", label: "Lãi cao nhất" },
                  { key: "low", label: "Lãi thấp & lỗ" },
                ]}
                value={itemMode}
                onChange={setItemMode}
              />
            }
            items={rankedItems}
            valueLabel="Lãi gộp"
            emptyMessage="Không có món nào được bán trong khoảng này."
          />
        </>
      ) : (
        <>
          <DailyGrossProfitTable days={days} />
          <ReportItemsTable items={items} />
        </>
      )}
    </div>
  );
}

export function GrossProfitReportView(): ReactElement {
  const page = useReportPage("/manage/reports/gross-profit");
  const query = useGrossProfitReport(page.range);
  const shell = useReportShell(page, query, {
    errorMessage: inventoryReportErrorMessage,
    exportConfig: inventoryReportExportConfig(
      "gross_profit",
      "Lãi gộp theo món & theo ngày (2 sheet)",
    ),
    buildPrintDocument: (context) => buildGrossProfitPrintDocument(context),
  });

  return (
    <ReportPageShell {...shell}>
      {({ report, range }) => (
        <GrossProfitReportPanel
          range={range}
          report={report}
          isFetching={query.isFetching}
          view={page.view}
        />
      )}
    </ReportPageShell>
  );
}
