import { useState, type ReactElement } from "react";
import { useNavigate, useSearch } from "@tanstack/react-router";
import { AlertTriangle } from "lucide-react";
import { toast } from "sonner";
import type {
  InventoryPurchasingDay,
  InventoryPurchasingIngredientRow,
  InventoryPurchasingReportResponse,
} from "@/api/generated/models";
import { Badge } from "@/components/ui/badge";
import { disabledNotices } from "@/features/inventory/lib/report-range";
import { unitLabel } from "@/features/inventory/lib/units";
import {
  ReportBarChart,
  type ReportBarPoint,
} from "@/features/reports/components/bar-chart";
import { ReportsToolbar } from "@/features/reports/components/reports-toolbar";
import {
  currentDate,
  dateKey,
  dayLabel,
  formatFullDateKey,
  formatPercent,
  parseDateKey,
  resolveReportRange,
  type ReportSearchParams,
  type ResolvedReportRange,
} from "@/features/reports/lib/period";
import { useMidnightRollover } from "@/features/reports/lib/use-midnight-rollover";
import { useStoreProfile } from "@/features/store/api/use-store-profile";
import { buildPurchasingPrintDocument } from "@/lib/printing/builders/inventory-report";
import { printService } from "@/lib/printing/service";
import { cn, formatVND } from "@/lib/utils";
import { useSessionStore } from "@/stores/use-session-store";
import {
  downloadInventoryReportsXLSX,
  inventoryReportErrorMessage,
  usePurchasingReport,
} from "../api/use-inventory-reports";
import { formatSignedPercent, formatStockQty, formatUnitCost } from "../lib/format";

const NUM_CELL = "px-4 py-2.5 text-right font-mono tabular-nums text-foreground whitespace-nowrap";

function KpiCard({
  label,
  value,
  hint,
  loss = false,
}: {
  label: string;
  value: string;
  hint?: string;
  loss?: boolean;
}): ReactElement {
  return (
    <div className="rounded-2xl border border-border bg-card p-4 shadow-2xs">
      <div className="text-xs font-semibold text-muted-foreground">{label}</div>
      <div
        className={cn(
          "mt-1 font-mono text-xl font-bold tabular-nums",
          loss ? "text-destructive" : "text-foreground",
        )}
      >
        {value}
      </div>
      {hint && <div className="mt-0.5 text-2xs text-muted-foreground">{hint}</div>}
    </div>
  );
}

function WarningNotice({ children }: { children: string }): ReactElement {
  return (
    <p className="flex items-start gap-2 rounded-xl border border-warning/30 bg-warning-soft px-3 py-2 text-xs font-semibold text-warning">
      <AlertTriangle aria-hidden className="mt-0.5 h-4 w-4 shrink-0" />
      <span>{children}</span>
    </p>
  );
}

function contiguousDateKeys(
  daily: readonly InventoryPurchasingDay[],
  range?: ResolvedReportRange,
): string[] {
  let startKey = range?.fromKey;
  let endKey = range?.toKey;
  if (!startKey || !endKey) {
    const dated = daily.map((d) => d.date).filter((d): d is string => Boolean(d && parseDateKey(d)));
    if (dated.length === 0) return [];
    const sorted = [...dated].toSorted();
    startKey = sorted[0];
    endKey = sorted[sorted.length - 1];
  }
  const start = parseDateKey(startKey ?? "");
  const end = parseDateKey(endKey ?? "");
  if (!start || !end || start > end) {
    return daily.map((d) => d.date ?? "").filter(Boolean);
  }
  const keys: string[] = [];
  const cur = new Date(start.getFullYear(), start.getMonth(), start.getDate());
  while (cur <= end) {
    keys.push(dateKey(cur));
    cur.setDate(cur.getDate() + 1);
  }
  return keys;
}

function buildDailySpendPoints(
  daily: readonly InventoryPurchasingDay[],
  range?: ResolvedReportRange,
): ReportBarPoint[] {
  if (daily.length === 0) return [];
  const byDate = new Map<string, InventoryPurchasingDay>();
  for (const day of daily) {
    if (day.date) byDate.set(day.date, day);
  }
  return contiguousDateKeys(daily, range).map((key) => {
    const day = byDate.get(key);
    const spend = day?.spend_vnd ?? 0;
    const receipts = day?.receipt_count ?? 0;
    const label = dayLabel(key);
    return {
      key: key || label,
      label,
      value: spend,
      secondaryValue: receipts,
      ariaLabel: `${formatFullDateKey(key)}: chi phí nhập ${formatVND(spend)}, ${receipts} phiếu`,
      tooltipRows: [
        { label: "Chi phí nhập", value: formatVND(spend), strong: true },
        { label: "Số phiếu nhập", value: String(receipts) },
      ],
    };
  });
}

function PriceChangeBadge({ pct }: { pct: number | null | undefined }): ReactElement {
  const formatted = formatSignedPercent(pct);
  if (formatted === "—") {
    return <span className="font-mono text-muted-foreground">—</span>;
  }
  const value = pct ?? 0;
  return (
    <Badge
      variant="outline"
      className={cn(
        "font-mono text-2xs font-bold tabular-nums",
        value > 0
          ? "border-destructive/30 bg-destructive-soft text-destructive"
          : value < 0
            ? "border-success/30 bg-success-soft text-success"
            : "border-border bg-muted text-muted-foreground",
      )}
    >
      {formatted}
    </Badge>
  );
}

function rowKey(row: InventoryPurchasingIngredientRow, index: number): string {
  return row.ingredient_id || `${row.ingredient_name ?? "ingredient"}-${index}`;
}

export interface PurchasingPanelProps {
  report: InventoryPurchasingReportResponse;
  range?: ResolvedReportRange;
  isFetching?: boolean;
}

/** Pure presentational purchasing spend panel for SSR tests and the wired route view. */
export function PurchasingPanel({
  report,
  range,
  isFetching = false,
}: PurchasingPanelProps): ReactElement {
  const summary = report.summary ?? {};
  const daily = report.daily ?? [];
  const ingredients = report.ingredients ?? [];
  const intervalNotices = disabledNotices(report.disabled_intervals);
  const voidedCount = summary.voided_receipt_count ?? 0;

  return (
    <div className={cn("space-y-4 transition-opacity", isFetching && "opacity-60")}>
      <div className="grid grid-cols-2 gap-3 @3xl/manage:grid-cols-4">
        <KpiCard
          label="Tổng chi nhập hàng"
          value={formatVND(summary.total_spend_vnd ?? 0)}
        />
        <KpiCard
          label="Số phiếu nhập"
          value={`${summary.receipt_count ?? 0} phiếu`}
          hint={`${summary.line_count ?? 0} dòng · ${summary.unique_ingredients ?? 0} NL`}
        />
        <KpiCard
          label="Giá trị TB / phiếu"
          value={summary.avg_receipt_vnd != null ? formatVND(summary.avg_receipt_vnd) : "—"}
        />
        <KpiCard
          label="Phiếu nhập đã hủy"
          value={`${voidedCount} phiếu`}
          hint={formatVND(summary.voided_amount_vnd ?? 0)}
          loss={voidedCount > 0}
        />
      </div>

      {intervalNotices.length > 0 && (
        <div className="space-y-2">
          {intervalNotices.map((notice) => (
            <WarningNotice key={notice}>{notice}</WarningNotice>
          ))}
        </div>
      )}

      <ReportBarChart
        title="Chi phí nhập hàng theo ngày"
        subtitle="Tổng giá trị phiếu nhập hợp lệ theo từng ngày trong kỳ."
        points={buildDailySpendPoints(daily, range)}
        valueLabel="Chi phí nhập"
        secondaryLabel="Số phiếu"
        emptyMessage="Chưa có phiếu nhập hàng phát sinh trong kỳ này."
        tableSummary="Xem bảng chi phí theo ngày"
      />

      <section className="space-y-3 rounded-2xl border border-border bg-card p-4 shadow-2xs">
        <h3 className="text-sm font-bold text-foreground">Chi phí nhập theo nguyên liệu</h3>
        {ingredients.length === 0 ? (
          <p className="rounded-xl border border-dashed border-border p-8 text-center text-sm text-muted-foreground">
            Chưa có dữ liệu nhập hàng theo nguyên liệu trong kỳ.
          </p>
        ) : (
          <div className="overflow-x-auto rounded-xl border border-border">
            <table className="w-full text-left text-sm">
              <thead className="border-b border-border bg-muted text-xs font-bold text-muted-foreground">
                <tr>
                  <th className="px-4 py-3">Nguyên liệu</th>
                  <th className="px-4 py-3 text-right whitespace-nowrap">Số phiếu</th>
                  <th className="px-4 py-3 text-right whitespace-nowrap">Lượng nhập</th>
                  <th className="px-4 py-3 text-right whitespace-nowrap">Tổng chi</th>
                  <th className="px-4 py-3 text-right whitespace-nowrap">Tỷ trọng</th>
                  <th className="px-4 py-3 text-right whitespace-nowrap">Giá BQ kỳ</th>
                  <th className="px-4 py-3 text-right whitespace-nowrap">Thấp / Cao nhất</th>
                  <th className="px-4 py-3 text-right whitespace-nowrap">Giá gần nhất</th>
                  <th className="px-4 py-3 text-right whitespace-nowrap">Biến động giá</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-border">
                {ingredients.map((row, index) => {
                  const unit = unitLabel(row.stock_unit ?? "");
                  const minCost = formatUnitCost(row.min_unit_cost_vnd);
                  const maxCost = formatUnitCost(row.max_unit_cost_vnd);
                  return (
                    <tr
                      key={rowKey(row, index)}
                      className={cn(row.retired && "bg-muted/30 opacity-80")}
                    >
                      <td className="px-4 py-2.5">
                        <div className="flex flex-wrap items-center gap-1.5">
                          <span className="font-semibold text-foreground">
                            {row.ingredient_name || "—"}
                          </span>
                          {row.retired && (
                            <Badge variant="outline" className="text-2xs font-semibold text-muted-foreground">
                              Đã ngưng
                            </Badge>
                          )}
                        </div>
                      </td>
                      <td className={NUM_CELL}>{row.receipt_count ?? 0}</td>
                      <td className={NUM_CELL}>
                        {`${formatStockQty(row.total_stock_qty ?? 0)} ${unit}`}
                      </td>
                      <td className={cn(NUM_CELL, "font-semibold")}>
                        {formatVND(row.total_spend_vnd ?? 0)}
                      </td>
                      <td className={NUM_CELL}>{formatPercent(row.spend_share_pct)}</td>
                      <td className={NUM_CELL}>{formatUnitCost(row.avg_unit_cost_vnd)}</td>
                      <td className={NUM_CELL}>{`${minCost} / ${maxCost}`}</td>
                      <td className={NUM_CELL}>{formatUnitCost(row.latest_unit_cost_vnd)}</td>
                      <td className="px-4 py-2.5 text-right whitespace-nowrap">
                        <PriceChangeBadge pct={row.price_change_pct} />
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
      </section>
    </div>
  );
}

export function PurchasingView(): ReactElement {
  useMidnightRollover();
  const search = useSearch({ from: "/_app/manage/reports" });
  const navigate = useNavigate({ from: "/manage/reports/purchasing" });
  const resolved = resolveReportRange(search, currentDate());
  const range = resolved.ok ? resolved.range : null;

  const { report, isPending, isFetching, error, refetch } = usePurchasingReport(range);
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
      const doc = buildPurchasingPrintDocument({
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
          sectionHint: "Chi phí nhập hàng & biến động giá (1 sheet)",
          onDownload: (target) => {
            if (!range) {
              return Promise.reject(new Error("Khoảng thời gian báo cáo không hợp lệ."));
            }
            return downloadInventoryReportsXLSX(
              range,
              target === "all" ? "all" : "purchasing",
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
        <PurchasingPanel report={report} range={range} isFetching={isFetching} />
      )}
    </div>
  );
}
