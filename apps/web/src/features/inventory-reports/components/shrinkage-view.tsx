import { useMemo, useState, type ReactElement } from "react";
import { useNavigate, useSearch } from "@tanstack/react-router";
import { AlertTriangle, Info } from "lucide-react";
import { toast } from "sonner";
import type {
  InventoryShrinkageAdjustmentRow,
  InventoryShrinkageIngredientRow,
  InventoryShrinkageReasonRow,
  InventoryShrinkageReportResponse,
} from "@/api/generated/models";
import { Badge } from "@/components/ui/badge";
import { disabledNotices } from "@/features/inventory/lib/report-range";
import { unitLabel } from "@/features/inventory/lib/units";
import {
  DonutShareChart,
  HorizontalRankChart,
  type DonutSliceInput,
  type HorizontalRankItem,
} from "@/features/reports/components/charts";
import { ReportsToolbar } from "@/features/reports/components/reports-toolbar";
import {
  currentDate,
  formatReportTimestamp,
  resolveReportRange,
  resolveReportView,
  type ReportSearchParams,
  type ReportViewMode,
} from "@/features/reports/lib/period";
import { useMidnightRollover } from "@/features/reports/lib/use-midnight-rollover";
import { useStoreProfile } from "@/features/store/api/use-store-profile";
import { buildShrinkagePrintDocument } from "@/lib/printing/builders/inventory-report";
import { printService } from "@/lib/printing/service";
import { cn, formatVND } from "@/lib/utils";
import { useSessionStore } from "@/stores/use-session-store";
import {
  downloadInventoryReportsXLSX,
  inventoryReportErrorMessage,
  useShrinkageReport,
} from "../api/use-inventory-reports";
import { formatStockQty, shrinkageReasonLabel } from "../lib/format";

const NUM_CELL = "px-4 py-2.5 text-right font-mono tabular-nums text-foreground whitespace-nowrap";

const SHRINKAGE_DONUT_PALETTE = [
  "var(--chart-5)",
  "var(--chart-4)",
  "var(--chart-1)",
  "var(--chart-3)",
] as const;

const SHRINKAGE_DISCLOSURE =
  "Hao hụt pha chế được tính theo giá vốn thực tế tại thời điểm bán/hủy; hư hỏng, hết hạn và chênh lệch kiểm kê được ước tính theo đơn giá hiện tại.";

function formatSignedVND(value: number | null | undefined): string {
  if (value == null || !Number.isFinite(value)) return "—";
  if (value === 0) return formatVND(0);
  const abs = formatVND(Math.abs(value));
  return value > 0 ? `+${abs}` : `-${abs}`;
}

function formatAdjustmentMode(mode?: string): string {
  if (mode === "SET") return "Tồn đúng là";
  if (mode === "DELTA") return "Thêm/bớt";
  return mode || "—";
}

function formatSignedQty(qty: number | null | undefined, unit: string): string {
  if (qty == null || !Number.isFinite(qty)) return "—";
  const prefix = qty > 0 ? "+" : "";
  return `${prefix}${formatStockQty(qty)} ${unit}`;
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

function ReasonBreakdownSection({
  rows,
}: {
  rows: readonly InventoryShrinkageReasonRow[];
}): ReactElement {
  return (
    <section className="space-y-3 rounded-2xl border border-border bg-card p-4 shadow-2xs">
      <h3 className="text-sm font-bold text-foreground">Phân tích theo lý do</h3>
      {rows.length === 0 ? (
        <p className="rounded-xl border border-dashed border-border p-8 text-center text-sm text-muted-foreground">
          Chưa có dữ liệu hao hụt theo lý do trong kỳ.
        </p>
      ) : (
        <div className="overflow-x-auto rounded-xl border border-border">
          <table className="w-full text-left text-sm">
            <thead className="border-b border-border bg-muted text-xs font-bold text-muted-foreground">
              <tr>
                <th className="px-4 py-3">Lý do</th>
                <th className="px-4 py-3 text-right whitespace-nowrap">Số lượt</th>
                <th className="px-4 py-3 text-right whitespace-nowrap">Lượt giảm</th>
                <th className="px-4 py-3 text-right whitespace-nowrap">Lượt tăng</th>
                <th className="px-4 py-3 text-right whitespace-nowrap">Giá trị hao hụt</th>
                <th className="px-4 py-3 text-right whitespace-nowrap">Giá trị tăng</th>
                <th className="px-4 py-3 text-right whitespace-nowrap">Giá trị ròng</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-border">
              {rows.map((row, index) => {
                const net = row.net_value_vnd ?? 0;
                return (
                  <tr key={`${row.reason ?? "reason"}-${index}`}>
                    <td className="px-4 py-2.5 font-semibold text-foreground">
                      {shrinkageReasonLabel(row.reason)}
                    </td>
                    <td className={NUM_CELL}>{row.entry_count ?? 0}</td>
                    <td className={NUM_CELL}>{row.negative_count ?? 0}</td>
                    <td className={NUM_CELL}>{row.positive_count ?? 0}</td>
                    <td className={cn(NUM_CELL, (row.loss_value_vnd ?? 0) > 0 && "text-destructive")}>
                      {formatVND(row.loss_value_vnd ?? 0)}
                    </td>
                    <td className={cn(NUM_CELL, (row.gain_value_vnd ?? 0) > 0 && "text-success")}>
                      {formatVND(row.gain_value_vnd ?? 0)}
                    </td>
                    <td
                      className={cn(
                        NUM_CELL,
                        "font-semibold",
                        net < 0 ? "text-destructive" : net > 0 ? "text-success" : "text-foreground",
                      )}
                    >
                      {formatSignedVND(net)}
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

function IngredientRankingSection({
  rows,
}: {
  rows: readonly InventoryShrinkageIngredientRow[];
}): ReactElement {
  return (
    <section className="space-y-3 rounded-2xl border border-border bg-card p-4 shadow-2xs">
      <h3 className="text-sm font-bold text-foreground">Nguyên liệu hao hụt nhiều nhất</h3>
      {rows.length === 0 ? (
        <p className="rounded-xl border border-dashed border-border p-8 text-center text-sm text-muted-foreground">
          Không có nguyên liệu nào phát sinh hao hụt trong kỳ báo cáo.
        </p>
      ) : (
        <div className="overflow-x-auto rounded-xl border border-border">
          <table className="w-full text-left text-sm">
            <thead className="border-b border-border bg-muted text-xs font-bold text-muted-foreground">
              <tr>
                <th className="px-4 py-3">Nguyên liệu</th>
                <th className="px-4 py-3 text-right whitespace-nowrap">Pha hỏng</th>
                <th className="px-4 py-3 text-right whitespace-nowrap">Hư hỏng</th>
                <th className="px-4 py-3 text-right whitespace-nowrap">Hết hạn</th>
                <th className="px-4 py-3 text-right whitespace-nowrap">Hao hụt khác</th>
                <th className="px-4 py-3 text-right whitespace-nowrap">Tăng ĐC</th>
                <th className="px-4 py-3 text-right whitespace-nowrap">Tổng hao hụt</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-border">
              {rows.map((row, index) => {
                const unit = unitLabel(row.stock_unit ?? "");
                const totalLoss = row.total_loss_value_vnd ?? 0;
                return (
                  <tr
                    key={row.ingredient_id || `${row.ingredient_name ?? "ing"}-${index}`}
                    className={cn(row.retired && "bg-muted/30 opacity-80")}
                  >
                    <td className="px-4 py-2.5">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <span className="font-semibold text-foreground">
                          {row.ingredient_name || "—"}
                        </span>
                        <span className="text-2xs font-medium text-muted-foreground">({unit})</span>
                        {row.retired && (
                          <Badge variant="outline" className="text-2xs font-semibold text-muted-foreground">
                            Đã ngưng
                          </Badge>
                        )}
                      </div>
                    </td>
                    <td className={NUM_CELL}>{formatStockQty(row.brew_waste_qty ?? 0)}</td>
                    <td className={NUM_CELL}>{formatStockQty(row.damaged_qty ?? 0)}</td>
                    <td className={NUM_CELL}>{formatStockQty(row.expired_qty ?? 0)}</td>
                    <td className={NUM_CELL}>{formatStockQty(row.other_loss_qty ?? 0)}</td>
                    <td className={cn(NUM_CELL, (row.gain_qty ?? 0) > 0 && "text-success")}>
                      {formatStockQty(row.gain_qty ?? 0)}
                    </td>
                    <td className={cn(NUM_CELL, "font-semibold", totalLoss > 0 && "text-destructive")}>
                      {formatVND(totalLoss)}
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

function AdjustmentsLogSection({
  rows,
  truncated,
  totalAdjustmentCount,
}: {
  rows: readonly InventoryShrinkageAdjustmentRow[];
  truncated: boolean;
  totalAdjustmentCount: number;
}): ReactElement {
  return (
    <section className="space-y-3 rounded-2xl border border-border bg-card p-4 shadow-2xs">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 className="text-sm font-bold text-foreground">Nhật ký điều chỉnh gần đây</h3>
        <span className="text-xs text-muted-foreground">
          {rows.length} dòng hiển thị
        </span>
      </div>

      {truncated && (
        <Notice tone="warning">
          {`Chỉ hiển thị 200 phiếu điều chỉnh gần nhất; tổng số liệu bên trên đã bao gồm toàn bộ ${totalAdjustmentCount} phiếu trong kỳ.`}
        </Notice>
      )}

      {rows.length === 0 ? (
        <p className="rounded-xl border border-dashed border-border p-8 text-center text-sm text-muted-foreground">
          Chưa có phiếu điều chỉnh tồn kho nào trong kỳ.
        </p>
      ) : (
        <div className="overflow-x-auto rounded-xl border border-border">
          <table className="w-full text-left text-sm">
            <thead className="border-b border-border bg-muted text-xs font-bold text-muted-foreground">
              <tr>
                <th className="px-4 py-3 whitespace-nowrap">Thời điểm</th>
                <th className="px-4 py-3">Nguyên liệu</th>
                <th className="px-4 py-3 whitespace-nowrap">Kiểu</th>
                <th className="px-4 py-3 whitespace-nowrap">Lý do</th>
                <th className="px-4 py-3 text-right whitespace-nowrap">Chênh lệch</th>
                <th className="px-4 py-3 text-right whitespace-nowrap">Giá trị ước tính</th>
                <th className="px-4 py-3 whitespace-nowrap">Người thực hiện</th>
                <th className="px-4 py-3">Ghi chú</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-border">
              {rows.map((adj, index) => {
                const delta = adj.stock_delta ?? 0;
                const unit = unitLabel(adj.stock_unit ?? "");
                const estimated = adj.estimated_value_vnd;
                return (
                  <tr key={adj.id || `adj-${index}`}>
                    <td className="px-4 py-2.5 text-xs whitespace-nowrap text-muted-foreground">
                      {formatReportTimestamp(adj.recorded_at)}
                    </td>
                    <td className="px-4 py-2.5 font-semibold text-foreground">
                      {adj.ingredient_name || "—"}
                    </td>
                    <td className="px-4 py-2.5 text-xs whitespace-nowrap text-muted-foreground">
                      {formatAdjustmentMode(adj.mode)}
                    </td>
                    <td className="px-4 py-2.5 whitespace-nowrap">
                      <Badge variant="outline" className="text-2xs font-bold">
                        {shrinkageReasonLabel(adj.reason)}
                      </Badge>
                    </td>
                    <td
                      className={cn(
                        NUM_CELL,
                        delta < 0 ? "font-semibold text-destructive" : delta > 0 ? "font-semibold text-success" : "",
                      )}
                    >
                      {formatSignedQty(adj.stock_delta, unit)}
                    </td>
                    <td
                      className={cn(
                        NUM_CELL,
                        estimated != null && estimated < 0
                          ? "text-destructive"
                          : estimated != null && estimated > 0
                            ? "text-success"
                            : "",
                      )}
                    >
                      {formatSignedVND(estimated)}
                    </td>
                    <td className="px-4 py-2.5 whitespace-nowrap text-foreground">
                      {adj.actor_name || "—"}
                    </td>
                    <td className="px-4 py-2.5 text-xs text-muted-foreground">
                      {adj.note || "—"}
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

export interface ShrinkagePanelProps {
  report: InventoryShrinkageReportResponse;
  isFetching?: boolean;
  view?: ReportViewMode;
}

/** Pure presentational shrinkage & stock-adjustment panel for SSR tests and the wired route view. */
export function ShrinkagePanel({
  report,
  isFetching = false,
  view = "chart",
}: ShrinkagePanelProps): ReactElement {
  const summary = report.summary ?? {};
  const byReason = report.by_reason ?? [];
  const rawByIngredient = report.by_ingredient;
  const byIngredient = rawByIngredient ?? [];
  const adjustments = report.adjustments ?? [];
  const intervalNotices = disabledNotices(report.disabled_intervals);
  const totalLoss = summary.total_loss_value_vnd ?? 0;
  const uncostedEntries = summary.uncosted_entries_count ?? 0;

  const reasonSlices = useMemo<DonutSliceInput[]>(
    () => [
      {
        key: "waste",
        label: "Hao hụt pha chế",
        value: summary.brew_waste_cost_vnd ?? 0,
        detail: `${summary.wasted_unit_count ?? 0} phần pha hỏng`,
      },
      {
        key: "spoilage",
        label: "Hư hỏng",
        value: summary.damaged_loss_value_vnd ?? 0,
      },
      {
        key: "expired",
        label: "Hết hạn",
        value: summary.expired_loss_value_vnd ?? 0,
      },
      {
        key: "count-other",
        label: "Kiểm kê / Khác",
        value: summary.other_loss_value_vnd ?? 0,
      },
    ],
    [
      summary.brew_waste_cost_vnd,
      summary.wasted_unit_count,
      summary.damaged_loss_value_vnd,
      summary.expired_loss_value_vnd,
      summary.other_loss_value_vnd,
    ],
  );

  const ingredientItems = useMemo<HorizontalRankItem[]>(
    () =>
      (rawByIngredient ?? [])
        .filter(
          (row) =>
            row.total_loss_value_vnd != null &&
            Number.isFinite(row.total_loss_value_vnd) &&
            row.total_loss_value_vnd > 0,
        )
        .toSorted(
          (a, b) =>
            (b.total_loss_value_vnd ?? 0) - (a.total_loss_value_vnd ?? 0) ||
            (a.ingredient_name ?? "").localeCompare(b.ingredient_name ?? "", "vi"),
        )
        .slice(0, 10)
        .map((row, index) => {
          const unit = unitLabel(row.stock_unit ?? "");
          return {
            key: `ing-${index}`,
            label: row.ingredient_name || "—",
            value: row.total_loss_value_vnd ?? 0,
            tooltipExtras: [
              { label: "Pha hỏng", value: `${formatStockQty(row.brew_waste_qty ?? 0)} ${unit}` },
              { label: "Hư hỏng", value: `${formatStockQty(row.damaged_qty ?? 0)} ${unit}` },
              { label: "Hết hạn", value: `${formatStockQty(row.expired_qty ?? 0)} ${unit}` },
              { label: "Hao hụt khác", value: `${formatStockQty(row.other_loss_qty ?? 0)} ${unit}` },
            ],
          };
        }),
    [rawByIngredient],
  );

  return (
    <div className={cn("space-y-4 transition-opacity", isFetching && "opacity-60")}>
      <div className="grid grid-cols-2 gap-3 @3xl/manage:grid-cols-3 @min-[96rem]/manage:grid-cols-5">
        <KpiCard
          label="Tổng giá trị hao hụt"
          value={formatVND(totalLoss)}
          loss={totalLoss > 0}
        />
        <KpiCard
          label="Hao hụt pha chế"
          value={formatVND(summary.brew_waste_cost_vnd ?? 0)}
          hint={`${summary.wasted_unit_count ?? 0} phần pha hỏng`}
        />
        <KpiCard
          label="Hư hỏng"
          value={formatVND(summary.damaged_loss_value_vnd ?? 0)}
        />
        <KpiCard
          label="Hết hạn"
          value={formatVND(summary.expired_loss_value_vnd ?? 0)}
        />
        <KpiCard
          label="Kiểm kê / Khác"
          value={formatVND(summary.other_loss_value_vnd ?? 0)}
          hint={`Điều chỉnh tăng: +${formatVND(summary.adjustment_gain_value_vnd ?? 0)}`}
        />
      </div>

      <div className="space-y-2">
        <Notice tone="neutral">{SHRINKAGE_DISCLOSURE}</Notice>
        {uncostedEntries > 0 && (
          <Notice tone="warning">
            {`Có ${uncostedEntries} dòng hao hụt/điều chỉnh chưa có đơn giá nên giá trị hao hụt chưa đầy đủ.`}
          </Notice>
        )}
        {intervalNotices.map((notice) => (
          <Notice key={notice} tone="warning">
            {notice}
          </Notice>
        ))}
      </div>

      {view === "chart" ? (
        <div className="grid grid-cols-1 gap-4 @4xl/manage:grid-cols-2">
          <DonutShareChart
            title="Cơ cấu hao hụt theo nhóm lý do"
            slices={reasonSlices}
            centerLabel="Tổng hao hụt"
            centerValue={formatVND(totalLoss)}
            palette={SHRINKAGE_DONUT_PALETTE}
            emptyMessage="Chưa có dữ liệu hao hụt theo nhóm lý do trong kỳ."
          />
          <HorizontalRankChart
            title="Top 10 nguyên liệu hao hụt nhiều nhất"
            items={ingredientItems}
            valueLabel="Tổng hao hụt"
            barColor="var(--chart-5)"
            emptyMessage="Không có nguyên liệu nào phát sinh hao hụt trong kỳ báo cáo."
          />
        </div>
      ) : (
        <>
          <ReasonBreakdownSection rows={byReason} />
          <IngredientRankingSection rows={byIngredient} />
          <AdjustmentsLogSection
            rows={adjustments}
            truncated={report.adjustments_truncated === true}
            totalAdjustmentCount={summary.adjustment_entry_count ?? 0}
          />
        </>
      )}
    </div>
  );
}

export function ShrinkageView(): ReactElement {
  useMidnightRollover();
  const search = useSearch({ from: "/_app/manage/reports" });
  const navigate = useNavigate({ from: "/manage/reports/shrinkage" });
  const resolved = resolveReportRange(search, currentDate());
  const range = resolved.ok ? resolved.range : null;

  const { report, isPending, isFetching, error, refetch } = useShrinkageReport(range);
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
      const doc = buildShrinkagePrintDocument({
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
          sectionHint: "Hao hụt pha chế & chênh lệch kiểm kê (1 sheet)",
          onDownload: (target) => {
            if (!range) {
              return Promise.reject(new Error("Khoảng thời gian báo cáo không hợp lệ."));
            }
            return downloadInventoryReportsXLSX(
              range,
              target === "all" ? "all" : "shrinkage",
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
        <ShrinkagePanel
          report={report}
          isFetching={isFetching}
          view={resolveReportView(search)}
        />
      )}
    </div>
  );
}
