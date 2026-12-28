import { AlertTriangle, AlertCircle, ChefHat, Tag } from "lucide-react";
import type {
  SalesManualDiscountResponse,
  SalesPreparationUnitResponse,
  SalesServiceSessionResponse,
} from "@/api/generated/models";
import { PrintActionMenu } from "@/features/printing/components/print-action-menu";
import { listOrderStations } from "@/features/printing/use-operational-print";
import {
  listLiveChecks,
  selectOpenCheck,
  hasMultipleOpenChecks,
  isPostPaymentPhase,
  preparationProgress,
  type PosPhase,
} from "../lib/phase";
import { checkHasDiscounts, itemDiscounts, itemDiscountVnd, summaryDeductions } from "@/lib/discounts";
import { formatManualDiscountSummary, isCheckDiscountsLocked } from "../lib/manual-discount";
import { latestPaymentChangeDue } from "../lib/payment";
import { PHASE_CHIP_TONES } from "../lib/pending-orders";
import { formatVND } from "@/lib/utils";
import {
  holdsMoneyWithoutOrder,
  selectCancellableQueuedUnits,
  type CancelAction,
} from "../lib/session-actions";
import { CancellableUnitsList } from "./cancellable-units-list";
import { CheckPanelActions } from "./check-panel-actions";
import { DiscountLines } from "./discount-lines";
import { LinePrice } from "./line-price";
import { OrderNoteField } from "./order-note-field";

export interface CheckPanelProps {
  session: SalesServiceSessionResponse | null;
  phase: PosPhase;
  onCollect: () => void;
  onSubmit: () => void;
  onClose: () => void;
  onNextCustomer: () => void;
  isSubmitting: boolean;
  isClosing: boolean;
  submitError: string | null;
  cancelAction?: CancelAction;
  onCancelAction?: () => void;
  isShiftOpen?: boolean;
  canPrintKitchen?: boolean;
  canPrintLabels?: boolean;
  splitByStation?: boolean;
  stationOrder?: readonly string[];
  onReprintKitchen?: (orderId: string, stationFilter: string | null) => void;
  onReprintLabels?: (orderId: string) => void;
  onRequestCancelUnit?: (unit: SalesPreparationUnitResponse) => void;
  onPrintPreCheck?: () => void;
  onPrintReceipt?: () => void;
  onEditCommittedItemDiscount?: (committedItemId: string, current: SalesManualDiscountResponse | null) => void;
  onRemoveCommittedItemDiscount?: (committedItemId: string) => void;
  onEditBillDiscount?: (checkId?: string, current?: SalesManualDiscountResponse | null) => void;
  onRemoveBillDiscount?: (checkId?: string) => void;
  onSaveOrderNote?: (note: string) => void | Promise<void>;
  isOrderNotePending?: boolean;
  orderNoteError?: string | null;
  className?: string;
}

const HEADINGS: Partial<Record<PosPhase, { badge: string; caption: string }>> = {
  AWAITING_PAYMENT: { badge: "Đã chốt", caption: "Đơn đã chốt giá, chờ thu tiền" },
  AWAITING_SUBMIT: { badge: "Chờ gửi bếp", caption: "Đã thu tiền, chưa gửi bếp" },
  IN_PREPARATION: { badge: "Đang pha chế", caption: "Bếp đang làm món" },
  READY_TO_CLOSE: { badge: "Sẵn sàng hoàn tất", caption: "Bếp đã xong, có thể hoàn tất đơn" },
};

/**
 * The Order Bill once the draft is committed: a read-only Check, then the
 * kitchen's progress, then closure.
 *
 * Every amount here is the server's frozen snapshot. Nothing on this panel is
 * recomputed from the catalog, because the customer is charged what the Check
 * says and not what the menu says today.
 */
export function CheckPanel({
  session,
  phase,
  onCollect,
  onSubmit,
  onClose,
  onNextCustomer,
  isSubmitting,
  isClosing,
  submitError,
  cancelAction,
  onCancelAction,
  isShiftOpen,
  canPrintKitchen = false,
  canPrintLabels = false,
  splitByStation = false,
  stationOrder,
  onReprintKitchen,
  onReprintLabels,
  onRequestCancelUnit,
  onPrintPreCheck,
  onPrintReceipt,
  onEditCommittedItemDiscount,
  onRemoveCommittedItemDiscount,
  onEditBillDiscount,
  onRemoveBillDiscount,
  onSaveOrderNote,
  isOrderNotePending = false,
  orderNoteError = null,
  className,
}: CheckPanelProps) {
  const asideLayout =
    className ?? "w-full md:w-[380px] lg:w-[420px] shrink-0 border-l border-border";

  const isSettled = isPostPaymentPhase(phase);
  const openCheck = selectOpenCheck(session);
  const checks = listLiveChecks(session);
  const check = openCheck ?? checks[0] ?? null;
  const ambiguous = hasMultipleOpenChecks(session);

  const allocations = check?.allocations ?? [];
  const deductions = summaryDeductions([check]);
  const showCheckDiscounts = checkHasDiscounts(check);
  const canEditDiscounts = !ambiguous && !isCheckDiscountsLocked(check);
  const billManualDiscount = check?.manual_discount ?? null;
  const totalApplied = checks.reduce((sum, c) => sum + (c.total_applied_vnd ?? 0), 0);
  const changeGiven = latestPaymentChangeDue(check);
  const serviceNumber = session?.service_number;
  const heading = HEADINGS[phase];
  // A bill settled at 0 ₫ (promotion or comp) reaches this phase with nothing collected.
  const caption =
    phase === "AWAITING_SUBMIT" && totalApplied === 0
      ? "Đơn 0 ₫ đã chốt, chưa gửi bếp"
      : heading?.caption;

  const showProgress = phase === "IN_PREPARATION" || phase === "READY_TO_CLOSE";
  const progress = preparationProgress(session);
  const percent = progress.total > 0 ? Math.round((progress.done * 100) / progress.total) : 0;
  const submittedOrders = (session?.orders ?? []).filter((o) => Boolean(o.id));
  const cancellableUnits = selectCancellableQueuedUnits(session);
  const showReprintControls =
    showProgress &&
    Boolean(session) &&
    submittedOrders.length > 0 &&
    ((canPrintKitchen && Boolean(onReprintKitchen)) || (canPrintLabels && Boolean(onReprintLabels)));

  return (
    <aside className={`flex flex-col bg-card overflow-hidden select-none ${asideLayout}`}>
      {/* Header */}
      <div className="border-b border-border px-4 py-3 bg-muted/20 shrink-0">
        <div className="flex items-center justify-between gap-2">
          <span className="truncate text-sm font-bold text-foreground">
            {serviceNumber ? `Đơn mang về #${serviceNumber}` : "Đơn mang về"}
          </span>
          {heading && (
            <span className={`shrink-0 rounded-md px-2 py-0.5 text-2xs font-bold ${PHASE_CHIP_TONES[phase]}`}>
              {heading.badge}
            </span>
          )}
        </div>
        {heading && <p className="text-2xs text-muted-foreground mt-0.5">{caption}</p>}
      </div>

      {/* Committed items, read-only */}
      <div className="flex-1 overflow-y-auto p-4 space-y-2.5 bg-muted/10">
        {session?.id && onSaveOrderNote && (
          <OrderNoteField
            key={session.id}
            note={session.order_note}
            onSave={onSaveOrderNote}
            isPending={isOrderNotePending}
            disabled={isShiftOpen === false}
            error={orderNoteError}
          />
        )}

        {allocations.map((allocation) => (
          <div
            key={allocation.id}
            className="rounded-xl border border-border bg-card p-3 space-y-1"
          >
            <div className="flex items-start justify-between gap-2">
              <span className="text-sm font-bold text-foreground">{allocation.name}</span>
              <LinePrice
                menuVnd={allocation.amount_vnd ?? 0}
                discountVnd={itemDiscountVnd(check, allocation.id ?? "")}
                className="text-sm font-bold text-foreground"
              />
            </div>
            <p className="text-2xs text-muted-foreground">
              {[
                `SL ${allocation.allocated_quantity ?? 0}`,
                allocation.size_name,
                ...(allocation.modifiers ?? []).map((m) => m.option_name),
              ]
                .filter(Boolean)
                .join(" · ")}
            </p>
            {allocation.preparation_note && (
              <p className="text-2xs italic text-muted-foreground">
                Ghi chú: {allocation.preparation_note}
              </p>
            )}
            <DiscountLines lines={itemDiscounts(check, allocation.id ?? "")} className="pl-2 pt-0.5 space-y-0.5" />
            {canEditDiscounts && onEditCommittedItemDiscount && allocation.committed_item_id && (
              <div className="flex items-center gap-1.5 pl-2 pt-0.5 text-2xs">
                <span className="text-muted-foreground">
                  {allocation.manual_discount
                    ? `Giảm tay ${formatManualDiscountSummary(allocation.manual_discount)}`
                    : "Giảm tay"}
                </span>
                {allocation.manual_discount ? (
                  <>
                    <button
                      type="button"
                      onClick={() =>
                        onEditCommittedItemDiscount(
                          allocation.committed_item_id!,
                          allocation.manual_discount ?? null,
                        )
                      }
                      className="font-semibold text-primary hover:underline"
                    >
                      sửa
                    </button>
                    {onRemoveCommittedItemDiscount && (
                      <button
                        type="button"
                        onClick={() => onRemoveCommittedItemDiscount(allocation.committed_item_id!)}
                        className="font-semibold text-destructive hover:underline"
                      >
                        bỏ
                      </button>
                    )}
                  </>
                ) : (
                  <button
                    type="button"
                    onClick={() => onEditCommittedItemDiscount(allocation.committed_item_id!, null)}
                    className="font-semibold text-primary hover:underline"
                  >
                    + Giảm giá
                  </button>
                )}
              </div>
            )}
          </div>
        ))}

        {showReprintControls && session && (
          <div className="space-y-1.5 pt-1">
            {submittedOrders.map((order) => {
              const orderId = order.id!;
              const stations = splitByStation
                ? listOrderStations(session, orderId, stationOrder)
                : [];
              return (
                <div
                  key={orderId}
                  className="flex flex-wrap items-center justify-end gap-1.5 rounded-xl border border-border/70 bg-card/70 px-3 py-2"
                >
                  {canPrintKitchen && onReprintKitchen && (
                    <PrintActionMenu
                      label="In lại phiếu bếp"
                      size="xs"
                      stations={stations}
                      splitByStation={splitByStation}
                      onPrint={(stationFilter) => onReprintKitchen(orderId, stationFilter)}
                    />
                  )}
                  {canPrintLabels && onReprintLabels && (
                    <button
                      type="button"
                      onClick={() => onReprintLabels(orderId)}
                      className="inline-flex h-8 items-center gap-1 rounded-lg border border-border bg-card px-2.5 text-2xs font-semibold text-foreground hover:bg-muted transition cursor-pointer"
                    >
                      <Tag aria-hidden className="h-3.5 w-3.5" />
                      <span>In lại tem</span>
                    </button>
                  )}
                </div>
              );
            })}
          </div>
        )}

        {showProgress && isShiftOpen && onRequestCancelUnit && cancellableUnits.length > 0 && (
          <CancellableUnitsList
            units={cancellableUnits}
            onRequestCancelUnit={onRequestCancelUnit}
          />
        )}
      </div>

      {ambiguous && (
        <div
          role="alert"
          className="mx-4 mb-2 flex items-start gap-2 rounded-xl border border-destructive/30 bg-destructive-soft text-destructive px-3 py-2.5 text-xs font-semibold"
        >
          <AlertTriangle className="h-4 w-4 shrink-0 mt-0.5" />
          <span>
            Phiên này có nhiều hóa đơn đang mở. Chức năng tách hóa đơn chưa hỗ trợ ở
            phiên bản này, vui lòng báo quản lý.
          </span>
        </div>
      )}

      {phase === "AWAITING_SUBMIT" && submitError && (
        <div
          role="alert"
          className="mx-4 mb-2 flex items-start gap-2 rounded-xl bg-warning-soft text-warning px-3 py-2.5 text-xs font-semibold"
        >
          <AlertCircle className="h-4 w-4 shrink-0 mt-0.5" />
          <span>Chưa gửi được bếp. {submitError}</span>
        </div>
      )}

      {/* Kitchen progress */}
      {showProgress && (
        <div className="border-t border-border bg-card px-4 py-3 space-y-1.5 shrink-0">
          <div className="flex items-center justify-between text-xs">
            <span className="flex items-center gap-1.5 font-semibold text-foreground">
              <ChefHat className="h-3.5 w-3.5" />
              Pha chế
            </span>
            <span className="font-mono tabular-nums text-muted-foreground">
              {`Đã xong ${progress.done}/${progress.total} món`}
            </span>
          </div>
          <div className="h-1.5 w-full rounded-full bg-muted overflow-hidden">
            <div className="h-full rounded-full bg-primary transition-all" style={{ width: `${percent}%` }} />
          </div>
        </div>
      )}

      {/* Financial summary */}
      <div className="border-t border-border bg-card p-4 space-y-1.5 shrink-0 shadow-2xs">
        {canEditDiscounts && onEditBillDiscount && (
          <div className="flex items-center justify-between gap-2 text-xs">
            <span className="truncate text-muted-foreground">
              {billManualDiscount
                ? `Chiết khấu đơn ${formatManualDiscountSummary(billManualDiscount)}`
                : "Chiết khấu đơn"}
            </span>
            <span className="flex shrink-0 items-center gap-2">
              {billManualDiscount ? (
                <>
                  <button
                    type="button"
                    onClick={() => onEditBillDiscount(check?.id, billManualDiscount)}
                    className="font-semibold text-primary hover:underline"
                  >
                    sửa
                  </button>
                  {onRemoveBillDiscount && (
                    <button
                      type="button"
                      onClick={() => onRemoveBillDiscount(check?.id)}
                      className="font-semibold text-destructive hover:underline"
                    >
                      bỏ
                    </button>
                  )}
                </>
              ) : (
                <button
                  type="button"
                  onClick={() => onEditBillDiscount(check?.id, billManualDiscount)}
                  className="font-semibold text-primary hover:underline"
                >
                  + Giảm giá
                </button>
              )}
            </span>
          </div>
        )}
        {showCheckDiscounts && (
          <>
            <div className="flex items-baseline justify-between text-xs text-muted-foreground">
              <span>Tạm tính</span>
              <span className="font-mono tabular-nums font-semibold text-foreground">
                {formatVND(check?.base_charge_vnd ?? check?.charge_vnd ?? 0)}
              </span>
            </div>
            <DiscountLines lines={deductions} />
          </>
        )}
        {isSettled ? (
          <>
            {showCheckDiscounts && (
              <div className="flex items-baseline justify-between pt-1 border-t border-border/50 text-sm font-bold text-foreground">
                <span>Phải trả</span>
                <span className="font-mono tabular-nums">{formatVND(check?.charge_vnd ?? 0)}</span>
              </div>
            )}
            <div className="flex items-baseline justify-between text-xs text-muted-foreground">
              <span>Đã thu</span>
              <span className="font-mono tabular-nums font-semibold text-foreground">
                {formatVND(totalApplied)}
              </span>
            </div>
            <div className="flex items-baseline justify-between pt-1 border-t border-border/50">
              <span className="text-sm font-bold text-foreground">Tiền thối</span>
              <span className="font-mono text-2xl font-bold text-success tabular-nums">
                {formatVND(changeGiven)}
              </span>
            </div>
          </>
        ) : showCheckDiscounts ? (
          <>
            <div className="flex items-baseline justify-between pt-1 border-t border-border/50">
              <span className="text-sm font-bold text-foreground">Phải trả</span>
              <span className="font-mono text-2xl font-bold text-warning tabular-nums">
                {formatVND(totalApplied > 0 ? (check?.charge_vnd ?? 0) : (check?.balance_vnd ?? 0))}
              </span>
            </div>
            {totalApplied > 0 && (
              <div className="flex items-baseline justify-between text-xs text-muted-foreground">
                <span>Còn phải thu</span>
                <span className="font-mono font-bold text-warning tabular-nums">
                  {formatVND(check?.balance_vnd ?? 0)}
                </span>
              </div>
            )}
          </>
        ) : (
          <div className="flex items-baseline justify-between pt-1">
            <span className="text-sm font-bold text-foreground">Còn phải thu</span>
            <span className="font-mono text-2xl font-bold text-warning tabular-nums">
              {formatVND(check?.balance_vnd ?? 0)}
            </span>
          </div>
        )}
      </div>

      <CheckPanelActions
        phase={phase}
        canCollect={!ambiguous && Boolean(openCheck)}
        isSubmitting={isSubmitting}
        isClosing={isClosing}
        onCollect={onCollect}
        onSubmit={onSubmit}
        onClose={onClose}
        onNextCustomer={onNextCustomer}
        cancelAction={cancelAction}
        onCancelAction={onCancelAction}
        cancelBlocked={holdsMoneyWithoutOrder(session)}
        isShiftOpen={isShiftOpen}
        onPrintPreCheck={
          openCheck && (openCheck.balance_vnd ?? 0) <= 0 ? undefined : onPrintPreCheck
        }
        onPrintReceipt={onPrintReceipt}
      />
    </aside>
  );
}
