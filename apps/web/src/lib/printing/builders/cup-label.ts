import { compactTableLabel } from "@/lib/table-label";
import { formatVND } from "@/lib/utils";
import type { PrintDocument } from "../types";
import {
  formatServiceRef,
  formatTimeHHMM,
  type PrintablePreparationUnit,
} from "./kitchen-ticket";
import { formatServiceModeLabel } from "./labels";

export type { PrintablePreparationUnit } from "./kitchen-ticket";

/** Supported thermal sticker paper sizes for cup labels. */
export type CupLabelPaperSize = "label_50x30" | "label_40x30";

/** Input payload for building 1-per-unit cup label {@link PrintDocument}s. */
export interface CupLabelBuildInput {
  orderId?: string | null;
  serviceNumber: number | string;
  serviceMode: "DINE_IN" | "TAKEAWAY" | (string & {});
  tableNames?: readonly string[];
  occurredAt: Date | string | number;
  paper: CupLabelPaperSize;
  showPrice: boolean;
  includeTerminalStates?: boolean;
  /** When set, return only the label for this unit while preserving its `k/N` index across all eligible units. */
  targetUnitId?: string | null;
  units: readonly PrintablePreparationUnit[];
}

const EXCLUDED_TERMINAL_STATES = new Set(["CANCELLED", "WASTED"]);

function formatCupLabelServiceBadge(
  serviceMode: string,
  serviceNumber: number | string,
  tableNames?: readonly string[],
): string {
  const serviceRef = formatServiceRef(serviceNumber);
  if (serviceMode === "DINE_IN") {
    const cleanTables = (tableNames ?? []).map((t) => t.trim()).filter((t) => t.length > 0);
    if (cleanTables.length > 0) {
      return `${serviceRef} · ${compactTableLabel(cleanTables)}`;
    }
    return `${serviceRef} · Tại bàn`;
  }
  if (serviceMode === "TAKEAWAY") {
    return `${serviceRef} · Mang đi`;
  }
  return `${serviceRef} · ${formatServiceModeLabel(serviceMode)}`;
}

/**
 * Pure builder producing one cup label {@link PrintDocument} per eligible preparation unit.
 * Identical units are never consolidated because every physical cup receives its own sticker.
 */
export function buildCupLabelDocuments(input: CupLabelBuildInput): PrintDocument[] {
  const eligibleUnits = input.units.filter((unit) => {
    if (!unit.printLabel) return false;
    if (!input.includeTerminalStates) {
      const normalizedState = unit.state?.trim().toUpperCase();
      if (normalizedState && EXCLUDED_TERMINAL_STATES.has(normalizedState)) {
        return false;
      }
    }
    return true;
  });

  if (eligibleUnits.length === 0) {
    return [];
  }

  const total = eligibleUnits.length;
  const serviceBadge = formatCupLabelServiceBadge(
    input.serviceMode,
    input.serviceNumber,
    input.tableNames,
  );
  const fallbackTimeText = formatTimeHHMM(input.occurredAt);
  const orderKey =
    input.orderId?.trim() || String(input.serviceNumber).trim().replace(/^#/, "") || "order";
  const targetUnitId = input.targetUnitId?.trim() || null;

  const docs: PrintDocument[] = [];
  for (let index = 0; index < eligibleUnits.length; index += 1) {
    const unit = eligibleUnits[index]!;
    if (targetUnitId && unit.id !== targetUnitId) {
      continue;
    }
    const itemName = unit.itemName.trim();
    const sizeName = unit.sizeName?.trim() || null;
    const cleanModifiers = unit.modifiers.map((m) => m.trim()).filter((m) => m.length > 0);
    const modifiersText = cleanModifiers.length > 0 ? cleanModifiers.join(", ") : null;
    const note = unit.preparationNote?.trim() || null;
    const priceText =
      input.showPrice && unit.unitPriceVnd != null && Number.isFinite(unit.unitPriceVnd)
        ? formatVND(Math.round(unit.unitPriceVnd))
        : null;
    const isRemake = unit.priority?.trim().toUpperCase() === "REMAKE";
    const stationName = unit.stationName?.trim() || null;
    const indexText = `${index + 1}/${total}`;
    const timeText = unit.occurredAt != null ? formatTimeHHMM(unit.occurredAt) : fallbackTimeText;

    docs.push({
      id: `cup-label-${orderKey}-${index + 1}-of-${total}-${unit.id}`,
      title: `Tem ly ${indexText} — ${itemName}`,
      kind: "cup_label",
      stationName,
      cutAfter: true,
      defaultPaper: input.paper,
      blocks: [
        {
          type: "cup-label",
          serviceBadge,
          indexText,
          timeText,
          itemName,
          sizeName,
          modifiersText,
          note,
          priceText,
          isRemake,
        },
      ],
    });
  }
  return docs;
}

/**
 * Build 2 sample cup label documents (`1/2` and `2/2`) for printer test-print buttons in Settings.
 */
export function buildSampleCupLabelDocuments(
  paper: CupLabelPaperSize,
  showPrice: boolean,
  occurredAt: Date = new Date(),
): PrintDocument[] {
  return buildCupLabelDocuments({
    orderId: "sample",
    serviceNumber: 12,
    serviceMode: "DINE_IN",
    tableNames: ["Bàn 05"],
    occurredAt,
    paper,
    showPrice,
    units: [
      {
        id: "sample-cup-1",
        itemName: "Trà đào cam sả",
        sizeName: "L",
        modifiers: ["Ít đường", "Thêm thạch đào"],
        preparationNote: "Ít đá",
        stationName: "Quầy Trà",
        skipKitchenTicket: false,
        printLabel: true,
        unitPriceVnd: 45_000,
      },
      {
        id: "sample-cup-2",
        itemName: "Cà phê sữa",
        sizeName: "M",
        modifiers: ["Nhiều sữa"],
        preparationNote: null,
        stationName: "Quầy Cà phê",
        skipKitchenTicket: false,
        printLabel: true,
        unitPriceVnd: 35_000,
      },
    ],
  });
}
