import { compactTableLabel } from "@/lib/table-label";
import type { PrintBlock, PrintDocument, PrintTicketItemRow } from "../types";
import { formatServiceModeLabel } from "./labels";

/** Display label for units without an assigned preparation station. */
export const UNASSIGNED_STATION_LABEL = "Quầy chung";

/** Sentinel filter value matching unassigned units (`stationName == null` or blank). */
export const UNASSIGNED_STATION_FILTER = "__unassigned__";

/** Supported thermal roll paper widths for kitchen tickets. */
export type KitchenTicketPaperSize = "80mm" | "58mm";

/** Lifecycle event that triggered kitchen ticket printing. */
export type KitchenTicketContext = "NEW_ORDER" | "ADD_ON" | "REMAKE" | "CANCELLATION";

/** Transport-agnostic preparation unit projection consumed by kitchen ticket and cup label builders. */
export interface PrintablePreparationUnit {
  id: string;
  itemName: string;
  sizeName?: string | null;
  modifiers: readonly string[];
  preparationNote?: string | null;
  stationName?: string | null;
  skipKitchenTicket: boolean;
  printLabel: boolean;
  priority?: string;
  state?: string;
  unitPriceVnd?: number | null;
  occurredAt?: Date | string | number | null;
}

/** Input payload for building one or more kitchen ticket {@link PrintDocument}s. */
export interface KitchenTicketBuildInput {
  storeName?: string | null;
  orderId?: string | null;
  serviceNumber: number | string;
  serviceMode: "DINE_IN" | "TAKEAWAY" | (string & {});
  tableNames?: readonly string[];
  actorName?: string | null;
  occurredAt: Date | string | number;
  context: KitchenTicketContext;
  reasonLabel?: string | null;
  orderNote?: string | null;
  isReprint?: boolean;
  splitByStation: boolean;
  stationOrder?: readonly string[];
  stationFilter?: string | null;
  paper: KitchenTicketPaperSize;
  units: readonly PrintablePreparationUnit[];
}

const CONTEXT_TITLES: Record<KitchenTicketContext, string> = {
  NEW_ORDER: "PHIẾU BẾP",
  ADD_ON: "GỌI THÊM",
  REMAKE: "★ LÀM LẠI (ƯU TIÊN)",
  CANCELLATION: "✕ HỦY MÓN",
};

/** Format a timestamp as local `HH:mm` without locale-dependent 24:xx edge cases. */
export function formatTimeHHMM(value: Date | string | number): string {
  const date = value instanceof Date ? value : new Date(value);
  if (Number.isNaN(date.getTime())) {
    return "—";
  }
  const hours = String(date.getHours()).padStart(2, "0");
  const minutes = String(date.getMinutes()).padStart(2, "0");
  return `${hours}:${minutes}`;
}

/** Normalize a service number to `#<number>` form without duplicating leading `#`. */
export function formatServiceRef(serviceNumber: number | string): string {
  const normalized = String(serviceNumber).trim().replace(/^#/, "");
  return `#${normalized}`;
}

function formatKitchenServiceHeadline(
  serviceMode: string,
  serviceNumber: number | string,
  tableNames?: readonly string[],
): string {
  const serviceRef = formatServiceRef(serviceNumber);
  if (serviceMode === "DINE_IN") {
    const cleanTables = (tableNames ?? []).map((t) => t.trim()).filter((t) => t.length > 0);
    if (cleanTables.length > 0) {
      return `${compactTableLabel(cleanTables).toUpperCase()} · ${serviceRef}`;
    }
    return `TẠI CHỖ · ${serviceRef}`;
  }
  if (serviceMode === "TAKEAWAY") {
    return `MANG VỀ · ${serviceRef}`;
  }
  return `${formatServiceModeLabel(serviceMode).toUpperCase()} · ${serviceRef}`;
}

function matchesStationFilter(unit: PrintablePreparationUnit, stationFilter: string): boolean {
  const unitStation = unit.stationName?.trim() || "";
  if (stationFilter === UNASSIGNED_STATION_FILTER) {
    return unitStation.length === 0;
  }
  return unitStation === stationFilter;
}

interface StationGroup {
  stationName: string | null;
  units: PrintablePreparationUnit[];
}

function partitionUnits(
  units: readonly PrintablePreparationUnit[],
  splitByStation: boolean,
  stationOrder?: readonly string[],
): StationGroup[] {
  if (!splitByStation) {
    return [{ stationName: null, units: [...units] }];
  }

  const byStation = new Map<string, PrintablePreparationUnit[]>();
  for (const unit of units) {
    const key = unit.stationName?.trim() || UNASSIGNED_STATION_FILTER;
    const bucket = byStation.get(key);
    if (bucket) {
      bucket.push(unit);
    } else {
      byStation.set(key, [unit]);
    }
  }

  const orderIndex = new Map<string, number>();
  for (const rawName of stationOrder ?? []) {
    const name = rawName.trim();
    if (name && name !== UNASSIGNED_STATION_FILTER && !orderIndex.has(name)) {
      orderIndex.set(name, orderIndex.size);
    }
  }

  const sortedKeys = Array.from(byStation.keys()).sort((a, b) => {
    if (a === UNASSIGNED_STATION_FILTER && b !== UNASSIGNED_STATION_FILTER) return 1;
    if (b === UNASSIGNED_STATION_FILTER && a !== UNASSIGNED_STATION_FILTER) return -1;

    const idxA = orderIndex.get(a);
    const idxB = orderIndex.get(b);
    if (idxA !== undefined && idxB !== undefined) {
      return idxA - idxB;
    }
    if (idxA !== undefined) return -1;
    if (idxB !== undefined) return 1;

    return a.localeCompare(b, "vi");
  });

  return sortedKeys.map((key) => ({
    stationName: key === UNASSIGNED_STATION_FILTER ? UNASSIGNED_STATION_LABEL : key,
    units: byStation.get(key)!,
  }));
}

function consolidateTicketItems(
  units: readonly PrintablePreparationUnit[],
  context: KitchenTicketContext,
): PrintTicketItemRow[] {
  const rowsByKey = new Map<string, PrintTicketItemRow>();

  for (const unit of units) {
    const itemName = unit.itemName.trim();
    const sizeName = unit.sizeName?.trim() || null;
    const cleanModifiers = unit.modifiers.map((m) => m.trim()).filter((m) => m.length > 0);
    const sortedModifiers = [...cleanModifiers].sort((a, b) => a.localeCompare(b, "vi"));
    const note = unit.preparationNote?.trim() || null;
    const priorityKey = unit.priority?.trim().toUpperCase() || "NORMAL";

    const badge: PrintTicketItemRow["badge"] =
      context === "CANCELLATION"
        ? "CANCELLED"
        : context === "REMAKE" || priorityKey === "REMAKE"
          ? "REMAKE"
          : undefined;

    const key = JSON.stringify([itemName, sizeName ?? "", sortedModifiers, note ?? "", priorityKey]);
    const existing = rowsByKey.get(key);
    if (existing) {
      existing.quantity += 1;
      continue;
    }

    const row: PrintTicketItemRow = {
      quantity: 1,
      itemName,
      sizeName,
      modifiers: cleanModifiers,
      note,
    };
    if (badge) {
      row.badge = badge;
    }
    rowsByKey.set(key, row);
  }

  return Array.from(rowsByKey.values());
}

/**
 * Pure builder producing zero or more thermal kitchen ticket {@link PrintDocument}s
 * partitioned by preparation station (or combined into one ticket) with identical-item consolidation.
 */
export function buildKitchenTicketDocuments(input: KitchenTicketBuildInput): PrintDocument[] {
  const filter = input.stationFilter?.trim() || "";
  const eligibleUnits = input.units.filter((unit) => {
    if (unit.skipKitchenTicket) return false;
    if (filter && !matchesStationFilter(unit, filter)) return false;
    return true;
  });

  if (eligibleUnits.length === 0) {
    return [];
  }

  const groups = partitionUnits(eligibleUnits, input.splitByStation, input.stationOrder);
  const baseContextTitle = CONTEXT_TITLES[input.context];
  const fullContextTitle = input.isReprint ? `[IN LẠI] ${baseContextTitle}` : baseContextTitle;
  const serviceHeadline = formatKitchenServiceHeadline(
    input.serviceMode,
    input.serviceNumber,
    input.tableNames,
  );
  const timeText = formatTimeHHMM(input.occurredAt);
  const actorName = input.actorName?.trim() || "Nhân viên";
  const reasonLabel = input.reasonLabel?.trim() || "";
  const orderNote = input.orderNote?.trim() || "";
  const orderKey =
    input.orderId?.trim() || String(input.serviceNumber).trim().replace(/^#/, "") || "order";
  const isAlertContext = input.context === "REMAKE" || input.context === "CANCELLATION";

  return groups.map((group, index) => {
    const items = consolidateTicketItems(group.units, input.context);
    const totalQty = items.reduce((sum, row) => sum + row.quantity, 0);

    const blocks: PrintBlock[] = [];

    if (input.splitByStation && group.stationName) {
      blocks.push({
        type: "banner",
        text: group.stationName,
        counter: groups.length > 1 ? `${index + 1}/${groups.length}` : null,
        tone: "station",
      });
    }

    if (isAlertContext) {
      blocks.push({
        type: "banner",
        text: fullContextTitle,
        counter: null,
        tone: "alert",
      });
      blocks.push({
        type: "header",
        storeName: "",
        title: serviceHeadline,
      });
    } else {
      blocks.push({
        type: "header",
        storeName: fullContextTitle,
        title: serviceHeadline,
      });
    }

    const metaItems: { label: string; value: string }[] = [
      { label: "Giờ", value: timeText },
      { label: "NV", value: actorName },
    ];
    if (reasonLabel) {
      metaItems.push({ label: "Lý do", value: reasonLabel });
    }

    blocks.push({ type: "meta", items: metaItems });
    if (orderNote) {
      blocks.push({
        type: "note",
        title: "Ghi chú đơn",
        lines: [orderNote],
      });
    }
    blocks.push(
      { type: "divider", style: "dashed" },
      { type: "ticket-items", items },
      { type: "divider", style: "dashed" },
      { type: "footer", text: `Tổng: ${totalQty} món` },
    );

    const docTitle = group.stationName
      ? `${fullContextTitle} — ${group.stationName} (${serviceHeadline})`
      : `${fullContextTitle} (${serviceHeadline})`;

    return {
      id: `kitchen-ticket-${orderKey}-${index + 1}-of-${groups.length}`,
      title: docTitle,
      kind: "kitchen_ticket",
      stationName: group.stationName,
      cutAfter: true,
      defaultPaper: input.paper,
      blocks,
    };
  });
}

/**
 * Build sample kitchen ticket documents for printer test-print buttons in Settings.
 * Returns 2 station tickets when `splitByStation` is true, or 1 combined ticket when false.
 */
export function buildSampleKitchenTicketDocuments(
  splitByStation: boolean,
  paper: KitchenTicketPaperSize,
  occurredAt: Date = new Date(),
): PrintDocument[] {
  return buildKitchenTicketDocuments({
    storeName: "Open POS — In thử",
    orderId: "sample",
    serviceNumber: 12,
    serviceMode: "DINE_IN",
    tableNames: ["Bàn 05"],
    actorName: "Nhân viên in thử",
    occurredAt,
    context: "NEW_ORDER",
    splitByStation,
    stationOrder: ["Quầy Cà phê", "Bếp đồ ăn"],
    paper,
    units: [
      {
        id: "sample-1",
        itemName: "Cà phê sữa",
        sizeName: "L",
        modifiers: ["Ít đường", "Nhiều sữa"],
        preparationNote: "Ít đá",
        stationName: "Quầy Cà phê",
        skipKitchenTicket: false,
        printLabel: true,
      },
      {
        id: "sample-2",
        itemName: "Cà phê sữa",
        sizeName: "L",
        modifiers: ["Nhiều sữa", "Ít đường"],
        preparationNote: "Ít đá",
        stationName: "Quầy Cà phê",
        skipKitchenTicket: false,
        printLabel: true,
      },
      {
        id: "sample-3",
        itemName: "Bánh mì ốp la",
        sizeName: null,
        modifiers: ["Không hành"],
        preparationNote: "Làm nóng giòn",
        stationName: "Bếp đồ ăn",
        skipKitchenTicket: false,
        printLabel: false,
      },
    ],
  });
}
