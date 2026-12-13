import {
  AlertCircle,
  BellRing,
  ChevronRight,
  MapPin,
  MoreHorizontal,
  Pencil,
  PlusCircle,
  Power,
  QrCode,
} from "lucide-react";
import * as React from "react";
import type { TableInboxBadge } from "@/features/guest-orders/lib/inbox-helpers";
import type { FloorTable } from "../lib/floor";

export interface TableCardProps {
  table: FloorTable;
  canAdminister: boolean;
  onOpen: (table: FloorTable) => void;
  onRename: (table: FloorTable) => void;
  onToggleAvailability: (table: FloorTable) => void;
  guestInboxBadge?: TableInboxBadge;
  onOpenGuestInbox?: (table: FloorTable) => void;
  onShowQr?: (table: FloorTable) => void;
}

export function TableCard({
  table,
  canAdminister,
  onOpen,
  onRename,
  onToggleAvailability,
  guestInboxBadge,
  onOpenGuestInbox,
  onShowQr,
}: TableCardProps) {
  const [isMenuOpen, setIsMenuOpen] = React.useState(false);
  const menuRef = React.useRef<HTMLDivElement | null>(null);
  const switchedOff = !table.available && table.state === "OCCUPIED";

  React.useEffect(() => {
    if (!isMenuOpen) return;
    const handlePointerDown = (event: MouseEvent) => {
      if (menuRef.current && !menuRef.current.contains(event.target as Node)) {
        setIsMenuOpen(false);
      }
    };
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") setIsMenuOpen(false);
    };
    document.addEventListener("mousedown", handlePointerDown);
    document.addEventListener("keydown", handleKeyDown);
    return () => {
      document.removeEventListener("mousedown", handlePointerDown);
      document.removeEventListener("keydown", handleKeyDown);
    };
  }, [isMenuOpen]);

  // 1. Available Table (FREE / Trống)
  if (table.state === "FREE") {
    return (
      <div className="relative rounded-2xl border-2 border-dashed border-border bg-card p-4 min-h-[175px] flex flex-col justify-between select-none shadow-2xs hover:border-success/60 hover:bg-success-soft/60 transition-all active:scale-[0.985]">
        <button
          type="button"
          onClick={() => onOpen(table)}
          className="w-full h-full flex flex-col justify-between text-left cursor-pointer rounded-2xl focus:outline-none"
        >
          <div>
            <div className="flex items-start justify-between gap-1 pr-10">
              <div className="flex items-center gap-2">
                <span className="font-mono font-bold text-base text-foreground">{table.name}</span>
              </div>
              <span className="px-2 py-0.5 rounded-full text-2xs font-semibold bg-success-soft text-success border border-success/30">
                Trống
              </span>
            </div>
            <div className="flex items-center gap-1 text-xs text-muted-foreground mt-1.5">
              <MapPin className="w-3.5 h-3.5 text-muted-foreground/70" />
              <span>Khu vực chính</span>
            </div>
          </div>

          <div className="pt-3 border-t border-border flex items-center justify-between">
            <span className="min-h-[48px] flex items-center gap-1.5 text-xs font-bold text-success">
              <PlusCircle className="w-4 h-4" />
              <span>+ Mở bàn phục vụ</span>
            </span>
            <span className="text-2xs font-mono text-muted-foreground">Sẵn sàng</span>
          </div>
        </button>

        {renderGuestInboxBar()}
        {renderAdminMenu()}
      </div>
    );
  }

  // 2. Occupied Table (Có khách / Đang ngồi)
  if (table.state === "OCCUPIED") {
    return (
      <div className="relative rounded-2xl border border-primary/30 bg-card p-4 min-h-[175px] flex flex-col justify-between select-none shadow-card hover:shadow-card-hover hover:border-primary/60 transition-all active:scale-[0.985]">
        <button
          type="button"
          onClick={() => onOpen(table)}
          className="w-full h-full flex flex-col justify-between text-left cursor-pointer rounded-2xl focus:outline-none"
        >
          <div>
            <div className="flex items-start justify-between gap-1 pr-10">
              <div className="flex items-center gap-2">
                <span className="font-mono font-bold text-base text-foreground">{table.name}</span>
              </div>
              <div className="flex items-center gap-1">
                {switchedOff && (
                  <span className="px-2 py-0.5 rounded-full text-2xs font-bold bg-warning-soft text-warning border border-warning/30 flex items-center gap-1">
                    <span className="w-1.5 h-1.5 rounded-full bg-warning animate-ping" />
                    <span>Tạm ngưng</span>
                  </span>
                )}
                <span className="px-2 py-0.5 rounded-full text-2xs font-bold bg-primary-soft text-primary border border-primary/30 flex items-center gap-1.5">
                  <span className="w-1.5 h-1.5 rounded-full bg-primary" />
                  <span>Có khách</span>
                </span>
              </div>
            </div>

            <div className="flex flex-wrap items-center gap-1.5 text-xs text-muted-foreground mt-2">
              {table.occupants.map((o) => (
                <span
                  key={o.sessionId}
                  className="rounded-md bg-muted px-2 py-0.5 font-mono text-xs font-semibold text-foreground"
                >
                  {`#${o.serviceNumber}`}
                </span>
              ))}
              {table.occupants.length > 1 && (
                <span className="px-1.5 py-0.5 rounded bg-muted text-muted-foreground text-3xs font-bold border border-border">
                  {`Ghép ${table.occupants.length} đơn`}
                </span>
              )}
            </div>
          </div>

          <div className="pt-3 border-t border-border flex items-center justify-between">
            <div className="flex flex-col">
              <span className="text-3xs text-muted-foreground uppercase font-bold tracking-wider">
                Đơn phục vụ
              </span>
              <span className="font-mono font-bold text-sm text-foreground tabular-nums">
                {table.occupants.map((o) => `#${o.serviceNumber}`).join(", ")}
              </span>
            </div>
            <span className="min-h-[48px] flex items-center text-2xs font-bold text-primary gap-1">
              <span>Thao tác</span>
              <ChevronRight className="w-4 h-4" />
            </span>
          </div>
        </button>

        {renderGuestInboxBar()}
        {renderAdminMenu()}
      </div>
    );
  }

  // 3. Unavailable Table (UNAVAILABLE / Tạm ngưng)
  return (
    <div className="relative rounded-2xl border-2 border-dashed border-border bg-muted/20 p-4 min-h-[175px] flex flex-col justify-between select-none opacity-60 transition-all">
      <button
        type="button"
        disabled
        className="w-full h-full flex flex-col justify-between text-left cursor-not-allowed rounded-2xl focus:outline-none"
      >
        <div>
          <div className="flex items-start justify-between gap-1 pr-10">
            <div className="flex items-center gap-2">
              <span className="font-mono font-bold text-base text-muted-foreground">{table.name}</span>
            </div>
            <span className="px-2 py-0.5 rounded-full text-2xs font-bold bg-muted text-muted-foreground border border-border flex items-center gap-1">
              <Power className="w-3 h-3 text-muted-foreground" />
              <span>Tạm ngưng</span>
            </span>
          </div>
          <div className="flex items-center gap-1 text-xs text-muted-foreground mt-1.5">
            <AlertCircle className="w-3.5 h-3.5 text-muted-foreground/70" />
            <span>Ngưng nhận khách</span>
          </div>
        </div>

        <div className="pt-3 border-t border-muted/50 flex items-center justify-between text-xs text-muted-foreground">
          <span className="min-h-[48px] flex items-center">Chưa sẵn sàng</span>
          <span className="text-2xs font-mono">Đóng</span>
        </div>
      </button>

      {renderGuestInboxBar()}
      {renderAdminMenu()}
    </div>
  );

  function renderGuestInboxBar() {
    if (!guestInboxBadge) return null;
    const { pendingOrders, billCallOpen } = guestInboxBadge;
    if (pendingOrders <= 0 && !billCallOpen) return null;

    return (
      <div className="mt-2 pt-2 border-t border-warning/30">
        <button
          type="button"
          onClick={() => onOpenGuestInbox?.(table)}
          className="flex w-full min-h-[36px] flex-wrap items-center gap-1.5 rounded-xl border border-warning/40 bg-warning-soft px-2.5 py-1.5 text-left text-2xs font-bold text-warning transition hover:bg-warning/15 active:scale-[0.99] focus:outline-none focus:ring-2 focus:ring-warning/30"
        >
          <BellRing className="size-3.5 shrink-0" />
          {pendingOrders > 0 && (
            <span className="rounded-full bg-warning px-1.5 py-0.5 font-mono text-3xs font-bold leading-none text-warning-foreground tabular-nums">
              {`${pendingOrders} chờ duyệt`}
            </span>
          )}
          {billCallOpen && (
            <span className="rounded-full border border-warning/40 bg-card px-1.5 py-0.5 text-3xs font-bold leading-none text-warning">
              Gọi thanh toán
            </span>
          )}
        </button>
      </div>
    );
  }

  function renderAdminMenu() {
    if (!canAdminister && !onShowQr) return null;
    const titleParts: string[] = [];
    if (onShowQr) titleParts.push("Mã QR gọi món");
    if (canAdminister) {
      titleParts.push("Đổi tên", table.available ? "Tạm ngưng" : "Mở lại");
    }

    return (
      <div ref={menuRef} className="absolute top-2 right-2">
        <button
          type="button"
          aria-label={`Tùy chọn ${table.name}`}
          aria-expanded={isMenuOpen}
          aria-haspopup="menu"
          title={titleParts.join(" / ")}
          onClick={() => setIsMenuOpen((open) => !open)}
          className="h-12 w-12 min-h-[48px] rounded-xl flex items-center justify-center text-muted-foreground hover:text-foreground hover:bg-muted/80 active:scale-[0.98] transition focus:outline-none focus:ring-2 focus:ring-primary/20"
        >
          <MoreHorizontal className="h-4 w-4" />
        </button>
        {isMenuOpen && (
          <div
            role="menu"
            className="absolute right-0 z-20 mt-1 w-48 rounded-2xl border border-border bg-card p-1.5 shadow-xl"
          >
            {onShowQr && (
              <button
                type="button"
                role="menuitem"
                onClick={() => {
                  setIsMenuOpen(false);
                  onShowQr(table);
                }}
                className="w-full min-h-[48px] px-3 rounded-xl text-left text-xs font-semibold flex items-center gap-2 hover:bg-muted transition text-foreground"
              >
                <QrCode className="h-4 w-4 text-primary" />
                <span>Mã QR gọi món</span>
              </button>
            )}
            {onShowQr && canAdminister && <div className="my-1 h-px bg-border" />}
            {canAdminister && (
              <>
                <button
                  type="button"
                  role="menuitem"
                  onClick={() => {
                    setIsMenuOpen(false);
                    onRename(table);
                  }}
                  className="w-full min-h-[48px] px-3 rounded-xl text-left text-xs font-semibold flex items-center gap-2 hover:bg-muted transition text-foreground"
                >
                  <Pencil className="h-4 w-4 text-muted-foreground" />
                  <span>Đổi tên</span>
                </button>
                <button
                  type="button"
                  role="menuitem"
                  onClick={() => {
                    setIsMenuOpen(false);
                    onToggleAvailability(table);
                  }}
                  className="w-full min-h-[48px] px-3 rounded-xl text-left text-xs font-semibold flex items-center gap-2 hover:bg-muted transition text-foreground"
                >
                  <Power className="h-4 w-4 text-muted-foreground" />
                  <span>{table.available ? "Tạm ngưng" : "Mở lại"}</span>
                </button>
              </>
            )}
          </div>
        )}
      </div>
    );
  }
}
