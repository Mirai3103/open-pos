import * as React from "react";
import { Bell, BellRing, Volume2, VolumeX } from "lucide-react";
import { useGuestInbox, useGuestInboxDrawerStore } from "@/features/guest-orders/api/use-guest-inbox";
import { GuestInboxDrawer } from "@/features/guest-orders/components/guest-inbox-drawer";
import { PendingOrdersHeaderButton } from "@/features/pos";
import { useSound, playTapChirp } from "@/lib/sound";
import { HeaderClock } from "./header-clock";
import { ShiftStatusBadge } from "./shift-status-badge";

/** The right-hand controls of the sales header and the Quản lý header. Mount one at a time: it owns the inbox chime. */
export function ShellControls({ showShift, showPendingOrders }: { showShift: boolean; showPendingOrders: boolean }) {
  const { enabled: soundEnabled, toggle: toggleSound } = useSound();
  const guestInbox = useGuestInbox({ enableChime: true });
  const inboxDrawerOpen = useGuestInboxDrawerStore((s) => s.open);
  const inboxFilterTableId = useGuestInboxDrawerStore((s) => s.filterTableId);
  const openInboxDrawer = useGuestInboxDrawerStore((s) => s.openDrawer);
  const setInboxDrawerOpen = useGuestInboxDrawerStore((s) => s.setOpen);
  const clearInboxFilter = useGuestInboxDrawerStore((s) => s.clearFilter);

  React.useEffect(() => {
    if (!guestInbox.enabled && inboxDrawerOpen) {
      setInboxDrawerOpen(false);
    }
  }, [guestInbox.enabled, inboxDrawerOpen, setInboxDrawerOpen]);

  return (
    <>
      {showShift && <ShiftStatusBadge />}

      {/* Guest QR Table Orders Inbox Pill */}
      {guestInbox.enabled && (
        <button
          type="button"
          onClick={() => {
            playTapChirp();
            openInboxDrawer(null);
          }}
          className={`flex h-11 min-h-[44px] cursor-pointer items-center gap-2 rounded-xl border px-3 text-sm font-semibold transition select-none active:scale-95 focus-visible:outline-none focus-visible:ring-2 pointer-coarse:h-12 pointer-coarse:min-h-[48px] ${
            guestInbox.totalCount > 0
              ? "border-warning/40 bg-warning-soft text-warning hover:bg-warning-soft/80 focus-visible:ring-warning"
              : "border-border bg-muted/70 text-muted-foreground hover:bg-muted hover:text-foreground focus-visible:ring-muted-foreground"
          }`}
          aria-label={
            guestInbox.totalCount > 0
              ? `Yêu cầu từ bàn (${guestInbox.totalCount} chờ xử lý)`
              : "Yêu cầu từ bàn"
          }
        >
          {guestInbox.totalCount > 0 ? (
            <BellRing className="size-4 shrink-0" />
          ) : (
            <Bell className="size-4 shrink-0" />
          )}
          <span className="sr-only min-[1366px]:not-sr-only">Từ bàn</span>
          {guestInbox.totalCount > 0 && (
            <span className="inline-flex min-w-5 items-center justify-center rounded-full bg-warning px-1.5 py-0.5 font-mono text-2xs font-bold leading-none text-warning-foreground tabular-nums">
              {guestInbox.totalCount}
            </span>
          )}
        </button>
      )}

      {showPendingOrders && <PendingOrdersHeaderButton />}

      {/* Real-time Digital Clock */}
      <HeaderClock />

      {/* Sound Feedback Toggle */}
      <button
        type="button"
        onClick={toggleSound}
        className={`flex h-11 w-11 min-h-[44px] min-w-[44px] cursor-pointer items-center justify-center rounded-xl border transition select-none active:scale-95 focus-visible:outline-none focus-visible:ring-2 pointer-coarse:h-12 pointer-coarse:w-12 pointer-coarse:min-h-[48px] pointer-coarse:min-w-[48px] ${
          soundEnabled
            ? "border-primary/30 bg-primary-soft text-primary hover:bg-primary-soft/80 focus-visible:ring-ring"
            : "border-border bg-muted text-muted-foreground hover:bg-muted/80 focus-visible:ring-muted-foreground"
        }`}
        title={soundEnabled ? "Âm thanh phản hồi: Đang bật (Nhấn để tắt)" : "Âm thanh phản hồi: Đang tắt (Nhấn để bật)"}
        aria-label="Bật/tắt âm thanh"
        aria-pressed={soundEnabled}
      >
        {soundEnabled ? <Volume2 className="size-4" /> : <VolumeX className="size-4" />}
      </button>
      {guestInbox.enabled && (
        <GuestInboxDrawer
          open={inboxDrawerOpen}
          onOpenChange={setInboxDrawerOpen}
          filterTableId={inboxFilterTableId}
          onClearFilter={clearInboxFilter}
        />
      )}
    </>
  );
}
