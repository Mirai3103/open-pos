import { useNavigate } from "@tanstack/react-router";
import { ClipboardList, Maximize2, RefreshCw, AlertCircle } from "lucide-react";
import type { SalesServiceSessionResponse } from "@/api/generated/models";
import { Sheet, SheetContent, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import type { PendingOrder } from "../lib/pending-orders";
import { PendingOrderRow } from "./pending-order-row";

export interface PendingOrdersButtonProps {
  count: number;
  readyCount: number;
  onClick: () => void;
}

export function PendingOrdersButton({ count, readyCount, onClick }: PendingOrdersButtonProps) {
  return (
    <button
      type="button"
      onClick={onClick}
      className="h-11 min-h-[44px] shrink-0 rounded-xl border border-border bg-card px-3 text-sm font-semibold text-foreground hover:bg-muted flex items-center gap-2 select-none active:scale-[0.98] transition outline-none focus-visible:ring-2 focus-visible:ring-ring"
    >
      <ClipboardList className="h-4 w-4" />
      <span className="sr-only min-[1366px]:not-sr-only">Đơn chờ </span>
      <span>{`(${count})`}</span>
      {readyCount > 0 && (
        <span
          aria-label={`${readyCount} đơn sẵn sàng hoàn tất`}
          className="min-w-5 h-5 rounded-full bg-success px-1.5 text-2xs font-bold text-success-foreground flex items-center justify-center tabular-nums"
        >
          {readyCount}
        </span>
      )}
      <span className="text-2xs font-normal text-muted-foreground">F4</span>
    </button>
  );
}

export interface PendingOrdersListProps {
  orders: PendingOrder[];
  isLoading: boolean;
  errorMessage: string | null;
  activeSessionId: string | null;
  /** When the list was last fetched; ages are measured from it so render stays pure. */
  nowMs: number;
  onSelect: (sessionId: string) => void;
  onRetry: () => void;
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

/** The drawer body: loading, error, empty, or one row per order. */
export function PendingOrdersList({
  orders,
  isLoading,
  errorMessage,
  activeSessionId,
  nowMs,
  onSelect,
  onRetry,
  canPrintKitchen = false,
  canPrintLabels = false,
  splitByStation = false,
  stationOrder,
  onReprintKitchen,
  onReprintLabels,
  onPrintPreCheck,
  onPrintReceipt,
}: PendingOrdersListProps) {
  if (isLoading) {
    return (
      <div className="space-y-2">
        {[0, 1, 2].map((key) => (
          <div key={key} className="h-20 rounded-xl bg-muted animate-pulse" />
        ))}
      </div>
    );
  }

  if (errorMessage) {
    return (
      <div className="space-y-3">
        <div
          role="alert"
          className="flex items-start gap-2 rounded-xl border border-destructive/30 bg-destructive-soft text-destructive px-3 py-2.5 text-xs font-semibold"
        >
          <AlertCircle className="h-4 w-4 shrink-0 mt-0.5" />
          <span>{errorMessage}</span>
        </div>
        <button
          type="button"
          onClick={onRetry}
          className="min-h-[48px] w-full rounded-xl border border-border bg-card text-sm font-bold text-foreground hover:bg-muted flex items-center justify-center gap-2 select-none active:scale-[0.98] transition"
        >
          <RefreshCw className="h-4 w-4" />
          Thử lại
        </button>
      </div>
    );
  }

  if (orders.length === 0) {
    return (
      <p className="py-12 text-center text-sm text-muted-foreground">Không có đơn nào đang chờ</p>
    );
  }

  return (
    <div className="space-y-2">
      {orders.map((order) => (
        <PendingOrderRow
          key={order.sessionId}
          order={order}
          isActive={order.sessionId === activeSessionId}
          nowMs={nowMs}
          onSelect={onSelect}
          canPrintKitchen={canPrintKitchen}
          canPrintLabels={canPrintLabels}
          splitByStation={splitByStation}
          stationOrder={stationOrder}
          onReprintKitchen={onReprintKitchen}
          onReprintLabels={onReprintLabels}
          onPrintPreCheck={onPrintPreCheck}
          onPrintReceipt={onPrintReceipt}
        />
      ))}
    </div>
  );
}

export interface PendingOrdersDrawerHeaderProps {
  count: number;
  onOpenFullScreen: () => void;
}

export function PendingOrdersDrawerHeader({
  count,
  onOpenFullScreen,
}: PendingOrdersDrawerHeaderProps) {
  return (
    <SheetHeader className="flex-row items-center justify-between gap-2 border-b border-border bg-muted/20 p-4 pr-12">
      <SheetTitle className="text-base font-bold truncate">
        {`Đơn đang chờ (${count})`}
      </SheetTitle>
      <button
        type="button"
        onClick={onOpenFullScreen}
        className="inline-flex h-8 shrink-0 items-center gap-1 rounded-lg border border-border bg-card px-2.5 text-2xs font-semibold text-foreground transition hover:bg-muted active:scale-[0.98] cursor-pointer"
      >
        <Maximize2 aria-hidden className="h-3.5 w-3.5" />
        <span>Xem toàn màn hình</span>
      </button>
    </SheetHeader>
  );
}

export interface PendingOrdersDrawerProps extends PendingOrdersListProps {
  isOpen: boolean;
  onClose: () => void;
}

/**
 * Every active takeaway session. It has no action buttons of its own:
 * reopening a session hands it to the Check panel, so each action has one path.
 */
export function PendingOrdersDrawer({ isOpen, onClose, ...listProps }: PendingOrdersDrawerProps) {
  const navigate = useNavigate();
  const handleOpenFullScreen = () => {
    onClose();
    void navigate({ to: "/orders" });
  };

  return (
    <Sheet open={isOpen} onOpenChange={(open) => !open && onClose()}>
      <SheetContent side="right" className="w-full sm:max-w-sm gap-0 p-0">
        <PendingOrdersDrawerHeader
          count={listProps.orders.length}
          onOpenFullScreen={handleOpenFullScreen}
        />
        <div className="flex-1 overflow-y-auto p-3">
          <PendingOrdersList {...listProps} />
        </div>
      </SheetContent>
    </Sheet>
  );
}
