import { useState, type ReactElement } from "react";
import { AlertTriangle, CheckCircle2 } from "lucide-react";
import { useGetShiftsShiftId } from "@/api/generated/endpoints/shifts/shifts";
import type {
  ReportsHandoverSalesSummary,
  ReportsShiftDetailSalesSummary,
  ShiftClosedShiftDetailResponse,
  ShiftStaffSummary,
} from "@/api/generated/models";
import { Badge } from "@/components/ui/badge";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import { SaleDetailSheet } from "@/features/history/components/sale-detail-sheet";
import {
  DIMENSION_LABELS,
  REASON_LABELS,
  type ShiftCloseDiscrepancyInputDimension,
  type ShiftCloseDiscrepancyInputReason,
} from "@/features/shift/lib/shift-reconciliation";
import { messageForError } from "@/lib/error-messages";
import { unwrap, type ApiError } from "@/lib/unwrap";
import { cn, formatVND } from "@/lib/utils";
import { useSessionStore } from "@/stores/use-session-store";
import { reportErrorMessage, useShiftDetail } from "../api/use-reports";
import { formatReportTimestamp } from "../lib/period";
import { PrintHandoverButton } from "./print-handover-button";
import {
  ShiftCashMovementsList,
  ShiftCategoriesTable,
  ShiftOrdersList,
  ShiftPaymentMethodsCard,
  ShiftManualDiscountsCard,
  ShiftPromotionsCard,
  ShiftServiceModesCard,
} from "./shift-detail-sections";

const SECTION_LABEL = "text-2xs font-bold tracking-wide text-muted-foreground uppercase";

function formatStaff(staff?: ShiftStaffSummary | { display_name?: string; login_code?: string }): string {
  return staff?.display_name?.trim() || staff?.login_code?.trim() || "—";
}

function formatSignedVND(diff: number | undefined | null): string {
  if (diff == null || !Number.isFinite(diff)) return "—";
  if (diff > 0) return `+${formatVND(diff)}`;
  return formatVND(diff);
}

interface ReconRow {
  label: string;
  expected: number | undefined;
  observed: number | undefined;
  diff: number | undefined;
}

export interface ShiftDetailDrawerProps {
  shiftId: string | null;
  onClose: () => void;
}

/** Compact shift revenue breakdown showing discount beside comp, order count, and AOV. */
export function ShiftSalesSummarySection({
  summary,
}: {
  summary: ReportsHandoverSalesSummary | ReportsShiftDetailSalesSummary;
}): ReactElement {
  const aov = summary.average_order_value_vnd;
  const formattedAov = aov != null && Number.isFinite(aov) ? formatVND(aov) : "—";

  return (
    <section className="space-y-2 border-t border-border pt-4">
      <h3 className={SECTION_LABEL}>Tổng quan bán hàng trong ca</h3>
      <dl className="grid grid-cols-2 gap-x-4 gap-y-1.5 rounded-xl border border-border bg-card p-3 text-xs">
        <div className="flex justify-between gap-2">
          <dt className="text-muted-foreground">Doanh thu gộp</dt>
          <dd className="font-mono font-semibold text-foreground">
            {formatVND(summary.gross_sales_vnd ?? 0)}
          </dd>
        </div>
        <div className="flex justify-between gap-2">
          <dt className="text-muted-foreground">Doanh thu thuần</dt>
          <dd className="font-mono font-bold text-foreground">
            {formatVND(summary.net_revenue_vnd ?? 0)}
          </dd>
        </div>
        <div className="flex justify-between gap-2">
          <dt className="text-muted-foreground">Giảm giá</dt>
          <dd className="font-mono font-semibold text-foreground">
            {formatVND(summary.discount_vnd ?? 0)}
          </dd>
        </div>
        <div className="flex justify-between gap-2">
          <dt className="text-muted-foreground">Miễn tính tiền</dt>
          <dd className="font-mono font-semibold text-foreground">
            {formatVND(summary.comp_vnd ?? 0)}
          </dd>
        </div>
        <div className="flex justify-between gap-2">
          <dt className="text-muted-foreground">Hoàn tiền</dt>
          <dd className="font-mono font-semibold text-foreground">
            {formatVND(summary.refunded_vnd ?? 0)}
          </dd>
        </div>
        <div className="flex justify-between gap-2">
          <dt className="text-muted-foreground">Hủy món</dt>
          <dd className="font-mono font-semibold text-foreground">
            {formatVND(summary.cancelled_vnd ?? 0)}
          </dd>
        </div>
        <div className="flex justify-between gap-2">
          <dt className="text-muted-foreground">Số hóa đơn</dt>
          <dd className="font-mono font-semibold tabular-nums text-foreground">
            {summary.completed_sales_count ?? 0}
          </dd>
        </div>
        <div className="flex justify-between gap-2">
          <dt className="text-muted-foreground">Trung bình hóa đơn</dt>
          <dd className="font-mono font-semibold tabular-nums text-foreground">
            {formattedAov}
          </dd>
        </div>
      </dl>
    </section>
  );
}

function ShiftDetailBody({
  shiftId,
  onSelectSale,
}: {
  shiftId: string;
  onSelectSale: (completedSaleId: string) => void;
}): ReactElement {
  const detailQuery = useGetShiftsShiftId<ShiftClosedShiftDetailResponse, ApiError>(shiftId, {
    query: {
      staleTime: 30_000,
      select: unwrap,
    },
  });
  const shiftDetailQuery = useShiftDetail(shiftId);

  if (detailQuery.isPending) {
    return <p className="py-8 text-center text-sm text-muted-foreground">Đang tải chi tiết ca…</p>;
  }

  if (detailQuery.isError || !detailQuery.data) {
    return (
      <div
        role="alert"
        className="rounded-xl border border-destructive/30 bg-destructive-soft px-4 py-3 text-sm text-destructive"
      >
        {messageForError(detailQuery.error)}
      </div>
    );
  }

  const detail = detailQuery.data;
  const shiftDetail = shiftDetailQuery.detail;
  const cashCounts = detail.cash_counts ?? [];
  const qrObservations = detail.qr_observations ?? [];
  const discrepancies = detail.discrepancies ?? [];
  const movements = shiftDetail?.cash_movements ?? [];

  const reconRows: ReconRow[] = [
    {
      label: "Tiền mặt",
      expected: detail.expected_cash_vnd,
      observed: detail.observed_cash_vnd,
      diff: detail.cash_difference_vnd,
    },
    {
      label: "VietQR Đã Nhận",
      expected: detail.expected_manual_qr_received_vnd,
      observed: detail.observed_manual_qr_received_vnd,
      diff: detail.manual_qr_received_difference_vnd,
    },
    {
      label: "VietQR Hoàn Tiền",
      expected: detail.expected_manual_qr_refunded_vnd,
      observed: detail.observed_manual_qr_refunded_vnd,
      diff: detail.manual_qr_refunded_difference_vnd,
    },
  ];

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-border bg-muted/40 p-3">
        {detail.has_discrepancy ? (
          <Badge variant="outline" className="border-warning/40 bg-warning-soft text-warning font-bold">
            <AlertTriangle aria-hidden className="h-3.5 w-3.5" />
            Có chênh lệch
          </Badge>
        ) : (
          <Badge variant="outline" className="border-success/40 bg-success-soft text-success font-bold">
            <CheckCircle2 aria-hidden className="h-3.5 w-3.5" />
            Khớp đối soát
          </Badge>
        )}
        <PrintHandoverButton shiftId={shiftId} compact />
      </div>

      <section className="grid grid-cols-2 gap-3 text-xs">
        <div className="rounded-xl border border-border bg-card p-3">
          <div className="text-muted-foreground">Giờ mở</div>
          <div className="mt-0.5 font-semibold text-foreground">
            {formatReportTimestamp(detail.opened_at)}
          </div>
          <div className="mt-0.5 text-2xs text-muted-foreground">Bởi {formatStaff(detail.opener)}</div>
        </div>
        <div className="rounded-xl border border-border bg-card p-3">
          <div className="text-muted-foreground">Giờ đóng</div>
          <div className="mt-0.5 font-semibold text-foreground">
            {formatReportTimestamp(detail.closed_at)}
          </div>
          <div className="mt-0.5 text-2xs text-muted-foreground">Bởi {formatStaff(detail.closer)}</div>
        </div>
        <div className="rounded-xl border border-border bg-card p-3">
          <div className="text-muted-foreground">Người bắt đầu đối soát</div>
          <div className="mt-0.5 font-semibold text-foreground">{formatStaff(detail.starter)}</div>
        </div>
        <div className="rounded-xl border border-border bg-card p-3">
          <div className="text-muted-foreground">Quản lý duyệt lệch</div>
          <div className="mt-0.5 font-semibold text-foreground">
            {detail.approver ? formatStaff(detail.approver) : "Không cần"}
          </div>
        </div>
      </section>

      {shiftDetail?.sales_summary && (
        <ShiftSalesSummarySection summary={shiftDetail.sales_summary} />
      )}

      <section className="space-y-2 border-t border-border pt-4">
        <h3 className={SECTION_LABEL}>Bảng đối soát</h3>
        <div className="overflow-x-auto rounded-xl border border-border">
          <table className="w-full text-left text-xs">
            <thead className="border-b border-border bg-muted font-bold text-muted-foreground">
              <tr>
                <th className="px-3 py-2.5">Khoản mục</th>
                <th className="px-3 py-2.5 text-right">Dự kiến</th>
                <th className="px-3 py-2.5 text-right">Thực kiểm</th>
                <th className="px-3 py-2.5 text-right">Chênh lệch</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-border">
              {reconRows.map((row) => (
                <tr key={row.label}>
                  <td className="px-3 py-2.5 font-semibold text-foreground">{row.label}</td>
                  <td className="px-3 py-2.5 text-right font-mono tabular-nums text-foreground">
                    {row.expected != null ? formatVND(row.expected) : "—"}
                  </td>
                  <td className="px-3 py-2.5 text-right font-mono tabular-nums text-foreground">
                    {row.observed != null ? formatVND(row.observed) : "—"}
                  </td>
                  <td
                    className={cn(
                      "px-3 py-2.5 text-right font-mono font-bold tabular-nums",
                      row.diff == null || !Number.isFinite(row.diff)
                        ? "text-muted-foreground"
                        : row.diff === 0
                          ? "text-success"
                          : "text-destructive",
                    )}
                  >
                    {formatSignedVND(row.diff)}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>

        <dl className="grid grid-cols-2 gap-x-4 gap-y-1.5 rounded-xl border border-border bg-card p-3 text-xs">
          <div className="flex justify-between gap-2">
            <dt className="text-muted-foreground">Quỹ đầu ca</dt>
            <dd className="font-mono font-semibold text-foreground">
              {formatVND(detail.opening_float_vnd ?? 0)}
            </dd>
          </div>
          <div className="flex justify-between gap-2">
            <dt className="text-muted-foreground">Thu bán TM</dt>
            <dd className="font-mono font-semibold text-foreground">
              {formatVND(detail.cash_payment_vnd ?? 0)}
            </dd>
          </div>
          <div className="flex justify-between gap-2">
            <dt className="text-muted-foreground">Thu thêm</dt>
            <dd className="font-mono font-semibold text-success">
              +{formatVND(detail.pay_in_vnd ?? 0)}
            </dd>
          </div>
          <div className="flex justify-between gap-2">
            <dt className="text-muted-foreground">Chi ra</dt>
            <dd className="font-mono font-semibold text-destructive">
              -{formatVND(detail.pay_out_vnd ?? 0)}
            </dd>
          </div>
          <div className="flex justify-between gap-2">
            <dt className="text-muted-foreground">Hoàn TM</dt>
            <dd className="font-mono font-semibold text-foreground">
              {formatVND(detail.cash_refund_vnd ?? 0)}
            </dd>
          </div>
          <div className="flex justify-between gap-2">
            <dt className="text-muted-foreground">Hủy TT TM</dt>
            <dd className="font-mono font-semibold text-foreground">
              {formatVND(detail.cash_payment_void_vnd ?? 0)}
            </dd>
          </div>
          <div className="flex justify-between gap-2">
            <dt className="text-muted-foreground">Thu VietQR</dt>
            <dd className="font-mono font-semibold text-foreground">
              {formatVND(detail.manual_qr_payment_vnd ?? 0)}
            </dd>
          </div>
          <div className="flex justify-between gap-2">
            <dt className="text-muted-foreground">Hủy TT VietQR</dt>
            <dd className="font-mono font-semibold text-foreground">
              {formatVND(detail.manual_qr_payment_void_vnd ?? 0)}
            </dd>
          </div>
        </dl>
      </section>

      <section className="space-y-2 border-t border-border pt-4">
        <h3 className={SECTION_LABEL}>Lịch sử kiểm đếm tiền mặt</h3>
        {cashCounts.length === 0 ? (
          <p className="text-xs text-muted-foreground">Chưa có lần kiểm đếm nào.</p>
        ) : (
          <ol className="space-y-1.5">
            {cashCounts.map((cc, index) => (
              <li
                key={cc.id ?? `cc-${index}`}
                className="flex items-center justify-between gap-3 rounded-xl border border-border bg-card px-3 py-2 text-xs"
              >
                <div className="min-w-0">
                  <span className="font-semibold text-foreground">Lần {cc.sequence ?? index + 1}</span>
                  <span className="ml-2 text-muted-foreground">
                    {formatReportTimestamp(cc.counted_at)} · {formatStaff(cc.counted_by)}
                  </span>
                </div>
                <span className="shrink-0 font-mono font-bold tabular-nums text-foreground">
                  {formatVND(cc.counted_cash_vnd ?? 0)}
                </span>
              </li>
            ))}
          </ol>
        )}
      </section>

      <section className="space-y-2 border-t border-border pt-4">
        <h3 className={SECTION_LABEL}>Lịch sử đối soát VietQR</h3>
        {qrObservations.length === 0 ? (
          <p className="text-xs text-muted-foreground">Chưa có lần đối soát VietQR nào.</p>
        ) : (
          <ol className="space-y-1.5">
            {qrObservations.map((obs, index) => (
              <li
                key={obs.id ?? `qr-${index}`}
                className="rounded-xl border border-border bg-card px-3 py-2 text-xs"
              >
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div>
                    <span className="font-semibold text-foreground">Lần {obs.sequence ?? index + 1}</span>
                    <span className="ml-2 text-muted-foreground">
                      {formatReportTimestamp(obs.observed_at)} · {formatStaff(obs.observed_by)}
                    </span>
                  </div>
                </div>
                <div className="mt-1 flex flex-wrap gap-x-4 gap-y-1 text-2xs text-muted-foreground">
                  <span>
                    Đã nhận:{" "}
                    <span className="font-mono font-semibold text-foreground">
                      {formatVND(obs.observed_received_vnd ?? 0)}
                    </span>
                  </span>
                  <span>
                    Đã hoàn:{" "}
                    <span className="font-mono font-semibold text-foreground">
                      {formatVND(obs.observed_refunded_vnd ?? 0)}
                    </span>
                  </span>
                </div>
              </li>
            ))}
          </ol>
        )}
      </section>

      <section className="space-y-2 border-t border-border pt-4">
        <h3 className={SECTION_LABEL}>Thu / Chi trong ca</h3>
        <ShiftCashMovementsList
          movements={movements}
          isLoading={shiftDetailQuery.isPending}
          hasError={Boolean(shiftDetailQuery.error)}
        />
      </section>

      <section className="space-y-2 border-t border-border pt-4">
        <h3 className={SECTION_LABEL}>Lý do chênh lệch</h3>
        {discrepancies.length === 0 ? (
          <p className="text-xs text-muted-foreground">Không có chênh lệch nào được ghi nhận.</p>
        ) : (
          <ul className="space-y-2">
            {discrepancies.map((d, index) => {
              const dimLabel = d.dimension
                ? (DIMENSION_LABELS[d.dimension as ShiftCloseDiscrepancyInputDimension] ?? d.dimension)
                : "—";
              const reasonLabel = d.reason
                ? (REASON_LABELS[d.reason as ShiftCloseDiscrepancyInputReason] ?? d.reason)
                : "—";
              return (
                <li
                  key={`${d.dimension ?? ""}-${index}`}
                  className="space-y-1 rounded-xl border border-warning/30 bg-warning-soft px-3 py-2.5 text-xs"
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="font-bold text-foreground">{dimLabel}</span>
                    <span className="font-mono font-bold tabular-nums text-destructive">
                      {formatSignedVND(d.difference_vnd)}
                    </span>
                  </div>
                  <p className="text-foreground">{reasonLabel}</p>
                  {d.note && <p className="text-2xs text-muted-foreground">Ghi chú: {d.note}</p>}
                </li>
              );
            })}
          </ul>
        )}
      </section>

      {shiftDetailQuery.error && (
        <div
          role="alert"
          className="rounded-xl border border-destructive/30 bg-destructive-soft px-4 py-3 text-sm text-destructive"
        >
          {`Không thể tải đầy đủ phân tích bán hàng và danh sách đơn hàng: ${reportErrorMessage(shiftDetailQuery.error)}`}
        </div>
      )}

      {shiftDetail && (
        <div className="space-y-4 border-t border-border pt-4">
          <ShiftPaymentMethodsCard paymentMethods={shiftDetail.payment_methods} />
          <ShiftServiceModesCard serviceModes={shiftDetail.service_modes} />
          <ShiftPromotionsCard promotions={shiftDetail.promotions} />
          <ShiftManualDiscountsCard manualDiscounts={shiftDetail.manual_discounts} />
          <ShiftCategoriesTable categories={shiftDetail.categories} />
          <section className="space-y-2">
            <h3 className={SECTION_LABEL}>Danh sách đơn hàng trong ca</h3>
            <ShiftOrdersList orders={shiftDetail.orders} onSelectSale={onSelectSale} />
          </section>
        </div>
      )}
    </div>
  );
}

/** Accessible right-side sheet showing full immutable details for one closed shift. */
export function ShiftDetailDrawer({ shiftId, onClose }: ShiftDetailDrawerProps): ReactElement | null {
  const [prevShiftId, setPrevShiftId] = useState(shiftId);
  const [selectedSaleId, setSelectedSaleId] = useState<string | undefined>(undefined);
  const canInspectAudit = useSessionStore((s) => s.hasCapability("audit.inspect"));

  if (shiftId !== prevShiftId) {
    setPrevShiftId(shiftId);
    setSelectedSaleId(undefined);
  }

  if (!shiftId) return null;
  const shortId = shiftId.slice(0, 8).toUpperCase();

  return (
    <Sheet
      open
      onOpenChange={(open, eventDetails) => {
        if (!open) {
          if (selectedSaleId) {
            eventDetails?.cancel();
            setSelectedSaleId(undefined);
          } else {
            onClose();
          }
        }
      }}
    >
      <SheetContent side="right" className="w-full overflow-y-auto data-[side=right]:sm:max-w-xl">
        <SheetHeader>
          <SheetTitle className="text-lg font-bold">Chi tiết ca {shortId}</SheetTitle>
          <SheetDescription>Biên bản đối soát và lịch sử kiểm đếm bất biến</SheetDescription>
        </SheetHeader>
        <div className="px-6 pb-6">
          <ShiftDetailBody shiftId={shiftId} onSelectSale={setSelectedSaleId} />
        </div>
        <SaleDetailSheet
          saleId={selectedSaleId}
          onClose={() => setSelectedSaleId(undefined)}
          canInspectAudit={canInspectAudit}
        />
      </SheetContent>
    </Sheet>
  );
}
