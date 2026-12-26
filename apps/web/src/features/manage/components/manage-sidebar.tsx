import type { ReactElement, ReactNode } from "react";
import { Link, useRouterState } from "@tanstack/react-router";
import { ArrowLeft, LogIn } from "lucide-react";
import { BrandLogo } from "@/components/brand/brand-logo";
import { UserMenu } from "@/components/layout/user-menu";
import { validateReportSearch } from "@/features/reports/lib/period";
import { useStoreName } from "@/features/store/api/use-store-profile";
import { useStoreFeatures } from "@/features/store-features/api/use-store-features";
import { enabledFeatureKeys } from "@/features/store-features/lib/store-features";
import { useSessionStore } from "@/stores/use-session-store";
import { groupTabs, manageExit, permittedTabs } from "../lib/tabs";

const ITEM =
  "group flex min-h-[48px] w-full items-center gap-2.5 rounded-xl px-3 text-sm outline-none select-none transition focus-visible:ring-2 focus-visible:ring-ring";

type ReportPath =
  | "/manage/reports"
  | "/manage/reports/products"
  | "/manage/reports/shifts"
  | "/manage/reports/operations"
  | "/manage/reports/stock-movement"
  | "/manage/reports/gross-profit"
  | "/manage/reports/purchasing"
  | "/manage/reports/shrinkage";

const isReportsPath = (path: string): path is ReportPath =>
  path === "/manage/reports" || path.startsWith("/manage/reports/");

export interface ManageSidebarProps {
  /** Rendered at the end of a row, keyed by the row's route. */
  counters: Partial<Record<string, ReactNode>>;
  /** Fires when any link is chosen, so a drawer can close. */
  onNavigate?: () => void;
}

export function ManageSidebar({ counters, onNavigate }: ManageSidebarProps): ReactElement {
  const storeName = useStoreName();
  const capabilities = useSessionStore((s) => s.capabilities);
  const signedOut = useSessionStore((s) => s.state === "signed_out");
  const pathname = useRouterState({ select: (s) => s.location.pathname });
  const rawSearch = useRouterState({ select: (s) => s.location.search });
  const { map: features } = useStoreFeatures();
  const groups = groupTabs(permittedTabs(capabilities, enabledFeatureKeys(features)));
  const exit = manageExit(capabilities);
  const reportSearch =
    isReportsPath(pathname) && rawSearch && typeof rawSearch === "object"
      ? validateReportSearch(rawSearch as Record<string, unknown>)
      : undefined;

  return (
    <div className="flex h-full min-h-0 w-full flex-col bg-card">
      <div className="flex h-16 shrink-0 items-center gap-2.5 border-b border-border px-4">
        <span aria-hidden="true" className="flex shrink-0">
          <BrandLogo variant="mark" className="size-9" />
        </span>
        <div className="flex min-w-0 flex-col">
          <span title={storeName} className="truncate text-base font-bold leading-tight tracking-tight text-foreground">
            {storeName}
          </span>
          <span className="text-3xs font-medium text-muted-foreground">Quản lý</span>
        </div>
      </div>

      <nav aria-label="Quản lý" className="min-h-0 flex-1 space-y-4 overflow-y-auto p-3">
        {groups.map(({ group, tabs }) => (
          <div key={group} className="space-y-1">
            <p className="px-3 text-3xs font-bold uppercase tracking-wider text-muted-foreground">{group}</p>
            {tabs.map((tab) => {
              const Icon = tab.icon;
              if (isReportsPath(tab.to)) {
                return (
                  <Link
                    key={tab.to}
                    to={tab.to}
                    search={reportSearch}
                    activeOptions={{ exact: tab.exact }}
                    onClick={onNavigate}
                    className={ITEM}
                    activeProps={{ className: "bg-selected font-bold text-selected-foreground shadow-xs", "aria-current": "page" }}
                    inactiveProps={{ className: "font-semibold text-muted-foreground hover:bg-muted hover:text-foreground" }}
                  >
                    <Icon className="h-4 w-4 shrink-0" />
                    <span title={tab.label} className="min-w-0 flex-1 truncate">
                      {tab.label}
                    </span>
                    {counters[tab.to]}
                  </Link>
                );
              }
              return (
                <Link
                  key={tab.to}
                  to={tab.to}
                  activeOptions={{ exact: tab.exact }}
                  onClick={onNavigate}
                  className={ITEM}
                  activeProps={{ className: "bg-selected font-bold text-selected-foreground shadow-xs", "aria-current": "page" }}
                  inactiveProps={{ className: "font-semibold text-muted-foreground hover:bg-muted hover:text-foreground" }}
                >
                  <Icon className="h-4 w-4 shrink-0" />
                  <span title={tab.label} className="min-w-0 flex-1 truncate">
                    {tab.label}
                  </span>
                  {counters[tab.to]}
                </Link>
              );
            })}
          </div>
        ))}
      </nav>

      <div className="flex shrink-0 flex-col gap-2 border-t border-border p-3">
        {exit && (
          <Link
            to={exit.to}
            onClick={onNavigate}
            className={`${ITEM} border border-border font-semibold text-foreground hover:bg-muted`}
          >
            <ArrowLeft className="h-4 w-4 shrink-0 text-muted-foreground" />
            <span className="min-w-0 flex-1 truncate">{exit.label}</span>
            {exit.hotkey && (
              <kbd className="rounded-xs border border-border bg-muted px-1.5 py-0.5 font-mono text-3xs text-muted-foreground">
                {exit.hotkey}
              </kbd>
            )}
          </Link>
        )}
        {signedOut ? (
          <Link
            to="/auth/login"
            onClick={onNavigate}
            className={`${ITEM} border border-border font-semibold text-foreground hover:bg-muted`}
          >
            <LogIn className="h-4 w-4 shrink-0 text-muted-foreground" />
            <span className="min-w-0 flex-1 truncate">Đăng nhập lại</span>
          </Link>
        ) : (
          <UserMenu expanded />
        )}
      </div>
    </div>
  );
}
