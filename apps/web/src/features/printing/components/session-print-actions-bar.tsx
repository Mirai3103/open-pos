import type { ReactElement } from "react";
import { Printer, Receipt, Tag } from "lucide-react";
import type { SalesServiceSessionResponse } from "@/api/generated/models";
import type { PosPhase } from "@/features/pos/lib/phase";
import { formatTimeHHMM } from "@/lib/printing/builders/kitchen-ticket";
import {
  deriveSessionPrintActions,
  listOrderStations,
  type SessionPrintHandle,
} from "../pos-print";
import { PrintActionMenu } from "./print-action-menu";

export interface SessionPrintActionsBarProps {
  session: SalesServiceSessionResponse | null | undefined;
  phase: PosPhase;
  print: SessionPrintHandle;
  /** False before the first manual print of a just-settled receipt; defaults to reprint wording. */
  receiptPrinted?: boolean;
  /** Explicit receipt button wording (e.g. Pending Orders uses "In lại hóa đơn"). */
  receiptLabel?: string;
  className?: string;
}

/**
 * One shared bar for every Session print action: per-order kitchen ticket and cup
 * label reprints, pre-check, and payment receipt reprint. Availability comes from
 * {@link deriveSessionPrintActions}; actions call the unified print handle.
 */
export function SessionPrintActionsBar({
  session,
  phase,
  print,
  receiptPrinted,
  receiptLabel,
  className,
}: SessionPrintActionsBarProps): ReactElement | null {
  const actions = deriveSessionPrintActions(session, phase, print);
  if (!session) return null;

  const submittedOrders = (session.orders ?? []).filter((order) => Boolean(order.id));
  const showOperational = actions.kitchenTicket || actions.cupLabel;
  if (!showOperational && !actions.preCheck && !actions.receipt) return null;

  const buttonClass =
    "inline-flex h-12 min-h-[48px] items-center gap-1 rounded-lg border border-border bg-card px-2.5 text-2xs font-semibold text-foreground transition hover:bg-muted cursor-pointer";
  const label =
    receiptLabel ??
    (receiptPrinted === false ? "In phiếu thanh toán" : "In lại phiếu thanh toán");

  return (
    <div className={className ?? "space-y-1.5"}>
      {showOperational &&
        submittedOrders.map((order, index) => {
          const orderId = order.id!;
          const stations = print.splitByStation
            ? listOrderStations(session, orderId, print.stationOrder)
            : [];
          return (
            <div
              key={orderId}
              className="flex flex-wrap items-center justify-between gap-1.5 rounded-xl border border-border/70 bg-card/70 px-3 py-2"
            >
              {submittedOrders.length > 1 && (
                <span className="text-2xs font-semibold text-muted-foreground">
                  {`Lượt ${index + 1}${order.submitted_at ? ` · ${formatTimeHHMM(order.submitted_at)}` : ""}`}
                </span>
              )}
              <div className="ml-auto flex flex-wrap items-center gap-1.5">
                {actions.kitchenTicket && (
                  <PrintActionMenu
                    label="In lại phiếu bếp"
                    size="xs"
                    stations={stations}
                    splitByStation={print.splitByStation}
                    onPrint={(stationFilter) => {
                      void print.printOrderKitchenTickets(session, orderId, {
                        isReprint: true,
                        stationFilter,
                      });
                    }}
                  />
                )}
                {actions.cupLabel && (
                  <button
                    type="button"
                    onClick={() => {
                      void print.printOrderCupLabels(session, orderId);
                    }}
                    className={buttonClass}
                  >
                    <Tag aria-hidden className="h-3.5 w-3.5" />
                    <span>In lại tem</span>
                  </button>
                )}
              </div>
            </div>
          );
        })}

      {(actions.preCheck || actions.receipt) && (
        <div className="flex flex-wrap items-center justify-end gap-1.5">
          {actions.preCheck && (
            <button
              type="button"
              onClick={() => {
                void print.printPreCheck(session);
              }}
              className={buttonClass}
            >
              <Receipt aria-hidden className="h-3.5 w-3.5" />
              <span>In tạm tính</span>
            </button>
          )}
          {actions.receipt && (
            <button
              type="button"
              onClick={() => {
                void print.printSessionReceipt(session, {
                  isReprint: receiptPrinted !== false,
                });
              }}
              className={buttonClass}
            >
              <Printer aria-hidden className="h-3.5 w-3.5" />
              <span>{label}</span>
            </button>
          )}
        </div>
      )}
    </div>
  );
}
