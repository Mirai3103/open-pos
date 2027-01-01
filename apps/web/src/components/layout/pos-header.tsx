import * as React from "react";
import { Link, useRouterState } from "@tanstack/react-router";
import { Menu } from "lucide-react";
import { BrandLogo } from "@/components/brand/brand-logo";
import { Button } from "@/components/ui/button";
import { Sheet, SheetContent, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { useSessionStore } from "@/stores/use-session-store";
import { useStoreName } from "@/features/store/api/use-store-profile";
import { useStoreFeatures } from "@/features/store-features/api/use-store-features";
import { playTapChirp } from "@/lib/sound";
import { visibleNavItems } from "./nav-items";
import { collapsesInactiveTabs, salesHeaderControls } from "./header-controls";
import { ShellControls } from "./shell-controls";
import { UserMenu } from "./user-menu";

export function PosHeader() {
  const storeName = useStoreName();
  const routerState = useRouterState();
  const currentPath = routerState.location.pathname;
  const capabilities = useSessionStore((s) => s.capabilities);
  const { map: featureMap } = useStoreFeatures();
  const [navOpen, setNavOpen] = React.useState(false);
  const navItems = visibleNavItems(capabilities, featureMap);
  const collapseTabs = collapsesInactiveTabs(navItems.length);
  const controls = salesHeaderControls(capabilities, currentPath);
  return (
    <header className="flex h-16 w-full shrink-0 items-center gap-1 border-b border-border bg-card px-2 select-none sm:gap-2 sm:px-4">
      {/* Brand & Navigation */}
      <div className="flex min-w-0 shrink-0 items-center gap-1 sm:gap-2 lg:flex-1 lg:shrink lg:gap-5">
        <Button
          type="button"
          variant="outline"
          size="icon"
          onClick={() => {
            playTapChirp();
            setNavOpen(true);
          }}
          className="h-11 w-11 rounded-xl pointer-coarse:h-12 pointer-coarse:w-12 lg:hidden"
          aria-label="Mở menu điều hướng"
        >
          <Menu className="h-5 w-5" />
        </Button>

        {/* The text is hidden on phones, so the link carries its own name. */}
        <Link
          to="/"
          aria-label={`${storeName} — Quầy bán hàng`}
          className="flex min-h-11 min-w-11 shrink-0 items-center justify-center gap-2 font-bold text-foreground pointer-coarse:min-h-[48px] pointer-coarse:min-w-[48px] sm:gap-2.5 md:min-w-0 md:justify-start"
        >
          <span aria-hidden="true" className="flex shrink-0">
            <BrandLogo variant="mark" className="size-8 md:size-9" />
          </span>
          <div className="hidden flex-col md:flex">
            <span className="max-w-[10rem] truncate text-base font-bold leading-tight tracking-tight lg:max-w-none">{storeName}</span>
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
                className={`flex shrink-0 min-h-[44px] min-w-[44px] items-center justify-center gap-2 whitespace-nowrap rounded-xl px-3 py-2 text-sm font-medium transition-colors pointer-coarse:min-h-[48px] pointer-coarse:min-w-[48px] ${
                  isActive
                    ? "bg-primary text-primary-foreground shadow-xs font-semibold"
                    : "text-muted-foreground hover:bg-muted hover:text-foreground"
                }`}
              >
                <Icon className="h-4 w-4 shrink-0" />
                <span className={collapseTabs && !isActive ? "sr-only min-[1800px]:not-sr-only" : undefined}>{item.label}</span>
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
                  aria-current={isActive ? "page" : undefined}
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

      {/* Right Shell Controls: the only group that may scroll, so overflow never covers the brand. */}
      <div className="no-scrollbar -mx-1 flex min-w-0 flex-1 items-center justify-end-safe gap-1 overflow-x-auto px-1 py-1 sm:gap-2 lg:flex-none lg:shrink-0">
        <ShellControls {...controls} />

        <UserMenu />
      </div>
    </header>
  );
}
