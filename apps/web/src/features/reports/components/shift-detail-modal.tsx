import { useId, useState, type ReactElement } from "react";
import { ArrowLeft, ChevronRight, RefreshCw, X } from "lucide-react";
import type { ReportsShiftDetailResponse } from "@/api/generated/models";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Modal } from "@/components/ui/modal";
import { SaleDetailSheet } from "@/features/history/components/sale-detail-sheet";
import { cn, formatVND } from "@/lib/utils";
import { useSessionStore } from "@/stores/use-session-store";
import { reportErrorMessage, useShiftDetail } from "../api/use-reports";
import { formatReportTimestamp } from "../lib/period";
import {
  ShiftCashMovementsList,
  ShiftCategoriesTable,
  ShiftDetailKpiGrid,
  ShiftOrdersList,
  ShiftPaymentMethodsCard,
  ShiftManualDiscountsCard,
  ShiftPromotionsCard,
  ShiftServiceModesCard,
  ShiftUnpaidPanel,
  formatShiftStaff,
  formatShiftStateLabel,
} from "./shift-detail-sections";

export type ShiftDetailModalView = "overview" | "pay_in" | "pay_out" | "unpaid";

export interface ShiftDetailModalProps {
  shiftId: string | null;
  onClose: () => void;
  live?: boolean;
  onNavigateSession?: (serviceSessionId: string) => void;
}

export interface ShiftDetailModalContentProps {
  shiftId: string;
  detail: ReportsShiftDetailResponse | null;
  isPending: boolean;
  isFetching?: boolean;
  error: unknown;
  view?: ShiftDetailModalView;
  dismissible?: boolean;
  onViewChange?: (view: ShiftDetailModalView) => void;
  onRefresh?: () => void;
  onClose: () => void;
  onSelectSale?: (completedSaleId: string) => void;
  onNavigateSession?: (serviceSessionId: string) => void;
}

function stateBadgeClass(state?: string): string {
  if (state === "OPEN") {
    return "border-success/40 bg-success-soft text-success";
  }
  if (state === "CLOSING") {
    return "border-warning/40 bg-warning-soft text-warning";
  }
  return "border-border bg-muted text-foreground";
}

function drillDownTitle(view: Exclude<ShiftDetailModalView, "overview">): string {
  if (view === "pay_in") return "Chi tiết khoản Thu";
  if (view === "pay_out") return "Chi tiết khoản Chi";
  return "Món chưa thanh toán";
}

/**
 * Presentational modal body for shift detail. Extracted from the query wrapper
 * so SSR tests can verify every state and drill-down view without network hooks.
 */
export function ShiftDetailModalContent({
  shiftId,
  detail,
  isPending,
  isFetching = false,
  error,
  view = "overview",
  dismissible = true,
  onViewChange,
  onRefresh,
  onClose,
  onSelectSale,
  onNavigateSession,
}: ShiftDetailModalContentProps): ReactElement {
  const titleId = useId();
  const shortId = shiftId.slice(0, 8).toUpperCase();
  const shift = detail?.shift;
  const isOpen = shift?.state === "OPEN";
  const activeView: ShiftDetailModalView =
    view === "unpaid" && !isOpen ? "overview" : view;

  const unpaid = detail?.unpaid;
  const unpaidSessionsCount = unpaid?.sessions_count ?? (unpaid?.sessions?.length ?? 0);
  const unpaidItemsCount = unpaid?.items_count ?? 0;
  const unpaidTotal = unpaid?.unpaid_total_vnd ?? 0;

  return (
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

                <div
                  className={cn(
                    "grid grid-cols-1 gap-4",
                    isOpen && "lg:grid-cols-2",
                  )}
                >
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

                  <ShiftPaymentMethodsCard paymentMethods={detail.payment_methods} />
                </div>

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

                {(detail.orders?.length ?? 0) > 0 && onSelectSale && (
                  <section className="space-y-3 rounded-2xl border border-border bg-card p-4 shadow-2xs">
                    <h3 className="text-sm font-bold text-foreground">
                      Hóa đơn trong ca
                    </h3>
                    <ShiftOrdersList
                      orders={detail.orders}
                      onSelectSale={onSelectSale}
                    />
                  </section>
                )}
              </div>
            )}
          </div>
        )}
      </div>
    </Modal>
  );
}

/**
 * Shared shift detail modal supporting both live open shifts and historical shifts.
 * Renders nothing when `shiftId` is null so no detail query runs.
 */
export function ShiftDetailModal({
  shiftId,
  onClose,
  live = false,
  onNavigateSession,
}: ShiftDetailModalProps): ReactElement | null {
  if (!shiftId) return null;
  return (
    <ShiftDetailModalBody
      shiftId={shiftId}
      onClose={onClose}
      live={live}
      onNavigateSession={onNavigateSession}
    />
  );
}

function ShiftDetailModalBody({
  shiftId,
  onClose,
  live,
  onNavigateSession,
}: Omit<ShiftDetailModalProps, "shiftId"> & { shiftId: string }): ReactElement {
  const [prevShiftId, setPrevShiftId] = useState(shiftId);
  const [view, setView] = useState<ShiftDetailModalView>("overview");
  const [selectedSaleId, setSelectedSaleId] = useState<string | undefined>(
    undefined,
  );
  const canInspectAudit = useSessionStore((s) =>
    s.hasCapability("audit.inspect"),
  );

  if (shiftId !== prevShiftId) {
    setPrevShiftId(shiftId);
    setView("overview");
    setSelectedSaleId(undefined);
  }

  const query = useShiftDetail(shiftId, {
    enabled: Boolean(shiftId),
    live: Boolean(live),
  });

  return (
    <>
      <ShiftDetailModalContent
        shiftId={shiftId}
        detail={query.detail}
        isPending={query.isPending}
        isFetching={query.isFetching}
        error={query.error}
        view={view}
        dismissible={!selectedSaleId}
        onViewChange={setView}
        onRefresh={() => void query.refetch()}
        onClose={selectedSaleId ? () => setSelectedSaleId(undefined) : onClose}
        onSelectSale={setSelectedSaleId}
        onNavigateSession={onNavigateSession}
      />
      <SaleDetailSheet
        saleId={selectedSaleId}
        onClose={() => setSelectedSaleId(undefined)}
        canInspectAudit={canInspectAudit}
      />
    </>
  );
}
