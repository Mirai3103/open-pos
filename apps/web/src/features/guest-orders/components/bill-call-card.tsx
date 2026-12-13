import * as React from "react";
import { AlertCircle, ArrowRight, CheckCheck, Clock, Loader2, Receipt } from "lucide-react";
import type { GuestorderStaffInboxBillRequestResponse } from "@/api/generated/models";
import { Button } from "@/components/ui/button";
import { newRequestId } from "@/lib/command";
import { playErrorBuzz, playSuccessChirp } from "@/lib/sound";
import { formatVND } from "@/lib/utils";
import { formatWaitingDurationVi, guestOrderErrorMessage } from "../lib/inbox-helpers";

export interface BillCallCardProps {
  billRequest: GuestorderStaffInboxBillRequestResponse;
  nowMs: number;
  onAcknowledge: (billRequestId: string, requestId: string) => Promise<unknown>;
  onOpenTableCheckout: (
    billRequest: GuestorderStaffInboxBillRequestResponse,
    requestId: string,
  ) => Promise<unknown>;
}

export function BillCallCard({
  billRequest,
  nowMs,
  onAcknowledge,
  onOpenTableCheckout,
}: BillCallCardProps) {
  const [busyAction, setBusyAction] = React.useState<"checkout" | "ack" | null>(null);
  const [error, setError] = React.useState<string | null>(null);
  const requestIdRef = React.useRef<string | null>(null);

  const getStableRequestId = () => {
    if (!requestIdRef.current) {
      requestIdRef.current = newRequestId();
    }
    return requestIdRef.current;
  };

  const handleOpenCheckout = async () => {
    if (!billRequest.id || busyAction) return;
    setError(null);
    setBusyAction("checkout");
    try {
      await onOpenTableCheckout(billRequest, getStableRequestId());
      playSuccessChirp();
    } catch (err) {
      playErrorBuzz();
      setError(guestOrderErrorMessage(err));
    } finally {
      setBusyAction(null);
    }
  };

  const handleAcknowledge = async () => {
    if (!billRequest.id || busyAction) return;
    setError(null);
    setBusyAction("ack");
    try {
      await onAcknowledge(billRequest.id, getStableRequestId());
      playSuccessChirp();
    } catch (err) {
      playErrorBuzz();
      setError(guestOrderErrorMessage(err));
    } finally {
      setBusyAction(null);
    }
  };

  const waitingText = formatWaitingDurationVi(billRequest.created_at, nowMs);
  const unpaidBalance = billRequest.unpaid_balance_vnd ?? 0;

  return (
    <article className="rounded-2xl border border-warning/45 bg-warning-soft/50 p-4 shadow-card space-y-3">
      <div className="flex items-start justify-between gap-2">
        <div className="min-w-0">
          <div className="flex items-center gap-2">
            <h3 className="font-mono text-base font-bold text-foreground truncate">
              {billRequest.table_name ?? "Bàn"}
            </h3>
            <span className="inline-flex items-center gap-1 rounded-full border border-warning/40 bg-warning-soft px-2 py-0.5 text-2xs font-bold text-warning">
              <Receipt className="size-3" />
              <span>Gọi thanh toán</span>
            </span>
          </div>
          {waitingText && (
            <div className="mt-1 flex items-center gap-1 text-xs text-muted-foreground">
              <Clock className="size-3.5 shrink-0" />
              <span>{waitingText}</span>
            </div>
          )}
        </div>

        <div className="text-right shrink-0">
          <div className="text-3xs font-semibold uppercase tracking-wider text-muted-foreground">
            Còn phải thu
          </div>
          <div className="font-mono text-base font-extrabold text-foreground tabular-nums">
            {formatVND(unpaidBalance)}
          </div>
        </div>
      </div>

      {error && (
        <div
          role="alert"
          className="flex items-start gap-2 rounded-xl border border-destructive/30 bg-destructive-soft px-3 py-2 text-xs font-medium text-destructive"
        >
          <AlertCircle className="size-4 shrink-0 mt-0.5" />
          <span>{error}</span>
        </div>
      )}

      <div className="flex items-center gap-2">
        <Button
          type="button"
          disabled={!billRequest.id || busyAction !== null}
          onClick={() => void handleOpenCheckout()}
          className="flex-1 min-h-[44px] rounded-xl font-bold"
        >
          {busyAction === "checkout" ? (
            <>
              <Loader2 className="size-4 animate-spin" />
              <span>Đang mở bàn...</span>
            </>
          ) : (
            <>
              <span>Mở bàn tính tiền</span>
              <ArrowRight className="size-4" />
            </>
          )}
        </Button>

        <Button
          type="button"
          variant="outline"
          disabled={!billRequest.id || busyAction !== null}
          onClick={() => void handleAcknowledge()}
          className="min-h-[44px] rounded-xl bg-card font-semibold"
        >
          {busyAction === "ack" ? (
            <Loader2 className="size-4 animate-spin" />
          ) : (
            <>
              <CheckCheck className="size-4" />
              <span>Đã tiếp nhận</span>
            </>
          )}
        </Button>
      </div>
    </article>
  );
}
