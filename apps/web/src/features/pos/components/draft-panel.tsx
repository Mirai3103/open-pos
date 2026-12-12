import { Link } from "@tanstack/react-router";
import { Receipt, Trash2, ShoppingBag, Utensils, Banknote, QrCode } from "lucide-react";
import type {
  SalesServiceSessionResponse,
  SalesDraftItemResponse,
} from "@/api/generated/models";
import { DraftEmptyState } from "./draft-empty-state";
import { DraftItemRow } from "./draft-item-row";
import { NoShiftNotice } from "./no-shift-notice";
import { usePaymentMethodStore } from "../lib/payment-method";
import { calculateDraftSubtotal } from "../lib/pricing";
import { holdsMoneyWithoutOrder, REFUND_FIRST_HINT, type CancelAction } from "../lib/session-actions";
import { formatVND } from "@/lib/utils";

interface DraftPanelProps {
  session: SalesServiceSessionResponse | null;
  isShiftOpen: boolean;
  onEditItem: (item: SalesDraftItemResponse) => void;
  onQuantityChange: (itemId: string, nextQty: number) => void;
  onRemoveItem: (itemId: string) => void;
  onCheckout: () => void;
  canCheckout: boolean;
  /** Which Hủy đơn this screen offers (cancelActionFor); null leaves it disabled. */
  cancelAction?: CancelAction;
  onCancelAction?: () => void;
  disabled?: boolean;
  className?: string;
}

export function DraftPanel({
  session,
  isShiftOpen,
  onEditItem,
  onQuantityChange,
  onRemoveItem,
  onCheckout,
  canCheckout,
  cancelAction = null,
  onCancelAction,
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
  const subtotal = calculateDraftSubtotal(draftItems);
  const serviceNumber = session?.service_number;
  const holdsMoney = holdsMoneyWithoutOrder(session);

  return (
    <aside className={`flex flex-col bg-card overflow-hidden select-none ${asideLayout}`}>
      {/* Bill Header */}
      <div className="flex items-center justify-between border-b border-border px-4 py-3 bg-muted/20 shrink-0">
        <div className="flex items-center gap-2.5">
          <div className="h-9 w-9 rounded-xl bg-primary-soft text-primary flex items-center justify-center">
            <Receipt className="h-5 w-5" />
          </div>
          <div>
            <div className="flex items-center gap-2">
              <span className="text-sm font-bold text-foreground">
                {serviceNumber ? `Đơn mang đi #${serviceNumber}` : "Đơn mang đi"}
              </span>
              <span className="rounded-md bg-info-soft text-info border border-info/30 px-2 py-0.5 text-2xs font-bold">
                Mang đi
              </span>
            </div>
            <p className="text-2xs text-muted-foreground mt-0.5">Khách mua mang về</p>
          </div>
        </div>

        {/* Hủy đơn: ends the takeaway. A takeaway holding money cannot be abandoned, so it says to refund first. */}
        <button
          type="button"
          onClick={onCancelAction}
          disabled={cancelAction === null}
          title={cancelAction === null && holdsMoney ? REFUND_FIRST_HINT : undefined}
          className="h-10 min-h-[40px] px-2.5 rounded-xl text-xs font-semibold text-destructive border border-transparent hover:bg-destructive-soft disabled:text-muted-foreground disabled:opacity-45 disabled:cursor-not-allowed disabled:hover:bg-transparent flex items-center gap-1.5"
        >
          <Trash2 className="h-4 w-4" />
          <span>Hủy đơn</span>
        </button>
      </div>

      {cancelAction === null && holdsMoney && (
        <p className="border-b border-border bg-warning-soft px-4 py-1.5 text-2xs font-semibold text-warning shrink-0">{REFUND_FIRST_HINT}</p>
      )}

      {/* Bill Items Scrollable Container */}
      <div className="flex-1 overflow-y-auto p-3.5 space-y-2.5 bg-muted/15">
        {draftItems.length > 0 ? (
          draftItems.map((item) => (
            <DraftItemRow
              key={item.id}
              item={item}
              onEdit={onEditItem}
              onQuantityChange={onQuantityChange}
              onRemove={onRemoveItem}
              disabled={disabled}
            />
          ))
        ) : (
          <DraftEmptyState />
        )}
      </div>

      {/* Financial Summary */}
      <div className="border-t border-border bg-card px-4 py-3 space-y-1 shrink-0 shadow-2xs">
        <div className="flex items-center justify-between text-xs text-muted-foreground">
          <span>Tạm tính ({draftItems.length} món)</span>
          <span className="font-mono font-semibold text-foreground">{formatVND(subtotal)}</span>
        </div>
        <div className="flex items-baseline justify-between pt-1 border-t border-border/50">
          <span className="text-sm font-bold text-foreground">Tổng cộng</span>
          <span className="font-mono text-2xl font-bold text-success tabular-nums">
            {formatVND(subtotal)}
          </span>
        </div>
      </div>

      {/* Bill Actions / Checkout Drawer */}
      <div className="border-t border-border bg-muted/20 p-3 space-y-2 shrink-0">
        {/* Mode Switcher */}
        <div className="grid grid-cols-2 gap-1.5 p-1 bg-muted rounded-xl border border-border">
          <div className="min-h-[38px] h-9.5 px-3 rounded-lg font-bold text-xs bg-foreground text-background flex items-center justify-center gap-1.5 shadow-xs">
            <ShoppingBag className="h-3.5 w-3.5" />
            <span>Mang đi</span>
          </div>
          <Link
            to="/tables"
            className="min-h-[38px] h-9.5 px-3 rounded-lg font-medium text-xs text-foreground hover:bg-card flex items-center justify-center gap-1.5"
          >
            <Utensils className="h-3.5 w-3.5" />
            <span>Tại bàn</span>
          </Link>
        </div>

        {/* Payment method: the tab the payment dialog opens on */}
        <div className="grid grid-cols-2 gap-1.5 p-1 bg-muted rounded-xl border border-border">
          {(["CASH", "MANUAL_QR"] as const).map((m) => (
            <button
              key={m}
              type="button"
              aria-pressed={paymentMethod === m}
              onClick={() => setPaymentMethod(m)}
              className={`min-h-[38px] h-9.5 px-3 rounded-lg text-xs flex items-center justify-center gap-1.5 ${
                paymentMethod === m ? "font-bold bg-card text-foreground shadow-2xs" : "font-medium text-muted-foreground"
              }`}
            >
              {m === "CASH" ? <Banknote className="h-3.5 w-3.5 text-primary" /> : <QrCode className="h-3.5 w-3.5" />}
              <span>{m === "CASH" ? "Tiền mặt" : "VietQR"}</span>
            </button>
          ))}
        </div>

        {/* Checkout */}
        <button
          type="button"
          onClick={onCheckout}
          disabled={!canCheckout}
          className="min-h-[52px] h-13 w-full rounded-xl bg-primary hover:bg-primary-hover text-sm font-bold text-primary-foreground shadow-xs disabled:bg-muted disabled:text-muted-foreground disabled:shadow-none disabled:cursor-not-allowed flex items-center justify-center select-none active:scale-[0.98] transition"
        >
          <span>Thanh toán (F9)</span>
        </button>
      </div>
    </aside>
  );
}
