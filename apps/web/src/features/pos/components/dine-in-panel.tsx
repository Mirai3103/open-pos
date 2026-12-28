import { AlertCircle, AlertTriangle, Tag, Trash2 } from "lucide-react";
import type {
  CatalogSellableCategoryResponse,
  SalesDraftItemResponse,
  SalesManualDiscountResponse,
  SalesPreparationUnitResponse,
  SalesServiceSessionResponse,
} from "@/api/generated/models";
import { PrintActionMenu } from "@/features/printing/components/print-action-menu";
import { listOrderStations } from "@/features/printing/use-operational-print";
import { formatTimeHHMM } from "@/lib/printing/builders/kitchen-ticket";
import { formatVND } from "@/lib/utils";
import { CancellableUnitsList } from "./cancellable-units-list";
import { DiscountLines } from "./discount-lines";
import { DraftItemRow } from "./draft-item-row";
import { LinePrice } from "./line-price";
import { OrderNoteField } from "./order-note-field";
import { DineInHeader } from "./dine-in-header";
import { DineInActions } from "./dine-in-actions";
import { summaryDeductions, checkHasDiscounts, itemDiscounts, itemDiscountVnd } from "@/lib/discounts";
import { estimateDiscounts } from "../lib/discounts";
import {
  formatManualDiscountSummary,
  isCheckDiscountsLocked,
  resolveBillDiscountTarget,
  strandedDraftDiscount,
} from "../lib/manual-discount";
import { StrandedDraftDiscountRow } from "./stranded-draft-discount-row";
import { listLiveChecks } from "../lib/phase";
import { calculateDraftSubtotal } from "../lib/pricing";
import type { DineInStatus, ServiceMode } from "../lib/dine-in";
import {
  cancelActionFor,
  selectCancellableQueuedUnits,
  type CancelSurface,
} from "../lib/session-actions";

export interface DineInPanelProps {
  session: SalesServiceSessionResponse;
  status: DineInStatus;
  isShiftOpen: boolean;
  sendError: string | null;
  isSending: boolean;
  isClosing: boolean;
  /** The sellable menu; undefined until it has loaded. */
  menu?: CatalogSellableCategoryResponse[];
  /** True while a draft edit mutation is in flight, dimming the last estimate. */
  isEstimatePending?: boolean;
  onEditItem: (item: SalesDraftItemResponse) => void;
  onQuantityChange: (itemId: string, nextQty: number) => void;
  onRemoveItem: (itemId: string) => void;
  onEditItemDiscount?: (item: SalesDraftItemResponse) => void;
  onRemoveItemDiscount?: (itemId: string) => void;
  onEditCommittedItemDiscount?: (committedItemId: string, current: SalesManualDiscountResponse | null) => void;
  onRemoveCommittedItemDiscount?: (committedItemId: string) => void;
  onEditBillDiscount?: () => void;
  onRemoveBillDiscount?: () => void;
  onRemoveDraftBillDiscount?: () => void;
  onSaveOrderNote?: (note: string) => void | Promise<void>;
  isOrderNotePending?: boolean;
  orderNoteError?: string | null;
  onSend: () => void;
  onCollect: () => void;
  onClose: () => void;
  onLeave: () => void;
  onChangeTables: () => void;
  onMerge: () => void;
  mode: ServiceMode;
  onModeChange: (mode: ServiceMode) => void;
  modeLocked: boolean;
  modeDisabled?: boolean;
  /** Đơn mới: leave this order in Đơn chờ and start an empty one. */
  onNewOrder: () => void;
  /** Asks to cancel from a surface; the caller confirms and runs the command. */
  onRequestCancel?: (surface: CancelSurface) => void;
  /** A committed round is stuck unsent after a failed send (canWithdrawRound). */
  canWithdraw?: boolean;
  /** Asks to withdraw the stuck round; the caller asks why and runs the command. */
  onWithdrawRound?: () => void;
  canPrintKitchen?: boolean;
  canPrintLabels?: boolean;
  splitByStation?: boolean;
  stationOrder?: readonly string[];
  onReprintKitchen?: (orderId: string, stationFilter: string | null) => void;
  onReprintLabels?: (orderId: string) => void;
  onRequestCancelUnit?: (unit: SalesPreparationUnitResponse) => void;
  onPrintPreCheck?: () => void;
  onPrintReceipt?: () => void;
  receiptPrinted?: boolean;
  className?: string;
}

/**
 * The seated party's bill: the round being drafted, then what the bar already
 * has, then what is owed. Committed amounts are the server's frozen snapshot;
 * only the drafted round is priced locally, for display.
 */
export function DineInPanel(props: DineInPanelProps) {
  const { session, status, className } = props;
  const draftItems = status.hasEditableDraft ? (session.draft?.items ?? []) : [];
  const checks = listLiveChecks(session);
  const hasSettledCheck = checks.some(
    (c) =>
      c.state === "SETTLED" ||
      ((c.balance_vnd ?? 0) === 0 && (c.payments ?? []).some((p) => !p.void)),
  );
  // Only what the kitchen actually has; a committed-but-unsubmitted round
  // (submit failed, or hasn't run yet) is not "Đã gửi bếp" yet.
  const allocations = checks.flatMap((c) =>
    (c.allocations ?? []).filter((a) => a.submitted).map((allocation) => ({ check: c, allocation })),
  );
  const owed = checks.reduce((sum, c) => sum + (c.balance_vnd ?? 0), 0);
  const totalBaseCharge = checks.reduce((sum, c) => sum + (c.base_charge_vnd ?? c.charge_vnd ?? 0), 0);
  const totalCharge = checks.reduce((sum, c) => sum + (c.charge_vnd ?? 0), 0);
  const totalApplied = checks.reduce((sum, c) => sum + (c.total_applied_vnd ?? 0), 0);
  const deductions = summaryDeductions(checks);
  const hasAnyCheckDiscounts = checks.some((c) => checkHasDiscounts(c));

  const draftEstimate = draftItems.length > 0 ? session.draft?.estimate : null;
  const estDiscounts = estimateDiscounts(draftEstimate);
  const draftSubtotalVnd = draftEstimate?.draft_subtotal_vnd ?? calculateDraftSubtotal(draftItems);
  const addedChargeVnd = draftEstimate?.added_charge_vnd ?? draftSubtotalVnd;
  const checkChargeVnd = draftEstimate?.check_charge_vnd ?? addedChargeVnd;
  const hasExistingCheckCharge = draftEstimate != null && checkChargeVnd !== addedChargeVnd;
  const showDraftEstimate = draftEstimate != null && (estDiscounts.length > 0 || hasExistingCheckCharge);
  const estimateDimClass = props.isEstimatePending ? " opacity-50" : "";
  // Before the first round there is no bill yet, so a zero balance would read
  // as "nothing to pay"; show what the draft is expected to cost instead.
  const nothingBilledYet = draftItems.length > 0 && totalBaseCharge === 0 && totalApplied === 0;
  const billTarget = resolveBillDiscountTarget(session);
  const strandedDiscount = strandedDraftDiscount(session);
  const showBillDiscountControl =
    Boolean(props.onEditBillDiscount) &&
    (billTarget.kind === "CHECK" ||
      (billTarget.kind === "DRAFT" && (draftItems.length > 0 || Boolean(billTarget.current))));
  const billManualDiscount =
    billTarget.kind === "CHECK" || billTarget.kind === "DRAFT" ? billTarget.current : null;
  const { done, total } = status.progress;
  const clearDraftAction = cancelActionFor(session, "draft");
  const submittedOrders = (session.orders ?? []).filter((o) => Boolean(o.id));
  const cancellableUnits = selectCancellableQueuedUnits(session);
  const showReprintControls =
    submittedOrders.length > 0 &&
    ((props.canPrintKitchen && Boolean(props.onReprintKitchen)) ||
      (props.canPrintLabels && Boolean(props.onReprintLabels)));

  return (
    <aside className={`flex flex-col bg-card overflow-hidden select-none ${className ?? ""}`}>
      <DineInHeader
        session={session}
        mode={props.mode}
        onModeChange={props.onModeChange}
        modeLocked={props.modeLocked}
        modeDisabled={props.modeDisabled}
        onChangeTables={props.onChangeTables}
        onMerge={props.onMerge}
        onNewOrder={props.onNewOrder}
      />

      <div className="flex-1 overflow-y-auto p-4 space-y-4 bg-muted/10">
        {props.onSaveOrderNote && (
          <OrderNoteField
            key={session.id ?? "dine-in-note"}
            note={session.order_note}
            onSave={props.onSaveOrderNote}
            isPending={props.isOrderNotePending}
            disabled={!props.isShiftOpen}
            error={props.orderNoteError}
          />
        )}

        <section className="space-y-2">
          <div className="flex items-center justify-between">
            <h3 className="text-2xs font-bold uppercase tracking-wider text-muted-foreground">Lượt đang gọi</h3>
            {clearDraftAction === "clear-draft" && (
              <button
                type="button"
                onClick={() => props.onRequestCancel?.("draft")}
                disabled={!props.isShiftOpen}
                className="h-10 min-h-[40px] px-2.5 rounded-xl text-xs font-semibold text-destructive hover:bg-destructive-soft disabled:opacity-50 disabled:cursor-not-allowed flex items-center gap-1.5"
              >
                <Trash2 className="h-4 w-4" />
                <span>Hủy đơn</span>
              </button>
            )}
          </div>
          {!status.canOrder && (
            <p className="rounded-xl bg-warning-soft text-warning px-3 py-2 text-xs font-semibold">
              Gửi bếp lượt trước để gọi thêm
            </p>
          )}
          {draftItems.length > 0 ? (
            draftItems.map((item) => (
              <DraftItemRow
                key={item.id}
                item={item}
                estimateItems={session?.draft?.estimate?.items}
                menu={props.menu}
                onEdit={props.onEditItem}
                onQuantityChange={props.onQuantityChange}
                onRemove={props.onRemoveItem}
                onEditDiscount={props.onEditItemDiscount}
                onRemoveDiscount={props.onRemoveItemDiscount}
                disabled={!props.isShiftOpen}
              />
            ))
          ) : (
            status.canOrder && <p className="text-xs text-muted-foreground">Chọn món để bắt đầu lượt mới</p>
          )}
          {draftItems.length > 0 &&
            (showDraftEstimate ? (
              <div
                aria-busy={props.isEstimatePending || undefined}
                className={`rounded-xl border border-border bg-card p-3 space-y-1 transition-opacity${estimateDimClass}`}
              >
                <div className="flex items-center justify-between text-xs text-muted-foreground">
                  <span>Tạm tính</span>
                  <span className="font-mono tabular-nums font-semibold text-foreground">
                    {formatVND(draftSubtotalVnd)}
                  </span>
                </div>
                <DiscountLines lines={estDiscounts} />
                <div className="flex items-baseline justify-between pt-1 border-t border-border/50 text-xs">
                  <span className="font-bold text-foreground">Dự kiến phải trả</span>
                  <span className="font-mono font-bold text-success tabular-nums">
                    {formatVND(addedChargeVnd)}
                  </span>
                </div>
                {hasExistingCheckCharge && (
                  <div className="flex items-baseline justify-between text-xs text-muted-foreground">
                    <span>Bill sau khi thêm món</span>
                    <span className="font-mono font-semibold text-foreground tabular-nums">
                      {formatVND(checkChargeVnd)}
                    </span>
                  </div>
                )}
              </div>
            ) : (
              <p className={`text-right font-mono text-xs text-muted-foreground transition-opacity${estimateDimClass}`}>
                {`Tạm tính ${formatVND(draftSubtotalVnd)}`}
              </p>
            ))}
        </section>

        {allocations.length > 0 && (
          <section className="space-y-2">
            <div className="flex items-center justify-between">
              <h3 className="text-2xs font-bold uppercase tracking-wider text-muted-foreground">Đã gửi bếp</h3>
              {total > 0 && <span className="font-mono text-2xs tabular-nums text-muted-foreground">{`${done}/${total} món xong`}</span>}
            </div>
            {allocations.map(({ check, allocation: a }) => {
              const canEditCheckItem =
                !isCheckDiscountsLocked(check) &&
                Boolean(props.onEditCommittedItemDiscount) &&
                Boolean(a.committed_item_id);
              return (
                <div key={a.id} className="rounded-xl border border-border bg-card p-3 space-y-0.5">
                  <div className="flex items-start justify-between gap-2">
                    <span className="text-sm font-semibold">{`${a.allocated_quantity ?? 0} × ${a.name ?? ""}`}</span>
                    <LinePrice menuVnd={a.amount_vnd ?? 0} discountVnd={itemDiscountVnd(check, a.id ?? "")} className="text-sm" />
                  </div>
                  <DiscountLines lines={itemDiscounts(check, a.id ?? "")} className="pl-2 pt-0.5 space-y-0.5" />
                  {canEditCheckItem && (
                    <div className="flex items-center gap-1.5 pl-2 pt-0.5 text-2xs">
                      <span className="text-muted-foreground">
                        {a.manual_discount
                          ? `Giảm tay ${formatManualDiscountSummary(a.manual_discount)}`
                          : "Giảm tay"}
                      </span>
                      {a.manual_discount ? (
                        <>
                          <button
                            type="button"
                            disabled={!props.isShiftOpen}
                            onClick={() =>
                              props.onEditCommittedItemDiscount?.(
                                a.committed_item_id!,
                                a.manual_discount ?? null,
                              )
                            }
                            className="font-semibold text-primary hover:underline disabled:opacity-50"
                          >
                            sửa
                          </button>
                          {props.onRemoveCommittedItemDiscount && (
                            <button
                              type="button"
                              disabled={!props.isShiftOpen}
                              onClick={() => props.onRemoveCommittedItemDiscount?.(a.committed_item_id!)}
                              className="font-semibold text-destructive hover:underline disabled:opacity-50"
                            >
                              bỏ
                            </button>
                          )}
                        </>
                      ) : (
                        <button
                          type="button"
                          disabled={!props.isShiftOpen}
                          onClick={() => props.onEditCommittedItemDiscount?.(a.committed_item_id!, null)}
                          className="font-semibold text-primary hover:underline disabled:opacity-50"
                        >
                          + Giảm giá
                        </button>
                      )}
                    </div>
                  )}
                </div>
              );
            })}

            {showReprintControls && (
              <div className="space-y-1.5 pt-1">
                {submittedOrders.map((order, index) => {
                  const orderId = order.id!;
                  const stations = props.splitByStation
                    ? listOrderStations(session, orderId, props.stationOrder)
                    : [];
                  return (
                    <div
                      key={orderId}
                      className="flex flex-wrap items-center justify-between gap-1.5 rounded-xl border border-border/70 bg-card/70 px-3 py-2"
                    >
                      <span className="text-2xs font-semibold text-muted-foreground">
                        {`Lượt ${index + 1}${order.submitted_at ? ` · ${formatTimeHHMM(order.submitted_at)}` : ""}`}
                      </span>
                      <div className="flex flex-wrap items-center gap-1.5">
                        {props.canPrintKitchen && props.onReprintKitchen && (
                          <PrintActionMenu
                            label="In lại phiếu bếp"
                            size="xs"
                            stations={stations}
                            splitByStation={props.splitByStation === true}
                            onPrint={(stationFilter) =>
                              props.onReprintKitchen?.(orderId, stationFilter)
                            }
                          />
                        )}
                        {props.canPrintLabels && props.onReprintLabels && (
                          <button
                            type="button"
                            onClick={() => props.onReprintLabels?.(orderId)}
                            className="inline-flex h-8 items-center gap-1 rounded-lg border border-border bg-card px-2.5 text-2xs font-semibold text-foreground hover:bg-muted transition cursor-pointer"
                          >
                            <Tag aria-hidden className="h-3.5 w-3.5" />
                            <span>In lại tem</span>
                          </button>
                        )}
                      </div>
                    </div>
                  );
                })}
              </div>
            )}

            {props.isShiftOpen && props.onRequestCancelUnit && cancellableUnits.length > 0 && (
              <CancellableUnitsList
                units={cancellableUnits}
                onRequestCancelUnit={props.onRequestCancelUnit}
              />
            )}
          </section>
        )}
      </div>

      {status.hasMultipleOpenChecks && (
        <div role="alert" className="mx-4 mb-2 flex items-start gap-2 rounded-xl border border-destructive/30 bg-destructive-soft text-destructive px-3 py-2.5 text-xs font-semibold">
          <AlertTriangle className="h-4 w-4 shrink-0 mt-0.5" />
          <span>Phiên này có nhiều hóa đơn đang mở. Chức năng tách hóa đơn chưa hỗ trợ ở phiên bản này, vui lòng báo quản lý.</span>
        </div>
      )}
      {props.sendError && (
        <div role="alert" className="mx-4 mb-2 flex items-start gap-2 rounded-xl bg-warning-soft text-warning px-3 py-2.5 text-xs font-semibold">
          <AlertCircle className="h-4 w-4 shrink-0 mt-0.5" />
          <span>{`Chưa gửi được bếp. ${props.sendError}`}</span>
        </div>
      )}
      {props.canWithdraw && (
        <button
          type="button"
          onClick={props.onWithdrawRound}
          disabled={!props.isShiftOpen}
          className="mx-4 mb-2 min-h-[48px] h-12 rounded-xl border border-destructive/40 bg-card text-sm font-bold text-destructive hover:bg-destructive-soft disabled:opacity-50 disabled:cursor-not-allowed select-none active:scale-[0.98] transition"
        >
          Bỏ đợt chưa gửi bếp
        </button>
      )}

      <div className="border-t border-border bg-card p-4 space-y-1.5 shrink-0">
        {strandedDiscount && (
          <StrandedDraftDiscountRow
            discount={strandedDiscount}
            disabled={!props.isShiftOpen}
            onRemove={props.onRemoveDraftBillDiscount}
          />
        )}
        {showBillDiscountControl && (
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
                    disabled={!props.isShiftOpen}
                    onClick={() => props.onEditBillDiscount?.()}
                    className="font-semibold text-primary hover:underline disabled:opacity-50"
                  >
                    sửa
                  </button>
                  {props.onRemoveBillDiscount && (
                    <button
                      type="button"
                      disabled={!props.isShiftOpen}
                      onClick={() => props.onRemoveBillDiscount?.()}
                      className="font-semibold text-destructive hover:underline disabled:opacity-50"
                    >
                      bỏ
                    </button>
                  )}
                </>
              ) : (
                <button
                  type="button"
                  disabled={!props.isShiftOpen}
                  onClick={() => props.onEditBillDiscount?.()}
                  className="font-semibold text-primary hover:underline disabled:opacity-50"
                >
                  + Giảm giá
                </button>
              )}
            </span>
          </div>
        )}
        {hasAnyCheckDiscounts ? (
          <>
            <div className="flex items-baseline justify-between text-xs text-muted-foreground">
              <span>Tạm tính</span>
              <span className="font-mono font-semibold text-foreground tabular-nums">
                {formatVND(totalBaseCharge)}
              </span>
            </div>
            <DiscountLines lines={deductions} />
            <div className="flex items-baseline justify-between pt-1 border-t border-border/50">
              <span className="text-sm font-bold">Phải trả</span>
              <span className={`font-mono text-2xl font-bold tabular-nums ${owed > 0 ? "text-warning" : "text-foreground"}`}>
                {formatVND(totalApplied > 0 ? totalCharge : owed)}
              </span>
            </div>
            {totalApplied > 0 && (
              <div className="flex items-baseline justify-between text-xs text-muted-foreground">
                <span>Còn phải thu</span>
                <span className={`font-mono font-bold tabular-nums ${owed > 0 ? "text-warning" : "text-foreground"}`}>
                  {formatVND(owed)}
                </span>
              </div>
            )}
          </>
        ) : nothingBilledYet ? (
          <div className={`flex items-baseline justify-between transition-opacity${estimateDimClass}`}>
            <span className="text-sm font-bold">Dự kiến phải trả</span>
            <span className="font-mono text-2xl font-bold tabular-nums text-success">{formatVND(addedChargeVnd)}</span>
          </div>
        ) : (
          <div className="flex items-baseline justify-between">
            <span className="text-sm font-bold">Còn phải thu</span>
            <span className={`font-mono text-2xl font-bold tabular-nums ${owed > 0 ? "text-warning" : "text-foreground"}`}>{formatVND(owed)}</span>
          </div>
        )}
      </div>

      <DineInActions
        status={status}
        isShiftOpen={props.isShiftOpen}
        isSending={props.isSending}
        isClosing={props.isClosing}
        onSend={props.onSend}
        onCollect={props.onCollect}
        onClose={props.onClose}
        onLeave={props.onLeave}
        hasTables={(session.tables?.length ?? 0) > 0}
        cancelAction={cancelActionFor(session, "dine-in-panel")}
        onCancelAction={() => props.onRequestCancel?.("dine-in-panel")}
        onPrintPreCheck={props.onPrintPreCheck}
        onPrintReceipt={props.onPrintReceipt}
        hasSettledCheck={hasSettledCheck}
        receiptPrinted={props.receiptPrinted}
      />
    </aside>
  );
}
