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
          className="h-11 w-11 rounded-xl pointer-coarse:h-12 pointer-coarse:w-12 lg:hidden"
          aria-label="Mở menu điều hướng"
        >
          <Menu className="h-5 w-5" />
        </Button>

        <Link to="/" className="flex shrink-0 items-center gap-2.5 font-bold text-foreground pointer-coarse:min-h-[48px]">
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
        <ShellControls {...controls} />

        <UserMenu />
      </div>
    </header>
  );
}
