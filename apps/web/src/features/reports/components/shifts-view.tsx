import { useState, type ReactElement } from "react";
import { useNavigate, useSearch } from "@tanstack/react-router";
import { AlertTriangle, CheckCircle2, Clock } from "lucide-react";
import type {
  ReportsClosedShiftReportRow,
  ReportsShiftsReportResponse,
  ReportsStaffRef,
} from "@/api/generated/models";
import { Badge } from "@/components/ui/badge";
import { cn, formatVND } from "@/lib/utils";
import { reportErrorMessage, useShiftsReport } from "../api/use-reports";
import {
  currentDate,
  formatReportTimestamp,
  resolveReportRange,
  resolveReportView,
  type ReportSearchParams,
  type ReportViewMode,
} from "../lib/period";
import { useMidnightRollover } from "../lib/use-midnight-rollover";
import { TimeSeriesChart, safeFinite, type TimeSeriesDatum } from "./charts";
import { ReportsToolbar } from "./reports-toolbar";
import { ShiftDetailDrawer } from "./shift-detail-drawer";
import { ShiftDetailModal } from "./shift-detail-modal";

const MAX_CHART_SHIFTS = 30;

function formatShiftAxisLabel(openedAt?: string): string {
  const formatted = formatReportTimestamp(openedAt);
  if (formatted === "—") return "—";
  const timeFirst = /(\d{2}:\d{2}).*?(\d{2}\/\d{2})\/\d{4}/.exec(formatted);
  if (timeFirst) return `${timeFirst[2]} ${timeFirst[1]}`;
  const dateFirst = /(\d{2}\/\d{2})\/\d{4}.*?(\d{2}:\d{2})/.exec(formatted);
  if (dateFirst) return `${dateFirst[1]} ${dateFirst[2]}`;
  return formatted;
}

function shiftTimestamp(raw?: string): number {
  if (!raw) return 0;
  const parsed = Date.parse(raw);
  return Number.isFinite(parsed) ? parsed : 0;
}

function buildShiftChartData(shifts: readonly ReportsClosedShiftReportRow[]): {
  revenueRows: TimeSeriesDatum[];
  diffRows: TimeSeriesDatum[];
} {
  const recent = shifts
    .map((shift, index) => ({
      shift,
      index,
      closeTime: shiftTimestamp(shift.closed_at ?? shift.opened_at),
      openTime: shiftTimestamp(shift.opened_at ?? shift.closed_at),
    }))
    .sort((a, b) => b.closeTime - a.closeTime || b.openTime - a.openTime || b.index - a.index)
    .slice(0, MAX_CHART_SHIFTS)
    .sort((a, b) => a.openTime - b.openTime || a.closeTime - b.closeTime || a.index - b.index);

  const revenueRows: TimeSeriesDatum[] = [];
  const diffRows: TimeSeriesDatum[] = [];

  for (const { shift: s, index } of recent) {
    const key = s.shift_id || `shift-${index}`;
    const label = formatShiftAxisLabel(s.opened_at);
    const opener = formatStaff(s.opener);
    const closer = formatStaff(s.closer);
    const tooltipTitle = `${formatReportTimestamp(s.opened_at)} (${opener} / ${closer})`;

    const netCash =
      safeFinite(s.cash_payment_vnd) -
      safeFinite(s.cash_refund_vnd) -
      safeFinite(s.cash_payment_void_vnd);
    const netQr =
      safeFinite(s.manual_qr_payment_vnd) -
      safeFinite(s.manual_qr_refund_vnd) -
      safeFinite(s.manual_qr_payment_void_vnd);
    const cashDiff = safeFinite(s.cash_difference_vnd);
    const qrReceivedDiff = safeFinite(s.manual_qr_received_difference_vnd);
    const qrRefundedDiff = safeFinite(s.manual_qr_refunded_difference_vnd);
    const qrDiff = qrReceivedDiff + qrRefundedDiff;

    revenueRows.push({
      key,
      label,
      tooltipTitle,
      shiftId: s.shift_id,
      netCash,
      netQr,
      tooltipExtras: [
        { label: "Tổng thực thu", value: formatVND(netCash + netQr), strong: true },
        ...(s.completed_sales_count != null
          ? [{ label: "Số đơn hoàn thành", value: String(s.completed_sales_count) }]
          : []),
      ],
    });

    diffRows.push({
      key,
      label,
      tooltipTitle,
      shiftId: s.shift_id,
      cashDiff,
      qrDiff,
      tooltipExtras: [
        {
          label: "Lệch nhận VietQR",
          value: formatSignedVND(s.manual_qr_received_difference_vnd),
          tone: qrReceivedDiff !== 0 ? "negative" : "default",
        },
        {
          label: "Lệch hoàn VietQR",
          value: formatSignedVND(s.manual_qr_refunded_difference_vnd),
          tone: qrRefundedDiff !== 0 ? "negative" : "default",
        },
      ],
    });
  }

  return { revenueRows, diffRows };
}

function formatStaff(staff?: ReportsStaffRef): string {
  return staff?.display_name?.trim() || staff?.login_code?.trim() || "—";
}

function formatSignedVND(diff: number | undefined | null): string {
  if (diff == null || !Number.isFinite(diff)) return "—";
  if (diff > 0) return `+${formatVND(diff)}`;
  return formatVND(diff);
}

function diffToneClass(diff: number | undefined | null): string {
  if (diff == null || !Number.isFinite(diff)) return "text-muted-foreground";
  return diff === 0 ? "text-success" : "text-destructive";
}

const ACTIVE_STATE_LABELS: Record<string, string> = {
  OPEN: "Đang mở",
  CLOSING: "Đang đối soát",
};

interface KpiCardProps {
  label: string;
  value: string;
  hint?: string;
  tone?: "default" | "success" | "warning" | "destructive";
}

function KpiCard({ label, value, hint, tone = "default" }: KpiCardProps): ReactElement {
  return (
    <div className="rounded-2xl border border-border bg-card p-4 shadow-2xs">
      <div className="text-xs font-semibold text-muted-foreground">{label}</div>
      <div
        className={cn(
          "mt-1 font-mono text-xl font-bold tabular-nums",
          tone === "destructive"
            ? "text-destructive"
            : tone === "warning"
              ? "text-warning"
              : tone === "success"
                ? "text-success"
                : "text-foreground",
        )}
      >
        {value}
      </div>
      {hint && <div className="mt-0.5 text-2xs text-muted-foreground">{hint}</div>}
    </div>
  );
}

export interface ShiftsPanelProps {
  report: ReportsShiftsReportResponse;
  isFetching?: boolean;
  view?: ReportViewMode;
  onSelectShift?: (shiftId: string) => void;
  onOpenShift?: () => void;
  onInspectActiveShift?: (shiftId: string) => void;
}

/** Pure presentational shifts report panel for unit/SSR tests and the wired route view. */
export function ShiftsPanel({
  report,
  isFetching = false,
  view = "chart",
  onSelectShift,
  onOpenShift,
  onInspectActiveShift,
}: ShiftsPanelProps): ReactElement {
  const summary = report.summary ?? {};
  const shifts = report.shifts ?? [];
  const activeShift = report.active_shift;
  const showActiveBanner =
    Boolean(activeShift) && (activeShift?.state === "OPEN" || activeShift?.state === "CLOSING");

  const cashDiff = summary.total_cash_difference_vnd ?? 0;
  const qrReceivedDiff = summary.total_qr_received_difference_vnd ?? 0;
  const qrRefundedDiff = summary.total_qr_refunded_difference_vnd ?? 0;
  const hasQrDiff = qrReceivedDiff !== 0 || qrRefundedDiff !== 0;
  const discrepancyCount = summary.discrepancy_shifts_count ?? 0;
  const { revenueRows, diffRows } = buildShiftChartData(shifts);
  const capNote =
    shifts.length > MAX_CHART_SHIFTS
      ? `Hiển thị ${MAX_CHART_SHIFTS} ca gần nhất — chuyển sang Bảng để xem toàn bộ ${shifts.length} ca.`
      : undefined;
  const handleShiftPointClick = onSelectShift
    ? (datum: TimeSeriesDatum) => {
        if (datum.shiftId) onSelectShift(String(datum.shiftId));
      }
    : undefined;

  return (
    <div className={cn("space-y-4 transition-opacity", isFetching && "opacity-60")}>
      {showActiveBanner && activeShift && (
        <div
          role="status"
          className="flex flex-col gap-3 rounded-2xl border border-primary/30 bg-primary-soft/60 px-4 py-3 @3xl/manage:flex-row @3xl/manage:items-center @3xl/manage:justify-between"
        >
          <div className="flex items-start gap-2.5 text-xs text-foreground">
            <Clock aria-hidden className="mt-0.5 h-4 w-4 shrink-0 text-primary" />
            <div className="space-y-0.5">
              <p className="font-bold">
                Ca hiện tại:{" "}
                {activeShift.state
                  ? (ACTIVE_STATE_LABELS[activeShift.state] ?? activeShift.state)
                  : "Đang hoạt động"}
              </p>
              <p className="text-muted-foreground">
                Mở lúc {formatReportTimestamp(activeShift.opened_at)} bởi{" "}
                <span className="font-semibold text-foreground">
                  {formatStaff(activeShift.opener)}
                </span>
                {activeShift.opening_float_vnd != null
                  ? ` · Quỹ đầu ca ${formatVND(activeShift.opening_float_vnd)}`
                  : ""}
              </p>
            </div>
          </div>

          <div className="flex shrink-0 flex-wrap items-center gap-2">
            {activeShift.id && (
              <button
                type="button"
                onClick={() => {
                  if (activeShift.id && onInspectActiveShift) {
                    onInspectActiveShift(activeShift.id);
                  }
                }}
                disabled={!onInspectActiveShift}
                className="inline-flex min-h-[48px] shrink-0 items-center justify-center rounded-xl bg-primary px-4 text-xs font-bold text-primary-foreground transition hover:bg-primary/90 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-50"
              >
                Xem chi tiết ca
              </button>
            )}
            <a
              href="/shift"
              onClick={(event) => {
                if (!onOpenShift) return;
                event.preventDefault();
                onOpenShift();
              }}
              className="inline-flex min-h-[48px] shrink-0 items-center justify-center rounded-xl border border-border bg-card px-4 text-xs font-bold text-foreground transition hover:bg-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            >
              Mở màn hình ca
            </a>
          </div>
        </div>
      )}

      <div className="grid grid-cols-2 gap-3 @3xl/manage:grid-cols-3 @min-[96rem]/manage:grid-cols-6">
        <KpiCard
          label="Số ca đã đóng"
          value={String(summary.closed_shifts_count ?? 0)}
          hint={`${discrepancyCount} ca có chênh lệch`}
          tone={discrepancyCount > 0 ? "warning" : "default"}
        />
        <KpiCard
          label="Tổng thực thu Tiền mặt"
          value={formatVND(summary.total_net_cash_sales_vnd ?? 0)}
        />
        <KpiCard
          label="Tổng thực thu VietQR"
          value={formatVND(summary.total_net_qr_sales_vnd ?? 0)}
        />
        <KpiCard
          label="Thu / Chi trong ca"
          value={`+${formatVND(summary.total_pay_in_vnd ?? 0)}`}
          hint={`Chi ra: -${formatVND(summary.total_pay_out_vnd ?? 0)}`}
        />
        <KpiCard
          label="Tổng chênh lệch Tiền mặt"
          value={formatSignedVND(cashDiff)}
          tone={cashDiff === 0 ? "success" : "destructive"}
        />
        <KpiCard
          label="Tổng chênh lệch VietQR"
          value={`Nhận: ${formatSignedVND(qrReceivedDiff)}`}
          hint={`Hoàn: ${formatSignedVND(qrRefundedDiff)}`}
          tone={hasQrDiff ? "destructive" : "success"}
        />
      </div>

      {view === "chart" ? (
        <div className="space-y-4">
          <TimeSeriesChart
            title="Thực thu theo từng ca"
            subtitle={
              capNote ?? "Tiền mặt ròng và VietQR ròng (đã trừ hoàn tiền và hủy thanh toán)."
            }
            data={revenueRows}
            series={[
              {
                dataKey: "netCash",
                label: "Tiền mặt",
                kind: "bar",
                color: "var(--chart-1)",
                stackId: "netSales",
              },
              {
                dataKey: "netQr",
                label: "VietQR",
                kind: "bar",
                color: "var(--chart-2)",
                stackId: "netSales",
              },
            ]}
            emptyMessage={
              shifts.length === 0
                ? "Chưa có ca làm việc nào đã đóng trong kỳ."
                : "Chưa có phát sinh thực thu trong các ca đã đóng."
            }
            onPointClick={handleShiftPointClick}
          />
          <TimeSeriesChart
            title="Chênh lệch đối soát theo ca"
            subtitle={
              capNote ?? "Chênh lệch đối soát tiền mặt và VietQR theo từng ca (nhấn vào cột để xem chi tiết)."
            }
            data={diffRows}
            series={[
              {
                dataKey: "cashDiff",
                label: "Lệch Tiền mặt",
                kind: "bar",
                color: "var(--chart-3)",
                negativeColor: "var(--chart-5)",
                formatValue: formatSignedVND,
              },
              {
                dataKey: "qrDiff",
                label: "Lệch VietQR",
                kind: "bar",
                color: "var(--chart-4)",
                negativeColor: "var(--chart-5)",
                formatValue: formatSignedVND,
              },
            ]}
            emptyMessage={
              shifts.length === 0
                ? "Chưa có ca làm việc nào đã đóng trong kỳ."
                : "Không có chênh lệch đối soát trong các ca đã đóng."
            }
            onPointClick={handleShiftPointClick}
          />
        </div>
      ) : (
        <section className="space-y-3 rounded-2xl border border-border bg-card p-4 shadow-2xs">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h3 className="text-sm font-bold text-foreground">Danh sách ca đã đóng</h3>
            <span className="text-2xs text-muted-foreground">
              Nhấn vào một ca để xem đối soát chi tiết và in phiếu kết ca.
            </span>
          </div>

          {shifts.length === 0 ? (
            <p className="rounded-xl border border-dashed border-border p-8 text-center text-sm text-muted-foreground">
              Chưa có ca làm việc nào đã đóng trong kỳ.
            </p>
          ) : (
            <div className="overflow-x-auto rounded-xl border border-border">
              <table className="w-full text-left text-sm">
                <thead className="border-b border-border bg-muted text-xs font-bold text-muted-foreground">
                  <tr>
                    <th className="px-4 py-3">Mở – Đóng</th>
                    <th className="px-4 py-3">Người mở / Đóng</th>
                    <th className="px-4 py-3 text-right">Quỹ đầu ca</th>
                    <th className="px-4 py-3 text-right">Tiền mặt (DK / TT / Lệch)</th>
                    <th className="px-4 py-3 text-right">VietQR (DK / TT / Lệch)</th>
                    <th className="px-4 py-3">Trạng thái</th>
                    <th className="px-4 py-3 text-right">Chi tiết</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-border">
                  {shifts.map((shift, index) => {
                    const id = shift.shift_id ?? "";
                    const hasDiff = Boolean(shift.has_discrepancy);

                    return (
                      <tr
                        key={id || `shift-${index}`}
                        tabIndex={id && onSelectShift ? 0 : undefined}
                        onClick={() => {
                          if (id && onSelectShift) onSelectShift(id);
                        }}
                        onKeyDown={(event) => {
                          if (!id || !onSelectShift) return;
                          if (event.key === "Enter" || event.key === " ") {
                            event.preventDefault();
                            onSelectShift(id);
                          }
                        }}
                        className={cn(
                          "transition-colors",
                          id &&
                            onSelectShift &&
                            "cursor-pointer hover:bg-muted/50 focus-visible:outline-none focus-visible:bg-muted/60",
                        )}
                      >
                        <td className="px-4 py-2.5 text-xs whitespace-nowrap">
                          <div className="font-semibold text-foreground">
                            {formatReportTimestamp(shift.opened_at)}
                          </div>
                          <div className="text-muted-foreground">
                            → {formatReportTimestamp(shift.closed_at)}
                          </div>
                        </td>
                        <td className="px-4 py-2.5 text-xs whitespace-nowrap">
                          <div className="font-semibold text-foreground">{formatStaff(shift.opener)}</div>
                          <div className="text-muted-foreground">Đóng: {formatStaff(shift.closer)}</div>
                        </td>
                        <td className="px-4 py-2.5 text-right font-mono text-xs tabular-nums text-foreground">
                          {formatVND(shift.opening_float_vnd ?? 0)}
                        </td>
                        <td className="px-4 py-2.5 text-right font-mono text-xs tabular-nums whitespace-nowrap">
                          <div className="text-foreground">
                            {formatVND(shift.expected_cash_vnd ?? 0)} /{" "}
                            {shift.observed_cash_vnd != null ? formatVND(shift.observed_cash_vnd) : "—"}
                          </div>
                          <div
                            className={cn(
                              "font-bold",
                              diffToneClass(shift.cash_difference_vnd),
                            )}
                          >
                            {formatSignedVND(shift.cash_difference_vnd)}
                          </div>
                        </td>
                        <td className="px-4 py-2.5 text-right font-mono text-xs tabular-nums whitespace-nowrap">
                          <div className="text-foreground">
                            {formatVND(shift.expected_manual_qr_received_vnd ?? 0)} /{" "}
                            {shift.observed_manual_qr_received_vnd != null
                              ? formatVND(shift.observed_manual_qr_received_vnd)
                              : "—"}
                          </div>
                          <div
                            className={cn(
                              "font-bold",
                              diffToneClass(shift.manual_qr_received_difference_vnd),
                            )}
                          >
                            Nhận: {formatSignedVND(shift.manual_qr_received_difference_vnd)}
                          </div>
                          <div
                            className={cn(
                              "font-bold",
                              diffToneClass(shift.manual_qr_refunded_difference_vnd),
                            )}
                          >
                            Hoàn: {formatSignedVND(shift.manual_qr_refunded_difference_vnd)}
                          </div>
                        </td>
                        <td className="px-4 py-2.5">
                          {hasDiff ? (
                            <Badge
                              variant="outline"
                              className="border-warning/40 bg-warning-soft text-warning font-bold"
                            >
                              <AlertTriangle aria-hidden className="h-3 w-3" />
                              Có lệch
                            </Badge>
                          ) : (
                            <Badge
                              variant="outline"
                              className="border-success/40 bg-success-soft text-success font-bold"
                            >
                              <CheckCircle2 aria-hidden className="h-3 w-3" />
                              Khớp
                            </Badge>
                          )}
                        </td>
                        <td className="px-4 py-2.5 text-right">
                          <button
                            type="button"
                            onClick={(event) => {
                              event.stopPropagation();
                              if (id && onSelectShift) onSelectShift(id);
                            }}
                            disabled={!id || !onSelectShift}
                            className="inline-flex min-h-[40px] items-center justify-center rounded-xl border border-border bg-card px-3 text-xs font-bold text-foreground transition hover:bg-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-50"
                          >
                            Xem
                          </button>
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

export function ShiftsView(): ReactElement {
  useMidnightRollover();
  const search = useSearch({ from: "/_app/manage/reports" });
  const navigate = useNavigate({ from: "/manage/reports/shifts" });
  const resolved = resolveReportRange(search, currentDate());
  const range = resolved.ok ? resolved.range : null;

  const { report, isPending, isFetching, error, refetch } = useShiftsReport(range);
  const [selectedShiftId, setSelectedShiftId] = useState<string | null>(null);
  const [activeDetailShiftId, setActiveDetailShiftId] = useState<string | null>(null);

  const handleSearchChange = (next: ReportSearchParams) => {
    void navigate({ search: next, replace: true });
  };

  return (
    <div className="space-y-4">
      <ReportsToolbar
        section="shifts"
        range={range}
        search={search}
        onSearchChange={handleSearchChange}
        rangeError={resolved.ok ? null : resolved.error}
        isFetching={isFetching}
        onRefresh={() => void refetch()}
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
        <ShiftsPanel
          report={report}
          isFetching={isFetching}
          view={resolveReportView(search)}
          onSelectShift={(id) => setSelectedShiftId(id)}
          onOpenShift={() => void navigate({ to: "/shift" })}
          onInspectActiveShift={(id) => setActiveDetailShiftId(id)}
        />
      )}

      <ShiftDetailDrawer
        shiftId={selectedShiftId}
        onClose={() => setSelectedShiftId(null)}
      />

      <ShiftDetailModal
        shiftId={activeDetailShiftId}
        onClose={() => setActiveDetailShiftId(null)}
        live
      />
    </div>
  );
}
