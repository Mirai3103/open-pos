import type { ReactElement } from "react";
import { Outlet, useNavigate, useRouterState } from "@tanstack/react-router";
import { cn } from "@/lib/utils";
import { useSessionStore } from "@/stores/use-session-store";
import { permittedHistoryTabs, type HistoryTab } from "../lib/tabs";

const TAB_BASE =
  "group flex h-12 min-h-[48px] shrink-0 items-center whitespace-nowrap rounded-xl px-4 py-2 text-xs select-none transition sm:text-sm";

export interface HistoryTabsProps {
  capabilities: readonly string[];
  activeTo: string;
  /** Handles the click in-app; without it the anchor still carries the real URL. */
  onNavigate?: (to: HistoryTab["to"]) => void;
}

/**
 * The Lịch sử tab bar. Presentational on purpose: the capabilities decide what
 * exists, so it renders under `renderToString` without a router.
 */
export function HistoryTabs({ capabilities, activeTo, onNavigate }: HistoryTabsProps): ReactElement | null {
  const tabs = permittedHistoryTabs(capabilities);
  if (tabs.length === 0) return null;
  return (
    <nav aria-label="Lịch sử" className="flex items-center gap-2 sm:gap-3">
      {tabs.map((tab) => {
        const selected = tab.to === activeTo;
        return (
          <a
            key={tab.to}
            href={tab.to}
            aria-current={selected ? "page" : undefined}
            className={cn(
              TAB_BASE,
              "outline-none focus-visible:ring-2 focus-visible:ring-ring",
              selected
                ? "bg-selected font-bold text-selected-foreground shadow-xs"
                : "border border-transparent font-semibold text-muted-foreground hover:bg-muted hover:text-foreground",
            )}
            onClick={(event) => {
              if (!onNavigate) return;
              event.preventDefault();
              onNavigate(tab.to);
            }}
          >
            <span>{tab.label}</span>
          </a>
        );
      })}
    </nav>
  );
}

export function HistoryLayout(): ReactElement {
  const capabilities = useSessionStore((s) => s.capabilities);
  const navigate = useNavigate();
  const pathname = useRouterState({ select: (state) => state.location.pathname });

  return (
    <div className="flex h-full w-full flex-col bg-background">
      <h1 className="sr-only">Lịch sử bán hàng</h1>
      <div className="w-full shrink-0 border-b border-border bg-card px-4 py-2 sm:px-6">
        <div className="mx-auto flex max-w-7xl items-center justify-between gap-3 overflow-x-auto">
          <HistoryTabs
            capabilities={capabilities}
            activeTo={pathname}
            onNavigate={(to) => {
              if (to === "/history") void navigate({ to: "/history", search: { sale: undefined } });
              else void navigate({ to: "/history/audit", search: { sale: undefined } });
            }}
          />
        </div>
      </div>
      <main className="min-h-0 flex-1 overflow-y-auto">
        <div className="mx-auto w-full max-w-7xl space-y-6 p-4 sm:p-6 lg:p-8">
          <Outlet />
        </div>
      </main>
    </div>
  );
}
