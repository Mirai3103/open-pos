import { useState, type ReactElement } from "react";
import { useNavigate, useSearch } from "@tanstack/react-router";
import { Info, Minus, TrendingDown, TrendingUp } from "lucide-react";
import { toast } from "sonner";
import type {
  ReportsDailyOverviewRow,
  ReportsHourlyOverviewRow,
  ReportsOverviewReportResponse,
  ReportsPaymentMethodBreakdown,
  ReportsServiceModeBreakdown,
} from "@/api/generated/models";
import { useStoreProfile } from "@/features/store/api/use-store-profile";
import { buildBusinessReportDocument } from "@/lib/printing/builders/business-report";
import {
  formatPaymentMethodLabel,
  formatServiceModeLabel,
} from "@/lib/printing/builders/labels";
import { printService } from "@/lib/printing/service";
import { cn, formatVND } from "@/lib/utils";
import { useSessionStore } from "@/stores/use-session-store";
import { reportErrorMessage, useOverviewReport, useProductsReport } from "../api/use-reports";
import {
  currentDate,
  dayLabel,
  formatDeltaPct,
  formatFullDateKey,
  formatPercent,
  resolveReportRange,
  resolveReportView,
  type ReportSearchParams,
  type ReportViewMode,
  type ResolvedReportRange,
} from "../lib/period";
import { useMidnightRollover } from "../lib/use-midnight-rollover";
import {
  DonutShareChart,
  TimeSeriesChart,
  type DonutSliceInput,
  type TimeSeriesDatum,
} from "./charts";
import { ReportsToolbar } from "./reports-toolbar";

interface DeltaBadgeProps {
  current: number | undefined;
  previous: number | undefined;
  invertTone?: boolean;
  partial?: boolean;
}

function DeltaBadge({
  current,
  previous,
  invertTone = false,
  partial = false,
}: DeltaBadgeProps): ReactElement | null {
  if (current === undefined || previous === undefined) return null;
  const delta = formatDeltaPct(current, previous);
  if (!delta) return null;

  const Icon =
    delta.direction === "up" ? TrendingUp : delta.direction === "down" ? TrendingDown : Minus;

  const isGood = invertTone ? delta.direction === "down" : delta.direction === "up";
  const isBad = invertTone ? delta.direction === "up" : delta.direction === "down";

  return (
    <span
      className={cn(
        "mt-1.5 inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-2xs font-bold",
        isGood
          ? "bg-success-soft text-success"
          : isBad
            ? "bg-destructive-soft text-destructive"
            : "bg-muted text-muted-foreground",
      )}
    >
      <Icon aria-hidden className="h-3 w-3 shrink-0" />
      <span>{delta.text} {partial ? "so với cùng thời điểm kỳ trước" : "so với kỳ trước"}</span>
    </span>
  );
}

interface KpiCardProps {
  label: string;
  value: string;
  hint?: string;
  loss?: boolean;
  delta?: {
    current: number | undefined;
    previous: number | undefined;
    invertTone?: boolean;
    partial?: boolean;
  };
}

function KpiCard({ label, value, hint, loss = false, delta }: KpiCardProps): ReactElement {
  return (
    <div className="rounded-2xl border border-border bg-card p-4 shadow-2xs">
      <div className="text-xs font-semibold text-muted-foreground">{label}</div>
      <div className={cn("mt-1 font-mono text-xl font-bold", loss ? "text-destructive" : "text-foreground")}>
        {value}
      </div>
      {hint && <div className="mt-0.5 text-2xs text-muted-foreground">{hint}</div>}
      {delta && (
        <DeltaBadge
          current={delta.current}
          previous={delta.previous}
          invertTone={delta.invertTone}
          partial={delta.partial}
        />
      )}
    </div>
  );
}

function buildDailySeries(days: readonly ReportsDailyOverviewRow[]): TimeSeriesDatum[] {
  return days.map((day, index) => {
    const key = day.date ?? "";
    const label = dayLabel(key);
    const cashNet = day.cash_net_vnd ?? 0;
    const qrNet = day.manual_qr_net_vnd ?? 0;
    return {
      key: key || `day-${index}`,
      label,
      tooltipTitle: formatFullDateKey(key),
      netRevenue: day.net_revenue_vnd ?? 0,
      salesCount: day.sales_count ?? 0,
      tooltipExtras: [
        { label: "Số món", value: String(day.units_sold ?? 0) },
        {
          label: "Tiền mặt ròng",
          value: formatVND(cashNet),
          tone: cashNet < 0 ? "negative" : "default",
        },
        {
          label: "VietQR ròng",
          value: formatVND(qrNet),
          tone: qrNet < 0 ? "negative" : "default",
        },
      ],
    };
  });
}

function buildHourlySeries(
  hours: readonly ReportsHourlyOverviewRow[],
  options: { includeSalesInTooltip?: boolean } = {},
): TimeSeriesDatum[] {
  const byHour = new Map(hours.map((h) => [h.hour ?? -1, h]));
  return Array.from({ length: 24 }, (_, hour) => {
    const row = byHour.get(hour);
    const net = row?.net_revenue_vnd ?? 0;
    const sales = row?.sales_count ?? 0;
    const units = row?.units_sold ?? 0;
    const label = `${String(hour).padStart(2, "0")}h`;
    const tooltipExtras = options.includeSalesInTooltip
      ? [
          { label: "Số đơn", value: String(sales) },
          { label: "Số món", value: String(units) },
        ]
      : [{ label: "Số món", value: String(units) }];
    return {
      key: `hour-${hour}`,
      label,
      tooltipTitle: `${label} (${String(hour).padStart(2, "0")}:00 – ${String(hour).padStart(2, "0")}:59)`,
      netRevenue: net,
      salesCount: sales,
      tooltipExtras,
    };
  });
}

function PaymentMethodsCard({ rows }: { rows: readonly ReportsPaymentMethodBreakdown[] }): ReactElement {
  return (
    <section className="space-y-3 rounded-2xl border border-border bg-card p-4 shadow-2xs">
      <h3 className="text-sm font-bold text-foreground">Phương thức thanh toán</h3>
      {rows.length === 0 ? (
        <p className="rounded-xl border border-dashed border-border p-6 text-center text-sm text-muted-foreground">
          Chưa có giao dịch thanh toán trong kỳ.
        </p>
      ) : (
        <div className="space-y-3">
          {rows.map((pm) => {
            const share =
              pm.share_pct != null && Number.isFinite(pm.share_pct)
                ? Math.max(0, Math.min(100, pm.share_pct))
                : 0;
            const net = pm.net_collected_vnd ?? 0;
            return (
              <div key={pm.method ?? "unknown"} className="space-y-1.5 rounded-xl border border-border/70 p-3">
                <div className="flex items-center justify-between gap-2">
                  <span className="text-sm font-bold text-foreground">
                    {formatPaymentMethodLabel(pm.method)}
                  </span>
                  <span className={cn("font-mono text-sm font-bold", net < 0 ? "text-destructive" : "text-foreground")}>
                    {formatVND(net)}
                  </span>
                </div>
                <div className="h-2 w-full overflow-hidden rounded-full bg-muted">
                  <div className="h-full rounded-full bg-primary transition-all" style={{ width: `${share}%` }} />
                </div>
                <div className="flex flex-wrap items-center justify-between gap-2 text-2xs text-muted-foreground">
                  <span>
                    Thu {formatVND(pm.received_vnd ?? 0)} ({pm.received_count ?? 0}) · Hoàn{" "}
                    {formatVND(pm.refunded_vnd ?? 0)} ({pm.refunded_count ?? 0})
                  </span>
                  <span className="font-mono font-semibold text-foreground">
                    {formatPercent(pm.share_pct)}
                  </span>
                </div>
              </div>
            );
          })}
        </div>
      )}
    </section>
  );
}

function ServiceModesCard({ rows }: { rows: readonly ReportsServiceModeBreakdown[] }): ReactElement {
  return (
    <section className="space-y-3 rounded-2xl border border-border bg-card p-4 shadow-2xs">
      <h3 className="text-sm font-bold text-foreground">Hình thức phục vụ</h3>
      {rows.length === 0 ? (
        <p className="rounded-xl border border-dashed border-border p-6 text-center text-sm text-muted-foreground">
          Chưa có đơn hàng hoàn thành trong kỳ.
        </p>
      ) : (
        <div className="space-y-3">
          {rows.map((sm) => {
            const share =
              sm.share_pct != null && Number.isFinite(sm.share_pct)
                ? Math.max(0, Math.min(100, sm.share_pct))
                : 0;
            const net = sm.net_revenue_vnd ?? 0;
            return (
              <div key={sm.service_mode ?? "unknown"} className="space-y-1.5 rounded-xl border border-border/70 p-3">
                <div className="flex items-center justify-between gap-2">
                  <span className="text-sm font-bold text-foreground">
                    {formatServiceModeLabel(sm.service_mode)}
                  </span>
                  <span className={cn("font-mono text-sm font-bold", net < 0 ? "text-destructive" : "text-foreground")}>
                    {formatVND(net)}
                  </span>
                </div>
                <div className="h-2 w-full overflow-hidden rounded-full bg-muted">
                  <div className="h-full rounded-full bg-success transition-all" style={{ width: `${share}%` }} />
                </div>
                <div className="flex flex-wrap items-center justify-between gap-2 text-2xs text-muted-foreground">
                  <span>
                    {sm.sales_count ?? 0} đơn · {sm.units_sold ?? 0} món · TB{" "}
                    {sm.average_order_value_vnd != null ? formatVND(sm.average_order_value_vnd) : "—"}
                  </span>
                  <span className="font-mono font-semibold text-foreground">
                    {formatPercent(sm.share_pct)}
                  </span>
                </div>
              </div>
            );
          })}
        </div>
      )}
    </section>
  );
}

const NUM_CELL = "px-4 py-2.5 text-right font-mono text-foreground";

function DailyBreakdownTable({ days }: { days: readonly ReportsDailyOverviewRow[] }): ReactElement {
  if (days.length === 0) {
    return (
      <section className="space-y-2 rounded-2xl border border-border bg-card p-4 shadow-2xs">
        <h3 className="text-sm font-bold text-foreground">Chi tiết theo ngày</h3>
        <p className="rounded-xl border border-dashed border-border p-8 text-center text-sm text-muted-foreground">
          Chưa có dữ liệu theo ngày trong khoảng thời gian này.
        </p>
      </section>
    );
  }

  let totalSales = 0;
  let totalUnits = 0;
  let totalCash = 0;
  let totalQr = 0;
  let totalDiscount = 0;
  let totalComp = 0;
  let totalRefunded = 0;
  let totalNet = 0;

  for (const day of days) {
    totalSales += day.sales_count ?? 0;
    totalUnits += day.units_sold ?? 0;
    totalCash += day.cash_net_vnd ?? 0;
    totalQr += day.manual_qr_net_vnd ?? 0;
    totalDiscount += day.discount_vnd ?? 0;
    totalComp += day.comp_vnd ?? 0;
    totalRefunded += day.refunded_vnd ?? 0;
    totalNet += day.net_revenue_vnd ?? 0;
  }

  return (
    <section className="space-y-3 rounded-2xl border border-border bg-card p-4 shadow-2xs">
      <h3 className="text-sm font-bold text-foreground">Chi tiết theo ngày</h3>
      <div className="overflow-x-auto rounded-xl border border-border">
        <table className="w-full text-left text-sm">
          <thead className="border-b border-border bg-muted text-xs font-bold text-muted-foreground">
            <tr>
              <th className="px-4 py-3">Ngày</th>
              <th className="px-4 py-3 text-right">Số đơn</th>
              <th className="px-4 py-3 text-right">Số món</th>
              <th className="px-4 py-3 text-right">Tiền mặt ròng</th>
              <th className="px-4 py-3 text-right">VietQR ròng</th>
              <th className="px-4 py-3 text-right">Giảm giá</th>
              <th className="px-4 py-3 text-right">Miễn phí</th>
              <th className="px-4 py-3 text-right">Hoàn tiền</th>
              <th className="px-4 py-3 text-right">Doanh thu thuần</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-border">
            {days.map((day) => {
              const cashNet = day.cash_net_vnd ?? 0;
              const qrNet = day.manual_qr_net_vnd ?? 0;
              const discount = day.discount_vnd ?? 0;
              const comp = day.comp_vnd ?? 0;
              const refunded = day.refunded_vnd ?? 0;
              const netRev = day.net_revenue_vnd ?? 0;
              return (
                <tr key={day.date ?? ""}>
                  <td className="px-4 py-2.5 font-semibold whitespace-nowrap text-foreground">
                    {formatFullDateKey(day.date ?? "")}
                  </td>
                  <td className={NUM_CELL}>{day.sales_count ?? 0}</td>
                  <td className={NUM_CELL}>{day.units_sold ?? 0}</td>
                  <td className={cn(NUM_CELL, cashNet < 0 && "text-destructive")}>
                    {formatVND(cashNet)}
                  </td>
                  <td className={cn(NUM_CELL, qrNet < 0 && "text-destructive")}>
                    {formatVND(qrNet)}
                  </td>
                  <td className={NUM_CELL}>{formatVND(discount)}</td>
                  <td className={NUM_CELL}>{formatVND(comp)}</td>
                  <td className={NUM_CELL}>{formatVND(refunded)}</td>
                  <td className={cn(NUM_CELL, "font-semibold", netRev < 0 && "text-destructive")}>
                    {formatVND(netRev)}
                  </td>
                </tr>
              );
            })}
          </tbody>
          <tfoot className="border-t-2 border-border bg-muted/60 text-xs font-bold">
            <tr>
              <td className="px-4 py-3 text-foreground">Tổng cộng</td>
              <td className={NUM_CELL}>{totalSales}</td>
              <td className={NUM_CELL}>{totalUnits}</td>
              <td className={cn(NUM_CELL, totalCash < 0 && "text-destructive")}>
                {formatVND(totalCash)}
              </td>
              <td className={cn(NUM_CELL, totalQr < 0 && "text-destructive")}>
                {formatVND(totalQr)}
              </td>
              <td className={NUM_CELL}>{formatVND(totalDiscount)}</td>
              <td className={NUM_CELL}>{formatVND(totalComp)}</td>
              <td className={NUM_CELL}>{formatVND(totalRefunded)}</td>
              <td className={cn(NUM_CELL, totalNet < 0 && "text-destructive")}>
                {formatVND(totalNet)}
              </td>
            </tr>
          </tfoot>
        </table>
      </div>
    </section>
  );
}

function HourlyBreakdownTable({ hours }: { hours: readonly ReportsHourlyOverviewRow[] }): ReactElement {
  const byHour = new Map(hours.map((h) => [h.hour ?? -1, h]));
  const rows = Array.from({ length: 24 }, (_, hour) => {
    const row = byHour.get(hour);
    return {
      hour,
      label: `${String(hour).padStart(2, "0")}h`,
      sales: row?.sales_count ?? 0,
      units: row?.units_sold ?? 0,
      net: row?.net_revenue_vnd ?? 0,
    };
  });

  let totalSales = 0;
  let totalUnits = 0;
  let totalNet = 0;
  for (const row of rows) {
    totalSales += row.sales;
    totalUnits += row.units;
    totalNet += row.net;
  }

  return (
    <section className="space-y-3 rounded-2xl border border-border bg-card p-4 shadow-2xs">
      <h3 className="text-sm font-bold text-foreground">Chi tiết theo giờ</h3>
      <div className="overflow-x-auto rounded-xl border border-border">
        <table className="w-full text-left text-sm">
          <thead className="border-b border-border bg-muted text-xs font-bold text-muted-foreground">
            <tr>
              <th className="px-4 py-3">Giờ</th>
              <th className="px-4 py-3 text-right">Số đơn</th>
              <th className="px-4 py-3 text-right">Số món</th>
              <th className="px-4 py-3 text-right">Doanh thu thuần</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-border">
            {rows.map((row) => (
              <tr key={`hour-row-${row.hour}`}>
                <td className="px-4 py-2.5 font-mono font-semibold whitespace-nowrap text-foreground">
                  {row.label}
                </td>
                <td className={NUM_CELL}>{row.sales}</td>
                <td className={NUM_CELL}>{row.units}</td>
                <td className={cn(NUM_CELL, "font-semibold", row.net < 0 && "text-destructive")}>
                  {formatVND(row.net)}
                </td>
              </tr>
            ))}
          </tbody>
          <tfoot className="border-t-2 border-border bg-muted/60 text-xs font-bold">
            <tr>
              <td className="px-4 py-3 text-foreground">Tổng cộng</td>
              <td className={NUM_CELL}>{totalSales}</td>
              <td className={NUM_CELL}>{totalUnits}</td>
              <td className={cn(NUM_CELL, totalNet < 0 && "text-destructive")}>
                {formatVND(totalNet)}
              </td>
            </tr>
          </tfoot>
        </table>
      </div>
    </section>
  );
}

export interface OverviewPanelProps {
  range: ResolvedReportRange;
  report: ReportsOverviewReportResponse;
  isFetching?: boolean;
  view?: ReportViewMode;
}

/** Pure presentational overview panel for unit/SSR tests and the wired route view. */
export function OverviewPanel({
  range,
  report,
  isFetching = false,
  view = "chart",
}: OverviewPanelProps): ReactElement {
  const totals = report.totals ?? {};
  const previous = report.previous_totals ?? {};
  const days = report.days ?? [];
  const hours = report.hours ?? [];
  const paymentMethods = report.payment_methods ?? [];
  const serviceModes = report.service_modes ?? [];
  const liveActive = report.live_active;
  const deductions = totals.deductions_vnd ?? (totals.comp_vnd ?? 0) + (totals.cancelled_vnd ?? 0);
  const previousDeductions =
    previous.deductions_vnd ??
    (previous.comp_vnd !== undefined || previous.cancelled_vnd !== undefined
      ? (previous.comp_vnd ?? 0) + (previous.cancelled_vnd ?? 0)
      : undefined);

  const isSingleDay = range.dayCount === 1;
  const hourlySeriesData = buildHourlySeries(hours);
  const hourlyPeakSeriesData = buildHourlySeries(hours, { includeSalesInTooltip: true });
  const dailySeriesData = buildDailySeries(days);

  const paymentSlices: DonutSliceInput[] = paymentMethods.map((pm, index) => ({
    key: `payment-${index}`,
    label: formatPaymentMethodLabel(pm.method),
    value: pm.net_collected_vnd ?? 0,
    detail: `Thu ${formatVND(pm.received_vnd ?? 0)} (${pm.received_count ?? 0}) · Hoàn ${formatVND(pm.refunded_vnd ?? 0)} (${pm.refunded_count ?? 0})`,
  }));

  const serviceModeSlices: DonutSliceInput[] = serviceModes.map((sm, index) => ({
    key: `service-${index}`,
    label: formatServiceModeLabel(sm.service_mode),
    value: sm.net_revenue_vnd ?? 0,
    detail: `${sm.sales_count ?? 0} đơn · ${sm.units_sold ?? 0} món`,
  }));

  return (
    <div className={cn("space-y-4 transition-opacity", isFetching && "opacity-60")}>
      {liveActive && (liveActive.active_sessions_count ?? 0) > 0 && (
        <div
          role="status"
          className="flex items-start gap-2.5 rounded-2xl border border-primary/30 bg-primary-soft/60 px-4 py-3 text-xs font-medium text-foreground"
        >
          <Info aria-hidden className="mt-0.5 h-4 w-4 shrink-0 text-primary" />
          <div className="space-y-0.5">
            <p className="font-bold">
              Đang có {liveActive.active_sessions_count} bàn/đơn đang mở chưa kết thúc.
            </p>
            <p className="text-muted-foreground">
              Tạm tính hóa đơn mở:{" "}
              <span className="font-mono font-semibold text-foreground">
                {formatVND(liveActive.open_checks_charge_vnd ?? 0)}
              </span>{" "}
              · Đã nhận thanh toán:{" "}
              <span className="font-mono font-semibold text-foreground">
                {formatVND(liveActive.payments_received_vnd ?? 0)}
              </span>
              . Số liệu này chưa cộng vào doanh thu đã hoàn tất bên dưới.
            </p>
          </div>
        </div>
      )}

      <div className="grid grid-cols-2 gap-3 @3xl/manage:grid-cols-4 @min-[96rem]/manage:grid-cols-7">
        <KpiCard
          label="Doanh thu thuần"
          value={formatVND(totals.net_revenue_vnd ?? 0)}
          hint={`Gộp: ${formatVND(totals.gross_sales_vnd ?? 0)}`}
          loss={(totals.net_revenue_vnd ?? 0) < 0}
          delta={{
            current: totals.net_revenue_vnd,
            previous: previous.net_revenue_vnd,
            partial: report.previous_period_partial,
          }}
        />
        <KpiCard
          label="Thực thu ròng"
          value={formatVND(totals.total_net_collected_vnd ?? 0)}
          hint={`Tiền mặt + VietQR · Hoàn ${formatVND(totals.refunded_vnd ?? 0)}`}
          loss={(totals.total_net_collected_vnd ?? 0) < 0}
          delta={{
            current: totals.total_net_collected_vnd,
            previous: previous.total_net_collected_vnd,
            partial: report.previous_period_partial,
          }}
        />
        <KpiCard
          label="Đơn hoàn thành"
          value={String(totals.completed_sales_count ?? 0)}
          delta={{
            current: totals.completed_sales_count,
            previous: previous.completed_sales_count,
            partial: report.previous_period_partial,
          }}
        />
        <KpiCard
          label="Giá trị đơn TB"
          value={
            totals.average_order_value_vnd != null
              ? formatVND(totals.average_order_value_vnd)
              : "—"
          }
          delta={{
            current: totals.average_order_value_vnd,
            previous: previous.average_order_value_vnd,
            partial: report.previous_period_partial,
          }}
        />
        <KpiCard
          label="Số món bán"
          value={String(totals.units_sold ?? 0)}
          delta={{
            current: totals.units_sold,
            previous: previous.units_sold,
            partial: report.previous_period_partial,
          }}
        />
        <KpiCard
          label="Giảm giá"
          value={formatVND(totals.discount_vnd ?? 0)}
          delta={{
            current: totals.discount_vnd,
            previous: previous.discount_vnd,
            invertTone: true,
            partial: report.previous_period_partial,
          }}
        />
        <KpiCard
          label="Giảm trừ (Miễn phí & Hủy)"
          value={formatVND(deductions)}
          hint={`Miễn phí ${formatVND(totals.comp_vnd ?? 0)} · Hủy ${formatVND(totals.cancelled_vnd ?? 0)}`}
          delta={{
            current: deductions,
            previous: previousDeductions,
            invertTone: true,
            partial: report.previous_period_partial,
          }}
        />
      </div>

      {view === "chart" ? (
        <>
          {isSingleDay ? (
            <TimeSeriesChart
              title="Doanh thu & số đơn theo giờ"
              subtitle="Phân bố doanh thu thuần và số đơn trong 24 giờ."
              data={hourlySeriesData}
              series={[
                {
                  dataKey: "netRevenue",
                  label: "Doanh thu thuần",
                  kind: "bar",
                  color: "var(--chart-1)",
                  negativeColor: "var(--chart-5)",
                },
                {
                  dataKey: "salesCount",
                  label: "Số đơn",
                  kind: "line",
                  color: "var(--chart-3)",
                  yAxis: "right",
                  formatValue: (v) => `${v} đơn`,
                },
              ]}
              emptyMessage="Chưa có doanh thu phát sinh trong ngày này."
            />
          ) : (
            <div className="space-y-4">
              <TimeSeriesChart
                title="Doanh thu theo ngày"
                subtitle="Doanh thu thuần (doanh thu gộp sau giảm giá và miễn phí)."
                data={dailySeriesData}
                series={[
                  {
                    dataKey: "netRevenue",
                    label: "Doanh thu thuần",
                    kind: "area",
                    color: "var(--chart-1)",
                  },
                  {
                    dataKey: "salesCount",
                    label: "Số đơn",
                    kind: "line",
                    color: "var(--chart-3)",
                    yAxis: "right",
                    formatValue: (v) => `${v} đơn`,
                  },
                ]}
                emptyMessage="Chưa có doanh thu phát sinh trong kỳ này."
              />
              <TimeSeriesChart
                title="Khung giờ cao điểm"
                subtitle="Tổng hợp doanh thu thuần theo từng giờ trong ngày."
                data={hourlyPeakSeriesData}
                series={[
                  {
                    dataKey: "netRevenue",
                    label: "Doanh thu thuần",
                    kind: "bar",
                    color: "var(--chart-2)",
                    negativeColor: "var(--chart-5)",
                  },
                ]}
                emptyMessage="Chưa có dữ liệu theo khung giờ."
              />
            </div>
          )}

          <div className="grid grid-cols-1 gap-4 @3xl/manage:grid-cols-2">
            <DonutShareChart
              title="Phương thức thanh toán"
              slices={paymentSlices}
              centerLabel="Thực thu ròng"
              centerValue={formatVND(totals.total_net_collected_vnd ?? 0)}
              emptyMessage="Chưa có giao dịch thanh toán trong kỳ."
            />
            <DonutShareChart
              title="Hình thức phục vụ"
              slices={serviceModeSlices}
              centerLabel="Đơn hoàn thành"
              centerValue={String(totals.completed_sales_count ?? 0)}
              emptyMessage="Chưa có đơn hàng hoàn thành trong kỳ."
            />
          </div>
        </>
      ) : (
        <>
          <div className="grid grid-cols-1 gap-4 @3xl/manage:grid-cols-2">
            <PaymentMethodsCard rows={paymentMethods} />
            <ServiceModesCard rows={serviceModes} />
          </div>

          <DailyBreakdownTable days={days} />
          <HourlyBreakdownTable hours={hours} />
        </>
      )}
    </div>
  );
}

export function OverviewView(): ReactElement {
  useMidnightRollover();
  const search = useSearch({ from: "/_app/manage/reports" });
  const navigate = useNavigate({ from: "/manage/reports" });
  const resolved = resolveReportRange(search, currentDate());
  const range = resolved.ok ? resolved.range : null;

  const { report, isPending, isFetching, error, refetch } = useOverviewReport(range);
  const {
    report: productsReport,
    isFetching: isProductsFetching,
    error: productsError,
    refetch: refetchProducts,
  } = useProductsReport(range);
  const { profile } = useStoreProfile();
  const displayName = useSessionStore((s) => s.displayName);
  const loginCode = useSessionStore((s) => s.loginCode);
  const [isPrinting, setIsPrinting] = useState(false);

  const anyFetching = isFetching || isProductsFetching;

  const handleSearchChange = (next: ReportSearchParams) => {
    void navigate({ search: next, replace: true });
  };

  const handleRefresh = () => {
    void refetch();
    void refetchProducts();
  };

  const handlePrint = async () => {
    if (!range || !report || isPrinting || anyFetching) return;
    setIsPrinting(true);
    try {
      const doc = buildBusinessReportDocument({
        storeName: profile?.store_name || "Cửa hàng",
        storeAddress: profile?.address,
        storeHotline: profile?.hotline,
        periodLabel: range.label,
        printedBy: displayName || loginCode || "Nhân viên",
        overview: report,
        products: productsReport ?? undefined,
        productsUnavailable: Boolean(productsError) && !productsReport,
      });
      await printService.print(doc, "a4");
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Không thể in báo cáo. Vui lòng thử lại.");
    } finally {
      setIsPrinting(false);
    }
  };

  return (
    <div className="space-y-4">
      <ReportsToolbar
        section="overview"
        range={range}
        search={search}
        onSearchChange={handleSearchChange}
        rangeError={resolved.ok ? null : resolved.error}
        isFetching={anyFetching}
        onRefresh={handleRefresh}
        onPrint={report ? () => void handlePrint() : undefined}
        isPrinting={isPrinting}
      />

      {error ? (
        <div
          role="alert"
          className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-destructive/30 bg-destructive-soft px-4 py-3 text-sm text-destructive"
        >
          <span>{reportErrorMessage(error)}</span>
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
        <OverviewPanel
          range={range}
          report={report}
          isFetching={isFetching}
          view={resolveReportView(search)}
        />
      )}
    </div>
  );
}
