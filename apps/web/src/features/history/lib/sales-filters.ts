import type { GetSalesCompletedSalesMethod, GetSalesCompletedSalesParams } from "@/api/generated/models";
import { periodRange, type PeriodPreset } from "./period";

/** Who is asking: a Manager reads every sale, a Cashier only their open Shift. */
export type SalesViewer = "manager" | "cashier";

export type SalesMethodFilter = "" | GetSalesCompletedSalesMethod;

export interface SalesFilters {
  query: string;
  method: SalesMethodFilter;
  /** Staff id; only a Manager's filter ever reaches the request. */
  completedBy: string;
  period: PeriodPreset;
  customRange?: { from: string; to: string };
  /** The instant the window is cut against. */
  now: Date;
}

export const METHOD_LABELS: Record<string, string> = {
  CASH: "Tiền mặt",
  MANUAL_QR: "VietQR",
};

export const METHOD_FILTERS: readonly { value: SalesMethodFilter; label: string }[] = [
  { value: "", label: "Tất cả" },
  { value: "CASH", label: METHOD_LABELS.CASH },
  { value: "MANUAL_QR", label: METHOD_LABELS.MANUAL_QR },
];

export function methodLabel(method: string): string {
  return METHOD_LABELS[method] ?? method;
}

/**
 * Builds the list query from the visible filters. A Manager always sends the
 * window (the server requires one for that scope); a Cashier never does,
 * because the server scopes their list to the current Shift. Empty strings are
 * dropped so the query key and the request agree.
 */
export function toCompletedSalesParams(filters: SalesFilters, scope: SalesViewer): GetSalesCompletedSalesParams {
  const params: GetSalesCompletedSalesParams = {};
  if (scope === "manager") {
    const range = periodRange(filters.period, filters.now, filters.customRange);
    params.completed_from = range.from;
    params.completed_to = range.to;
    if (filters.completedBy) params.completed_by = filters.completedBy;
  }
  const query = filters.query.trim();
  if (query) params.q = query;
  if (filters.method) params.method = filters.method;
  return params;
}
