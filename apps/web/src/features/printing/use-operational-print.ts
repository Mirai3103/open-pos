import { useMemo } from "react";
import { toast } from "sonner";
import type {
  PreparationUnitResponse,
  SalesServiceSessionResponse,
} from "@/api/generated/models";
import { useActiveStations } from "@/features/catalog/api/use-stations";
import type { BoardTicket, BoardUnit } from "@/features/kds/lib/board";
import { useFeatureEnabled } from "@/features/store-features/api/use-store-features";
import {
  CUP_LABEL_PRINTING_FEATURE,
  KITCHEN_TICKET_PRINTING_FEATURE,
  PREPARATION_STATIONS_FEATURE,
} from "@/features/store-features/lib/store-features";
import {
  buildCupLabelDocuments,
  type CupLabelPaperSize,
} from "@/lib/printing/builders/cup-label";
import {
  buildKitchenTicketDocuments,
  UNASSIGNED_STATION_FILTER,
  UNASSIGNED_STATION_LABEL,
  type KitchenTicketContext,
  type KitchenTicketPaperSize,
  type PrintablePreparationUnit,
} from "@/lib/printing/builders/kitchen-ticket";
import { printService } from "@/lib/printing/service";
import type { PrintDocument, PrintPaperSize } from "@/lib/printing/types";
import {
  usePreferencesStore,
  type KitchenAutoPrintMode,
} from "@/stores/use-preferences-store";
import { useSessionStore } from "@/stores/use-session-store";

export const EMPTY_KITCHEN_TICKET_MESSAGE = "Đơn này không có món cần in phiếu bếp";
export const EMPTY_CUP_LABEL_MESSAGE = "Đơn này không có món cần in tem";
const DEFAULT_PRINT_ERROR_MESSAGE = "Không thể in. Vui lòng kiểm tra máy in và thử lại.";

/** Sentinel key recorded when all stations of an order have already been printed. */
export const ALL_STATIONS_PRINTED_KEY = "__all__";

/**
 * Reports whether printing a kitchen ticket for `stationFilter` (`null` = all stations)
 * should carry the `[IN LẠI]` reprint marker given previously printed keys for the order.
 */
export function isKitchenPrintReprint(
  printedKeys: ReadonlySet<string>,
  stationFilter: string | null,
): boolean {
  if (printedKeys.has(ALL_STATIONS_PRINTED_KEY)) return true;
  if (stationFilter === null) return printedKeys.size > 0;
  return printedKeys.has(stationFilter);
}

/** Returns a new printed-key set recording a completed kitchen ticket print. */
export function recordKitchenPrintKey(
  printedKeys: ReadonlySet<string>,
  stationFilter: string | null,
): ReadonlySet<string> {
  const next = new Set(printedKeys);
  next.add(stationFilter ?? ALL_STATIONS_PRINTED_KEY);
  return next;
}

export interface OperationalPrintResult {
  printed: boolean;
  count: number;
  kind?: "kitchen" | "label";
  empty?: boolean;
  error?: string;
}

export interface StationOption {
  value: string;
  label: string;
  count: number;
}

export interface CancellationPrintInput {
  serviceNumber: number | string;
  serviceMode: "DINE_IN" | "TAKEAWAY" | (string & {});
  tableNames?: readonly string[];
  orderId?: string | null;
  actorName?: string | null;
  reasonLabel?: string | null;
  orderNote?: string | null;
  occurredAt?: Date | string | number;
  units: readonly PrintablePreparationUnit[];
  silentIfEmpty?: boolean;
}

export interface RemakePrintMeta {
  serviceNumber: number | string;
  serviceMode?: "DINE_IN" | "TAKEAWAY" | (string & {});
  tableNames?: readonly string[];
  actorName?: string | null;
  reasonLabel?: string | null;
  orderNote?: string | null;
  occurredAt?: Date | string | number;
}

export interface OperationalPrintDeps {
  canPrintKitchen: boolean;
  canPrintLabels: boolean;
  splitByStation: boolean;
  stationOrder: readonly string[];
  kitchenAutoPrint: KitchenAutoPrintMode;
  kitchenPaper: KitchenTicketPaperSize;
  labelPaper: CupLabelPaperSize;
  labelShowPrice: boolean;
  defaultActorName: string;
  printBatch: (docs: readonly PrintDocument[], paper?: PrintPaperSize) => Promise<void>;
  notifyInfo?: (message: string) => void;
  notifyError?: (message: string) => void;
}

export interface OperationalPrintController {
  canPrintKitchen: boolean;
  canPrintLabels: boolean;
  splitByStation: boolean;
  stationOrder: readonly string[];
  autoPrintAfterSubmit: (
    session: SalesServiceSessionResponse,
    submittedOrderId: string,
    actorName?: string | null,
  ) => Promise<OperationalPrintResult>;
  printOrderKitchenTickets: (
    session: SalesServiceSessionResponse,
    orderId: string,
    opts?: { isReprint?: boolean; stationFilter?: string | null; actorName?: string | null },
  ) => Promise<OperationalPrintResult>;
  printOrderCupLabels: (
    session: SalesServiceSessionResponse,
    orderId: string,
  ) => Promise<OperationalPrintResult>;
  printCancellationTicket: (
    input: CancellationPrintInput,
  ) => Promise<OperationalPrintResult>;
  autoPrintCancellationTicket: (
    input: CancellationPrintInput,
  ) => Promise<OperationalPrintResult>;
  printKdsTicket: (
    ticket: BoardTicket,
    opts?: { isReprint?: boolean; stationFilter?: string | null; actorName?: string | null },
  ) => Promise<OperationalPrintResult>;
  printKdsLabels: (ticket: BoardTicket) => Promise<OperationalPrintResult>;
  printSingleKdsLabel: (ticket: BoardTicket, unit: BoardUnit) => Promise<OperationalPrintResult>;
  printRemakeDocuments: (
    unit: PreparationUnitResponse | PrintablePreparationUnit,
    meta: RemakePrintMeta,
    opts?: { kind?: "kitchen" | "label"; isReprint?: boolean; silentIfEmpty?: boolean },
  ) => Promise<OperationalPrintResult>;
  autoPrintAfterRemake: (
    unit: PreparationUnitResponse | PrintablePreparationUnit,
    meta: RemakePrintMeta,
  ) => Promise<OperationalPrintResult>;
}

const EXCLUDED_TERMINAL_STATES = new Set(["CANCELLED", "WASTED"]);

function isExcludedTerminalState(state: string | undefined): boolean {
  const normalized = state?.trim().toUpperCase();
  return Boolean(normalized && EXCLUDED_TERMINAL_STATES.has(normalized));
}

/** Normalizes a session service mode to `DINE_IN`, `TAKEAWAY`, or an uppercased fallback. */
export function normalizeServiceMode(mode: string | undefined): "DINE_IN" | "TAKEAWAY" | (string & {}) {
  const upper = mode?.trim().toUpperCase();
  if (upper === "DINE_IN") return "DINE_IN";
  if (upper === "TAKEAWAY") return "TAKEAWAY";
  return upper || "TAKEAWAY";
}

/** Extracts trimmed non-empty table names attached to a service session. */
export function extractTableNames(session: SalesServiceSessionResponse): string[] {
  return (session.tables ?? [])
    .map((table) => table.name?.trim() ?? "")
    .filter((name) => name.length > 0);
}

/**
 * Resolves per-unit prices for one submitted Order from `session.checks[].allocations`
 * matched through `order.items[].committed_item_id` (ADR-024: financial data stays in Sales).
 */
export function resolveUnitPriceByOrderItem(
  session: SalesServiceSessionResponse,
  orderId: string,
): Map<string, number> {
  const priceByCommittedItem = new Map<string, number>();

  for (const check of session.checks ?? []) {
    for (const allocation of check.allocations ?? []) {
      const committedId = allocation.committed_item_id;
      if (!committedId) continue;
      if (allocation.withdrawn && priceByCommittedItem.has(committedId)) continue;

      let unitPrice: number | null = null;
      if (
        allocation.committed_quantity != null &&
        allocation.committed_quantity > 0 &&
        allocation.committed_total_vnd != null
      ) {
        unitPrice = Math.round(allocation.committed_total_vnd / allocation.committed_quantity);
      } else if (
        allocation.allocated_quantity != null &&
        allocation.allocated_quantity > 0 &&
        allocation.amount_vnd != null
      ) {
        unitPrice = Math.round(allocation.amount_vnd / allocation.allocated_quantity);
      }

      if (unitPrice !== null && Number.isFinite(unitPrice)) {
        priceByCommittedItem.set(committedId, unitPrice);
      }
    }
  }

  const order = (session.orders ?? []).find((entry) => entry.id === orderId);
  const priceByOrderItem = new Map<string, number>();
  for (const item of order?.items ?? []) {
    if (!item.id || !item.committed_item_id) continue;
    const price = priceByCommittedItem.get(item.committed_item_id);
    if (price !== undefined) {
      priceByOrderItem.set(item.id, price);
    }
  }
  return priceByOrderItem;
}

/**
 * Selects only the preparation units belonging to `orderId`, never leaking prior rounds.
 * Excludes terminal `CANCELLED` and `WASTED` units by default so order reprints and
 * station pickers never list cancelled/wasted items as active work to prepare.
 */
export function selectOrderPrintableUnits(
  session: SalesServiceSessionResponse,
  orderId: string,
  opts?: { includePrice?: boolean; excludeTerminalStates?: boolean },
): PrintablePreparationUnit[] {
  const order = (session.orders ?? []).find((entry) => entry.id === orderId);
  const orderItemIds = new Set(
    (order?.items ?? []).flatMap((item) => (item.id ? [item.id] : [])),
  );
  if (orderItemIds.size === 0) return [];

  const includePrice = opts?.includePrice === true;
  const excludeTerminal = opts?.excludeTerminalStates !== false;
  const priceByOrderItem = includePrice ? resolveUnitPriceByOrderItem(session, orderId) : null;

  return (session.preparation_units ?? [])
    .filter((unit) => {
      if (!unit.order_item_id || !orderItemIds.has(unit.order_item_id)) return false;
      if (excludeTerminal && isExcludedTerminalState(unit.state)) return false;
      return true;
    })
    .map((unit) => ({
      id: unit.id ?? "",
      itemName: unit.item_name ?? "",
      sizeName: unit.size_name ?? null,
      modifiers: (unit.modifiers ?? [])
        .map((modifier) => modifier.option_name?.trim() ?? "")
        .filter((name) => name.length > 0),
      preparationNote: unit.preparation_note ?? null,
      stationName: unit.station_name?.trim() || null,
      skipKitchenTicket: unit.skip_kitchen_ticket ?? false,
      printLabel: unit.print_label ?? false,
      priority: unit.priority,
      state: unit.state,
      unitPriceVnd:
        includePrice && unit.order_item_id
          ? (priceByOrderItem?.get(unit.order_item_id) ?? null)
          : null,
    }));
}

/** Returns `NEW_ORDER` for the session's first order and `ADD_ON` for subsequent rounds. */
export function resolveOrderTicketContext(
  session: SalesServiceSessionResponse,
  orderId: string,
): Extract<KitchenTicketContext, "NEW_ORDER" | "ADD_ON"> {
  const orders = session.orders ?? [];
  if (orders.length <= 1) return "NEW_ORDER";
  return orders[0]?.id === orderId ? "NEW_ORDER" : "ADD_ON";
}

/** Finds the newly created Order ID after a Submit call. */
export function findNewlySubmittedOrderId(
  previousOrderIds: ReadonlySet<string> | null | undefined,
  nextSession: SalesServiceSessionResponse | null | undefined,
): string | null {
  const orders = nextSession?.orders ?? [];
  if (!previousOrderIds || previousOrderIds.size === 0) {
    const lastId = orders[orders.length - 1]?.id;
    return lastId ?? null;
  }
  for (let i = orders.length - 1; i >= 0; i -= 1) {
    const id = orders[i]?.id;
    if (id && !previousOrderIds.has(id)) return id;
  }
  return null;
}

/** Counts eligible non-terminal cup label units for a submitted Order. */
export function countOrderCupLabels(
  session: SalesServiceSessionResponse,
  orderId: string,
): number {
  return selectOrderPrintableUnits(session, orderId).filter((unit) => unit.printLabel).length;
}

function buildStationOptions(
  units: readonly PrintablePreparationUnit[],
  stationOrder?: readonly string[],
): StationOption[] {
  const counts = new Map<string, number>();
  for (const unit of units) {
    if (unit.skipKitchenTicket) continue;
    const key = unit.stationName?.trim() || UNASSIGNED_STATION_FILTER;
    counts.set(key, (counts.get(key) ?? 0) + 1);
  }

  const orderIndex = new Map<string, number>();
  for (const rawName of stationOrder ?? []) {
    const trimmed = rawName.trim();
    if (trimmed && !orderIndex.has(trimmed)) {
      orderIndex.set(trimmed, orderIndex.size);
    }
  }

  return Array.from(counts.entries())
    .sort(([a], [b]) => {
      if (a === UNASSIGNED_STATION_FILTER && b !== UNASSIGNED_STATION_FILTER) return 1;
      if (b === UNASSIGNED_STATION_FILTER && a !== UNASSIGNED_STATION_FILTER) return -1;
      const idxA = orderIndex.get(a);
      const idxB = orderIndex.get(b);
      if (idxA !== undefined && idxB !== undefined) return idxA - idxB;
      if (idxA !== undefined) return -1;
      if (idxB !== undefined) return 1;
      return a.localeCompare(b, "vi");
    })
    .map(([value, count]) => ({
      value,
      label: value === UNASSIGNED_STATION_FILTER ? UNASSIGNED_STATION_LABEL : value,
      count,
    }));
}

/** Distinct printable stations for a POS Order, ordered by active stations. */
export function listOrderStations(
  session: SalesServiceSessionResponse,
  orderId: string,
  stationOrder?: readonly string[],
): StationOption[] {
  return buildStationOptions(selectOrderPrintableUnits(session, orderId), stationOrder);
}

/** Converts a KDS BoardUnit to PrintablePreparationUnit (always without price per ADR-024). */
export function toKdsPrintableUnit(unit: BoardUnit): PrintablePreparationUnit {
  const modifiers =
    unit.modifiers && unit.modifiers.length > 0
      ? unit.modifiers
      : unit.modifierSummary
        ? unit.modifierSummary
            .split(",")
            .map((part) => part.trim())
            .filter(Boolean)
        : [];
  return {
    id: unit.id,
    itemName: unit.itemName,
    sizeName: unit.sizeName,
    modifiers,
    preparationNote: unit.preparationNote,
    stationName: unit.stationName ?? null,
    skipKitchenTicket: unit.skipKitchenTicket ?? false,
    printLabel: unit.printLabel ?? false,
    priority: unit.isRemake ? "REMAKE" : "STANDARD",
    state: unit.state,
    unitPriceVnd: null,
    occurredAt: unit.queuedAt || null,
  };
}

/** Distinct printable stations for a KDS TicketCard, ordered by active stations. */
export function listTicketStations(
  units: readonly BoardUnit[],
  stationOrder?: readonly string[],
): StationOption[] {
  return buildStationOptions(units.map(toKdsPrintableUnit), stationOrder);
}

function isPrintableUnit(
  unit: PreparationUnitResponse | PrintablePreparationUnit,
): unit is PrintablePreparationUnit {
  return "itemName" in unit;
}

function toRemakePrintableUnit(
  unit: PreparationUnitResponse | PrintablePreparationUnit,
): PrintablePreparationUnit {
  if (isPrintableUnit(unit)) {
    return {
      ...unit,
      priority: "REMAKE",
      unitPriceVnd: null,
    };
  }
  return {
    id: unit.id ?? "",
    itemName: unit.item_name ?? "",
    sizeName: unit.size_name ?? null,
    modifiers: (unit.modifiers ?? [])
      .map((m) => m.option_name?.trim() ?? "")
      .filter((name) => name.length > 0),
    preparationNote: unit.preparation_note ?? null,
    stationName: unit.station_name?.trim() || null,
    skipKitchenTicket: unit.skip_kitchen_ticket ?? false,
    printLabel: unit.print_label ?? false,
    priority: "REMAKE",
    state: unit.state,
    unitPriceVnd: null,
  };
}

/** Formats an unknown print transport error into a user-facing Vietnamese message. */
export function formatPrintError(err: unknown): string {
  return err instanceof Error && err.message.trim() ? err.message : DEFAULT_PRINT_ERROR_MESSAGE;
}

/** Pure factory powering {@link useOperationalPrint} for deterministic unit testing. */
export function createOperationalPrintController(
  deps: OperationalPrintDeps,
): OperationalPrintController {
  const safePrint = async (
    docs: readonly PrintDocument[],
    paper: PrintPaperSize,
    emptyMessage: string,
    silentIfEmpty: boolean,
  ): Promise<OperationalPrintResult> => {
    if (docs.length === 0) {
      if (!silentIfEmpty) deps.notifyInfo?.(emptyMessage);
      return { printed: false, count: 0, empty: true };
    }
    try {
      await deps.printBatch(docs, paper);
      return { printed: true, count: docs.length };
    } catch (err) {
      const error = formatPrintError(err);
      deps.notifyError?.(error);
      return { printed: false, count: 0, error };
    }
  };

  const printOrderKitchenTicketsInternal = async (
    session: SalesServiceSessionResponse,
    orderId: string,
    opts?: {
      isReprint?: boolean;
      stationFilter?: string | null;
      actorName?: string | null;
      silentIfEmpty?: boolean;
    },
  ): Promise<OperationalPrintResult> => {
    if (!deps.canPrintKitchen) return { printed: false, count: 0 };
    const order = (session.orders ?? []).find((entry) => entry.id === orderId);
    const units = selectOrderPrintableUnits(session, orderId, { includePrice: false });
    const docs = buildKitchenTicketDocuments({
      orderId,
      serviceNumber: session.service_number ?? "",
      serviceMode: normalizeServiceMode(session.service_mode),
      tableNames: extractTableNames(session),
      actorName: opts?.actorName ?? deps.defaultActorName,
      occurredAt: order?.submitted_at ?? new Date(),
      context: resolveOrderTicketContext(session, orderId),
      orderNote: session.order_note ?? null,
      isReprint: opts?.isReprint ?? false,
      splitByStation: deps.splitByStation,
      stationOrder: deps.stationOrder,
      stationFilter: opts?.stationFilter ?? null,
      paper: deps.kitchenPaper,
      units,
    });
    return safePrint(
      docs,
      deps.kitchenPaper,
      EMPTY_KITCHEN_TICKET_MESSAGE,
      opts?.silentIfEmpty === true,
    );
  };

  const printOrderCupLabelsInternal = async (
    session: SalesServiceSessionResponse,
    orderId: string,
    silentIfEmpty: boolean,
  ): Promise<OperationalPrintResult> => {
    if (!deps.canPrintLabels) return { printed: false, count: 0 };
    const order = (session.orders ?? []).find((entry) => entry.id === orderId);
    const units = selectOrderPrintableUnits(session, orderId, {
      includePrice: deps.labelShowPrice,
    });
    const docs = buildCupLabelDocuments({
      orderId,
      serviceNumber: session.service_number ?? "",
      serviceMode: normalizeServiceMode(session.service_mode),
      tableNames: extractTableNames(session),
      occurredAt: order?.submitted_at ?? new Date(),
      paper: deps.labelPaper,
      showPrice: deps.labelShowPrice,
      units,
    });
    return safePrint(docs, deps.labelPaper, EMPTY_CUP_LABEL_MESSAGE, silentIfEmpty);
  };

  const printCancellationTicket = async (
    input: CancellationPrintInput,
  ): Promise<OperationalPrintResult> => {
    if (!deps.canPrintKitchen) return { printed: false, count: 0 };
    const docs = buildKitchenTicketDocuments({
      orderId: input.orderId ?? null,
      serviceNumber: input.serviceNumber,
      serviceMode: normalizeServiceMode(input.serviceMode),
      tableNames: input.tableNames,
      actorName: input.actorName ?? deps.defaultActorName,
      occurredAt: input.occurredAt ?? new Date(),
      context: "CANCELLATION",
      reasonLabel: input.reasonLabel ?? null,
      orderNote: input.orderNote ?? null,
      splitByStation: deps.splitByStation,
      stationOrder: deps.stationOrder,
      paper: deps.kitchenPaper,
      units: input.units,
    });
    return safePrint(
      docs,
      deps.kitchenPaper,
      EMPTY_KITCHEN_TICKET_MESSAGE,
      input.silentIfEmpty === true,
    );
  };

  const printRemakeDocuments = async (
    unit: PreparationUnitResponse | PrintablePreparationUnit,
    meta: RemakePrintMeta,
    opts?: { kind?: "kitchen" | "label"; isReprint?: boolean; silentIfEmpty?: boolean },
  ): Promise<OperationalPrintResult> => {
    const printable = toRemakePrintableUnit(unit);
    const serviceMode =
      meta.serviceMode ??
      ((meta.tableNames?.length ?? 0) > 0 ? "DINE_IN" : "TAKEAWAY");
    const kind = opts?.kind ?? "kitchen";

    if (kind === "label") {
      if (!deps.canPrintLabels) return { printed: false, count: 0 };
      const docs = buildCupLabelDocuments({
        orderId: printable.id || undefined,
        serviceNumber: meta.serviceNumber,
        serviceMode: normalizeServiceMode(serviceMode),
        tableNames: meta.tableNames,
        occurredAt: meta.occurredAt ?? new Date(),
        paper: deps.labelPaper,
        showPrice: false, // ADR-024: KDS never prints prices
        units: [printable],
      });
      return safePrint(
        docs,
        deps.labelPaper,
        EMPTY_CUP_LABEL_MESSAGE,
        opts?.silentIfEmpty === true,
      );
    }

    if (!deps.canPrintKitchen) return { printed: false, count: 0 };
    const docs = buildKitchenTicketDocuments({
      orderId: printable.id || undefined,
      serviceNumber: meta.serviceNumber,
      serviceMode: normalizeServiceMode(serviceMode),
      tableNames: meta.tableNames,
      actorName: meta.actorName ?? deps.defaultActorName,
      occurredAt: meta.occurredAt ?? new Date(),
      context: "REMAKE",
      reasonLabel: meta.reasonLabel ?? null,
      orderNote: meta.orderNote ?? null,
      isReprint: opts?.isReprint ?? false,
      splitByStation: deps.splitByStation,
      stationOrder: deps.stationOrder,
      paper: deps.kitchenPaper,
      units: [printable],
    });
    return safePrint(
      docs,
      deps.kitchenPaper,
      EMPTY_KITCHEN_TICKET_MESSAGE,
      opts?.silentIfEmpty === true,
    );
  };

  return {
    canPrintKitchen: deps.canPrintKitchen,
    canPrintLabels: deps.canPrintLabels,
    splitByStation: deps.splitByStation,
    stationOrder: deps.stationOrder,

    autoPrintAfterSubmit: async (session, submittedOrderId, actorName) => {
      if (deps.kitchenAutoPrint === "kitchen" && deps.canPrintKitchen) {
        const res = await printOrderKitchenTicketsInternal(session, submittedOrderId, {
          actorName,
          isReprint: false,
          silentIfEmpty: true,
        });
        return { ...res, kind: "kitchen" };
      }
      if (deps.kitchenAutoPrint === "label" && deps.canPrintLabels) {
        const res = await printOrderCupLabelsInternal(session, submittedOrderId, true);
        return { ...res, kind: "label" };
      }
      return { printed: false, count: 0 };
    },

    printOrderKitchenTickets: (session, orderId, opts) =>
      printOrderKitchenTicketsInternal(session, orderId, {
        ...opts,
        silentIfEmpty: false,
      }),

    printOrderCupLabels: (session, orderId) =>
      printOrderCupLabelsInternal(session, orderId, false),

    printCancellationTicket,

    autoPrintCancellationTicket: async (input) => {
      if (deps.kitchenAutoPrint !== "kitchen" || !deps.canPrintKitchen) {
        return { printed: false, count: 0 };
      }
      return printCancellationTicket({ ...input, silentIfEmpty: true });
    },

    printKdsTicket: async (ticket, opts) => {
      if (!deps.canPrintKitchen) return { printed: false, count: 0 };
      const units = ticket.units.map(toKdsPrintableUnit);
      const earliestQueuedAt =
        ticket.units.reduce<string | null>((earliest, unit) => {
          if (!unit.queuedAt) return earliest;
          if (!earliest) return unit.queuedAt;
          return unit.queuedAt < earliest ? unit.queuedAt : earliest;
        }, null) ?? new Date();
      const docs = buildKitchenTicketDocuments({
        orderId: ticket.serviceNumber,
        serviceNumber: ticket.serviceNumber,
        serviceMode: ticket.serviceMode,
        tableNames: ticket.tableNames,
        actorName: opts?.actorName ?? deps.defaultActorName,
        occurredAt: earliestQueuedAt,
        context: "NEW_ORDER",
        orderNote: ticket.orderNote ?? null,
        isReprint: opts?.isReprint ?? true,
        splitByStation: deps.splitByStation,
        stationOrder: deps.stationOrder,
        stationFilter: opts?.stationFilter ?? null,
        paper: deps.kitchenPaper,
        units,
      });
      return safePrint(docs, deps.kitchenPaper, EMPTY_KITCHEN_TICKET_MESSAGE, false);
    },

    printKdsLabels: async (ticket) => {
      if (!deps.canPrintLabels) return { printed: false, count: 0 };
      const units = ticket.units.map(toKdsPrintableUnit);
      const earliestQueuedAt =
        ticket.units.reduce<string | null>((earliest, unit) => {
          if (!unit.queuedAt) return earliest;
          if (!earliest) return unit.queuedAt;
          return unit.queuedAt < earliest ? unit.queuedAt : earliest;
        }, null) ?? new Date();
      const docs = buildCupLabelDocuments({
        orderId: ticket.serviceNumber,
        serviceNumber: ticket.serviceNumber,
        serviceMode: ticket.serviceMode,
        tableNames: ticket.tableNames,
        occurredAt: earliestQueuedAt,
        paper: deps.labelPaper,
        showPrice: false, // ADR-024: KDS never prints prices
        units,
      });
      return safePrint(docs, deps.labelPaper, EMPTY_CUP_LABEL_MESSAGE, false);
    },

    printSingleKdsLabel: async (ticket, unit) => {
      if (!deps.canPrintLabels) return { printed: false, count: 0 };
      const allUnits = ticket.units.map(toKdsPrintableUnit);
      const units = allUnits.some((entry) => entry.id === unit.id)
        ? allUnits
        : [toKdsPrintableUnit(unit)];
      const docs = buildCupLabelDocuments({
        orderId: ticket.serviceNumber,
        serviceNumber: ticket.serviceNumber,
        serviceMode: ticket.serviceMode,
        tableNames: ticket.tableNames,
        occurredAt: unit.queuedAt || new Date(),
        paper: deps.labelPaper,
        showPrice: false, // ADR-024: KDS never prints prices
        targetUnitId: unit.id,
        units,
      });
      return safePrint(docs, deps.labelPaper, EMPTY_CUP_LABEL_MESSAGE, false);
    },

    printRemakeDocuments,

    autoPrintAfterRemake: async (unit, meta) => {
      if (deps.kitchenAutoPrint !== "kitchen" || !deps.canPrintKitchen) {
        return { printed: false, count: 0 };
      }
      return printRemakeDocuments(unit, meta, { kind: "kitchen", silentIfEmpty: true });
    },
  };
}

export interface UseOperationalPrintOptions {
  onNotify?: (notice: { tone: "info" | "error"; message: string }) => void;
}

/**
 * Operational printing hook shared by POS and KDS: reads Store Features, per-device
 * print preferences, active station ordering, and current actor, and exposes safe
 * non-throwing print helpers backed by {@link printService}.
 */
export function useOperationalPrint(
  options?: UseOperationalPrintOptions,
): OperationalPrintController {
  const canPrintKitchen = useFeatureEnabled(KITCHEN_TICKET_PRINTING_FEATURE);
  const canPrintLabels = useFeatureEnabled(CUP_LABEL_PRINTING_FEATURE);
  const splitByStation = useFeatureEnabled(PREPARATION_STATIONS_FEATURE);
  const { stations } = useActiveStations({ enabled: splitByStation });
  const kitchenAutoPrint = usePreferencesStore((s) => s.kitchenAutoPrint);
  const kitchenPaper = usePreferencesStore((s) => s.kitchenPaper);
  const labelPaper = usePreferencesStore((s) => s.labelPaper);
  const labelShowPrice = usePreferencesStore((s) => s.labelShowPrice);
  const displayName = useSessionStore((s) => s.displayName);
  const loginCode = useSessionStore((s) => s.loginCode);
  const defaultActorName = displayName || loginCode || "Nhân viên";
  const onNotify = options?.onNotify;

  const stationOrder = useMemo(
    () => stations.map((station) => station.name),
    [stations],
  );

  return useMemo(
    () =>
      createOperationalPrintController({
        canPrintKitchen,
        canPrintLabels,
        splitByStation,
        stationOrder,
        kitchenAutoPrint,
        kitchenPaper,
        labelPaper,
        labelShowPrice,
        defaultActorName,
        printBatch: (docs, paper) => printService.printBatch(docs, paper),
        notifyInfo: (message) => {
          if (onNotify) onNotify({ tone: "info", message });
          else toast.info(message);
        },
        notifyError: (message) => {
          if (onNotify) onNotify({ tone: "error", message });
          else toast.error(message);
        },
      }),
    [
      canPrintKitchen,
      canPrintLabels,
      splitByStation,
      stationOrder,
      kitchenAutoPrint,
      kitchenPaper,
      labelPaper,
      labelShowPrice,
      defaultActorName,
      onNotify,
    ],
  );
}
