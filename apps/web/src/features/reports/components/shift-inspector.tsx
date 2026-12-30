import { useId, useState, type ReactElement, type ReactNode } from "react";
import { AlertTriangle, ArrowLeft, CheckCircle2, ChevronRight, RefreshCw, X } from "lucide-react";
import { useGetShiftsShiftId } from "@/api/generated/endpoints/shifts/shifts";
import type { ReportsShiftDetailResponse, ShiftClosedShiftDetailResponse } from "@/api/generated/models";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Modal } from "@/components/ui/modal";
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
import { cn, formatVND } from "@/lib/utils";
import { unwrap, type ApiError } from "@/lib/unwrap";
import { useSessionStore } from "@/stores/use-session-store";
import { reportErrorMessage, useShiftDetail } from "../api/use-reports";
import { formatReportTimestamp, formatSignedVND } from "../lib/format";
import { PrintHandoverButton } from "./print-handover-button";
import {
  ShiftCashMovementsList,
  ShiftCategoriesTable,
  ShiftDetailKpiGrid,
  ShiftManualDiscountsCard,
  ShiftOrdersList,
  ShiftPaymentMethodsCard,
  ShiftPromotionsCard,
  ShiftSalesSummarySection,
  ShiftServiceModesCard,
  ShiftUnpaidPanel,
  formatShiftStaff,
  formatShiftStateLabel,
} from "./shift-detail-sections";

export type ShiftInspectorPresentation = "drawer" | "modal";
export type ShiftInspectorView = "overview" | "pay_in" | "pay_out" | "unpaid";

const SECTION_LABEL = "text-2xs font-bold tracking-wide text-muted-foreground uppercase";

function stateBadgeClass(state?: string): string {
  if (state === "OPEN") {
    return "border-success/40 bg-success-soft text-success";
  }
  if (state === "CLOSING") {
    return "border-warning/40 bg-warning-soft text-warning";
  }
  return "border-border bg-muted text-foreground";
}

function drillDownTitle(view: Exclude<ShiftInspectorView, "overview">): string {
  if (view === "pay_in") return "Chi tiết khoản Thu";
  if (view === "pay_out") return "Chi tiết khoản Chi";
  return "Món chưa thanh toán";
}

interface ReconRow {
  label: string;
  expected: number | undefined;
  observed: number | undefined;
  diff: number | undefined;
}

function ShiftReconciliationAudit({
  shiftId,
  detail,
}: {
  shiftId: string;
  detail: ShiftClosedShiftDetailResponse;
}): ReactElement {
  const cashCounts = detail.cash_counts ?? [];
  const qrObservations = detail.qr_observations ?? [];
  const discrepancies = detail.discrepancies ?? [];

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
          <div className="mt-0.5 text-2xs text-muted-foreground">Bởi {formatShiftStaff(detail.opener)}</div>
        </div>
        <div className="rounded-xl border border-border bg-card p-3">
          <div className="text-muted-foreground">Giờ đóng</div>
          <div className="mt-0.5 font-semibold text-foreground">
            {formatReportTimestamp(detail.closed_at)}
          </div>
          <div className="mt-0.5 text-2xs text-muted-foreground">Bởi {formatShiftStaff(detail.closer)}</div>
        </div>
        <div className="rounded-xl border border-border bg-card p-3">
          <div className="text-muted-foreground">Người bắt đầu đối soát</div>
          <div className="mt-0.5 font-semibold text-foreground">{formatShiftStaff(detail.starter)}</div>
        </div>
        <div className="rounded-xl border border-border bg-card p-3">
          <div className="text-muted-foreground">Quản lý duyệt lệch</div>
          <div className="mt-0.5 font-semibold text-foreground">
            {detail.approver ? formatShiftStaff(detail.approver) : "Không cần"}
          </div>
        </div>
      </section>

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
                    {formatReportTimestamp(cc.counted_at)} · {formatShiftStaff(cc.counted_by)}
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
                      {formatReportTimestamp(obs.observed_at)} · {formatShiftStaff(obs.observed_by)}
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
    </div>
  );
}

function ClosedShiftReconciliation({ shiftId }: { shiftId: string }): ReactElement {
  const query = useGetShiftsShiftId<ShiftClosedShiftDetailResponse, ApiError>(shiftId, {
    query: {
      staleTime: 30_000,
      select: unwrap,
      enabled: true,
    },
  });

  if (query.isPending) {
    return <p className="py-8 text-center text-sm text-muted-foreground">Đang tải chi tiết ca…</p>;
  }

  if (query.isError || !query.data) {
    return (
      <div
        role="alert"
        className="rounded-xl border border-destructive/30 bg-destructive-soft px-4 py-3 text-sm text-destructive"
      >
        {reportErrorMessage(query.error)}
      </div>
    );
  }

  return <ShiftReconciliationAudit shiftId={shiftId} detail={query.data} />;
}

/** Payment, category, promotion, discount and order breakdowns shared by drawer and modal. */
function ShiftAnalyticsSections({
  detail,
  onSelectSale,
}: {
  detail: ReportsShiftDetailResponse;
  onSelectSale?: (completedSaleId: string) => void;
}): ReactElement {
  return (
    <>
      <ShiftPaymentMethodsCard paymentMethods={detail.payment_methods} />
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-12">
        <div className="lg:col-span-7">
          <ShiftCategoriesTable categories={detail.categories} />
        </div>
        <div className="space-y-4 lg:col-span-5">
          <ShiftServiceModesCard serviceModes={detail.service_modes} />
          <ShiftPromotionsCard promotions={detail.promotions} />
          <ShiftManualDiscountsCard manualDiscounts={detail.manual_discounts} />
        </div>
      </div>
      {onSelectSale && (
        <section className="space-y-3 rounded-2xl border border-border bg-card p-4 shadow-2xs">
          <h3 className="text-sm font-bold text-foreground">Danh sách đơn hàng trong ca</h3>
          <ShiftOrdersList orders={detail.orders} onSelectSale={onSelectSale} />
        </section>
      )}
    </>
  );
}

export interface SalesShiftInspectorContentProps {
  shiftId: string;
  presentation: ShiftInspectorPresentation;
  detail: ReportsShiftDetailResponse | null;
  isPending: boolean;
  isFetching?: boolean;
  error: unknown;
  view?: ShiftInspectorView;
  dismissible?: boolean;
  selectedSaleId?: string;
  canInspectAudit?: boolean;
  onViewChange?: (view: ShiftInspectorView) => void;
  onRefresh?: () => void;
  onClose: () => void;
  onCloseSale?: () => void;
  onSelectSale?: (completedSaleId: string) => void;
  onNavigateSession?: (serviceSessionId: string) => void;
  closedAudit?: ReactNode;
}

/**
 * Presentational Sales Shift Inspector body supporting both closed-shift drawer
 * inspection and live/open-shift modal presentation.
 */
export function SalesShiftInspectorContent({
  shiftId,
  presentation,
  detail,
  isPending,
  isFetching = false,
  error,
  view = "overview",
  dismissible = true,
  selectedSaleId,
  canInspectAudit = false,
  onViewChange,
  onRefresh,
  onClose,
  onCloseSale,
  onSelectSale,
  onNavigateSession,
  closedAudit,
}: SalesShiftInspectorContentProps): ReactElement {
  const titleId = useId();
  const shortId = shiftId.slice(0, 8).toUpperCase();
  const shift = detail?.shift;
  const isOpen = shift?.state === "OPEN";
  const isClosed = shift?.state === "CLOSED";
  const activeView: ShiftInspectorView = view === "unpaid" && !isOpen ? "overview" : view;

  const unpaid = detail?.unpaid;
  const unpaidSessionsCount = unpaid?.sessions_count ?? (unpaid?.sessions?.length ?? 0);
  const unpaidItemsCount = unpaid?.items_count ?? 0;
  const unpaidTotal = unpaid?.unpaid_total_vnd ?? 0;


  if (presentation === "drawer") {
    return (
      <Sheet
        open
        onOpenChange={(open, eventDetails) => {
          if (!open) {
            if (selectedSaleId) {
              eventDetails?.cancel();
              onCloseSale?.();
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
            <div className="space-y-5">
              {closedAudit}
              {detail?.sales_summary && (
                <ShiftSalesSummarySection summary={detail.sales_summary} />
              )}
              <section className="space-y-2 border-t border-border pt-4">
                <h3 className={SECTION_LABEL}>Thu / Chi trong ca</h3>
                <ShiftCashMovementsList
                  movements={detail?.cash_movements ?? []}
                  isLoading={isPending}
                  hasError={Boolean(error)}
                />
              </section>
              {error && !detail ? (
                <div
                  role="alert"
                  className="rounded-xl border border-destructive/30 bg-destructive-soft px-4 py-3 text-sm text-destructive"
                >
                  {`Không thể tải đầy đủ phân tích bán hàng và danh sách đơn hàng: ${reportErrorMessage(error)}`}
                </div>
              ) : null}
              {detail && <ShiftAnalyticsSections detail={detail} onSelectSale={onSelectSale} />}
            </div>
          </div>
          {selectedSaleId && (
            <SaleDetailSheet
              saleId={selectedSaleId}
              onClose={() => onCloseSale?.()}
              canInspectAudit={canInspectAudit}
            />
          )}
        </SheetContent>
      </Sheet>
    );
  }

  return (
    <>
      <Modal
        open
        dismissible={dismissible}
        onClose={onClose}
        labelledBy={titleId}
        panelClassName="flex max-h-[90vh] w-full max-w-5xl flex-col overflow-hidden rounded-2xl border border-border bg-card shadow-modal outline-none"
      >
        <header className="flex flex-wrap items-start justify-between gap-3 border-b border-border bg-card px-4 py-3.5 sm:px-6">
          <div className="min-w-0 space-y-1">
            <div className="flex flex-wrap items-center gap-2">
              <h2 id={titleId} className="text-lg font-bold text-foreground">
                {`Chi tiết ca #${shortId}`}
              </h2>
              {shift?.state && (
                <Badge
                  variant="outline"
                  className={cn("font-bold", stateBadgeClass(shift.state))}
                >
                  {formatShiftStateLabel(shift.state)}
                </Badge>
              )}
            </div>
            {shift && (
              <p className="text-xs text-muted-foreground">
                {`Mở bởi ${formatShiftStaff(shift.opener)} · ${formatReportTimestamp(shift.opened_at)}`}
              </p>
            )}
          </div>

          <div className="flex shrink-0 items-center gap-2">
            {onRefresh && (
              <Button
                type="button"
                variant="outline"
                size="icon"
                aria-label="Làm mới"
                onClick={onRefresh}
                disabled={isFetching}
                className="min-h-[44px] min-w-[44px] rounded-xl"
              >
                <RefreshCw
                  aria-hidden
                  className={cn("h-4 w-4", isFetching && "animate-spin")}
                />
              </Button>
            )}
            <Button
              type="button"
              variant="ghost"
              size="icon"
              aria-label="Đóng"
              onClick={onClose}
              className="min-h-[44px] min-w-[44px] rounded-xl"
            >
              <X aria-hidden className="h-5 w-5" />
            </Button>
          </div>
        </header>

        <div className="flex-1 overflow-y-auto bg-muted/20 p-4 sm:p-6">
          {isPending ? (
            <p className="py-12 text-center text-sm text-muted-foreground">
              Đang tải chi tiết ca…
            </p>
          ) : error && !detail ? (
            <div
              role="alert"
              className="rounded-xl border border-destructive/30 bg-destructive-soft px-4 py-3 text-sm text-destructive"
            >
              {reportErrorMessage(error)}
            </div>
          ) : !detail ? (
            <p className="py-12 text-center text-sm text-muted-foreground">
              Không có dữ liệu chi tiết ca.
            </p>
          ) : (
            <div className="space-y-4">
              {error ? (
                <div
                  role="alert"
                  className="rounded-xl border border-destructive/30 bg-destructive-soft px-4 py-2.5 text-xs text-destructive"
                >
                  {`Không thể làm mới dữ liệu: ${reportErrorMessage(error)}`}
                </div>
              ) : null}
              {activeView !== "overview" ? (
                <div className="space-y-4">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <Button
                      type="button"
                      variant="outline"
                      onClick={() => onViewChange?.("overview")}
                      className="min-h-[44px] rounded-xl text-xs font-bold"
                    >
                      <ArrowLeft aria-hidden className="mr-1.5 h-4 w-4" />
                      Quay lại tổng quan
                    </Button>
                    <h3 className="text-sm font-bold text-foreground">
                      {drillDownTitle(activeView)}
                    </h3>
                  </div>

                  {activeView === "pay_in" ? (
                    <ShiftCashMovementsList
                      movements={detail.cash_movements ?? []}
                      filter="PAY_IN"
                    />
                  ) : activeView === "pay_out" ? (
                    <ShiftCashMovementsList
                      movements={detail.cash_movements ?? []}
                      filter="PAY_OUT"
                    />
                  ) : (
                    <ShiftUnpaidPanel
                      unpaid={detail.unpaid}
                      onNavigateSession={onNavigateSession}
                    />
                  )}
                </div>
              ) : (
                <div className="space-y-4">
                  <ShiftDetailKpiGrid
                    detail={detail}
                    onSelectPayIn={
                      onViewChange ? () => onViewChange("pay_in") : undefined
                    }
                    onSelectPayOut={
                      onViewChange ? () => onViewChange("pay_out") : undefined
                    }
                  />

                  {isOpen && (
                    <button
                      type="button"
                      onClick={() => onViewChange?.("unpaid")}
                      className="flex min-h-[48px] w-full cursor-pointer items-center justify-between gap-3 rounded-2xl border border-border bg-card p-4 text-left shadow-2xs transition hover:border-primary/40 hover:bg-muted/40 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                    >
                      <div className="min-w-0 space-y-1">
                        <div className="text-sm font-bold text-foreground">
                          Món chưa thanh toán
                        </div>
                        <div className="font-mono text-sm font-semibold tabular-nums text-foreground">
                          {unpaidSessionsCount === 0
                            ? "Không có"
                            : `${unpaidItemsCount} món · ${formatVND(unpaidTotal)}`}
                        </div>
                      </div>
                      <ChevronRight
                        aria-hidden
                        className="h-5 w-5 shrink-0 text-muted-foreground"
                      />
                    </button>
                  )}

                  <ShiftAnalyticsSections detail={detail} onSelectSale={onSelectSale} />

                  {isClosed ? closedAudit : null}
                </div>
              )}
            </div>
          )}
        </div>
      </Modal>
      {selectedSaleId && (
        <SaleDetailSheet
          saleId={selectedSaleId}
          onClose={() => onCloseSale?.()}
          canInspectAudit={canInspectAudit}
        />
      )}
    </>
  );
}

export interface SalesShiftInspectorProps {
  shiftId: string | null;
  onClose: () => void;
  presentation?: ShiftInspectorPresentation;
  live?: boolean;
  onNavigateSession?: (serviceSessionId: string) => void;
}

/**
 * Unified Sales Shift Inspector: a right-side drawer for closed historical
 * shifts (with reconciliation audit blocks) and the modal chrome for live
 * open/closing shifts. Renders nothing when `shiftId` is null.
 */
export function SalesShiftInspector({
  shiftId,
  onClose,
  live = false,
  presentation = live ? "modal" : "drawer",
  onNavigateSession,
}: SalesShiftInspectorProps): ReactElement | null {
  if (!shiftId) return null;
  return (
    <SalesShiftInspectorBody
      key={shiftId}
      shiftId={shiftId}
      onClose={onClose}
      presentation={presentation}
      live={live}
      onNavigateSession={onNavigateSession}
    />
  );
}

function SalesShiftInspectorBody({
  shiftId,
  onClose,
  presentation,
  live,
  onNavigateSession,
}: {
  shiftId: string;
  onClose: () => void;
  presentation: ShiftInspectorPresentation;
  live: boolean;
  onNavigateSession?: (serviceSessionId: string) => void;
}): ReactElement {
  const [view, setView] = useState<ShiftInspectorView>("overview");
  const [selectedSaleId, setSelectedSaleId] = useState<string | undefined>(undefined);
  const canInspectAudit = useSessionStore((s) => s.hasCapability("audit.inspect"));
  const detailQuery = useShiftDetail(shiftId, { enabled: true, live: Boolean(live) });
  const closed =
    presentation === "drawer" || detailQuery.detail?.shift?.state === "CLOSED";

  const handleCloseSale = () => setSelectedSaleId(undefined);

  return (
    <SalesShiftInspectorContent
      shiftId={shiftId}
      presentation={presentation}
      detail={detailQuery.detail}
      isPending={detailQuery.isPending}
      isFetching={detailQuery.isFetching}
      error={detailQuery.error}
      view={view}
      dismissible={!selectedSaleId}
      selectedSaleId={selectedSaleId}
      canInspectAudit={canInspectAudit}
      onViewChange={setView}
      onRefresh={() => void detailQuery.refetch()}
      onClose={() => {
        if (selectedSaleId) handleCloseSale();
        else onClose();
      }}
      onCloseSale={handleCloseSale}
      onSelectSale={setSelectedSaleId}
      onNavigateSession={onNavigateSession}
      closedAudit={closed ? <ClosedShiftReconciliation shiftId={shiftId} /> : null}
    />
  );
}
