import { useHotkeys } from "react-hotkeys-hook";

export interface ConfirmActionDialogProps {
  open: boolean;
  title: string;
  confirmLabel: string;
  isPending: boolean;
  onConfirm: () => void;
  onClose: () => void;
}

/**
 * The one confirm every POS cancel action asks once before it runs. It only
 * asks; the caller owns what Xác nhận does, so the same dialog serves Hủy đơn,
 * Xóa món and Hủy bàn.
 */
export function ConfirmActionDialog({ open, title, confirmLabel, isPending, onConfirm, onClose }: ConfirmActionDialogProps) {
  useHotkeys(
    "escape",
    (event) => {
      event.preventDefault();
      if (!isPending) onClose();
    },
    { enabled: open, enableOnFormTags: true },
  );

  if (!open) return null;

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-scrim/60 p-4 backdrop-blur-xs animate-in fade-in duration-150">
      <div
        role="dialog"
        aria-modal="true"
        aria-labelledby="confirm-action-title"
        className="flex w-full max-w-sm flex-col gap-5 rounded-2xl border border-border bg-card p-6 shadow-xl"
      >
        <h2 id="confirm-action-title" className="text-base font-bold text-foreground">
          {title}
        </h2>
        <div className="grid grid-cols-2 gap-2.5">
          <button
            type="button"
            autoFocus
            onClick={onClose}
            disabled={isPending}
            className="min-h-[48px] h-12 rounded-xl border border-border bg-card text-sm font-bold text-foreground hover:bg-muted disabled:opacity-50 disabled:cursor-not-allowed select-none active:scale-[0.98] transition"
          >
            Giữ lại
          </button>
          <button
            type="button"
            onClick={onConfirm}
            disabled={isPending}
            className="min-h-[48px] h-12 rounded-xl bg-destructive text-sm font-bold text-destructive-foreground hover:bg-destructive/90 disabled:opacity-50 disabled:cursor-not-allowed select-none active:scale-[0.98] transition"
          >
            {isPending ? "Đang xử lý..." : confirmLabel}
          </button>
        </div>
      </div>
    </div>
  );
}
