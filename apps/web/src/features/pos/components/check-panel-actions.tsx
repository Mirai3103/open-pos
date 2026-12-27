import type { ReactNode } from "react";
import { CheckCircle2, ChefHat, Printer, Receipt, Trash2 } from "lucide-react";
import type { PosPhase } from "../lib/phase";
import { REFUND_FIRST_HINT, type CancelAction } from "../lib/session-actions";

export interface CheckPanelActionsProps {
  phase: PosPhase;
  canCollect: boolean;
  isSubmitting: boolean;
  isClosing: boolean;
  onCollect: () => void;
  onSubmit: () => void;
  onClose: () => void;
  onNextCustomer: () => void;
  /** Hủy đơn for a takeaway whose customer walked away (cancelActionFor "check"). */
  cancelAction?: CancelAction;
  onCancelAction?: () => void;
  /** A takeaway that holds money without an Order: Hủy đơn shows disabled with a refund-first hint. */
  cancelBlocked?: boolean;
  /** Hủy đơn follows the shift like the other actions; closed shift disables it. */
  isShiftOpen?: boolean;
  onPrintPreCheck?: () => void;
  onPrintReceipt?: () => void;
}

const PRIMARY =
  "min-h-[48px] h-12 w-full rounded-xl bg-primary text-sm font-bold text-primary-foreground hover:bg-primary-hover disabled:opacity-50 disabled:cursor-not-allowed flex items-center justify-center gap-2 select-none active:scale-[0.98] transition";
const SECONDARY =
  "min-h-[48px] h-12 w-full rounded-xl border border-border bg-card text-sm font-bold text-foreground hover:bg-muted disabled:opacity-50 disabled:cursor-not-allowed flex items-center justify-center gap-2 select-none active:scale-[0.98] transition";

function CancelButton({ onClick, disabled, hint }: { onClick?: () => void; disabled: boolean; hint?: string }) {
  return (
    <>
      <button
        type="button"
        onClick={onClick}
        disabled={disabled}
        title={hint}
        className={`${SECONDARY} text-destructive disabled:opacity-50 disabled:cursor-not-allowed`}
      >
        <Trash2 className="h-4 w-4" />
        Hủy đơn
      </button>
      {hint && <p className="text-2xs text-muted-foreground text-center">{hint}</p>}
    </>
  );
}

function Bar({ children }: { children: ReactNode }) {
  return <div className="border-t border-border bg-muted/20 p-4 space-y-2.5 shrink-0">{children}</div>;
}

/**
 * One primary action per phase, labelled with the key that fires it.
 * F9 mapping lives in hooks/use-pos-hotkeys.ts and must match these labels.
 */
export function CheckPanelActions({
  phase,
  canCollect,
  isSubmitting,
  isClosing,
  onCollect,
  onSubmit,
  onClose,
  onNextCustomer,
  cancelAction = null,
  onCancelAction,
  cancelBlocked = false,
  isShiftOpen = true,
  onPrintPreCheck,
  onPrintReceipt,
}: CheckPanelActionsProps) {
  const cancel =
    cancelAction !== null ? (
      <CancelButton onClick={onCancelAction} disabled={!isShiftOpen} />
    ) : cancelBlocked ? (
      <CancelButton disabled hint={REFUND_FIRST_HINT} />
    ) : null;

  const receiptButton = onPrintReceipt ? (
    <button type="button" onClick={onPrintReceipt} className={SECONDARY}>
      <Printer className="h-4 w-4" />
      In lại phiếu thanh toán
    </button>
  ) : null;

  switch (phase) {
    case "AWAITING_PAYMENT":
      return (
        <Bar>
          <button type="button" onClick={onCollect} disabled={!canCollect} className={PRIMARY}>
            Thu tiền (F9)
          </button>
          {onPrintPreCheck && (
            <button type="button" onClick={onPrintPreCheck} disabled={!canCollect} className={SECONDARY}>
              <Receipt className="h-4 w-4" />
              In tạm tính
            </button>
          )}
          {cancel}
        </Bar>
      );
    case "AWAITING_SUBMIT":
      return (
        <Bar>
          <button type="button" onClick={onSubmit} disabled={isSubmitting} className={PRIMARY}>
            <ChefHat className="h-4 w-4" />
            {isSubmitting ? "Đang gửi bếp..." : "Gửi bếp (F9)"}
          </button>
          <button type="button" onClick={onNextCustomer} className={SECONDARY}>
            Khách tiếp theo
          </button>
          {receiptButton}
          {cancel}
        </Bar>
      );
    case "IN_PREPARATION":
      return (
        <Bar>
          <button type="button" onClick={onNextCustomer} className={SECONDARY}>
            <CheckCircle2 className="h-4 w-4" />
            Khách tiếp theo (F9)
          </button>
          <button type="button" disabled className={`${PRIMARY} flex-col gap-0`}>
            <span>Hoàn tất</span>
            <span className="text-2xs font-normal">Chờ bếp hoàn tất</span>
          </button>
          {receiptButton}
        </Bar>
      );
    case "READY_TO_CLOSE":
      return (
        <Bar>
          <button type="button" onClick={onClose} disabled={isClosing} className={PRIMARY}>
            <CheckCircle2 className="h-4 w-4" />
            {isClosing ? "Đang hoàn tất..." : "Hoàn tất (F9)"}
          </button>
          <button type="button" onClick={onNextCustomer} className={SECONDARY}>
            Khách tiếp theo
          </button>
          {receiptButton}
        </Bar>
      );
    default:
      return null;
  }
}
