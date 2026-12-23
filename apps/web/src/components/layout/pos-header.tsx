import * as React from "react";
import { Link, useRouterState } from "@tanstack/react-router";
import { Bell, BellRing, Menu, Volume2, VolumeX } from "lucide-react";
import { BrandLogo } from "@/components/brand/brand-logo";
import { Button } from "@/components/ui/button";
import { Sheet, SheetContent, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { HeaderClock } from "./header-clock";
import { useGuestInbox, useGuestInboxDrawerStore } from "@/features/guest-orders/api/use-guest-inbox";
import { GuestInboxDrawer } from "@/features/guest-orders/components/guest-inbox-drawer";
import { useSessionStore } from "@/stores/use-session-store";
import { PendingOrdersHeaderButton } from "@/features/pos";
import { useStoreName } from "@/features/store/api/use-store-profile";
import { useSound, playTapChirp } from "@/lib/sound";
import { visibleNavItems } from "./nav-items";
import { collapsesInactiveTabs, salesHeaderControls } from "./header-controls";
import { ShiftStatusBadge } from "./shift-status-badge";
import { UserMenu } from "./user-menu";

export function PosHeader() {
  const storeName = useStoreName();
  const routerState = useRouterState();
  const currentPath = routerState.location.pathname;
  const capabilities = useSessionStore((s) => s.capabilities);
  const { enabled: soundEnabled, toggle: toggleSound } = useSound();
  const [navOpen, setNavOpen] = React.useState(false);
  const navItems = visibleNavItems(capabilities);
  const collapseTabs = collapsesInactiveTabs(navItems.length);
  const controls = salesHeaderControls(capabilities, currentPath);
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
    <header className="flex h-16 w-full items-center justify-between border-b border-border bg-card px-3 sm:px-4 shrink-0 select-none">
      {/* Brand & Navigation */}
      <div className="flex min-w-0 items-center gap-2 sm:gap-4 lg:gap-5">
        <Button
          type="button"
          variant="outline"
          size="icon"
          onClick={() => {
            playTapChirp();
            setNavOpen(true);
          }}
          className="h-11 w-11 rounded-xl lg:hidden"
          aria-label="Mở menu điều hướng"
        >
          <Menu className="h-5 w-5" />
        </Button>

        <Link to="/" className="flex shrink-0 items-center gap-2.5 font-bold text-foreground">
          <span aria-hidden="true" className="flex shrink-0">
            <BrandLogo variant="mark" className="size-9" />
          </span>
          <div className="flex flex-col">
            <span className="text-base font-bold leading-tight tracking-tight">{storeName}</span>
            <span className="text-3xs font-medium text-muted-foreground">Quầy bán hàng</span>
          </div>
        </Link>

        {/* Desktop Navigation Tabs */}
        <nav className="hidden lg:flex min-w-0 items-center gap-1 overflow-x-auto no-scrollbar">
          {navItems.map((item) => {
            const Icon = item.icon;
            const isActive = item.to === "/" ? currentPath === "/" : currentPath.startsWith(item.to);
            return (
              <Link
                key={item.to}
                to={item.to}
                aria-current={isActive ? "page" : undefined}
                title={item.label}
                className={`flex shrink-0 min-h-[44px] min-w-[44px] items-center justify-center gap-2 whitespace-nowrap rounded-xl px-3 py-2 text-sm font-medium transition-colors ${
                  isActive
                    ? "bg-primary text-primary-foreground shadow-xs font-semibold"
                    : "text-muted-foreground hover:bg-muted hover:text-foreground"
                }`}
              >
                <Icon className="h-4 w-4 shrink-0" />
                <span className={collapseTabs && !isActive ? "sr-only 2xl:not-sr-only" : undefined}>{item.label}</span>
              </Link>
            );
          })}
        </nav>
      </div>

      {/* Tablet / Compact Drawer Navigation */}
      <Sheet open={navOpen} onOpenChange={setNavOpen}>
        <SheetContent side="left" className="w-72 p-0">
          <SheetHeader className="border-b border-border px-5 py-4">
            <SheetTitle className="flex items-center gap-2.5 font-bold">
              <span aria-hidden="true" className="flex shrink-0">
                <BrandLogo variant="mark" className="size-8" />
              </span>
              <span>{storeName}</span>
            </SheetTitle>
          </SheetHeader>
          <nav className="flex flex-col gap-1.5 p-3">
            {navItems.map((item) => {
              const Icon = item.icon;
              const isActive = item.to === "/" ? currentPath === "/" : currentPath.startsWith(item.to);
              return (
                <Link
                  key={item.to}
                  to={item.to}
                  onClick={() => setNavOpen(false)}
                  className={`flex min-h-[48px] items-center gap-3 rounded-xl px-4 text-sm font-semibold transition-colors ${
                    isActive
                      ? "bg-primary text-primary-foreground shadow-xs"
                      : "text-foreground hover:bg-muted"
                  }`}
                >
                  <Icon className="h-5 w-5 shrink-0" />
                  <span>{item.label}</span>
                </Link>
              );
            })}
          </nav>
        </SheetContent>
      </Sheet>

      {/* Right Shell Controls */}
      <div className="flex shrink-0 items-center gap-2">
        {controls.showShift && <ShiftStatusBadge />}

        {/* Guest QR Table Orders Inbox Pill */}
        {guestInbox.enabled && (
          <button
            type="button"
            onClick={() => {
              playTapChirp();
              openInboxDrawer(null);
            }}
            className={`flex h-11 min-h-[44px] cursor-pointer items-center gap-2 rounded-xl border px-3 text-sm font-semibold transition select-none active:scale-95 focus-visible:outline-none focus-visible:ring-2 ${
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

        {controls.showPendingOrders && <PendingOrdersHeaderButton />}

        {/* Real-time Digital Clock */}
        <HeaderClock />

        {/* Sound Feedback Toggle */}
        <button
          type="button"
          onClick={toggleSound}
          className={`flex h-11 w-11 min-h-[44px] min-w-[44px] cursor-pointer items-center justify-center rounded-xl border transition select-none active:scale-95 focus-visible:outline-none focus-visible:ring-2 ${
            soundEnabled
              ? "border-primary/30 bg-primary-soft text-primary hover:bg-primary-soft/80 focus-visible:ring-ring"
              : "border-border bg-muted text-muted-foreground hover:bg-muted/80 focus-visible:ring-muted-foreground"
          }`}
          title={soundEnabled ? "Âm thanh phản hồi: Đang bật (Click để tắt)" : "Âm thanh phản hồi: Đang tắt (Click để bật)"}
          aria-label="Bật/tắt âm thanh"
          aria-pressed={soundEnabled}
        >
          {soundEnabled ? <Volume2 className="size-4" /> : <VolumeX className="size-4" />}
        </button>

        <UserMenu />
      </div>
      {guestInbox.enabled && (
        <GuestInboxDrawer
          open={inboxDrawerOpen}
          onOpenChange={setInboxDrawerOpen}
          filterTableId={inboxFilterTableId}
          onClearFilter={clearInboxFilter}
        />
      )}
    </header>
  );
}
