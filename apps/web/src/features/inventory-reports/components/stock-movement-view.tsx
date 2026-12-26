import { useMemo, useState, type ReactElement } from "react";
import { useNavigate, useSearch } from "@tanstack/react-router";
import { AlertTriangle, Info, Search } from "lucide-react";
import { toast } from "sonner";
import type {
  InventoryStockMovementReportResponse,
  InventoryStockMovementRow,
} from "@/api/generated/models";
import { Badge } from "@/components/ui/badge";
import { Chip, INPUT_CLASS } from "@/features/catalog/components/form-bits";
import { disabledNotices } from "@/features/inventory/lib/report-range";
import { unitLabel } from "@/features/inventory/lib/units";
import {
  DonutShareChart,
  HorizontalRankChart,
  TimeSeriesChart,
  type DonutSliceInput,
  type HorizontalRankItem,
  type TimeSeriesDatum,
} from "@/features/reports/components/charts";
import { ReportsToolbar } from "@/features/reports/components/reports-toolbar";
import {
  currentDate,
  resolveReportRange,
  resolveReportView,
  type ReportSearchParams,
  type ReportViewMode,
} from "@/features/reports/lib/period";
import { useMidnightRollover } from "@/features/reports/lib/use-midnight-rollover";
import { useStoreProfile } from "@/features/store/api/use-store-profile";
import { buildStockMovementPrintDocument } from "@/lib/printing/builders/inventory-report";
import { printService } from "@/lib/printing/service";
import { cn, formatVND } from "@/lib/utils";
import { useSessionStore } from "@/stores/use-session-store";
import {
  downloadInventoryReportsXLSX,
  inventoryReportErrorMessage,
  useStockMovementReport,
} from "../api/use-inventory-reports";
import {
  filterStockMovementRows,
  formatStockQty,
  formatUnitCost,
  type StockMovementFilterOptions,
} from "../lib/format";

const DEFAULT_FILTERS: StockMovementFilterOptions = {
  query: "",
  kind: "ALL",
  onlyWithActivity: false,
  showRetired: false,
};

const KIND_OPTIONS: readonly { key: StockMovementFilterOptions["kind"]; label: string }[] = [
  { key: "ALL", label: "Tất cả" },
  { key: "RAW", label: "Nguyên liệu thô" },
  { key: "PREPARED", label: "Bán thành phẩm" },
];

const NUM_CELL = "px-4 py-2.5 text-right font-mono tabular-nums text-foreground whitespace-nowrap";

const VALUATION_DISCLOSURE =
  "Giá trị tồn đầu/cuối kỳ được ước tính theo đơn giá hiện tại; nguyên liệu tồn âm không cộng vào tổng giá trị tồn.";

function formatFilterSummary(filters: StockMovementFilterOptions): string | undefined {
  const parts: string[] = [];
  if (filters.kind === "RAW") parts.push("loại Nguyên liệu thô");
  if (filters.kind === "PREPARED") parts.push("loại Bán thành phẩm");
  if (filters.onlyWithActivity) parts.push("chỉ hiện có phát sinh");
  if (filters.showRetired) parts.push("bao gồm NL đã ngưng");
  const q = filters.query.trim();
  if (q) parts.push(`tìm "${q}"`);
  return parts.length > 0 ? `Đang lọc: ${parts.join(", ")}` : undefined;
}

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

function Notice({
  tone,
  children,
}: {
  tone: "warning" | "neutral";
  children: string;
}): ReactElement {
  const Icon = tone === "warning" ? AlertTriangle : Info;
  return (
    <p
      className={cn(
        "flex items-start gap-2 rounded-xl border px-3 py-2 text-xs font-semibold",
        tone === "warning"
          ? "border-warning/30 bg-warning-soft text-warning"
          : "border-border bg-muted text-muted-foreground",
      )}
    >
      <Icon aria-hidden className="mt-0.5 h-4 w-4 shrink-0" />
      <span>{children}</span>
    </p>
  );
}

function rowKey(row: InventoryStockMovementRow, index: number): string {
  return row.ingredient_id || `${row.name ?? "ingredient"}-${index}`;
}

export interface StockMovementPanelProps {
  report: InventoryStockMovementReportResponse;
  isFetching?: boolean;
  view?: ReportViewMode;
  filters?: StockMovementFilterOptions;
  onFiltersChange?: (next: StockMovementFilterOptions) => void;
}

/** Pure presentational stock movement panel for SSR tests and the wired route view. */
export function StockMovementPanel({
  report,
  isFetching = false,
  view = "chart",
  filters: controlledFilters,
  onFiltersChange,
}: StockMovementPanelProps): ReactElement {
  const [internalFilters, setInternalFilters] =
    useState<StockMovementFilterOptions>(DEFAULT_FILTERS);
  const filters = controlledFilters ?? internalFilters;
  const setFilters = (next: StockMovementFilterOptions) => {
    if (onFiltersChange) onFiltersChange(next);
    else setInternalFilters(next);
  };

  const totals = report.totals ?? {};
  const rawRows = report.rows;
  const totalRowCount = rawRows?.length ?? 0;
  const filteredRows = useMemo(
    () => filterStockMovementRows(rawRows ?? [], filters),
    [rawRows, filters],
  );
  const movementData = useMemo<TimeSeriesDatum[]>(
    () => [
      {
        key: "opening",
        label: "Tồn đầu",
        tooltipTitle: "Giá trị tồn đầu kỳ",
        value: totals.opening_value_vnd ?? 0,
      },
      {
        key: "receipt",
        label: "Nhập kho",
        tooltipTitle: "Tổng chi nhập kho",
        value: totals.receipt_in_value_vnd ?? 0,
      },
      {
        key: "sale",
        label: "Xuất bán",
        tooltipTitle: "Giá vốn xuất bán",
        value: totals.sale_out_value_vnd ?? 0,
      },
      {
        key: "closing",
        label: "Tồn cuối",
        tooltipTitle: "Giá trị tồn cuối kỳ",
        value: totals.closing_value_vnd ?? 0,
      },
    ],
    [
      totals.opening_value_vnd,
      totals.receipt_in_value_vnd,
      totals.sale_out_value_vnd,
      totals.closing_value_vnd,
    ],
  );
  const closingByKindSlices = useMemo<DonutSliceInput[]>(() => {
    let rawTotal = 0;
    let rawCount = 0;
    let preparedTotal = 0;
    let preparedCount = 0;

    for (const row of rawRows ?? []) {
      if (row.retired === true) continue;
      const value = row.closing_value_vnd;
      if (value == null || !Number.isFinite(value) || value <= 0) continue;
      if (row.kind === "PREPARED") {
        preparedTotal += value;
        preparedCount += 1;
      } else {
        rawTotal += value;
        rawCount += 1;
      }
    }

    return [
      {
        key: "raw",
        label: "Nguyên liệu thô",
        value: rawTotal,
        detail: `${rawCount} nguyên liệu`,
      },
      {
        key: "prepared",
        label: "Bán thành phẩm",
        value: preparedTotal,
        detail: `${preparedCount} nguyên liệu`,
      },
    ];
  }, [rawRows]);
  const topClosingItems = useMemo<HorizontalRankItem[]>(
    () =>
      (rawRows ?? [])
        .filter(
          (row) =>
            row.retired !== true &&
            row.closing_value_vnd != null &&
            Number.isFinite(row.closing_value_vnd) &&
            row.closing_value_vnd > 0,
        )
        .sort(
          (a, b) =>
            (b.closing_value_vnd ?? 0) - (a.closing_value_vnd ?? 0) ||
            (a.name ?? "").localeCompare(b.name ?? "", "vi"),
        )
        .slice(0, 10)
        .map((row, index) => ({
          key: `ing-${index}`,
          label: row.name || "—",
          value: row.closing_value_vnd ?? 0,
          tooltipExtras: [
            {
              label: "Tồn cuối",
              value: `${formatStockQty(row.closing_qty)} ${unitLabel(row.stock_unit ?? "")}`,
            },
            { label: "Đơn giá", value: formatUnitCost(row.unit_cost_vnd) },
          ],
        })),
    [rawRows],
  );
  const intervalNotices = disabledNotices(report.disabled_intervals);
  const uncostedSaleLines = totals.uncosted_sale_lines ?? 0;
  const negativeCount = totals.negative_stock_count ?? 0;
  const closingValueHint = `${totals.tracked_ingredient_count ?? 0} NL theo dõi · ${negativeCount} tồn âm · ${totals.uncosted_ingredient_count ?? 0} chưa có giá`;

  return (
    <div className={cn("space-y-4 transition-opacity", isFetching && "opacity-60")}>
      <div className="grid grid-cols-2 gap-3 @3xl/manage:grid-cols-4">
        <KpiCard
          label="Giá trị tồn đầu kỳ"
          value={formatVND(totals.opening_value_vnd ?? 0)}
        />
        <KpiCard
          label="Tổng chi nhập kho"
          value={formatVND(totals.receipt_in_value_vnd ?? 0)}
        />
        <KpiCard
          label="Giá vốn xuất bán"
          value={formatVND(totals.sale_out_value_vnd ?? 0)}
        />
        <KpiCard
          label="Giá trị tồn cuối kỳ"
          value={formatVND(totals.closing_value_vnd ?? 0)}
          hint={closingValueHint}
          loss={negativeCount > 0}
        />
      </div>

      <div className="space-y-2">
        <Notice tone="neutral">{VALUATION_DISCLOSURE}</Notice>
        {uncostedSaleLines > 0 && (
          <Notice tone="warning">
            {`Có ${uncostedSaleLines} dòng xuất bán chưa có đơn giá tại thời điểm bán; giá vốn xuất bán đang thấp hơn thực tế.`}
          </Notice>
        )}
        {(totals.reconciliation_delta_count ?? 0) > 0 && (
          <Notice tone="warning">
            {`Có ${totals.reconciliation_delta_count} nguyên liệu phát sinh chênh lệch đối chiếu (= Tồn cuối − [Tồn đầu + Nhập + SX vào − Xuất SX − Xuất bán + Điều chỉnh]) do chốt tồn kiểm kê (SET), bán trước lần nhập kho đầu tiên, hoặc thay đổi chứng từ trước mốc chốt tồn.`}
          </Notice>
        )}
        {intervalNotices.map((notice) => (
          <Notice key={notice} tone="warning">
            {notice}
          </Notice>
        ))}
      </div>

      {view === "chart" ? (
        <>
          <div className="grid grid-cols-1 gap-4 @4xl/manage:grid-cols-2">
            <TimeSeriesChart
              title="Luân chuyển giá trị kho trong kỳ"
              data={movementData}
              series={[
                {
                  dataKey: "value",
                  label: "Giá trị",
                  kind: "bar",
                  color: "var(--chart-1)",
                  negativeColor: "var(--chart-5)",
                },
              ]}
              showLegend={false}
              emptyMessage="Chưa có dữ liệu luân chuyển giá trị kho trong kỳ."
            />
            <DonutShareChart
              title="Cơ cấu giá trị tồn cuối kỳ theo loại"
              slices={closingByKindSlices}
              centerLabel="Tồn cuối kỳ"
              centerValue={formatVND(totals.closing_value_vnd ?? 0)}
              emptyMessage="Chưa có nguyên liệu đang dùng có giá trị tồn cuối kỳ dương."
            />
          </div>

          <HorizontalRankChart
            title="Top 10 nguyên liệu giá trị tồn cuối kỳ cao nhất"
            items={topClosingItems}
            valueLabel="Giá trị tồn cuối"
            emptyMessage="Chưa có nguyên liệu đang dùng có giá trị tồn cuối kỳ dương."
          />
        </>
      ) : (
        <section className="space-y-3 rounded-2xl border border-border bg-card p-4 shadow-2xs">
        <div className="flex flex-col gap-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h3 className="text-sm font-bold text-foreground">Chi tiết nhập – xuất – tồn</h3>
            <span className="text-xs text-muted-foreground">
              Hiển thị {filteredRows.length}/{totalRowCount} nguyên liệu
            </span>
          </div>

          <div className="flex flex-col gap-3 @4xl/manage:flex-row @4xl/manage:items-center @4xl/manage:justify-between">
            <div className="relative min-w-0 @4xl/manage:w-64">
              <Search
                aria-hidden
                className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-muted-foreground"
              />
              <input
                type="search"
                value={filters.query}
                onChange={(e) => setFilters({ ...filters, query: e.target.value })}
                placeholder="Tìm nguyên liệu…"
                aria-label="Tìm nguyên liệu"
                className={cn(INPUT_CLASS, "min-h-[48px] pl-9")}
              />
            </div>

            <div className="flex flex-wrap items-center gap-2">
              {KIND_OPTIONS.map((option) => (
                <Chip
                  key={option.key}
                  active={filters.kind === option.key}
                  inverse
                  onClick={() => setFilters({ ...filters, kind: option.key })}
                >
                  {option.label}
                </Chip>
              ))}
              <Chip
                active={filters.onlyWithActivity}
                onClick={() =>
                  setFilters({ ...filters, onlyWithActivity: !filters.onlyWithActivity })
                }
              >
                Chỉ hiện có phát sinh
              </Chip>
              <Chip
                active={filters.showRetired}
                onClick={() => setFilters({ ...filters, showRetired: !filters.showRetired })}
              >
                Hiện NL đã ngưng
              </Chip>
            </div>
          </div>
        </div>

        {filteredRows.length === 0 ? (
          <p className="rounded-xl border border-dashed border-border p-8 text-center text-sm text-muted-foreground">
            {totalRowCount === 0
              ? "Chưa có dữ liệu nguyên liệu trong kỳ báo cáo."
              : "Không có nguyên liệu nào khớp bộ lọc."}
          </p>
        ) : (
          <div className="overflow-x-auto rounded-xl border border-border">
            <table className="w-full text-left text-sm">
              <thead className="border-b border-border bg-muted text-xs font-bold text-muted-foreground">
                <tr>
                  <th className="px-4 py-3">Nguyên liệu</th>
                  <th className="px-4 py-3 text-right whitespace-nowrap">Tồn đầu</th>
                  <th className="px-4 py-3 text-right whitespace-nowrap">Nhập kho</th>
                  <th className="px-4 py-3 text-right whitespace-nowrap">SX vào</th>
                  <th className="px-4 py-3 text-right whitespace-nowrap">Xuất SX</th>
                  <th className="px-4 py-3 text-right whitespace-nowrap">Xuất bán</th>
                  <th className="px-4 py-3 text-right whitespace-nowrap">Điều chỉnh</th>
                  {((totals.reconciliation_delta_count ?? 0) > 0 ||
                    filteredRows.some((r) => (r.reconciliation_delta_qty ?? 0) !== 0)) && (
                    <th className="px-4 py-3 text-right whitespace-nowrap">Lệch đối chiếu</th>
                  )}
                  <th className="px-4 py-3 text-right whitespace-nowrap">Tồn cuối</th>
                  <th className="px-4 py-3 text-right whitespace-nowrap">Đơn giá</th>
                  <th className="px-4 py-3 text-right whitespace-nowrap">Giá trị cuối</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-border">
                {filteredRows.map((row, index) => {
                  const unit = unitLabel(row.stock_unit ?? "");
                  const isPrepared = row.kind === "PREPARED";
                  const isNegative = row.closing_negative === true;
                  const hasBaselineReset = (row.baseline_reset_count ?? 0) > 0;
                  return (
                    <tr
                      key={rowKey(row, index)}
                      className={cn(row.retired && "bg-muted/30 opacity-80")}
                    >
                      <td className="px-4 py-2.5">
                        <div className="flex flex-wrap items-center gap-1.5">
                          <span className="font-semibold text-foreground">
                            {row.name || "—"}
                          </span>
                          <span className="text-2xs font-medium text-muted-foreground">
                            ({unit})
                          </span>
                          <Badge
                            variant="outline"
                            className={cn(
                              "text-2xs font-bold",
                              isPrepared
                                ? "border-primary/30 bg-primary-soft text-primary"
                                : "border-border bg-muted text-muted-foreground",
                            )}
                          >
                            {isPrepared ? "Bán thành phẩm" : "Thô"}
                          </Badge>
                          {row.retired && (
                            <Badge variant="outline" className="text-2xs font-semibold text-muted-foreground">
                              Đã ngưng
                            </Badge>
                          )}
                          {hasBaselineReset && (
                            <Badge
                              variant="outline"
                              className="border-primary/30 bg-primary-soft text-2xs font-bold text-primary"
                            >
                              Chốt kiểm kê
                            </Badge>
                          )}
                          {row.feature_gap && (
                            <Badge
                              variant="outline"
                              className="border-warning/40 bg-warning-soft text-2xs font-bold text-warning"
                            >
                              Thiếu lịch sử
                            </Badge>
                          )}
                        </div>
                      </td>
                      <td className={NUM_CELL}>{formatStockQty(row.opening_qty)}</td>
                      <td className={NUM_CELL}>{formatStockQty(row.receipt_in_qty ?? 0)}</td>
                      <td className={NUM_CELL}>{formatStockQty(row.production_in_qty ?? 0)}</td>
                      <td className={NUM_CELL}>{formatStockQty(row.production_out_qty ?? 0)}</td>
                      <td className={NUM_CELL}>{formatStockQty(row.sale_out_qty ?? 0)}</td>
                      <td className={NUM_CELL}>{formatStockQty(row.adjustment_net_qty ?? 0)}</td>
                      {((totals.reconciliation_delta_count ?? 0) > 0 ||
                        filteredRows.some((r) => (r.reconciliation_delta_qty ?? 0) !== 0)) && (
                        <td
                          className={cn(
                            NUM_CELL,
                            (row.reconciliation_delta_qty ?? 0) !== 0 && "font-semibold text-warning",
                          )}
                        >
                          {formatStockQty(row.reconciliation_delta_qty ?? 0)}
                        </td>
                      )}
                      <td className={cn(NUM_CELL, isNegative && "font-bold text-destructive")}>
                        {formatStockQty(row.closing_qty)}
                      </td>
                      <td className={NUM_CELL}>{formatUnitCost(row.unit_cost_vnd)}</td>
                      <td className={cn(NUM_CELL, "font-semibold")}>
                        {row.closing_value_vnd != null ? formatVND(row.closing_value_vnd) : "—"}
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
        </section>
      )}
    </div>
  );
}

export function StockMovementView(): ReactElement {
  useMidnightRollover();
  const search = useSearch({ from: "/_app/manage/reports" });
  const navigate = useNavigate({ from: "/manage/reports/stock-movement" });
  const resolved = resolveReportRange(search, currentDate());
  const range = resolved.ok ? resolved.range : null;

  const { report, isPending, isFetching, error, refetch } = useStockMovementReport(range);
  const { profile } = useStoreProfile();
  const displayName = useSessionStore((s) => s.displayName);
  const loginCode = useSessionStore((s) => s.loginCode);
  const [filters, setFilters] = useState<StockMovementFilterOptions>(DEFAULT_FILTERS);
  const [isPrinting, setIsPrinting] = useState(false);

  const handleSearchChange = (next: ReportSearchParams) => {
    void navigate({ search: next, replace: true });
  };

  const handlePrint = async () => {
    if (!report || !range || isFetching || isPrinting) return;
    setIsPrinting(true);
    try {
      const filteredRows = filterStockMovementRows(report.rows ?? [], filters);
      const doc = buildStockMovementPrintDocument({
        storeName: profile?.store_name || "Cửa hàng",
        storeAddress: profile?.address,
        storeHotline: profile?.hotline,
        periodLabel: range.label,
        printedBy: displayName || loginCode || "Nhân viên",
        report,
        filteredRows,
        filterSummary: formatFilterSummary(filters),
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
          sectionHint: "Nhập – Xuất – Tồn nguyên liệu (1 sheet)",
          onDownload: (target) => {
            if (!range) {
              return Promise.reject(new Error("Khoảng thời gian báo cáo không hợp lệ."));
            }
            return downloadInventoryReportsXLSX(
              range,
              target === "all" ? "all" : "stock_movement",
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
        <StockMovementPanel
          report={report}
          isFetching={isFetching}
          view={resolveReportView(search)}
          filters={filters}
          onFiltersChange={setFilters}
        />
      )}
    </div>
  );
}
