import { Printer, Receipt, Tag } from "lucide-react";
import type { SalesServiceSessionResponse } from "@/api/generated/models";
import { PrintActionMenu } from "@/features/printing/components/print-action-menu";
import { listOrderStations } from "@/features/printing/use-operational-print";
import { formatTimeHHMM } from "@/lib/printing/builders/kitchen-ticket";
import {
  PENDING_PHASE_LABELS,
  PHASE_CHIP_TONES,
  formatAge,
  minutesSince,
  type PendingOrder,
} from "../lib/pending-orders";
import {
  hasMultipleOpenChecks,
  isPostPaymentPhase,
  listLiveChecks,
  selectOpenCheck,
} from "../lib/phase";
import { formatVND } from "@/lib/utils";

export interface PendingOrderRowProps {
  order: PendingOrder;
  isActive: boolean;
  nowMs: number;
  onSelect: (sessionId: string) => void;
  canPrintKitchen?: boolean;
  canPrintLabels?: boolean;
  splitByStation?: boolean;
  stationOrder?: readonly string[];
  onReprintKitchen?: (
    session: SalesServiceSessionResponse,
    orderId: string,
    stationFilter: string | null,
  ) => void;
  onReprintLabels?: (session: SalesServiceSessionResponse, orderId: string) => void;
  onPrintPreCheck?: (session: SalesServiceSessionResponse) => void;
  onPrintReceipt?: (session: SalesServiceSessionResponse) => void;
}

/** Tapping a row reopens that session; the right-hand panel then offers its action. */
export function PendingOrderRow({
  order,
  isActive,
  nowMs,
  onSelect,
  canPrintKitchen = false,
  canPrintLabels = false,
  splitByStation = false,
  stationOrder,
  onReprintKitchen,
  onReprintLabels,
  onPrintPreCheck,
  onPrintReceipt,
}: PendingOrderRowProps) {
  const showProgress = order.phase === "IN_PREPARATION" || order.phase === "READY_TO_CLOSE";
  const percent =
    order.progress.total > 0 ? Math.round((order.progress.done * 100) / order.progress.total) : 0;
  const session = order.session;
  const submittedOrders = (session?.orders ?? []).filter((o) => Boolean(o.id));
  const showOperationalReprint =
    Boolean(session) &&
    submittedOrders.length > 0 &&
    ((canPrintKitchen && Boolean(onReprintKitchen)) || (canPrintLabels && Boolean(onReprintLabels)));
  const openCheck = session ? selectOpenCheck(session) : null;
  const hasDraftItems =
    session?.draft?.state === "EDITABLE" && (session.draft.items?.length ?? 0) > 0;
  const hasSettledCheck = session
    ? listLiveChecks(session).some(
        (check) =>
          check.state === "SETTLED" ||
          ((check.balance_vnd ?? 0) === 0 && (check.payments ?? []).some((p) => !p.void)),
      )
    : false;
  const showPreCheck =
    Boolean(session && onPrintPreCheck) &&
    order.phase === "AWAITING_PAYMENT" &&
    Boolean(openCheck && (openCheck.balance_vnd ?? 0) > 0) &&
    !hasMultipleOpenChecks(session) &&
    !hasDraftItems;
  const showReceipt =
    Boolean(session && onPrintReceipt) &&
    isPostPaymentPhase(order.phase) &&
    hasSettledCheck;
  const showActionBar = Boolean(session) && (showOperationalReprint || showPreCheck || showReceipt);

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

      {showActionBar && session && (
        <div className="border-t border-border/70 px-3 py-2 space-y-1.5">
          {showOperationalReprint &&
            submittedOrders.map((submittedOrder, index) => {
              const orderId = submittedOrder.id!;
              const stations = splitByStation
                ? listOrderStations(session, orderId, stationOrder)
                : [];
              return (
                <div key={orderId} className="flex flex-wrap items-center justify-between gap-1.5">
                  {submittedOrders.length > 1 && (
                    <span className="text-2xs font-semibold text-muted-foreground">
                      {`Lượt ${index + 1}${submittedOrder.submitted_at ? ` · ${formatTimeHHMM(submittedOrder.submitted_at)}` : ""}`}
                    </span>
                  )}
                  <div className="flex flex-wrap items-center gap-1.5 ml-auto">
                    {canPrintKitchen && onReprintKitchen && (
                      <PrintActionMenu
                        label="In lại phiếu bếp"
                        size="xs"
                        stations={stations}
                        splitByStation={splitByStation}
                        onPrint={(stationFilter) =>
                          onReprintKitchen(session, orderId, stationFilter)
                        }
                      />
                    )}
                    {canPrintLabels && onReprintLabels && (
                      <button
                        type="button"
                        onClick={() => onReprintLabels(session, orderId)}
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
          {(showPreCheck || showReceipt) && (
            <div className="flex flex-wrap items-center justify-end gap-1.5">
              {showPreCheck && onPrintPreCheck && (
                <button
                  type="button"
                  onClick={() => onPrintPreCheck(session)}
                  className="inline-flex h-8 items-center gap-1 rounded-lg border border-border bg-card px-2.5 text-2xs font-semibold text-foreground hover:bg-muted transition cursor-pointer"
                >
                  <Receipt aria-hidden className="h-3.5 w-3.5" />
                  <span>In tạm tính</span>
                </button>
              )}
              {showReceipt && onPrintReceipt && (
                <button
                  type="button"
                  onClick={() => onPrintReceipt(session)}
                  className="inline-flex h-8 items-center gap-1 rounded-lg border border-border bg-card px-2.5 text-2xs font-semibold text-foreground hover:bg-muted transition cursor-pointer"
                >
                  <Printer aria-hidden className="h-3.5 w-3.5" />
                  <span>In lại hóa đơn</span>
                </button>
              )}
            </div>
          )}
        </div>
      )}
    </div>
  );
}
