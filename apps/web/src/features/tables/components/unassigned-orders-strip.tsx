import type { ReactElement } from "react";
import { AlertTriangle } from "lucide-react";
import type { UnassignedOrder } from "../lib/unassigned";

export interface UnassignedOrdersStripProps {
  orders: UnassignedOrder[];
  onOpen: (sessionId: string) => void;
}

function formatWait(minutes: number): string {
  return minutes < 1 ? "vừa xong" : `${minutes} phút`;
}

/**
 * Floor reminder strip for active dine-in Sessions that do not yet have a Table.
 */
export function UnassignedOrdersStrip({
  orders,
  onOpen,
}: UnassignedOrdersStripProps): ReactElement | null {
  if (orders.length === 0) return null;

  return (
    <div
      role="region"
      aria-label="Đơn tại chỗ chưa có bàn"
      className="flex flex-wrap items-center gap-2 rounded-2xl border border-warning/30 bg-warning-soft px-4 py-2.5 text-sm text-warning"
    >
      <div className="flex items-center gap-2 font-bold">
        <AlertTriangle className="h-4 w-4 shrink-0" />
        <span>{`${orders.length} đơn chưa có bàn:`}</span>
      </div>
      <div className="flex flex-wrap items-center gap-2">
        {orders.map((order) => (
          <button
            key={order.sessionId}
            type="button"
            onClick={() => onOpen(order.sessionId)}
            className="min-h-[48px] rounded-xl border border-warning/40 bg-card px-3 py-2 font-mono text-xs font-bold text-foreground hover:bg-muted outline-none focus-visible:ring-2 focus-visible:ring-ring"
          >
            {`#${order.serviceNumber} · ${formatWait(order.minutes)}`}
          </button>
        ))}
      </div>
    </div>
  );
}
