import * as React from "react";
import { useNavigate } from "@tanstack/react-router";
import { Bell, CheckCircle2, FilterX, Receipt, RefreshCw, UtensilsCrossed } from "lucide-react";
import type { GuestorderStaffInboxBillRequestResponse } from "@/api/generated/models";
import { Button } from "@/components/ui/button";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import { selectPosSession } from "@/features/pos";
import { playTapChirp } from "@/lib/sound";
import { useGuestInbox, useGuestInboxActions } from "../api/use-guest-inbox";
import { filterInboxByTable, guestOrderErrorMessage } from "../lib/inbox-helpers";
import { BillCallCard } from "./bill-call-card";
import { PendingOrderCard } from "./pending-order-card";

export interface GuestInboxDrawerProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  filterTableId?: string | null;
  onClearFilter?: () => void;
}

export function GuestInboxDrawer({
  open,
  onOpenChange,
  filterTableId = null,
  onClearFilter,
}: GuestInboxDrawerProps) {
  const navigate = useNavigate();
  const inbox = useGuestInbox();
  const actions = useGuestInboxActions();
  const [nowMs, setNowMs] = React.useState(() => Date.now());

  // Refresh relative timestamps when opened and every 30s while the drawer stays open.
  React.useEffect(() => {
    if (!open) return;
    const immediate = setTimeout(() => setNowMs(Date.now()), 0);
    const timer = setInterval(() => setNowMs(Date.now()), 30_000);
    return () => {
      clearTimeout(immediate);
      clearInterval(timer);
    };
  }, [open]);

  const { pendingOrders, billRequests } = filterInboxByTable(inbox.data, filterTableId);
  const filteredTotal = pendingOrders.length + billRequests.length;

  const filteredTableName = React.useMemo(() => {
    if (!filterTableId) return null;
    const fromOrder = pendingOrders.find((o) => o.table_name)?.table_name;
    if (fromOrder) return fromOrder;
    const fromBill = billRequests.find((b) => b.table_name)?.table_name;
    return fromBill ?? null;
  }, [filterTableId, pendingOrders, billRequests]);

  const handleOpenTableCheckout = async (
    billRequest: GuestorderStaffInboxBillRequestResponse,
    requestId: string,
  ) => {
    if (!billRequest.id) return;
    await actions.acknowledgeBill(billRequest.id, requestId, billRequest.active_session_id);
    onOpenChange(false);
    if (billRequest.active_session_id) {
      selectPosSession(billRequest.active_session_id);
      void navigate({ to: "/" });
    } else {
      void navigate({ to: "/tables" });
    }
  };

  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent
        side="right"
        className="flex h-full w-full flex-col p-0 data-[side=right]:sm:max-w-lg"
      >
        <SheetHeader className="border-b border-border px-5 py-4 pr-12">
          <div className="flex items-center gap-2.5">
            <div className="flex size-9 shrink-0 items-center justify-center rounded-xl border border-warning/35 bg-warning-soft text-warning">
              <Bell className="size-4" />
            </div>
            <div className="min-w-0">
              <SheetTitle className="flex items-center gap-2 text-base font-bold text-foreground">
                <span>Yêu cầu từ bàn</span>
                <span
                  className={`inline-flex min-w-6 items-center justify-center rounded-full px-2 py-0.5 font-mono text-xs font-bold tabular-nums ${
                    inbox.totalCount > 0
                      ? "bg-warning text-warning-foreground"
                      : "bg-muted text-muted-foreground"
                  }`}
                >
                  {inbox.totalCount}
                </span>
              </SheetTitle>
              <SheetDescription className="text-xs text-muted-foreground">
                Duyệt gọi món trước khi gửi pha chế và tiếp nhận gọi thanh toán.
              </SheetDescription>
            </div>
          </div>

          {filterTableId && (
            <div className="mt-2 flex items-center justify-between gap-2 rounded-xl border border-primary/25 bg-primary-soft/60 px-3 py-2 text-xs">
              <span className="font-semibold text-foreground">
                {filteredTableName ? `Đang lọc: ${filteredTableName}` : "Đang lọc theo bàn"}
              </span>
              {onClearFilter && (
                <button
                  type="button"
                  onClick={() => {
                    playTapChirp();
                    onClearFilter();
                  }}
                  className="inline-flex items-center gap-1 rounded-full bg-card px-2.5 py-1 text-2xs font-bold text-primary border border-primary/30 hover:bg-primary-soft transition"
                >
                  <FilterX className="size-3" />
                  <span>Xem tất cả bàn</span>
                </button>
              )}
            </div>
          )}
        </SheetHeader>

        <div className="flex-1 overflow-y-auto p-4 space-y-5">
          {inbox.isLoading ? (
            <div className="space-y-3">
              <div className="h-32 rounded-2xl border border-border bg-muted/50 animate-pulse" />
              <div className="h-44 rounded-2xl border border-border bg-muted/50 animate-pulse" />
            </div>
          ) : inbox.isError ? (
            <div className="flex flex-col items-center justify-center gap-3 py-14 text-center">
              <p className="text-sm font-semibold text-destructive">
                {guestOrderErrorMessage(inbox.error)}
              </p>
              <Button
                type="button"
                variant="outline"
                onClick={() => void inbox.refetch()}
                className="min-h-[44px] rounded-xl"
              >
                <RefreshCw className="size-4" />
                <span>Thử lại</span>
              </Button>
            </div>
          ) : filteredTotal === 0 ? (
            <div className="flex flex-col items-center justify-center gap-3 py-16 text-center">
              <div className="flex size-12 items-center justify-center rounded-2xl border border-border bg-muted text-muted-foreground">
                <CheckCircle2 className="size-6" />
              </div>
              <div className="space-y-1">
                <p className="text-sm font-bold text-foreground">
                  {filterTableId
                    ? "Bàn này không còn yêu cầu chờ xử lý"
                    : "Chưa có yêu cầu nào từ bàn"}
                </p>
                <p className="text-xs text-muted-foreground">
                  Danh sách tự động cập nhật mỗi 5 giây khi khách quét mã QR tại bàn.
                </p>
              </div>
              {filterTableId && onClearFilter && inbox.totalCount > 0 && (
                <Button
                  type="button"
                  variant="outline"
                  onClick={() => {
                    playTapChirp();
                    onClearFilter();
                  }}
                  className="min-h-[44px] rounded-xl font-semibold"
                >
                  {`Xem tất cả bàn (${inbox.totalCount})`}
                </Button>
              )}
            </div>
          ) : (
            <>
              {billRequests.length > 0 && (
                <section className="space-y-2.5">
                  <div className="flex items-center justify-between px-1">
                    <div className="flex items-center gap-1.5 text-xs font-extrabold uppercase tracking-wider text-warning">
                      <Receipt className="size-4" />
                      <span>Gọi thanh toán</span>
                    </div>
                    <span className="font-mono text-xs font-bold text-muted-foreground tabular-nums">
                      {billRequests.length}
                    </span>
                  </div>
                  <div className="space-y-3">
                    {billRequests.map((req) => (
                      <BillCallCard
                        key={req.id}
                        billRequest={req}
                        nowMs={nowMs}
                        onAcknowledge={(id, requestId) =>
                          actions.acknowledgeBill(id, requestId, req.active_session_id)
                        }
                        onOpenTableCheckout={handleOpenTableCheckout}
                      />
                    ))}
                  </div>
                </section>
              )}

              {pendingOrders.length > 0 && (
                <section className="space-y-2.5">
                  <div className="flex items-center justify-between px-1">
                    <div className="flex items-center gap-1.5 text-xs font-extrabold uppercase tracking-wider text-foreground">
                      <UtensilsCrossed className="size-4 text-primary" />
                      <span>Chờ xác nhận gọi món</span>
                    </div>
                    <span className="font-mono text-xs font-bold text-muted-foreground tabular-nums">
                      {pendingOrders.length}
                    </span>
                  </div>
                  <div className="space-y-3">
                    {pendingOrders.map((order) => (
                      <PendingOrderCard
                        key={order.id}
                        order={order}
                        nowMs={nowMs}
                        onConfirm={actions.confirmOrder}
                        onReject={actions.rejectOrder}
                      />
                    ))}
                  </div>
                </section>
              )}
            </>
          )}
        </div>
      </SheetContent>
    </Sheet>
  );
}
