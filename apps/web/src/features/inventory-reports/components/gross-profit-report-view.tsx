import { useMemo, useState, type ReactElement } from "react";
import { useNavigate, useSearch } from "@tanstack/react-router";
import { toast } from "sonner";
import type { InventoryGrossProfitResponse } from "@/api/generated/models";
import {
  GrossProfitKpis,
  ReportItemsTable,
  ReportWarnings,
} from "@/features/inventory/components/gross-profit-report";
import { formatPct } from "@/features/inventory/lib/costing";
import {
  fillDays,
  toFigures,
  toReportItems,
  type DayPoint,
} from "@/features/inventory/lib/report-range";
import {
  ChartMetricSwitch,
  HorizontalRankChart,
  TimeSeriesChart,
  type HorizontalRankItem,
  type TimeSeriesDatum,
} from "@/features/reports/components/charts";
import { ReportsToolbar } from "@/features/reports/components/reports-toolbar";
import {
  currentDate,
  formatFullDateKey,
  resolveReportRange,
  resolveReportView,
  type ReportSearchParams,
  type ReportViewMode,
  type ResolvedReportRange,
} from "@/features/reports/lib/period";
import { useMidnightRollover } from "@/features/reports/lib/use-midnight-rollover";
import { useStoreProfile } from "@/features/store/api/use-store-profile";
import { buildGrossProfitPrintDocument } from "@/lib/printing/builders/inventory-report";
import { printService } from "@/lib/printing/service";
import { cn, formatVND } from "@/lib/utils";
import { useSessionStore } from "@/stores/use-session-store";
import {
  downloadInventoryReportsXLSX,
  inventoryReportErrorMessage,
  useGrossProfitReport,
} from "../api/use-inventory-reports";

const NUM_CELL = "px-4 py-2.5 text-right font-mono tabular-nums text-foreground whitespace-nowrap";

function safeFormatPct(pct: number | null): string {
  return pct != null && Number.isFinite(pct) ? formatPct(pct) : "—";
}

function DailyGrossProfitTable({ days }: { days: readonly DayPoint[] }): ReactElement {
  return (
    <section className="space-y-3 rounded-2xl border border-border bg-card p-4 shadow-2xs">
      <h3 className="text-sm font-bold text-foreground">Lãi gộp theo ngày</h3>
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
  useMidnightRollover();
  const search = useSearch({ from: "/_app/manage/reports" });
  const navigate = useNavigate({ from: "/manage/reports/gross-profit" });
  const resolved = resolveReportRange(search, currentDate());
  const range = resolved.ok ? resolved.range : null;

  const { report, isPending, isFetching, error, refetch } = useGrossProfitReport(range);
  const { profile } = useStoreProfile();
  const displayName = useSessionStore((s) => s.displayName);
  const loginCode = useSessionStore((s) => s.loginCode);
  const [isPrinting, setIsPrinting] = useState(false);

  const handleSearchChange = (next: ReportSearchParams) => {
    void navigate({ search: next, replace: true });
  };

  const handlePrint = async () => {
    if (!report || !range || isFetching || isPrinting) return;
    setIsPrinting(true);
    try {
      const doc = buildGrossProfitPrintDocument({
        storeName: profile?.store_name || "Cửa hàng",
        storeAddress: profile?.address,
        storeHotline: profile?.hotline,
        periodLabel: range.label,
        printedBy: displayName || loginCode || "Nhân viên",
        report,
      });
      await printService.print(doc, "a4");
    } catch {
      toast.error("Không thể mở bản in. Vui lòng thử lại.");
    } finally {
      setIsPrinting(false);
    }
  };

  return (
    <div className="space-y-4">
      <ReportsToolbar
        exportConfig={{
          allLabel: "Xuất toàn bộ báo cáo Kho",
          allHint: "Nhập–Xuất–Tồn, Lãi gộp, Nhập hàng & Hao hụt (5 sheet)",
          sectionLabel: "Xuất tab hiện tại",
          sectionHint: "Lãi gộp theo món & theo ngày (2 sheet)",
          onDownload: (target) => {
            if (!range) {
              return Promise.reject(new Error("Khoảng thời gian báo cáo không hợp lệ."));
            }
            return downloadInventoryReportsXLSX(
              range,
              target === "all" ? "all" : "gross_profit",
            );
          },
        }}
        range={range}
        search={search}
        onSearchChange={handleSearchChange}
        rangeError={resolved.ok ? null : resolved.error}
        isFetching={isFetching}
        onRefresh={() => void refetch()}
        onPrint={report ? () => void handlePrint() : undefined}
        isPrinting={isPrinting}
      />

      {error ? (
        <div
          role="alert"
          className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-destructive/30 bg-destructive-soft px-4 py-3 text-sm text-destructive"
        >
          <span>{inventoryReportErrorMessage(error)}</span>
          <button
            type="button"
            onClick={() => void refetch()}
            className="min-h-[48px] font-bold underline"
          >
            Thử lại
          </button>
        </div>
      ) : !range ? null : isPending || !report ? (
        <p className="rounded-2xl border border-border bg-card p-8 text-center text-sm text-muted-foreground">
          Đang tải báo cáo…
        </p>
      ) : (
        <GrossProfitReportPanel
          range={range}
          report={report}
          isFetching={isFetching}
          view={resolveReportView(search)}
        />
      )}
    </div>
  );
}
