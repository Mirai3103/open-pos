import type { GetAuditEventsAreaItem, GetAuditEventsParams } from "@/api/generated/models";
import { periodRange, type PeriodPreset } from "./period";

/** Every area a row can carry; `other` exists in responses but cannot be requested. */
export type AuditArea = GetAuditEventsAreaItem | "other";

/** §6.4 area labels, shared by the chips and any row that names its area. */
export const AREA_LABELS: Record<AuditArea, string> = {
  sales: "Bán hàng",
  shift: "Ca & quỹ",
  preparation: "Pha chế",
  catalog: "Thực đơn",
  staff: "Nhân viên",
  inventory: "Kho",
  tables: "Bàn",
  store: "Cửa hàng",
  promotions: "Khuyến mãi",
  other: "Khác",
};

export const REQUESTABLE_AREAS: readonly GetAuditEventsAreaItem[] = [
  "sales",
  "shift",
  "preparation",
  "catalog",
  "staff",
  "inventory",
  "tables",
  "store",
  "promotions",
];

export const AREA_OPTIONS: readonly { area: GetAuditEventsAreaItem; label: string }[] = REQUESTABLE_AREAS.map(
  (area) => ({ area, label: AREA_LABELS[area] }),
);

export interface AuditFilters {
  /** Staff identity id; empty means every actor. */
  actorId: string;
  areas: GetAuditEventsAreaItem[];
  period: PeriodPreset;
  customRange?: { from: string; to: string };
}

/**
 * Adds or removes an area, keeping the chips' canonical order so the query key
 * and the repeated `area` params stay stable across toggles.
 */
export function toggleArea(
  areas: readonly GetAuditEventsAreaItem[],
  area: GetAuditEventsAreaItem,
): GetAuditEventsAreaItem[] {
  const selected = new Set(areas);
  if (selected.has(area)) selected.delete(area);
  else selected.add(area);
  return REQUESTABLE_AREAS.filter((candidate) => selected.has(candidate));
}

/**
 * The list request for the visible filters. A linked sale sends
 * `service_session_id` and no window (the server returns that Session plus every
 * Session merged into it); otherwise the Manager's window is required.
 */
export function toAuditEventsParams(
  filters: AuditFilters,
  now: Date,
  serviceSessionId?: string,
): GetAuditEventsParams {
  const params: GetAuditEventsParams = {};
  if (serviceSessionId) {
    params.service_session_id = serviceSessionId;
  } else {
    const range = periodRange(filters.period, now, filters.customRange);
    params.occurred_from = range.from;
    params.occurred_to = range.to;
  }
  if (filters.actorId) params.actor_id = filters.actorId;
  if (filters.areas.length > 0) params.area = [...filters.areas];
  return params;
}
