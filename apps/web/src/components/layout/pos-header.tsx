import * as React from "react";
import { Link, useRouterState } from "@tanstack/react-router";
import { Bell, BellRing, Clock, Lock, LogOut, Menu, Volume2, VolumeX } from "lucide-react";
import { BrandLogo } from "@/components/brand/brand-logo";
import { Button } from "@/components/ui/button";
import { Sheet, SheetContent, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { useGuestInbox, useGuestInboxDrawerStore } from "@/features/guest-orders/api/use-guest-inbox";
import { GuestInboxDrawer } from "@/features/guest-orders/components/guest-inbox-drawer";
import { useSessionStore } from "@/stores/use-session-store";
import { useLock, useSignOut } from "@/features/auth/api/use-auth";
import { useStoreName } from "@/features/store/api/use-store-profile";
import { useSound, playTapChirp } from "@/lib/sound";
import { visibleNavItems } from "./nav-items";

const WORKSPACE_LABELS: Record<string, string> = {
  cashier: "Quầy thu ngân",
  preparation: "Khu pha chế",
  manager: "Quản lý",
};

export function PosHeader() {
  const storeName = useStoreName();
  const routerState = useRouterState();
  const currentPath = routerState.location.pathname;
  const displayName = useSessionStore((s) => s.displayName);
  const workspace = useSessionStore((s) => s.workspace);
  const capabilities = useSessionStore((s) => s.capabilities);
  const lock = useLock();
  const signOut = useSignOut();
  const { enabled: soundEnabled, toggle: toggleSound } = useSound();
  const [navOpen, setNavOpen] = React.useState(false);
  const navItems = visibleNavItems(capabilities);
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

  const [time, setTime] = React.useState<string>("");

  React.useEffect(() => {
    const updateTime = () => {
      const now = new Date();
      setTime(
        now.toLocaleTimeString("vi-VN", {
          hour: "2-digit",
          minute: "2-digit",
          second: "2-digit",
        })
      );
    };
    updateTime();
    const timer = setInterval(updateTime, 1000);
    return () => clearInterval(timer);
  }, []);

  return (
    <header className="flex h-16 w-full items-center justify-between border-b border-border bg-card px-3 sm:px-4 shrink-0 select-none">
      {/* Brand & Navigation */}
      <div className="flex items-center gap-2 sm:gap-4 lg:gap-5">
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

        <Link to="/" className="flex items-center gap-2.5 font-bold text-foreground">
          <span aria-hidden="true" className="flex shrink-0">
            <BrandLogo variant="mark" className="size-9" />
          </span>
          <div className="flex flex-col">
            <span className="text-base font-bold leading-tight tracking-tight">{storeName}</span>
            <span className="text-3xs font-medium text-muted-foreground">Quầy bán hàng</span>
          </div>
        </Link>

        {/* Desktop Navigation Tabs */}
        <nav className="hidden lg:flex items-center gap-1">
          {navItems.map((item) => {
            const Icon = item.icon;
            const isActive = item.to === "/" ? currentPath === "/" : currentPath.startsWith(item.to);
            return (
              <Link
                key={item.to}
                to={item.to}
                className={`flex min-h-[40px] items-center gap-2 rounded-xl px-3 py-2 text-sm font-medium transition-colors ${
                  isActive
                    ? "bg-primary text-primary-foreground shadow-xs font-semibold"
                    : "text-muted-foreground hover:bg-muted hover:text-foreground"
                }`}
              >
                <Icon className="h-4 w-4 shrink-0" />
                <span>{item.label}</span>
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
      <div className="flex items-center gap-2.5 sm:gap-3">
        {/* Guest QR Table Orders Inbox Pill */}
        {guestInbox.enabled && (
          <button
            type="button"
            onClick={() => {
              playTapChirp();
              openInboxDrawer(null);
            }}
            className={`flex h-11 min-h-[44px] cursor-pointer items-center gap-2 rounded-xl border px-3 text-sm font-semibold transition select-none active:scale-95 focus:outline-none focus:ring-2 ${
              guestInbox.totalCount > 0
                ? "border-warning/40 bg-warning-soft text-warning hover:bg-warning-soft/80 focus:ring-warning/30"
                : "border-border bg-muted/70 text-muted-foreground hover:bg-muted hover:text-foreground focus:ring-muted"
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
            <span className="hidden sm:inline">Từ bàn</span>
            {guestInbox.totalCount > 0 && (
              <span className="inline-flex min-w-5 items-center justify-center rounded-full bg-warning px-1.5 py-0.5 font-mono text-2xs font-bold leading-none text-warning-foreground tabular-nums">
                {guestInbox.totalCount}
              </span>
            )}
          </button>
        )}

        {/* Sound Feedback Toggle */}
        <button
          type="button"
          onClick={toggleSound}
          className={`flex h-11 w-11 min-h-[44px] min-w-[44px] cursor-pointer items-center justify-center rounded-xl border transition select-none active:scale-95 focus:outline-none focus:ring-2 ${
            soundEnabled
              ? "border-primary/30 bg-primary-soft text-primary hover:bg-primary-soft/80 focus:ring-ring/30"
              : "border-border bg-muted text-muted-foreground hover:bg-muted/80 focus:ring-muted"
          }`}
          title={soundEnabled ? "Âm thanh phản hồi: Đang bật (Click để tắt)" : "Âm thanh phản hồi: Đang tắt (Click để bật)"}
          aria-label="Bật/tắt âm thanh"
          aria-pressed={soundEnabled}
        >
          {soundEnabled ? <Volume2 className="size-4" /> : <VolumeX className="size-4" />}
        </button>

        {/* Real-time Digital Clock */}
        <div className="hidden sm:flex items-center gap-2 rounded-lg bg-muted px-3 py-1.5">
          <Clock className="h-4 w-4 text-muted-foreground" />
          <span className="text-sm font-semibold font-mono tracking-wide text-foreground">{time}</span>
        </div>

        {/* Staff identity & session actions */}
        <div className="flex items-center gap-2">
          <div className="text-right">
            <div className="text-sm font-semibold text-foreground">{displayName ?? "—"}</div>
            <div className="text-2xs text-muted-foreground">
              {workspace ? WORKSPACE_LABELS[workspace] : "Chưa chọn khu vực"}
            </div>
          </div>
          <Button
            variant="outline"
            size="icon"
            className="h-12 w-12 rounded-xl"
            aria-label="Khóa màn hình"
            disabled={lock.isPending}
            onClick={() => {
              playTapChirp();
              lock.mutate();
            }}
          >
            <Lock className="size-5" />
          </Button>
          <Button
            variant="ghost"
            size="icon"
            className="h-12 w-12 rounded-xl"
            aria-label="Đăng xuất"
            disabled={signOut.isPending}
            onClick={() => {
              playTapChirp();
              signOut.mutate();
            }}
          >
            <LogOut className="size-5" />
          </Button>
        </div>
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
