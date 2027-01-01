import type { ReactElement } from "react";
import { ChefHat, LayoutGrid } from "lucide-react";
import type { PreparationStation } from "@/features/catalog/api/use-stations";
import { cn } from "@/lib/utils";
import { UNASSIGNED_STATION_FILTER, UNASSIGNED_STATION_LABEL } from "../lib/board";

export interface StationFilterBarProps {
  /** Active catalog stations in configured display order. */
  stations: readonly PreparationStation[];
  /** Distinct station keys observed on active queue units (may include `__unassigned__`). */
  queueStations: readonly string[];
  totalActiveCount: number;
  countsByStation: Readonly<Record<string, number>>;
  active: string | null;
  onSelect: (station: string | null, stationId?: string | null) => void;
}

export function StationFilterBar({
  stations,
  queueStations,
  totalActiveCount,
  countsByStation,
  active,
  onSelect,
}: StationFilterBarProps): ReactElement {
  const items: Array<{ key: string; label: string; count: number; stationId: string | null }> = [];
  const seen = new Set<string>();

  for (const station of stations) {
    const name = station.name.trim();
    if (!name || seen.has(name)) continue;
    seen.add(name);
    items.push({
      key: name,
      label: name,
      count: countsByStation[name] ?? 0,
      stationId: station.id,
    });
  }

  let hasUnassigned = false;
  for (const key of queueStations) {
    if (key === UNASSIGNED_STATION_FILTER) {
      hasUnassigned = true;
      continue;
    }
    if (!seen.has(key)) {
      seen.add(key);
      items.push({ key, label: key, count: countsByStation[key] ?? 0, stationId: null });
    }
  }

  if (hasUnassigned) {
    items.push({
      key: UNASSIGNED_STATION_FILTER,
      label: UNASSIGNED_STATION_LABEL,
      count: countsByStation[UNASSIGNED_STATION_FILTER] ?? 0,
      stationId: null,
    });
  }

  return (
    <div
      role="group"
      aria-label="Lọc theo trạm pha chế"
      className="flex items-center gap-2 bg-muted/90 p-1.5 rounded-2xl border border-border/80 overflow-x-auto shrink-0"
    >
      <button
        type="button"
        aria-pressed={active === null}
        onClick={() => onSelect(null, null)}
        className={cn(
          "min-h-[48px] h-12 px-4 rounded-xl text-xs font-semibold transition flex items-center gap-2 cursor-pointer shrink-0",
          active === null
            ? "bg-selected text-selected-foreground border border-selected shadow-xs font-bold"
            : "text-muted-foreground hover:text-foreground hover:bg-card/60",
        )}
      >
        <LayoutGrid
          className={cn("w-4 h-4", active === null ? "text-selected-foreground" : "text-primary")}
        />
        <span>Tất cả quầy</span>
        <span
          className={cn(
            "font-mono text-2xs font-bold px-1.5 py-0.5 rounded-full tabular-nums",
            active === null
              ? "bg-selected-foreground/20 text-selected-foreground"
              : "bg-card text-foreground border border-border",
          )}
        >
          {totalActiveCount}
        </span>
      </button>

      {items.map((item) => {
        const isActive = active === item.key;
        return (
          <button
            key={item.key}
            type="button"
            aria-pressed={isActive}
            onClick={() => onSelect(item.key, item.stationId)}
            className={cn(
              "min-h-[48px] h-12 px-4 rounded-xl text-xs font-semibold transition flex items-center gap-2 cursor-pointer shrink-0",
              isActive
                ? "bg-selected text-selected-foreground border border-selected shadow-xs font-bold"
                : "text-muted-foreground hover:text-foreground hover:bg-card/60",
            )}
          >
            <ChefHat
              className={cn(
                "w-4 h-4",
                isActive ? "text-selected-foreground" : "text-muted-foreground",
              )}
            />
            <span>{item.label}</span>
            <span
              className={cn(
                "font-mono text-2xs font-bold px-1.5 py-0.5 rounded-full tabular-nums",
                isActive
                  ? "bg-selected-foreground/20 text-selected-foreground"
                  : "bg-card text-foreground border border-border",
              )}
            >
              {item.count}
            </span>
          </button>
        );
      })}
    </div>
  );
}
