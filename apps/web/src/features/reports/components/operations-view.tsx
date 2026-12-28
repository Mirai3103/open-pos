import { useState, type ReactElement } from "react";
import { useNavigate, useSearch } from "@tanstack/react-router";
import type {
  ReportsKDSSpeedSummary,
  ReportsLossCategoryFigure,
  ReportsLossReasonRow,
  ReportsOperationsReportResponse,
  ReportsRecentIncidentRow,
  ReportsStaffActivityRow,
} from "@/api/generated/models";
import { Badge } from "@/components/ui/badge";
import {
  compReasonLabel,
  refundReasonLabel,
  voidReasonLabel,
} from "@/features/history/lib/correction-reasons";
import { ROLE_LABELS, type Role } from "@/features/staff/lib/staff";
import { useKdsEnabled } from "@/features/store-features/api/use-store-features";
import { cn, formatVND } from "@/lib/utils";
import { useSessionStore } from "@/stores/use-session-store";
import { reportErrorMessage, useOperationsReport } from "../api/use-reports";
import {
  currentDate,
  formatDurationSeconds,
  formatPercent,
  formatReportTimestamp,
  resolveReportRange,
  resolveReportView,
  type ReportSearchParams,
  type ReportViewMode,
} from "../lib/period";
import { useMidnightRollover } from "../lib/use-midnight-rollover";
import {
  ChartMetricSwitch,
  DonutShareChart,
  HorizontalRankChart,
  KdsStageChart,
  formatCompactNumber,
  safeFinite,
  type DonutSliceInput,
  type HorizontalRankItem,
} from "./charts";
import { ReportsToolbar } from "./reports-toolbar";

const LOSS_KIND_LABELS: Record<string, string> = {
  CANCELLATION: "Hủy món",
  WASTE: "Làm hỏng",
  REMAKE: "Làm lại",
  COMP: "Miễn tính tiền",
  REFUND: "Hoàn tiền",
  PAYMENT_VOID: "Hủy thanh toán",
};

const PREP_REASON_LABELS: Record<string, string> = {
  PREPARATION_ERROR: "Lỗi pha chế",
  QUALITY_FAILURE: "Không đạt chất lượng",
  CUSTOMER_REQUEST: "Khách yêu cầu",
  ORDER_ENTRY_ERROR: "Nhập sai đơn",
  ITEM_UNAVAILABLE: "Hết món / nguyên liệu",
  OTHER: "Lý do khác",
};

function lossKindLabel(kind?: string): string {
  if (!kind) return "—";
  return LOSS_KIND_LABELS[kind] ?? kind;
}

function lossReasonLabel(kind?: string, reason?: string): string {
  if (!reason) return "—";
  if (kind === "COMP") return compReasonLabel(reason);
  if (kind === "REFUND") return refundReasonLabel(reason);
  if (kind === "PAYMENT_VOID") return voidReasonLabel(reason);
  return PREP_REASON_LABELS[reason] ?? reason;
}

function formatRoles(roles?: readonly string[]): string {
  if (!roles || roles.length === 0) return "—";
  return roles
    .map((role) => ROLE_LABELS[role as Role] ?? role)
    .join(", ");
}

interface LossCardProps {
  label: string;
  figure?: ReportsLossCategoryFigure;
  informational?: boolean;
}

function LossKpiCard({ label, figure, informational = false }: LossCardProps): ReactElement {
  const amount = figure?.amount_vnd ?? 0;
  const count = figure?.count ?? 0;
  return (
    <div className="rounded-2xl border border-border bg-card p-4 shadow-2xs">
      <div className="text-xs font-semibold text-muted-foreground">{label}</div>
      <div
        className={cn(
          "mt-1 font-mono text-xl font-bold tabular-nums",
          informational || amount === 0 ? "text-foreground" : "text-destructive",
        )}
      >
        {formatVND(amount)}
      </div>
      <div className="mt-0.5 text-2xs text-muted-foreground">{count} lượt</div>
    </div>
  );
}

function KdsSummarySection({
  kds,
  kdsEnabled,
}: {
  kds: ReportsKDSSpeedSummary;
  kdsEnabled: boolean;
}): ReactElement {
  const stats = [
    { label: "Tổng ly", value: String(kds.total_units ?? 0) },
    { label: "Hoàn thành", value: String(kds.fulfilled_units ?? 0) },
    { label: "Tỷ lệ làm hỏng", value: formatPercent(kds.waste_rate_pct) },
    { label: "Chờ bắt đầu TB", value: formatDurationSeconds(kds.avg_wait_seconds) },
    { label: "Pha chế TB", value: formatDurationSeconds(kds.avg_prep_seconds) },
    { label: "Tổng thời gian ra món TB", value: formatDurationSeconds(kds.avg_total_seconds) },
    { label: "P90 ra món", value: formatDurationSeconds(kds.p90_total_seconds) },
    { label: "Chờ giao TB", value: formatDurationSeconds(kds.avg_handoff_seconds) },
  ];

  return (
    <section className="space-y-3 rounded-2xl border border-border bg-card p-4 shadow-2xs">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 className="text-sm font-bold text-foreground">
          {kdsEnabled ? "Tốc độ pha chế (KDS)" : "Tốc độ ra món"}
        </h3>
        <span className="text-2xs text-muted-foreground">
          Hủy {kds.cancelled_units ?? 0} · Hỏng {kds.wasted_units ?? 0} · Làm lại{" "}
          {kds.remake_units ?? 0}
        </span>
      </div>
      <div className="grid grid-cols-2 gap-3 @3xl/manage:grid-cols-4">
        {stats.map((stat) => (
          <div key={stat.label} className="rounded-xl border border-border/70 bg-muted/30 p-3">
            <div className="text-2xs font-semibold text-muted-foreground">{stat.label}</div>
            <div className="mt-1 font-mono text-lg font-bold tabular-nums text-foreground">
              {stat.value}
            </div>
          </div>
        ))}
      </div>
    </section>
  );
}

function ByReasonTable({ rows }: { rows: readonly ReportsLossReasonRow[] }): ReactElement {
  return (
    <section className="space-y-3 rounded-2xl border border-border bg-card p-4 shadow-2xs">
      <h3 className="text-sm font-bold text-foreground">Thất thoát theo lý do</h3>
      {rows.length === 0 ? (
        <p className="rounded-xl border border-dashed border-border p-6 text-center text-sm text-muted-foreground">
          Chưa có dữ liệu thất thoát theo lý do trong kỳ.
        </p>
      ) : (
        <div className="overflow-x-auto rounded-xl border border-border">
          <table className="w-full text-left text-sm">
            <thead className="border-b border-border bg-muted text-xs font-bold text-muted-foreground">
              <tr>
                <th className="px-4 py-3">Loại</th>
                <th className="px-4 py-3">Lý do</th>
                <th className="px-4 py-3 text-right">Số lượt</th>
                <th className="px-4 py-3 text-right">Giá trị</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-border">
              {rows.map((row, index) => (
                <tr key={`${row.kind ?? ""}-${row.reason ?? ""}-${index}`}>
                  <td className="px-4 py-2.5 font-semibold whitespace-nowrap text-foreground">
                    {lossKindLabel(row.kind)}
                  </td>
                  <td className="px-4 py-2.5 text-foreground">
                    {lossReasonLabel(row.kind, row.reason)}
                  </td>
                  <td className="px-4 py-2.5 text-right font-mono tabular-nums text-foreground">
                    {row.count ?? 0}
                  </td>
                  <td className="px-4 py-2.5 text-right font-mono tabular-nums text-foreground">
                    {formatVND(row.amount_vnd ?? 0)}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}

function StaffActivityTable({ rows }: { rows: readonly ReportsStaffActivityRow[] }): ReactElement {
  return (
    <section className="space-y-3 rounded-2xl border border-border bg-card p-4 shadow-2xs">
      <h3 className="text-sm font-bold text-foreground">Hoạt động nhân viên</h3>
      {rows.length === 0 ? (
        <p className="rounded-xl border border-dashed border-border p-6 text-center text-sm text-muted-foreground">
          Chưa có hoạt động nhân viên trong kỳ.
        </p>
      ) : (
        <div className="overflow-x-auto rounded-xl border border-border">
          <table className="w-full text-left text-sm">
            <thead className="border-b border-border bg-muted text-xs font-bold text-muted-foreground">
              <tr>
                <th className="px-4 py-3">Nhân viên</th>
                <th className="px-4 py-3">Vai trò</th>
                <th className="px-4 py-3 text-right">Đơn đã đóng</th>
                <th className="px-4 py-3 text-right">Tiền đã thu</th>
                <th className="px-4 py-3 text-right">Ly đã pha</th>
                <th className="px-4 py-3 text-right">Hủy / Hỏng / Hoàn / Hủy TT</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-border">
              {rows.map((st, index) => (
                <tr key={st.staff_id ?? st.login_code ?? `staff-${index}`}>
                  <td className="px-4 py-2.5">
                    <div className="font-semibold text-foreground">{st.display_name || "—"}</div>
                    {st.login_code && (
                      <div className="font-mono text-2xs text-muted-foreground">{st.login_code}</div>
                    )}
                  </td>
                  <td className="px-4 py-2.5 text-xs text-muted-foreground">
                    {formatRoles(st.roles)}
                  </td>
                  <td className="px-4 py-2.5 text-right font-mono tabular-nums text-foreground">
                    {st.completed_sales_count ?? 0}
                  </td>
                  <td className="px-4 py-2.5 text-right font-mono tabular-nums text-foreground">
                    {formatVND(st.payments_collected_vnd ?? 0)}
                  </td>
                  <td className="px-4 py-2.5 text-right font-mono tabular-nums text-foreground">
                    {st.units_prepared_count ?? 0}
                  </td>
                  <td className="px-4 py-2.5 text-right font-mono text-xs tabular-nums whitespace-nowrap text-foreground">
                    {st.cancellations_count ?? 0} / {st.wastes_count ?? 0} /{" "}
                    {st.refunds_count ?? 0} / {st.payment_voids_count ?? 0}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}

function RecentIncidentsList({
  rows,
  canInspectAudit,
  onOpenAudit,
}: {
  rows: readonly ReportsRecentIncidentRow[];
  canInspectAudit: boolean;
  onOpenAudit?: (serviceSessionId: string) => void;
}): ReactElement {
  return (
    <section className="space-y-3 rounded-2xl border border-border bg-card p-4 shadow-2xs">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 className="text-sm font-bold text-foreground">Sự cố gần đây</h3>
        <span className="text-2xs text-muted-foreground">Tối đa 50 sự cố mới nhất trong kỳ</span>
      </div>
      {rows.length === 0 ? (
        <p className="rounded-xl border border-dashed border-border p-6 text-center text-sm text-muted-foreground">
          Không có sự cố nào trong kỳ.
        </p>
      ) : (
        <ul className="divide-y divide-border overflow-hidden rounded-xl border border-border">
          {rows.map((inc, index) => {
            const sessionId = inc.service_session_id;
            const auditHref = sessionId
              ? `/history/audit?session=${encodeURIComponent(sessionId)}`
              : null;
            const isRemake = inc.kind === "REMAKE";

            return (
              <li
                key={`${inc.occurred_at ?? ""}-${inc.kind ?? ""}-${index}`}
                className="flex flex-col gap-2 bg-card px-4 py-3 text-xs @3xl/manage:flex-row @3xl/manage:items-center @3xl/manage:justify-between"
              >
                <div className="min-w-0 space-y-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <Badge
                      variant="outline"
                      className={cn(
                        "font-bold",
                        isRemake
                          ? "border-border bg-muted text-muted-foreground"
                          : "border-destructive/30 bg-destructive-soft text-destructive",
                      )}
                    >
                      {lossKindLabel(inc.kind)}
                    </Badge>
                    <span className="font-semibold text-foreground">
                      {inc.item_or_label || "—"}
                    </span>
                    <span className="text-muted-foreground">
                      · {formatReportTimestamp(inc.occurred_at)}
                    </span>
                  </div>
                  <p className="text-muted-foreground">
                    Lý do:{" "}
                    <span className="font-medium text-foreground">
                      {lossReasonLabel(inc.kind, inc.reason)}
                    </span>
                    {inc.note ? ` · ${inc.note}` : ""}
                  </p>
                  <p className="text-2xs text-muted-foreground">
                    Thực hiện: {inc.actor_name || "—"}
                    {inc.approver_name ? ` · Duyệt: ${inc.approver_name}` : ""}
                  </p>
                </div>

                <div className="flex shrink-0 items-center gap-3">
                  <span className="font-mono text-sm font-bold tabular-nums text-foreground">
                    {formatVND(inc.amount_vnd ?? 0)}
                  </span>
                  {canInspectAudit && auditHref && sessionId && (
                    <a
                      href={auditHref}
                      onClick={(event) => {
                        if (!onOpenAudit) return;
                        event.preventDefault();
                        onOpenAudit(sessionId);
                      }}
                      className="inline-flex min-h-[40px] items-center justify-center rounded-xl border border-border bg-card px-3 text-xs font-bold text-foreground transition hover:bg-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                    >
                      Xem nhật ký
                    </a>
                  )}
                </div>
              </li>
            );
          })}
        </ul>
      )}
    </section>
  );
}

export interface OperationsPanelProps {
  report: ReportsOperationsReportResponse;
  isFetching?: boolean;
  view?: ReportViewMode;
  canInspectAudit?: boolean;
  onOpenAudit?: (serviceSessionId: string) => void;
}

/** Pure presentational operations report panel for unit/SSR tests and the wired route view. */
export function OperationsPanel({
  report,
  isFetching = false,
  view = "chart",
  canInspectAudit = false,
  onOpenAudit,
}: OperationsPanelProps): ReactElement {
  const kdsEnabled = useKdsEnabled();
  const losses = report.losses ?? {};
  const byReason = report.by_reason ?? [];
  const kds = report.kds ?? {};
  const staff = report.staff ?? [];
  const incidents = report.recent_incidents ?? [];
  const [staffMetric, setStaffMetric] = useState<"collected" | "prepared" | "orders">("collected");

  const lossSlices: DonutSliceInput[] = [
    {
      key: "loss-cancel",
      label: "Hủy món",
      value: Math.max(0, safeFinite(losses.cancellations?.amount_vnd)),
      detail: `${losses.cancellations?.count ?? 0} lượt`,
    },
    {
      key: "loss-waste",
      label: "Làm hỏng",
      value: Math.max(0, safeFinite(losses.wastes?.amount_vnd)),
      detail: `${losses.wastes?.count ?? 0} lượt`,
    },
    {
      key: "loss-comp",
      label: "Miễn tính tiền",
      value: Math.max(0, safeFinite(losses.comps?.amount_vnd)),
      detail: `${losses.comps?.count ?? 0} lượt`,
    },
    {
      key: "loss-refund",
      label: "Hoàn tiền",
      value: Math.max(0, safeFinite(losses.refunds?.amount_vnd)),
      detail: `${losses.refunds?.count ?? 0} lượt`,
    },
    {
      key: "loss-void",
      label: "Hủy thanh toán",
      value: Math.max(0, safeFinite(losses.payment_voids?.amount_vnd)),
      detail: `${losses.payment_voids?.count ?? 0} lượt`,
    },
  ];
  const totalLossVnd = lossSlices.reduce((sum, slice) => sum + slice.value, 0);

  const topReasonItems: HorizontalRankItem[] = [...byReason]
    .filter((row) => safeFinite(row.amount_vnd) > 0)
    .sort(
      (a, b) =>
        safeFinite(b.amount_vnd) - safeFinite(a.amount_vnd) ||
        safeFinite(b.count) - safeFinite(a.count) ||
        lossReasonLabel(a.kind, a.reason).localeCompare(lossReasonLabel(b.kind, b.reason), "vi"),
    )
    .slice(0, 10)
    .map((row, index) => ({
      key: `reason-${index}`,
      label: lossReasonLabel(row.kind, row.reason),
      value: safeFinite(row.amount_vnd),
      tooltipExtras: [
        { label: "Loại", value: lossKindLabel(row.kind) },
        { label: "Số lượt", value: String(row.count ?? 0) },
      ],
    }));

  const staffMetricValue = (row: ReportsStaffActivityRow): number => {
    switch (staffMetric) {
      case "prepared":
        return safeFinite(row.units_prepared_count);
      case "orders":
        return safeFinite(row.completed_sales_count);
      case "collected":
        return safeFinite(row.payments_collected_vnd);
    }
  };

  const staffItems: HorizontalRankItem[] = staff
    .map((st, index) => ({ st, index, value: staffMetricValue(st) }))
    .filter(({ value }) => value > 0)
    .sort(
      (a, b) =>
        b.value - a.value ||
        (a.st.display_name || a.st.login_code || "").localeCompare(
          b.st.display_name || b.st.login_code || "",
          "vi",
        ),
    )
    .map(({ st, index, value }) => ({
      key: `staff-${index}`,
      label: st.display_name || st.login_code || "—",
      value,
      tooltipExtras: [
        { label: "Vai trò", value: formatRoles(st.roles) },
        ...(staffMetric !== "collected"
          ? [{ label: "Tiền đã thu", value: formatVND(safeFinite(st.payments_collected_vnd)) }]
          : []),
        ...(staffMetric !== "prepared"
          ? [{ label: "Ly đã pha", value: `${st.units_prepared_count ?? 0} ly` }]
          : []),
        ...(staffMetric !== "orders"
          ? [{ label: "Đơn đã đóng", value: `${st.completed_sales_count ?? 0} đơn` }]
          : []),
      ],
    }));

  return (
    <div className={cn("space-y-4 transition-opacity", isFetching && "opacity-60")}>
      <div className="grid grid-cols-2 gap-3 @3xl/manage:grid-cols-3 @min-[96rem]/manage:grid-cols-6">
        <LossKpiCard label="Hủy món" figure={losses.cancellations} />
        <LossKpiCard label="Làm hỏng" figure={losses.wastes} />
        <LossKpiCard
          label="Làm lại (tham khảo)"
          figure={losses.remakes}
          informational
        />
        <LossKpiCard label="Miễn tính tiền" figure={losses.comps} />
        <LossKpiCard label="Hoàn tiền" figure={losses.refunds} />
        <LossKpiCard label="Hủy thanh toán" figure={losses.payment_voids} />
      </div>

      {view === "chart" ? (
        <>
          <div className="grid grid-cols-1 gap-4 @4xl/manage:grid-cols-2">
            <DonutShareChart
              title="Cơ cấu giá trị thất thoát theo loại"
              subtitle="Không bao gồm Làm lại (tham khảo)."
              slices={lossSlices}
              centerLabel="Tổng thất thoát"
              centerValue={formatVND(totalLossVnd)}
              emptyMessage="Không phát sinh thất thoát trong kỳ."
            />
            <HorizontalRankChart
              title="Top lý do thất thoát"
              items={topReasonItems}
              valueLabel="Giá trị thất thoát"
              barColor="var(--chart-5)"
              emptyMessage="Chưa có dữ liệu thất thoát theo lý do trong kỳ."
            />
          </div>

          <div className="grid grid-cols-1 gap-4 @4xl/manage:grid-cols-2">
            <KdsStageChart
              title={
                kdsEnabled
                  ? "Cấu trúc thời gian pha chế (KDS)"
                  : "Cấu trúc thời gian ra món"
              }
              subtitle={`Hủy ${kds.cancelled_units ?? 0} · Hỏng ${kds.wasted_units ?? 0} · Làm lại ${kds.remake_units ?? 0}`}
              waitSeconds={kds.avg_wait_seconds}
              prepSeconds={kds.avg_prep_seconds}
              handoffSeconds={kds.avg_handoff_seconds}
              totalSeconds={kds.avg_total_seconds}
              p90Seconds={kds.p90_total_seconds}
              wasteRatePct={kds.waste_rate_pct}
              totalUnits={kds.total_units ?? 0}
              fulfilledUnits={kds.fulfilled_units ?? 0}
            />
            <HorizontalRankChart
              title="Hiệu suất nhân viên"
              action={
                <ChartMetricSwitch
                  ariaLabel="Chỉ số hiệu suất nhân viên"
                  options={[
                    { key: "collected", label: "Tiền thu" },
                    { key: "prepared", label: "Ly pha" },
                    { key: "orders", label: "Đơn đóng" },
                  ]}
                  value={staffMetric}
                  onChange={setStaffMetric}
                />
              }
              items={staffItems}
              valueLabel={
                staffMetric === "collected"
                  ? "Tiền đã thu"
                  : staffMetric === "prepared"
                    ? "Ly đã pha"
                    : "Đơn đã đóng"
              }
              formatValue={
                staffMetric === "prepared"
                  ? (v) => `${v} ly`
                  : staffMetric === "orders"
                    ? (v) => `${v} đơn`
                    : undefined
              }
              formatAxis={staffMetric === "collected" ? undefined : formatCompactNumber}
              emptyMessage="Chưa có hoạt động nhân viên trong kỳ."
            />
          </div>
        </>
      ) : (
        <>
          <ByReasonTable rows={byReason} />
          <KdsSummarySection kds={kds} kdsEnabled={kdsEnabled} />
          <StaffActivityTable rows={staff} />
          <RecentIncidentsList
            rows={incidents}
            canInspectAudit={canInspectAudit}
            onOpenAudit={onOpenAudit}
          />
        </>
      )}
    </div>
  );
}

export function OperationsView(): ReactElement {
  useMidnightRollover();
  const search = useSearch({ from: "/_app/manage/reports" });
  const navigate = useNavigate({ from: "/manage/reports/operations" });
  const canInspectAudit = useSessionStore((s) => s.capabilities.includes("audit.inspect"));
  const resolved = resolveReportRange(search, currentDate());
  const range = resolved.ok ? resolved.range : null;

  const { report, isPending, isFetching, error, refetch } = useOperationsReport(range);

  const handleSearchChange = (next: ReportSearchParams) => {
    void navigate({ search: next, replace: true });
  };

  return (
    <div className="space-y-4">
      <ReportsToolbar
        section="operations"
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
        <OperationsPanel
          report={report}
          isFetching={isFetching}
          view={resolveReportView(search)}
          canInspectAudit={canInspectAudit}
          onOpenAudit={(sessionId) =>
            void navigate({
              to: "/history/audit",
              search: { sale: undefined, session: sessionId, number: undefined },
            })
          }
        />
      )}
    </div>
  );
}
