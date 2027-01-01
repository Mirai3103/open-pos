import { useCallback, useEffect, useMemo, useState, type ReactElement } from "react";
import { useNavigate } from "@tanstack/react-router";
import { Search } from "lucide-react";
import type { AuditActorRef, SalesCompletedSaleSummaryResponse } from "@/api/generated/models";
import { INPUT_CLASS } from "@/features/catalog/components/form-bits";
import { useGetAuditEventsActors } from "@/api/generated/endpoints/audit/audit";
import { messageForError } from "@/lib/error-messages";
import { unwrap } from "@/lib/unwrap";
import { cn } from "@/lib/utils";
import { useSessionStore } from "@/stores/use-session-store";
import { useCompletedSales } from "../api/use-completed-sales";
import { METHOD_FILTERS, type SalesMethodFilter, type SalesViewer } from "../lib/sales-filters";
import type { PeriodPreset } from "../lib/period";
import { useWindowClock } from "../lib/use-window-clock";
import { PeriodPicker } from "./period-picker";
import { SalesHistoryRow } from "./sales-history-row";

const SEARCH_DEBOUNCE_MS = 300;

export interface SalesFiltersState {
  query: string;
  method: SalesMethodFilter;
  completedBy: string;
  period: PeriodPreset;
  customRange?: { from: string; to: string };
}

/** The server says which list it returned; the label and the picker follow that, not capability guesses. */
export type SalesListScope = "ALL" | "CURRENT_SHIFT";

export interface SalesHistoryPanelProps {
  role: SalesViewer;
  scope: SalesListScope | undefined;
  filters: SalesFiltersState;
  onFiltersChange: (patch: Partial<SalesFiltersState>) => void;
  /** Manager-only staff suggestions; a Cashier never queries them. */
  staffOptions?: readonly AuditActorRef[];
  rows: readonly SalesCompletedSaleSummaryResponse[];
  status: "loading" | "error" | "ready";
  errorMessage?: string | null;
  hasNextPage?: boolean;
  isLoadingMore?: boolean;
  onLoadMore?: () => void;
  onOpenSale?: (id: string) => void;
}

/**
 * The whole tab as props: filters bar, rows, empty states and paging. Kept free
 * of hooks so the SSR component tests can render each state directly.
 */
export function SalesHistoryPanel({
  role,
  scope,
  filters,
  onFiltersChange,
  staffOptions = [],
  rows,
  status,
  errorMessage,
  hasNextPage = false,
  isLoadingMore = false,
  onLoadMore,
  onOpenSale,
}: SalesHistoryPanelProps): ReactElement {
  const shiftScoped = scope === "CURRENT_SHIFT";
  const emptyText = shiftScoped ? "Chưa có đơn nào trong ca này" : "Không có đơn phù hợp";

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center gap-3">
        {shiftScoped ? (
          <span className="flex h-12 min-h-[48px] items-center rounded-xl border border-border bg-muted px-4 text-xs font-bold text-foreground sm:text-sm">
            Ca hiện tại
          </span>
        ) : role === "manager" ? (
          <PeriodPicker
            preset={filters.period}
            customRange={filters.customRange}
            onChange={(period, customRange) => onFiltersChange({ period, customRange })}
          />
        ) : null}

        <label className="flex h-12 min-h-[48px] min-w-0 flex-1 items-center gap-2 rounded-xl border border-input bg-card px-3 focus-within:border-ring focus-within:ring-2 focus-within:ring-ring">
          <Search aria-hidden="true" className="h-4 w-4 shrink-0 text-muted-foreground" />
          <input
            aria-label="Tìm mã đơn hoặc bàn"
            placeholder="Tìm mã đơn / bàn…"
            value={filters.query}
            onChange={(event) => onFiltersChange({ query: event.target.value })}
            className="w-full bg-transparent text-sm outline-none"
          />
        </label>

        <label className="flex items-center gap-2 text-sm font-semibold text-foreground">
          <span>Thanh toán:</span>
          <select
            aria-label="Lọc theo phương thức thanh toán"
            value={filters.method}
            onChange={(event) => onFiltersChange({ method: event.target.value as SalesMethodFilter })}
            className={cn(INPUT_CLASS, "w-auto")}
          >
            {METHOD_FILTERS.map((option) => (
              <option key={option.value} value={option.value}>
                {option.label}
              </option>
            ))}
          </select>
        </label>

        {role === "manager" && (
          <label className="flex items-center gap-2 text-sm font-semibold text-foreground">
            <span>NV</span>
            <select
              aria-label="Lọc theo nhân viên"
              value={filters.completedBy}
              onChange={(event) => onFiltersChange({ completedBy: event.target.value })}
              className={cn(INPUT_CLASS, "w-auto")}
            >
              <option value="">Tất cả</option>
              {staffOptions.map((actor) => (
                <option key={actor.id} value={actor.id}>
                  {actor.display_name}
                </option>
              ))}
            </select>
          </label>
        )}
      </div>

      {status === "error" ? (
        <div
          role="alert"
          className="rounded-xl border border-destructive/30 bg-destructive-soft px-4 py-3 text-sm text-destructive"
        >
          {errorMessage ?? "Không tải được danh sách đơn"}
        </div>
      ) : status === "loading" ? (
        <p className="py-8 text-center text-sm text-muted-foreground">Đang tải đơn…</p>
      ) : rows.length === 0 ? (
        <p className="py-8 text-center text-sm text-muted-foreground">{emptyText}</p>
      ) : (
        <ul className="flex flex-col gap-2">
          {rows.map((sale) => (
            <li key={sale.id}>
              <SalesHistoryRow sale={sale} onOpen={onOpenSale} />
            </li>
          ))}
        </ul>
      )}

      {status === "ready" && hasNextPage && (
        <div className="flex justify-center">
          <button
            type="button"
            onClick={onLoadMore}
            disabled={isLoadingMore}
            className="h-12 min-h-[48px] rounded-xl border border-border bg-card px-5 text-sm font-bold text-foreground shadow-2xs transition hover:bg-muted disabled:opacity-60"
          >
            {isLoadingMore ? "Đang tải…" : "Xem thêm"}
          </button>
        </div>
      )}
    </div>
  );
}

/** Đơn đã bán: wires the filters to the paged read and feeds the presentational panel. */
export function SalesHistoryTab(): ReactElement {
  const capabilities = useSessionStore((s) => s.capabilities);
  const role: SalesViewer = capabilities.includes("audit.inspect") ? "manager" : "cashier";
  const navigate = useNavigate();
  const [filters, setFilters] = useState<SalesFiltersState>({
    query: "",
    method: "",
    completedBy: "",
    period: "today",
  });
  const [debouncedQuery, setDebouncedQuery] = useState("");

  useEffect(() => {
    const timer = setTimeout(() => setDebouncedQuery(filters.query), SEARCH_DEBOUNCE_MS);
    return () => clearTimeout(timer);
  }, [filters.query]);

  // The window is cut when a filter changes and again at local midnight.
  const [now, recutWindow] = useWindowClock();
  const queryFilters = useMemo(() => ({ ...filters, query: debouncedQuery, now }), [filters, debouncedQuery, now]);
  const { data, isPending, isError, error, hasNextPage, isFetchingNextPage, fetchNextPage, rangeError } =
    useCompletedSales(queryFilters, role);

  // Manager only: the Cashier never calls /audit-events/actors.
  const actors = useGetAuditEventsActors({ query: { select: unwrap, enabled: role === "manager" } });

  const rows = useMemo(() => data?.pages.flatMap((page) => page.items ?? []) ?? [], [data]);
  const scope: SalesListScope | undefined =
    data?.pages[0]?.scope === "CURRENT_SHIFT"
      ? "CURRENT_SHIFT"
      : data?.pages[0]?.scope === "ALL"
        ? "ALL"
        : undefined;

  const onOpenSale = useCallback(
    (id: string) => {
      if (!id) return;
      void navigate({ to: "/history", search: { sale: id } });
    },
    [navigate],
  );

  return (
    <SalesHistoryPanel
      role={role}
      scope={scope}
      filters={filters}
      onFiltersChange={(patch) => {
        recutWindow();
        setFilters((prev) => ({ ...prev, ...patch }));
      }}
      staffOptions={actors.data ?? []}
      rows={rows}
      status={rangeError ? "error" : isError ? "error" : isPending ? "loading" : "ready"}
      errorMessage={rangeError ?? (isError ? messageForError(error) : null)}
      hasNextPage={hasNextPage}
      isLoadingMore={isFetchingNextPage}
      onLoadMore={() => void fetchNextPage()}
      onOpenSale={onOpenSale}
    />
  );
}
