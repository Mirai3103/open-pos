import { useMemo, useState, type ReactElement } from "react";
import type { AuditActorRef, AuditAuditEventResponse } from "@/api/generated/models";
import { INPUT_CLASS } from "@/features/catalog/components/form-bits";
import { messageForError } from "@/lib/error-messages";
import { cn } from "@/lib/utils";
import { useAuditActors, useAuditEvents } from "../api/use-audit-events";
import { AREA_OPTIONS, toggleArea, type AuditFilters } from "../lib/audit-filters";
import { useWindowClock } from "../lib/use-window-clock";
import { PeriodPicker } from "./period-picker";
import { AuditEventRow } from "./audit-row";

export interface AuditSessionFilter {
  id: string;
  number?: string;
}

export interface AuditTabPanelProps {
  filters: AuditFilters;
  onFiltersChange: (patch: Partial<AuditFilters>) => void;
  /** The sale the tab arrived from, shown as a removable chip instead of the window. */
  session?: AuditSessionFilter;
  onClearSession?: () => void;
  actors?: readonly AuditActorRef[];
  rows: readonly AuditAuditEventResponse[];
  status: "loading" | "error" | "ready";
  errorMessage?: string | null;
  expandedId?: string | null;
  onToggleRow?: (id: string) => void;
  hasNextPage?: boolean;
  isLoadingMore?: boolean;
  onLoadMore?: () => void;
}

/**
 * The whole Nhật ký tab as props: filters, area chips, rows, empty/error states
 * and paging. Kept free of hooks so the SSR tests can render each state.
 */
export function AuditTabPanel({
  filters,
  onFiltersChange,
  session,
  onClearSession,
  actors = [],
  rows,
  status,
  errorMessage,
  expandedId,
  onToggleRow,
  hasNextPage = false,
  isLoadingMore = false,
  onLoadMore,
}: AuditTabPanelProps): ReactElement {
  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center gap-3">
        {session ? (
          <span className="flex h-12 min-h-[48px] items-center gap-1 rounded-xl border border-border bg-muted pl-4 pr-1 text-xs font-bold text-foreground sm:text-sm">
            <span>{`Đơn ${session.number ?? ""}`.trim()}</span>
            <button
              type="button"
              aria-label="Bỏ lọc đơn"
              onClick={onClearSession}
              className="flex h-12 w-12 min-h-[48px] min-w-[48px] items-center justify-center rounded-lg text-muted-foreground transition hover:bg-card hover:text-foreground"
            >
              ×
            </button>
          </span>
        ) : (
          <PeriodPicker
            preset={filters.period}
            customRange={filters.customRange}
            onChange={(period, customRange) => onFiltersChange({ period, customRange })}
          />
        )}

        <label className="flex items-center gap-2 text-sm font-semibold text-foreground">
          <span>NV</span>
          <select
            aria-label="Lọc theo nhân viên"
            value={filters.actorId}
            onChange={(event) => onFiltersChange({ actorId: event.target.value })}
            className={cn(INPUT_CLASS, "w-auto")}
          >
            <option value="">Tất cả</option>
            {actors.map((actor) => (
              <option key={actor.id} value={actor.id}>
                {actor.display_name}
              </option>
            ))}
          </select>
        </label>
      </div>

      <div role="group" aria-label="Khu vực" className="flex flex-wrap gap-2">
        {AREA_OPTIONS.map((option) => {
          const active = filters.areas.includes(option.area);
          return (
            <button
              key={option.area}
              type="button"
              aria-pressed={active}
              onClick={() => onFiltersChange({ areas: toggleArea(filters.areas, option.area) })}
              className={cn(
                "h-12 min-h-[48px] rounded-xl border px-3 text-xs font-semibold transition sm:text-sm",
                active
                  ? "border-selected bg-selected text-selected-foreground"
                  : "border-border bg-card text-muted-foreground hover:bg-muted hover:text-foreground",
              )}
            >
              {option.label}
            </button>
          );
        })}
      </div>

      {status === "error" ? (
        <div
          role="alert"
          className="rounded-xl border border-destructive/30 bg-destructive-soft px-4 py-3 text-sm text-destructive"
        >
          {errorMessage ?? "Không tải được nhật ký"}
        </div>
      ) : status === "loading" ? (
        <p className="py-8 text-center text-sm text-muted-foreground">Đang tải nhật ký…</p>
      ) : rows.length === 0 ? (
        <p className="py-8 text-center text-sm text-muted-foreground">Không có sự kiện phù hợp</p>
      ) : (
        <ul className="flex flex-col gap-2">
          {rows.map((event, index) => (
            <li key={event.id ?? `audit-event-${index}`}>
              <AuditEventRow
                event={event}
                expanded={expandedId === event.id}
                onToggle={onToggleRow ?? (() => {})}
              />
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

export interface AuditTabProps {
  sessionId?: string;
  sessionNumber?: string;
  onClearSession: () => void;
}

/** Nhật ký: wires the filters and the linked sale to the paged audit read. */
export function AuditTab({ sessionId, sessionNumber, onClearSession }: AuditTabProps): ReactElement {
  const [filters, setFilters] = useState<AuditFilters>({ actorId: "", areas: [], period: "today" });
  const [expandedId, setExpandedId] = useState<string | null>(null);
  // The window is cut when a filter changes and again at local midnight.
  const [now, recutWindow] = useWindowClock();

  const { data, isPending, isError, error, hasNextPage, isFetchingNextPage, fetchNextPage, rangeError } =
    useAuditEvents(filters, now, sessionId);
  const actors = useAuditActors(true);

  const rows = useMemo(() => data?.pages.flatMap((page) => page.items ?? []) ?? [], [data]);

  return (
    <AuditTabPanel
      filters={filters}
      onFiltersChange={(patch) => {
        recutWindow();
        setFilters((prev) => ({ ...prev, ...patch }));
      }}
      session={sessionId ? { id: sessionId, number: sessionNumber } : undefined}
      onClearSession={onClearSession}
      actors={actors.data ?? []}
      rows={rows}
      status={rangeError ? "error" : isError ? "error" : isPending ? "loading" : "ready"}
      errorMessage={rangeError ?? (isError ? messageForError(error) : null)}
      expandedId={expandedId}
      onToggleRow={(id) => setExpandedId((prev) => (prev === id ? null : id))}
      hasNextPage={hasNextPage}
      isLoadingMore={isFetchingNextPage}
      onLoadMore={() => void fetchNextPage()}
    />
  );
}
