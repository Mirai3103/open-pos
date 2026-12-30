import { SessionPrintActionsBar } from "@/features/printing/components/session-print-actions-bar";
import type { SessionPrintHandle } from "@/features/printing/pos-print";
import {
  PENDING_PHASE_LABELS,
  PHASE_CHIP_TONES,
  formatAge,
  minutesSince,
  type PendingOrder,
} from "../lib/pending-orders";
import { formatVND } from "@/lib/utils";

export interface PendingOrderRowProps {
  order: PendingOrder;
  isActive: boolean;
  nowMs: number;
  onSelect: (sessionId: string) => void;
  /** Unified print handle; renders the shared Session print actions bar when provided. */
  print?: SessionPrintHandle;
}

/** Tapping a row reopens that session; the right-hand panel then offers its action. */
export function PendingOrderRow({
  order,
  isActive,
  nowMs,
  onSelect,
  print,
}: PendingOrderRowProps) {
  const showProgress = order.phase === "IN_PREPARATION" || order.phase === "READY_TO_CLOSE";
  const percent =
    order.progress.total > 0 ? Math.round((order.progress.done * 100) / order.progress.total) : 0;
  const session = order.session;

  return (
    <div
      className={`w-full rounded-xl border transition ${
        isActive ? "border-primary bg-primary-soft" : "border-border bg-card"
      }`}
    >
      <button
        type="button"
        onClick={() => onSelect(order.sessionId)}
        aria-current={isActive ? "true" : undefined}
        className={`w-full min-h-[48px] rounded-xl p-3 text-left space-y-1.5 select-none active:scale-[0.98] transition cursor-pointer ${
          isActive ? "hover:bg-primary-soft" : "hover:bg-muted"
        }`}
      >
        <div className="flex items-center justify-between gap-2">
          <span className="text-sm font-bold text-foreground truncate">
            {order.tableLabel ? `${order.tableLabel} · #${order.serviceNumber}` : `#${order.serviceNumber}`}
          </span>
          <span className={`rounded-md px-2 py-0.5 text-2xs font-bold ${PHASE_CHIP_TONES[order.phase]}`}>
            {PENDING_PHASE_LABELS[order.phase]}
          </span>
        </div>
        <div className="flex items-baseline justify-between gap-2 text-2xs text-muted-foreground">
          <span className="truncate">{order.itemSummary}</span>
          <span className="font-mono tabular-nums font-semibold text-foreground shrink-0">
            {formatVND(order.totalVnd)}
          </span>
        </div>
        {showProgress && (
          <div className="flex items-center gap-2">
            <div className="h-1.5 flex-1 rounded-full bg-muted overflow-hidden">
              <div className="h-full rounded-full bg-primary" style={{ width: `${percent}%` }} />
            </div>
            <span className="font-mono text-2xs tabular-nums text-muted-foreground">
              {`${order.progress.done}/${order.progress.total} món xong`}
            </span>
          </div>
        )}
        <p className="text-2xs text-muted-foreground">{formatAge(minutesSince(order.createdAt, nowMs))}</p>
      </button>

      {print && (
        <SessionPrintActionsBar
          session={session}
          phase={order.phase}
          print={print}
          receiptLabel="In lại hóa đơn"
          className="space-y-1.5 border-t border-border/70 px-3 py-2"
        />
      )}
    </div>
  );
}
