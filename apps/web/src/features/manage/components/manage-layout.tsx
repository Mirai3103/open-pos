import { useState, type ReactElement, type ReactNode } from "react";
import { Outlet, useNavigate, useRouterState } from "@tanstack/react-router";
import { Menu } from "lucide-react";
import { useHotkeys } from "react-hotkeys-hook";
import { salesHeaderControls } from "@/components/layout/header-controls";
import { ShellControls } from "@/components/layout/shell-controls";
import { Button } from "@/components/ui/button";
import { Sheet, SheetContent, SheetTitle } from "@/components/ui/sheet";
import { useSessionStore } from "@/stores/use-session-store";
import { playTapChirp } from "@/lib/sound";
import { activeTabLabel } from "../lib/tabs";
import { ManageSidebar } from "./manage-sidebar";

export interface ManageLayoutProps {
  /** Rendered at the end of a sidebar row, keyed by the row's route. */
  counters?: Partial<Record<string, ReactNode>>;
}

export function ManageLayout({ counters = {} }: ManageLayoutProps): ReactElement {
  const capabilities = useSessionStore((s) => s.capabilities);
  const pathname = useRouterState({ select: (s) => s.location.pathname });
  const navigate = useNavigate();
  const [navOpen, setNavOpen] = useState(false);
  const canSell = capabilities.includes("sales.operate");
  const locked = useSessionStore((s) => s.state === "locked");
  // The drawer is portalled and would paint over the lock overlay, whether the
  // lock came from its own menu or from inactivity.
  if (locked && navOpen) setNavOpen(false);

  useHotkeys(
    "f1",
    (event) => {
      event.preventDefault();
      void navigate({ to: "/" });
    },
    { enabled: canSell },
  );

  // The "Cỡ chữ" setting scales rem sizes but not viewport breakpoints. Container
  // breakpoints do scale, so Quản lý pages use `/manage` ones and collapse to the
  // drawer and fewer columns when enlarged. The container is this full-screen box,
  // not the scroller, so fixed toasts and modals stay anchored to the screen.
  return (
    <div className="@container/manage h-full w-full">
      <div className="flex h-full w-full bg-background">
        <aside className="hidden w-72 shrink-0 border-r border-border @5xl/manage:block">
          <ManageSidebar counters={counters} />
        </aside>

        <div className="flex min-w-0 flex-1 flex-col">
          <header className="flex h-16 shrink-0 items-center justify-between gap-3 border-b border-border bg-card px-3 select-none @min-[40rem]/manage:px-6">
            <div className="flex min-w-0 items-center gap-3">
              <Button
                type="button"
                variant="outline"
                size="icon"
                onClick={() => {
                  playTapChirp();
                  setNavOpen(true);
                }}
                className="h-11 w-11 shrink-0 rounded-xl @5xl/manage:hidden"
                aria-label="Mở menu điều hướng"
              >
                <Menu className="h-5 w-5" />
              </Button>
              <h1 className="truncate text-lg font-bold text-foreground">{activeTabLabel(pathname)}</h1>
            </div>
            <div className="flex shrink-0 items-center gap-2">
              <ShellControls showShift={salesHeaderControls(capabilities, pathname).showShift} showPendingOrders={false} />
            </div>
          </header>

          <main className="min-h-0 flex-1 overflow-y-auto">
            <div className="mx-auto w-full max-w-7xl space-y-6 p-4 @min-[40rem]/manage:p-6 @5xl/manage:p-8">
              <Outlet />
            </div>
          </main>
        </div>

        <Sheet open={navOpen} onOpenChange={setNavOpen}>
          <SheetContent side="left" className="w-72 p-0" showCloseButton={false}>
            <SheetTitle className="sr-only">Quản lý</SheetTitle>
            <ManageSidebar counters={counters} onNavigate={() => setNavOpen(false)} />
          </SheetContent>
        </Sheet>
      </div>
    </div>
  );
}
