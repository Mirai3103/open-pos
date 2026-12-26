import type { InventoryStockMovementRow } from "@/api/generated/models";
import { normalizeVietnamese } from "@/lib/search";

const stockQtyFormatter = new Intl.NumberFormat("vi-VN", {
  maximumFractionDigits: 3,
});

const unitCostFormatter = new Intl.NumberFormat("vi-VN", {
  style: "currency",
  currency: "VND",
  maximumFractionDigits: 2,
});

/** Formats a stock quantity in vi-VN up to 3 decimal places, normalizing -0 and invalid values. */
export function formatStockQty(value: number | null | undefined): string {
  if (value == null || !Number.isFinite(value)) return "—";
  const rounded = Math.round(value * 1000) / 1000;
  // Normalize -0 after rounding so tiny negative residuals never render as "-0".
  const normalized = rounded === 0 ? 0 : rounded;
  return stockQtyFormatter.format(normalized);
}

/** Formats a per-unit VND cost with up to 2 fractional digits and normalizes -0 to 0. */
export function formatUnitCost(value: number | null | undefined): string {
  if (value == null || !Number.isFinite(value)) return "—";
  const rounded = Math.round(value * 100) / 100;
  const normalized = rounded === 0 ? 0 : rounded;
  return unitCostFormatter.format(normalized);
}

/** Formats a signed percentage rounded to 1 decimal place (e.g. "+5.9%", "-2.0%", "0.0%"). */
export function formatSignedPercent(value: number | null | undefined): string {
  if (value == null || !Number.isFinite(value)) return "—";
  const rounded = Math.round(value * 10) / 10;
  const normalized = rounded === 0 ? 0 : rounded;
  const prefix = normalized > 0 ? "+" : "";
  return `${prefix}${normalized.toFixed(1)}%`;
}

export const SHRINKAGE_REASON_LABELS: Record<string, string> = {
  WASTED: "Hao hụt pha chế",
  DAMAGED: "Hư hỏng",
  EXPIRED: "Hết hạn",
  CORRECTION: "Chênh lệch kiểm kê",
  OTHER: "Khác",
};

/** Maps a shrinkage reason code to its Vietnamese display label. */
export function shrinkageReasonLabel(reason?: string): string {
  const trimmed = reason?.trim();
  if (!trimmed) return "Khác";
  return SHRINKAGE_REASON_LABELS[trimmed] ?? trimmed;
}

export interface StockMovementFilterOptions {
  query: string;
  kind: "ALL" | "RAW" | "PREPARED";
  onlyWithActivity: boolean;
  showRetired: boolean;
}

/** Filters stock movement rows by retirement status, ingredient kind, activity flag, and search query. */
export function filterStockMovementRows(
  rows: readonly InventoryStockMovementRow[],
  options: StockMovementFilterOptions,
): InventoryStockMovementRow[] {
  const query = normalizeVietnamese(options.query);
  return rows.filter((row) => {
    if (!options.showRetired && row.retired === true) return false;
    if (options.kind !== "ALL" && row.kind !== options.kind) return false;
    if (options.onlyWithActivity && row.has_activity !== true) return false;
    if (query) {
      const nameMatch = normalizeVietnamese(row.name ?? "").includes(query);
      const unitMatch = normalizeVietnamese(row.stock_unit ?? "").includes(query);
      if (!nameMatch && !unitMatch) return false;
    }
    return true;
  });
}
