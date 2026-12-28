import { AlertTriangle } from "lucide-react";
import { Modal } from "@/components/ui/modal";
import { formatVND } from "@/lib/utils";

export interface ZeroDiscountConfirmDialogProps {
  open: boolean;
  discountAmountVnd: number;
  isPending?: boolean;
  onConfirm: () => void;
  onClose: () => void;
}

/**
 * Confirmation dialog required when a manual discount reduces a Check to 0 ₫.
 * Explicitly states the discounted amount, remaining amount due (0 ₫), and
 * that once settled at 0 ₫ the bill cannot be reopened.
 */
export function ZeroDiscountConfirmDialog({
  open,
  discountAmountVnd,
  isPending = false,
  onConfirm,
  onClose,
}: ZeroDiscountConfirmDialogProps) {
  if (!open) return null;

  return (
    <Modal
      labelledBy="zero-discount-confirm-title"
      onClose={onClose}
      dismissible={!isPending}
      overlayClassName="fixed inset-0 z-50 flex items-center justify-center bg-scrim/60 p-4 backdrop-blur-xs animate-in fade-in duration-150"
      panelClassName="flex w-full max-w-sm flex-col gap-4 rounded-2xl border border-border bg-card p-6 shadow-xl"
    >
      <div className="flex items-start gap-3">
        <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-warning-soft text-warning">
          <AlertTriangle aria-hidden className="h-5 w-5" />
        </div>
        <div className="space-y-1">
          <h2 id="zero-discount-confirm-title" className="text-base font-bold text-foreground">
            Xác nhận giảm giá về 0₫
          </h2>
          <p className="text-sm text-muted-foreground">
            Hóa đơn sẽ được giảm{" "}
            <span className="font-mono font-bold text-foreground tabular-nums">
              {formatVND(discountAmountVnd)}
            </span>
            . Số tiền còn phải thanh toán:{" "}
            <span className="font-mono font-bold text-foreground tabular-nums">
              {formatVND(0)}
            </span>
            .
          </p>
          <p className="text-sm font-semibold text-destructive">
            Sau khi tất toán ở mức 0₫, hóa đơn không thể mở lại.
          </p>
        </div>
      </div>

      <div className="grid grid-cols-2 gap-2.5 pt-1">
        <button
          type="button"
          autoFocus
          onClick={onClose}
          disabled={isPending}
          className="h-12 min-h-[48px] rounded-xl border border-border bg-card text-sm font-bold text-foreground hover:bg-muted disabled:opacity-50"
        >
          Hủy
        </button>
        <button
          type="button"
          onClick={onConfirm}
          disabled={isPending}
          className="h-12 min-h-[48px] rounded-xl bg-warning text-sm font-bold text-warning-foreground hover:opacity-90 disabled:opacity-50"
        >
          {isPending ? "Đang xử lý..." : "Xác nhận"}
        </button>
      </div>
    </Modal>
  );
}
