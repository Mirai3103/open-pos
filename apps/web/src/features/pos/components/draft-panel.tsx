import { Trash2, Banknote, QrCode } from "lucide-react";
import type {
  CatalogSellableCategoryResponse,
  SalesServiceSessionResponse,
  SalesDraftItemResponse,
} from "@/api/generated/models";
import { DiscountLines } from "./discount-lines";
import { DraftEmptyState } from "./draft-empty-state";
import { DraftItemRow } from "./draft-item-row";
import { NoShiftNotice } from "./no-shift-notice";
import { OrderNoteField } from "./order-note-field";
import { ServiceModeSwitch } from "./service-mode-switch";
import { TableButton } from "./table-button";
import type { ServiceMode } from "../lib/dine-in";
import { estimateDiscounts } from "../lib/discounts";
import {
  formatManualDiscountSummary,
  resolveBillDiscountTarget,
  strandedDraftDiscount,
} from "../lib/manual-discount";
import { StrandedDraftDiscountRow } from "./stranded-draft-discount-row";
import { usePaymentMethodStore } from "../lib/payment-method";
import { calculateDraftSubtotal } from "../lib/pricing";
import { holdsMoneyWithoutOrder, REFUND_FIRST_HINT, type CancelAction } from "../lib/session-actions";
import { formatVND } from "@/lib/utils";

interface DraftPanelProps {
  session: SalesServiceSessionResponse | null;
  isShiftOpen: boolean;
  /** The sellable menu; undefined until it has loaded. */
  menu?: CatalogSellableCategoryResponse[];
  /** True while a draft edit mutation is in flight, dimming the last estimate. */
  isEstimatePending?: boolean;
  onEditItem: (item: SalesDraftItemResponse) => void;
  onQuantityChange: (itemId: string, nextQty: number) => void;
  onRemoveItem: (itemId: string) => void;
  onEditItemDiscount?: (item: SalesDraftItemResponse) => void;
  onRemoveItemDiscount?: (itemId: string) => void;
  onEditBillDiscount?: () => void;
  onRemoveBillDiscount?: () => void;
  onRemoveDraftBillDiscount?: () => void;
  onSaveOrderNote?: (note: string) => void | Promise<void>;
  isOrderNotePending?: boolean;
  orderNoteError?: string | null;
  onCheckout: () => void;
  canCheckout: boolean;
  /** Which Hủy đơn this screen offers (cancelActionFor); null leaves it disabled. */
  cancelAction?: CancelAction;
  onCancelAction?: () => void;
  /** Lưu chờ: set this takeaway aside; the draft stays on the server. */
  onHold?: () => void;
  mode?: ServiceMode;
  onModeChange?: (mode: ServiceMode) => void;
  modeLocked?: boolean;
  modeDisabled?: boolean;
  onSelectTables?: () => void;
  disabled?: boolean;
  className?: string;
}

export function DraftPanel({
  session,
  isShiftOpen,
  menu,
  isEstimatePending = false,
  onEditItem,
  onQuantityChange,
  onRemoveItem,
  onEditItemDiscount,
  onRemoveItemDiscount,
  onEditBillDiscount,
  onRemoveBillDiscount,
  onRemoveDraftBillDiscount,
  onSaveOrderNote,
  isOrderNotePending = false,
  orderNoteError = null,
  onCheckout,
  canCheckout,
  cancelAction = null,
  onCancelAction,
  onHold,
  mode = "TAKEAWAY",
  onModeChange = () => {},
  modeLocked = false,
  modeDisabled = false,
  onSelectTables,
  disabled = false,
  className,
}: DraftPanelProps) {
  const paymentMethod = usePaymentMethodStore((s) => s.method);
  const setPaymentMethod = usePaymentMethodStore((s) => s.setMethod);
  const asideLayout = className ?? "w-full md:w-[380px] lg:w-[420px] shrink-0 border-l border-border";

  if (!isShiftOpen) {
    return (
      <aside className={`flex flex-col bg-card overflow-hidden select-none ${asideLayout}`}>
        <NoShiftNotice />
      </aside>
    );
  }

  const draftItems = session?.draft?.items ?? [];
  const strandedDiscount = strandedDraftDiscount(session);
  const billTarget = strandedDiscount ? resolveBillDiscountTarget(session) : null;
  const billManualDiscount = billTarget
    ? billTarget.kind === "CHECK"
      ? billTarget.current
      : null
    : (session?.draft?.manual_discount ?? null);
  const subtotal = calculateDraftSubtotal(draftItems);
  const estimate = draftItems.length > 0 ? session?.draft?.estimate : null;
  const estDiscounts = estimateDiscounts(estimate);
  const draftSubtotalVnd = estimate?.draft_subtotal_vnd ?? subtotal;
  const addedChargeVnd = estimate?.added_charge_vnd ?? draftSubtotalVnd;
  const checkChargeVnd = estimate?.check_charge_vnd ?? addedChargeVnd;
  const hasExistingCheckCharge = estimate != null && checkChargeVnd !== addedChargeVnd;
  const showEstimate = estimate != null && (estDiscounts.length > 0 || hasExistingCheckCharge);
  const showBillDiscountControl =
    Boolean(onEditBillDiscount) &&
    billTarget?.kind !== "LOCKED" &&
    (draftItems.length > 0 || Boolean(billManualDiscount));
  const serviceNumber = session?.service_number;
  const holdsMoney = holdsMoneyWithoutOrder(session);
  const totalQuantity = draftItems.reduce((sum, item) => sum + (item.quantity ?? 1), 0);

  return (
    <aside className={`flex flex-col bg-card overflow-hidden select-none ${asideLayout}`}>
      {/* Bill Header */}
      <div className="border-b border-border px-3 py-3 space-y-2 bg-muted/20 shrink-0">
        <ServiceModeSwitch mode={mode} onChange={onModeChange} locked={modeLocked} disabled={modeDisabled}>
          {/* Hủy đơn: ends the takeaway. A takeaway holding money cannot be abandoned, so it says to refund first. */}
          <button
            type="button"
            onClick={onCancelAction}
            disabled={cancelAction === null}
            aria-label="Hủy đơn"
            title={cancelAction === null && holdsMoney ? REFUND_FIRST_HINT : "Hủy đơn"}
            className="h-12 w-12 shrink-0 rounded-xl text-destructive border border-border bg-card hover:bg-destructive-soft disabled:text-muted-foreground disabled:opacity-45 disabled:cursor-not-allowed disabled:hover:bg-card flex items-center justify-center outline-none focus-visible:ring-2 focus-visible:ring-ring"
          >
            <Trash2 className="h-4 w-4" />
          </button>
        </ServiceModeSwitch>
        {mode === "DINE_IN" ? (
          <div className="flex items-center justify-between gap-2">
            <TableButton session={session} onClick={onSelectTables ?? (() => {})} />
            <span className="truncate text-sm font-bold text-foreground">Đơn tại chỗ</span>
          </div>
        ) : (
          <div className="flex items-center justify-between gap-2 px-1">
            <span className="truncate text-sm font-bold text-foreground">
              {serviceNumber ? `Đơn mang về #${serviceNumber}` : "Đơn mang về"}
            </span>
            <span className="shrink-0 text-xs text-muted-foreground">{`${totalQuantity} món trong đơn`}</span>
          </div>
        )}
      </div>

      {cancelAction === null && holdsMoney && (
        <p className="border-b border-border bg-warning-soft px-4 py-1.5 text-2xs font-semibold text-warning shrink-0">{REFUND_FIRST_HINT}</p>
      )}

      {session?.id && onSaveOrderNote && (
        <div className="border-b border-border bg-card px-3 py-2 shrink-0">
          <OrderNoteField
            key={session.id}
            note={session.order_note}
            onSave={onSaveOrderNote}
            isPending={isOrderNotePending}
            disabled={disabled || !isShiftOpen}
            error={orderNoteError}
          />
        </div>
      )}

      {/* Bill Items Scrollable Container */}
      <div className="flex-1 overflow-y-auto p-3 space-y-2.5 bg-muted/15">
        {draftItems.length > 0 ? (
          draftItems.map((item) => (
            <DraftItemRow
              key={item.id}
              item={item}
              estimateItems={estimate?.items}
              menu={menu}
              onEdit={onEditItem}
              onQuantityChange={onQuantityChange}
              onRemove={onRemoveItem}
              onEditDiscount={onEditItemDiscount}
              onRemoveDiscount={onRemoveItemDiscount}
              disabled={disabled}
            />
          ))
        ) : (
          <DraftEmptyState />
        )}
      </div>

      {/* Financial Summary */}
      <div
        aria-busy={isEstimatePending || undefined}
        className={`border-t border-border bg-card px-4 py-3 space-y-1 shrink-0 shadow-2xs transition-opacity${isEstimatePending ? " opacity-50" : ""}`}
      >
        <div className="flex items-center justify-between text-xs text-muted-foreground">
          <span>Tạm tính</span>
          <span className="font-mono font-semibold text-foreground">{formatVND(draftSubtotalVnd)}</span>
        </div>
        {strandedDiscount && (
          <StrandedDraftDiscountRow
            discount={strandedDiscount}
            disabled={disabled}
            onRemove={onRemoveDraftBillDiscount}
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
                    disabled={disabled}
                    onClick={() => onEditBillDiscount?.()}
                    className="font-semibold text-primary hover:underline disabled:opacity-50"
                  >
                    sửa
                  </button>
                  {onRemoveBillDiscount && (
                    <button
                      type="button"
                      disabled={disabled}
                      onClick={() => onRemoveBillDiscount()}
                      className="font-semibold text-destructive hover:underline disabled:opacity-50"
                    >
                      bỏ
                    </button>
                  )}
                </>
              ) : (
                <button
                  type="button"
                  disabled={disabled}
                  onClick={() => onEditBillDiscount?.()}
                  className="font-semibold text-primary hover:underline disabled:opacity-50"
                >
                  + Giảm giá
                </button>
              )}
            </span>
          </div>
        )}
        {showEstimate ? (
          <>
            <DiscountLines lines={estDiscounts} />
            <div className="flex items-baseline justify-between pt-1 border-t border-border/50">
              <span className="text-sm font-bold text-foreground">Dự kiến phải trả</span>
              <span className="font-mono text-2xl font-bold text-success tabular-nums">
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
          </>
        ) : (
          <div className="flex items-baseline justify-between pt-1 border-t border-border/50">
            <span className="text-sm font-bold text-foreground">Tổng cộng</span>
            <span className="font-mono text-2xl font-bold text-success tabular-nums">
              {formatVND(subtotal)}
            </span>
          </div>
        )}
      </div>

      {/* Bill Actions */}
      <div className="border-t border-border bg-muted/20 p-3 space-y-2 shrink-0">
        {/* Payment method: the tab the payment dialog opens on */}
        <div className="grid grid-cols-2 gap-1.5 p-1 bg-muted rounded-xl border border-border">
          {(["CASH", "MANUAL_QR"] as const).map((m) => (
            <button
              key={m}
              type="button"
              aria-pressed={paymentMethod === m}
              onClick={() => setPaymentMethod(m)}
              className={`min-h-[44px] px-3 rounded-lg text-xs flex items-center justify-center gap-1.5 ${
                paymentMethod === m ? "font-bold bg-card text-foreground shadow-2xs" : "font-medium text-muted-foreground"
              }`}
            >
              {m === "CASH" ? <Banknote className="h-3.5 w-3.5 text-primary" /> : <QrCode className="h-3.5 w-3.5" />}
              <span>{m === "CASH" ? "Tiền mặt" : "VietQR"}</span>
            </button>
          ))}
        </div>

        <div className="flex gap-2">
          <button
            type="button"
            onClick={onHold}
            disabled={!onHold || draftItems.length === 0}
            className="min-h-[52px] shrink-0 rounded-xl border border-border bg-card px-4 text-sm font-bold text-foreground hover:bg-muted disabled:opacity-45 disabled:cursor-not-allowed select-none active:scale-[0.98] transition"
          >
            Lưu chờ
          </button>
          <button
            type="button"
            onClick={onCheckout}
            disabled={!canCheckout}
            className="min-h-[52px] flex-1 rounded-xl bg-primary hover:bg-primary-hover text-sm font-bold text-primary-foreground shadow-xs disabled:bg-muted disabled:text-muted-foreground disabled:shadow-none disabled:cursor-not-allowed flex items-center justify-center select-none active:scale-[0.98] transition"
          >
            <span>Thanh toán (F9)</span>
          </button>
        </div>
      </div>
    </aside>
  );
}
