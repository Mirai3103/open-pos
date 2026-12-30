import type {
  PreparationUnitResponse,
  SalesCompletedSaleResponse,
  SalesServiceSessionResponse,
  StoreProfileResponse,
} from "@/api/generated/models";
import type { BoardTicket, BoardUnit } from "@/features/kds/lib/board";
import {
  hasMultipleOpenChecks,
  isPostPaymentPhase,
  listLiveChecks,
  selectOpenCheck,
  type PosPhase,
} from "@/features/pos/lib/phase";
import {
  buildCupLabelDocuments,
  type CupLabelPaperSize,
} from "@/lib/printing/builders/cup-label";
import {
  buildCompletedSaleReceiptDocuments,
  buildPaymentReceiptDocuments,
  buildPreCheckDocument,
  isLiveSettledCheck,
  type ReceiptPaperSize,
} from "@/lib/printing/builders/customer-bill";
import {
  buildKitchenTicketDocuments,
  UNASSIGNED_STATION_FILTER,
  UNASSIGNED_STATION_LABEL,
  type KitchenTicketContext,
  type KitchenTicketPaperSize,
  type PrintablePreparationUnit,
} from "@/lib/printing/builders/kitchen-ticket";
import type { PrintService } from "@/lib/printing/service";
import type { PrintDocument, PrintPaperSize } from "@/lib/printing/types";
import type {
  KitchenAutoPrintMode,
} from "@/stores/use-preferences-store";

export const EMPTY_KITCHEN_TICKET_MESSAGE = "Đơn này không có món cần in phiếu bếp";
export const EMPTY_CUP_LABEL_MESSAGE = "Đơn này không có món cần in tem";
export const EMPTY_PRE_CHECK_MESSAGE = "Đơn này chưa có khoản cần thu để in tạm tính";
export const EMPTY_SESSION_RECEIPT_MESSAGE = "Đơn này chưa được thanh toán";
export const EMPTY_COMPLETED_SALE_RECEIPT_MESSAGE = "Không tìm thấy phiếu thanh toán để in";
const DEFAULT_PRINT_ERROR_MESSAGE = "Không thể in. Vui lòng kiểm tra máy in và thử lại.";

/** Sentinel key recorded when all stations of an order have already been printed. */
export const ALL_STATIONS_PRINTED_KEY = "__all__";

export interface PrintNotice {
  tone: "info" | "error";
  message: string;
}

export type PrintNotify = (notice: PrintNotice) => void;

export interface PrintResult {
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

export interface AutoPrintAfterPaymentInput {
  session: SalesServiceSessionResponse;
  serviceMode: "DINE_IN" | "TAKEAWAY";
  checkId?: string;
  submittedOrderId?: string | null;
  submitSucceeded?: boolean;
  actorName?: string | null;
}

export interface AutoPrintAfterPaymentOutcome {
  printedReceipt: boolean;
  printedKitchen: boolean;
  printedLabels: boolean;
  error?: string;
}

export interface SessionPrintCapabilities {
  canPrintKitchen: boolean;
  canPrintLabels: boolean;
}

export interface SessionPrintActions {
  preCheck: boolean;
  receipt: boolean;
  kitchenTicket: boolean;
  cupLabel: boolean;
}

export interface SessionPrintHandle extends SessionPrintCapabilities {
  splitByStation: boolean;
  stationOrder: readonly string[];
  printOrderKitchenTickets: (
    session: SalesServiceSessionResponse,
    orderId: string,
    opts?: { isReprint?: boolean; stationFilter?: string | null; actorName?: string | null },
  ) => Promise<PrintResult>;
  printOrderCupLabels: (
    session: SalesServiceSessionResponse,
    orderId: string,
  ) => Promise<PrintResult>;
  printPreCheck: (
    session: SalesServiceSessionResponse,
    opts?: { checkId?: string },
  ) => Promise<PrintResult>;
  printSessionReceipt: (
    session: SalesServiceSessionResponse,
    opts?: { checkId?: string; isReprint?: boolean },
  ) => Promise<PrintResult>;
}

export interface PosPrintDeps {
  storeProfile: StoreProfileResponse | null;
  canPrintKitchen: boolean;
  canPrintLabels: boolean;
  splitByStation: boolean;
  stationOrder: readonly string[];
  kitchenAutoPrint: KitchenAutoPrintMode;
  kitchenPaper: KitchenTicketPaperSize;
  labelPaper: CupLabelPaperSize;
  labelShowPrice: boolean;
  receiptAutoPrint: boolean;
  receiptPaper: ReceiptPaperSize;
  receiptShowQr: boolean;
  defaultActorName: string;
  printService: PrintService;
  onNotify?: PrintNotify;
}

export interface PosPrintController extends SessionPrintHandle {
  autoPrintAfterSubmit: (
    session: SalesServiceSessionResponse,
    submittedOrderId: string,
    actorName?: string | null,
  ) => Promise<PrintResult>;
  printCancellationTicket: (input: CancellationPrintInput) => Promise<PrintResult>;
  autoPrintCancellationTicket: (input: CancellationPrintInput) => Promise<PrintResult>;
  printKdsTicket: (
    ticket: BoardTicket,
    opts?: { isReprint?: boolean; stationFilter?: string | null; actorName?: string | null },
  ) => Promise<PrintResult>;
  printKdsLabels: (ticket: BoardTicket) => Promise<PrintResult>;
  printSingleKdsLabel: (ticket: BoardTicket, unit: BoardUnit) => Promise<PrintResult>;
  printRemakeDocuments: (
    unit: PreparationUnitResponse | PrintablePreparationUnit,
    meta: RemakePrintMeta,
    opts?: { kind?: "kitchen" | "label"; isReprint?: boolean; silentIfEmpty?: boolean },
  ) => Promise<PrintResult>;
  autoPrintAfterRemake: (
    unit: PreparationUnitResponse | PrintablePreparationUnit,
    meta: RemakePrintMeta,
  ) => Promise<PrintResult>;
  printCompletedSaleReceipt: (sale: SalesCompletedSaleResponse) => Promise<PrintResult>;
  autoPrintAfterPayment: (
    input: AutoPrintAfterPaymentInput,
  ) => Promise<AutoPrintAfterPaymentOutcome>;
}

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

/**
 * One pure derivation of which print actions a Session exposes across POS,
 * Dine-In, Check, and Pending Orders views.
 */
export function deriveSessionPrintActions(
  session: SalesServiceSessionResponse | null | undefined,
  phase: PosPhase,
  capabilities: SessionPrintCapabilities,
): SessionPrintActions {
  const openCheck = selectOpenCheck(session);
  const draftItems = session?.draft?.state === "EDITABLE" ? (session.draft.items ?? []) : [];
  const submittedOrders = (session?.orders ?? []).filter((order) => Boolean(order.id));
  return {
    preCheck:
      phase === "AWAITING_PAYMENT" &&
      Boolean(openCheck && (openCheck.balance_vnd ?? 0) > 0) &&
      !hasMultipleOpenChecks(session) &&
      draftItems.length === 0,
    receipt: isPostPaymentPhase(phase) && listLiveChecks(session).some(isLiveSettledCheck),
    kitchenTicket: capabilities.canPrintKitchen && submittedOrders.length > 0,
    cupLabel: capabilities.canPrintLabels && submittedOrders.length > 0,
  };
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

const NO_OP_OUTCOME: AutoPrintAfterPaymentOutcome = {
  printedReceipt: false,
  printedKitchen: false,
  printedLabels: false,
};

/** Pure factory powering {@link usePosPrint} for deterministic unit testing. */
export function createPosPrintController(deps: PosPrintDeps): PosPrintController {
  const notify = (notice: PrintNotice) => {
    try {
      deps.onNotify?.(notice);
    } catch {
      // Printing notifications must never break a money path.
    }
  };

  const safePrint = async (
    docs: readonly PrintDocument[],
    paper: PrintPaperSize,
    opts?: { emptyMessage?: string; silentIfEmpty?: boolean },
  ): Promise<PrintResult> => {
    if (docs.length === 0) {
      if (opts?.emptyMessage && opts.silentIfEmpty !== true) {
        notify({ tone: "info", message: opts.emptyMessage });
      }
      return { printed: false, count: 0, empty: true };
    }
    try {
      await deps.printService.printBatch(docs, paper);
      return { printed: true, count: docs.length };
    } catch (err) {
      const error = formatPrintError(err);
      notify({ tone: "error", message: error });
      return { printed: false, count: 0, error };
    }
  };

  const buildOrderKitchenDocs = (
    session: SalesServiceSessionResponse,
    orderId: string,
    opts: {
      isReprint: boolean;
      stationFilter?: string | null;
      actorName?: string | null;
      paper?: KitchenTicketPaperSize;
    },
  ): PrintDocument[] => {
    const order = (session.orders ?? []).find((entry) => entry.id === orderId);
    const units = selectOrderPrintableUnits(session, orderId, { includePrice: false });
    return buildKitchenTicketDocuments({
      orderId,
      serviceNumber: session.service_number ?? "",
      serviceMode: normalizeServiceMode(session.service_mode),
      tableNames: extractTableNames(session),
      actorName: opts.actorName ?? deps.defaultActorName,
      occurredAt: order?.submitted_at ?? new Date(),
      context: resolveOrderTicketContext(session, orderId),
      orderNote: session.order_note ?? null,
      isReprint: opts.isReprint,
      splitByStation: deps.splitByStation,
      stationOrder: deps.stationOrder,
      stationFilter: opts.stationFilter ?? null,
      paper: opts.paper ?? deps.kitchenPaper,
      units,
    });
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
  ): Promise<PrintResult> => {
    if (!deps.canPrintKitchen) return { printed: false, count: 0 };
    const docs = buildOrderKitchenDocs(session, orderId, {
      isReprint: opts?.isReprint ?? false,
      stationFilter: opts?.stationFilter ?? null,
      actorName: opts?.actorName,
    });
    return safePrint(docs, deps.kitchenPaper, {
      emptyMessage: EMPTY_KITCHEN_TICKET_MESSAGE,
      silentIfEmpty: opts?.silentIfEmpty === true,
    });
  };

  const buildOrderCupLabelDocs = (
    session: SalesServiceSessionResponse,
    orderId: string,
  ): PrintDocument[] => {
    const order = (session.orders ?? []).find((entry) => entry.id === orderId);
    const units = selectOrderPrintableUnits(session, orderId, {
      includePrice: deps.labelShowPrice,
    });
    return buildCupLabelDocuments({
      orderId,
      serviceNumber: session.service_number ?? "",
      serviceMode: normalizeServiceMode(session.service_mode),
      tableNames: extractTableNames(session),
      occurredAt: order?.submitted_at ?? new Date(),
      paper: deps.labelPaper,
      showPrice: deps.labelShowPrice,
      units,
    });
  };

  const printOrderCupLabelsInternal = async (
    session: SalesServiceSessionResponse,
    orderId: string,
    silentIfEmpty: boolean,
  ): Promise<PrintResult> => {
    if (!deps.canPrintLabels) return { printed: false, count: 0 };
    const docs = buildOrderCupLabelDocs(session, orderId);
    return safePrint(docs, deps.labelPaper, {
      emptyMessage: EMPTY_CUP_LABEL_MESSAGE,
      silentIfEmpty,
    });
  };

  const autoPrintAfterSubmitInternal = async (
    session: SalesServiceSessionResponse,
    submittedOrderId: string,
    actorName?: string | null,
  ): Promise<PrintResult> => {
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
  };

  const printCancellationTicket = async (
    input: CancellationPrintInput,
  ): Promise<PrintResult> => {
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
    return safePrint(docs, deps.kitchenPaper, {
      emptyMessage: EMPTY_KITCHEN_TICKET_MESSAGE,
      silentIfEmpty: input.silentIfEmpty === true,
    });
  };

  const printRemakeDocuments = async (
    unit: PreparationUnitResponse | PrintablePreparationUnit,
    meta: RemakePrintMeta,
    opts?: { kind?: "kitchen" | "label"; isReprint?: boolean; silentIfEmpty?: boolean },
  ): Promise<PrintResult> => {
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
      return safePrint(docs, deps.labelPaper, {
        emptyMessage: EMPTY_CUP_LABEL_MESSAGE,
        silentIfEmpty: opts?.silentIfEmpty === true,
      });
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
    return safePrint(docs, deps.kitchenPaper, {
      emptyMessage: EMPTY_KITCHEN_TICKET_MESSAGE,
      silentIfEmpty: opts?.silentIfEmpty === true,
    });
  };

  const printAutoReceiptOnly = async (
    receiptDocs: readonly PrintDocument[],
  ): Promise<AutoPrintAfterPaymentOutcome> => {
    if (receiptDocs.length === 0) {
      return NO_OP_OUTCOME;
    }
    const res = await safePrint(receiptDocs, deps.receiptPaper);
    if (!res.printed) {
      return { ...NO_OP_OUTCOME, ...(res.error ? { error: res.error } : {}) };
    }
    return { printedReceipt: true, printedKitchen: false, printedLabels: false };
  };

  return {
    canPrintKitchen: deps.canPrintKitchen,
    canPrintLabels: deps.canPrintLabels,
    splitByStation: deps.splitByStation,
    stationOrder: deps.stationOrder,

    autoPrintAfterSubmit: autoPrintAfterSubmitInternal,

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
      return safePrint(docs, deps.kitchenPaper, {
        emptyMessage: EMPTY_KITCHEN_TICKET_MESSAGE,
      });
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
      return safePrint(docs, deps.labelPaper, {
        emptyMessage: EMPTY_CUP_LABEL_MESSAGE,
      });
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
      return safePrint(docs, deps.labelPaper, {
        emptyMessage: EMPTY_CUP_LABEL_MESSAGE,
      });
    },

    printRemakeDocuments,

    autoPrintAfterRemake: async (unit, meta) => {
      if (deps.kitchenAutoPrint !== "kitchen" || !deps.canPrintKitchen) {
        return { printed: false, count: 0 };
      }
      return printRemakeDocuments(unit, meta, { kind: "kitchen", silentIfEmpty: true });
    },

    printPreCheck: async (session, opts) => {
      const doc = buildPreCheckDocument({
        session,
        checkId: opts?.checkId,
        storeProfile: deps.storeProfile,
        actorName: deps.defaultActorName,
        paper: deps.receiptPaper,
        showQr: deps.receiptShowQr,
      });
      if (!doc) {
        notify({ tone: "info", message: EMPTY_PRE_CHECK_MESSAGE });
        return { printed: false, count: 0, empty: true };
      }
      return safePrint([doc], deps.receiptPaper);
    },

    printSessionReceipt: async (session, opts) => {
      const docs = buildPaymentReceiptDocuments({
        session,
        checkId: opts?.checkId,
        storeProfile: deps.storeProfile,
        actorName: deps.defaultActorName,
        isReprint: opts?.isReprint ?? false,
        paper: deps.receiptPaper,
      });
      if (docs.length === 0) {
        notify({ tone: "info", message: EMPTY_SESSION_RECEIPT_MESSAGE });
        return { printed: false, count: 0, empty: true };
      }
      return safePrint(docs, deps.receiptPaper);
    },

    printCompletedSaleReceipt: async (sale) => {
      const docs = buildCompletedSaleReceiptDocuments({
        sale,
        storeProfile: deps.storeProfile,
        actorName: sale.completed_by_display_name?.trim() || deps.defaultActorName,
        isReprint: true,
        paper: deps.receiptPaper,
      });
      if (docs.length === 0) {
        notify({ tone: "info", message: EMPTY_COMPLETED_SALE_RECEIPT_MESSAGE });
        return { printed: false, count: 0, empty: true };
      }
      return safePrint(docs, deps.receiptPaper);
    },

    autoPrintAfterPayment: async (input) => {
      const actorName = input.actorName ?? deps.defaultActorName;

      if (input.serviceMode === "DINE_IN") {
        if (!deps.receiptAutoPrint) {
          return NO_OP_OUTCOME;
        }
        const receiptDocs = buildPaymentReceiptDocuments({
          session: input.session,
          checkId: input.checkId,
          storeProfile: deps.storeProfile,
          actorName,
          isReprint: false,
          paper: deps.receiptPaper,
        });
        return printAutoReceiptOnly(receiptDocs);
      }

      if (!deps.receiptAutoPrint) {
        if (input.submitSucceeded === true && input.submittedOrderId) {
          const res = await autoPrintAfterSubmitInternal(
            input.session,
            input.submittedOrderId,
            input.actorName,
          );
          return {
            printedReceipt: false,
            printedKitchen: res.printed && res.kind === "kitchen",
            printedLabels: res.printed && res.kind === "label",
            ...(res.error ? { error: res.error } : {}),
          };
        }
        return NO_OP_OUTCOME;
      }

      const receiptDocs = buildPaymentReceiptDocuments({
        session: input.session,
        checkId: input.checkId,
        storeProfile: deps.storeProfile,
        actorName,
        isReprint: false,
        paper: deps.receiptPaper,
      });

      const canBatchWithKitchen =
        input.submitSucceeded === true &&
        Boolean(input.submittedOrderId) &&
        deps.canPrintKitchen &&
        deps.kitchenAutoPrint === "kitchen" &&
        deps.receiptPaper === deps.kitchenPaper;

      if (!canBatchWithKitchen) {
        return printAutoReceiptOnly(receiptDocs);
      }

      const orderId = input.submittedOrderId!;
      const kitchenDocs = buildOrderKitchenDocs(input.session, orderId, {
        isReprint: false,
        actorName,
        paper: deps.receiptPaper,
      });

      const batch = [...receiptDocs, ...kitchenDocs];
      if (batch.length === 0) {
        return NO_OP_OUTCOME;
      }

      const res = await safePrint(batch, deps.receiptPaper);
      if (!res.printed) {
        return { ...NO_OP_OUTCOME, ...(res.error ? { error: res.error } : {}) };
      }
      return {
        printedReceipt: receiptDocs.length > 0,
        printedKitchen: kitchenDocs.length > 0,
        printedLabels: false,
      };
    },
  };
}
