import type {
  PreparationQueueUnitResponse,
  PreparationBulkAdvanceOutcome,
} from "@/api/generated/models";
import {
  UNASSIGNED_STATION_FILTER,
  UNASSIGNED_STATION_LABEL,
} from "@/lib/printing/builders/kitchen-ticket";

export { UNASSIGNED_STATION_FILTER, UNASSIGNED_STATION_LABEL };

export type ColumnKey = "QUEUED" | "IN_PREPARATION" | "READY";

export const COLUMN_KEYS: ColumnKey[] = ["QUEUED", "IN_PREPARATION", "READY"];

export const COLUMN_LABELS: Record<ColumnKey, string> = {
  QUEUED: "Chờ pha",
  IN_PREPARATION: "Đang pha",
  READY: "Đã xong",
};

/** The unit's next state, one Advance away (internal/preparation/domain.go's advanceChain). */
export const NEXT_STATE: Record<ColumnKey, string> = {
  QUEUED: "IN_PREPARATION",
  IN_PREPARATION: "READY",
  READY: "FULFILLED",
};

/**
 * The one legal Correct-state target reachable from a unit visible in this
 * column — null from Queued, which has no prior state to revert to.
 */
export const CORRECT_TARGET: Record<ColumnKey, string | null> = {
  QUEUED: null,
  IN_PREPARATION: "QUEUED",
  READY: "IN_PREPARATION",
};

export const PRIMARY_ACTION_LABEL: Record<ColumnKey, string> = {
  QUEUED: "Bắt đầu làm",
  IN_PREPARATION: "Xong món",
  READY: "Đã giao khách",
};

export interface BoardUnit {
  id: string;
  itemName: string;
  sizeName: string | null;
  modifierSummary: string | null;
  modifiers?: string[];
  preparationNote: string | null;
  unitNumber: number;
  state: ColumnKey;
  queuedAt: string;
  inPreparationAt: string | null;
  categoryName: string;
  isRemake: boolean;
  stationName?: string | null;
  skipKitchenTicket?: boolean;
  printLabel?: boolean;
}

export interface BoardTicket {
  serviceNumber: string;
  serviceMode: "DINE_IN" | "TAKEAWAY";
  tableNames: string[];
  orderNote?: string | null;
  units: BoardUnit[];
}

export type Board = Record<ColumnKey, BoardTicket[]>;

function isColumnKey(state: string | undefined): state is ColumnKey {
  return state === "QUEUED" || state === "IN_PREPARATION" || state === "READY";
}

function toBoardUnit(unit: PreparationQueueUnitResponse): BoardUnit | null {
  if (!unit.id || !isColumnKey(unit.state)) return null;
  const modifiers = (unit.modifiers ?? [])
    .map((modifier) => modifier.option_name?.trim())
    .filter((name): name is string => Boolean(name));
  const modifierSummary = modifiers.join(", ");
  return {
    id: unit.id,
    itemName: unit.item_name ?? "",
    sizeName: unit.size_name ?? null,
    modifierSummary: modifierSummary || null,
    modifiers,
    preparationNote: unit.preparation_note ?? null,
    unitNumber: unit.unit_number ?? 0,
    state: unit.state,
    queuedAt: unit.queued_at ?? "",
    inPreparationAt: unit.in_preparation_at ?? null,
    categoryName: unit.category_name ?? "",
    isRemake: unit.priority === "REMAKE",
    stationName: unit.station_name?.trim() || null,
    skipKitchenTicket: unit.skip_kitchen_ticket ?? false,
    printLabel: unit.print_label ?? false,
  };
}

/**
 * True when this poll brings a Queued unit the previous poll did not have.
 * `prevIds` holds every unit id of the previous poll (null before the first),
 * so a known unit corrected back to Queued does not ring.
 */
export function hasNewUnits(
  prevIds: ReadonlySet<string> | null,
  units: PreparationQueueUnitResponse[] | undefined,
): boolean {
  if (!prevIds) return false;
  return (units ?? []).some((unit) => unit.state === "QUEUED" && !!unit.id && !prevIds.has(unit.id));
}

/** Every category in the active board — exceptional units remain solely for alerts. */
export function distinctCategories(units: PreparationQueueUnitResponse[] | undefined): string[] {
  const seen = new Set<string>();
  for (const unit of units ?? []) {
    if (isColumnKey(unit.state) && unit.category_name) seen.add(unit.category_name);
  }
  return Array.from(seen).sort((a, b) => a.localeCompare(b, "vi"));
}

/** Every station in the active board, sorted Vietnamese-alphabetically with unassigned last. */
export function distinctStations(units: PreparationQueueUnitResponse[] | undefined): string[] {
  const seen = new Set<string>();
  let hasUnassigned = false;
  for (const unit of units ?? []) {
    if (!isColumnKey(unit.state)) continue;
    const station = unit.station_name?.trim() ?? "";
    if (station) seen.add(station);
    else hasUnassigned = true;
  }
  const sorted = Array.from(seen).sort((a, b) => a.localeCompare(b, "vi"));
  if (hasUnassigned) sorted.push(UNASSIGNED_STATION_FILTER);
  return sorted;
}

/** Counts active board units overall and per station key (`__unassigned__` for blank station). */
export function countActiveUnitsByStation(units: PreparationQueueUnitResponse[] | undefined): {
  total: number;
  byStation: Record<string, number>;
} {
  let total = 0;
  const byStation: Record<string, number> = {};
  for (const unit of units ?? []) {
    if (!isColumnKey(unit.state)) continue;
    total += 1;
    const key = unit.station_name?.trim() || UNASSIGNED_STATION_FILTER;
    byStation[key] = (byStation[key] ?? 0) + 1;
  }
  return { total, byStation };
}

export interface KdsStationSelection {
  /** Station name snapshot key (or `__unassigned__`). */
  key: string;
  /** Active catalog station ID when selected from the configured station list. */
  stationId: string | null;
}

/**
 * Resolves the effective KDS station filter key from the operator's selection.
 *
 * - If the selected active catalog station was renamed, follows its new name
 *   via `stationId` so new orders are not hidden.
 * - If the selected station was retired or disappeared from both active
 *   stations and the current queue (once stations have loaded), resets to
 *   `null` ("Tất cả quầy") instead of stranding the board on an empty filter.
 */
export function resolveKdsStationFilter(
  selection: KdsStationSelection | null,
  activeStations: ReadonlyArray<{ id: string; name: string }>,
  queueStations: readonly string[],
  stationsLoaded: boolean,
): string | null {
  if (!selection) return null;

  if (selection.stationId) {
    const activeMatch = activeStations.find((s) => s.id === selection.stationId);
    const activeName = activeMatch?.name.trim();
    if (activeName) return activeName;
    if (!stationsLoaded) return selection.key;
    return queueStations.includes(selection.key) ? selection.key : null;
  }

  if (queueStations.includes(selection.key)) return selection.key;
  if (activeStations.some((s) => s.name.trim() === selection.key)) return selection.key;
  return stationsLoaded ? null : selection.key;
}

function matchesStationFilter(
  raw: PreparationQueueUnitResponse,
  stationFilter: string | null,
): boolean {
  if (!stationFilter) return true;
  const station = raw.station_name?.trim() ?? "";
  if (stationFilter === UNASSIGNED_STATION_FILTER) return station.length === 0;
  return station === stationFilter;
}

/**
 * Groups the queue's active units into three columns, then into ticket cards
 * by service_number within each column — the same service_number can appear
 * as a separate ticket in two columns when its units have split across states
 * (partial handoff). The server already orders `units` by priority lane then
 * queued_at then id, and that order is preserved: no independent sort here.
 */
export function buildBoard(
  units: PreparationQueueUnitResponse[] | undefined,
  categoryFilter: string | null,
  stationFilter: string | null = null,
): Board {
  const board: Board = { QUEUED: [], IN_PREPARATION: [], READY: [] };
  const ticketsByColumn: Record<ColumnKey, Map<string, BoardTicket>> = {
    QUEUED: new Map(),
    IN_PREPARATION: new Map(),
    READY: new Map(),
  };

  for (const raw of units ?? []) {
    if (categoryFilter && raw.category_name !== categoryFilter) continue;
    if (!matchesStationFilter(raw, stationFilter)) continue;
    const unit = toBoardUnit(raw);
    if (!unit) continue;

    const serviceNumber = raw.service_number ?? "";
    const trimmedOrderNote = raw.order_note?.trim() || null;
    const column = ticketsByColumn[unit.state];
    let ticket = column.get(serviceNumber);
    if (!ticket) {
      const serviceMode = raw.service_mode === "DINE_IN" ? "DINE_IN" : "TAKEAWAY";
      ticket = {
        serviceNumber,
        serviceMode,
        tableNames: raw.table_names ?? [],
        orderNote: trimmedOrderNote,
        units: [],
      };
      column.set(serviceNumber, ticket);
      board[unit.state].push(ticket);
    } else if (!ticket.orderNote && trimmedOrderNote) {
      ticket.orderNote = trimmedOrderNote;
    }
    ticket.units.push(unit);
  }

  return board;
}

export function minutesSince(iso: string | null | undefined, nowMs: number): number {
  if (!iso) return 0;
  const at = Date.parse(iso);
  if (Number.isNaN(at)) return 0;
  return Math.max(0, Math.floor((nowMs - at) / 60_000));
}

export function formatElapsed(minutes: number): string {
  return minutes < 1 ? "Vừa xong" : `${minutes} phút`;
}

/** How many of a bulk-advance's per-unit outcomes actually advanced vs. failed. */
export function summarizeBulkOutcomes(
  outcomes: PreparationBulkAdvanceOutcome[],
): { succeeded: number; failed: number } {
  let succeeded = 0;
  let failed = 0;
  for (const outcome of outcomes) {
    if (outcome.status === "FAILED") failed += 1;
    else succeeded += 1;
  }
  return { succeeded, failed };
}
