import type {
  PromotionsCampaignResponse,
  PromotionsCampaignResponseStatus,
  PromotionsPromotionResponse,
  PromotionsWindow,
} from "@/api/generated/models";
import { formatVND } from "@/lib/utils";

export const WEEKDAY_LABELS: Readonly<Record<number, string>> = {
  1: "T2",
  2: "T3",
  3: "T4",
  4: "T5",
  5: "T6",
  6: "T7",
  7: "CN",
};

export const ISO_WEEKDAYS = [1, 2, 3, 4, 5, 6, 7] as const;

export const CAMPAIGN_STATUS_LABELS: Record<PromotionsCampaignResponseStatus, string> = {
  UPCOMING: "Sắp chạy",
  RUNNING: "Đang chạy",
  ENDED: "Đã kết thúc",
  DISABLED: "Đang tắt",
  ARCHIVED: "Đã lưu trữ",
};

const plainNumber = new Intl.NumberFormat("vi-VN", { maximumFractionDigits: 0 });

export function formatPlainVnd(value: number): string {
  return plainNumber.format(value);
}

export function formatMinute(minute: number): string {
  if (minute === 1440) return "24:00";
  const hours = Math.floor(minute / 60);
  const mins = minute % 60;
  return `${String(hours).padStart(2, "0")}:${String(mins).padStart(2, "0")}`;
}

export interface GroupedWindow {
  weekdays: number[];
  startMinute: number;
  endMinute: number;
}

/** Groups weekly windows sharing the same start/end time, ordered by earliest weekday then start. */
export function groupWindows(windows: readonly PromotionsWindow[] | undefined): GroupedWindow[] {
  if (!windows || windows.length === 0) return [];
  const buckets = new Map<string, GroupedWindow>();
  for (const w of windows) {
    if (w.weekday === undefined || w.start_minute === undefined || w.end_minute === undefined) continue;
    const key = `${w.start_minute}-${w.end_minute}`;
    const existing = buckets.get(key);
    if (existing) {
      if (!existing.weekdays.includes(w.weekday)) existing.weekdays.push(w.weekday);
    } else {
      buckets.set(key, { weekdays: [w.weekday], startMinute: w.start_minute, endMinute: w.end_minute });
    }
  }
  const groups = Array.from(buckets.values());
  for (const g of groups) g.weekdays.sort((a, b) => a - b);
  groups.sort((a, b) => a.weekdays[0] - b.weekdays[0] || a.startMinute - b.startMinute);
  return groups;
}

export function formatWindowHours(window: GroupedWindow): string {
  if (window.startMinute === 0 && window.endMinute === 1440) return "Cả ngày";
  return `${formatMinute(window.startMinute)}–${formatMinute(window.endMinute)}`;
}

/** The dates a campaign or promotion runs, naming the year once when both ends share it. */
export function formatDateRange(range: { starts_on?: string; ends_on?: string }): string {
  const format = (iso: string) => iso.split("-").reverse().join("/");
  const { starts_on: start, ends_on: end } = range;
  if (start && end) {
    const from = format(start);
    return `${start.slice(0, 4) === end.slice(0, 4) ? from.slice(0, 5) : from} – ${format(end)}`;
  }
  if (start) return `Từ ${format(start)}`;
  if (end) return `Đến ${format(end)}`;
  return "";
}

export function formatPromotionValue(p: Pick<PromotionsPromotionResponse, "kind" | "value">): string {
  const val = p.value ?? 0;
  return p.kind === "PERCENT" ? `-${val}%` : `-${formatVND(val)}`;
}

export function campaignStatus(campaign: PromotionsCampaignResponse): PromotionsCampaignResponseStatus {
  if (campaign.archived_at) return "ARCHIVED";
  return campaign.status ?? (campaign.enabled ? "RUNNING" : "DISABLED");
}

export function campaignStatusLabel(status: PromotionsCampaignResponseStatus | undefined): string {
  if (!status) return CAMPAIGN_STATUS_LABELS.DISABLED;
  return CAMPAIGN_STATUS_LABELS[status] ?? CAMPAIGN_STATUS_LABELS.DISABLED;
}

interface TargetCatalog {
  categories: readonly { id: string; name: string }[];
  items: readonly { id: string; name: string }[];
}

/** What the promotion discounts. Counts instead of names while the catalog lacks one (loading or retired). */
export function promotionTarget(
  p: Pick<PromotionsPromotionResponse, "scope" | "whole_menu" | "category_ids" | "menu_item_ids">,
  catalog: TargetCatalog,
): string {
  if (p.scope === "BILL") return "Toàn bill";
  if (p.whole_menu) return "Toàn bộ thực đơn";
  const categoryIds = p.category_ids ?? [];
  const itemIds = p.menu_item_ids ?? [];
  const names = [
    ...categoryIds.map((id) => {
      const name = catalog.categories.find((c) => c.id === id)?.name;
      return name && `Nhóm ${name}`;
    }),
    ...itemIds.map((id) => catalog.items.find((i) => i.id === id)?.name),
  ];
  if (names.some((name) => !name)) {
    const counts: string[] = [];
    if (categoryIds.length > 0) counts.push(`${categoryIds.length} nhóm`);
    if (itemIds.length > 0) counts.push(`${itemIds.length} món`);
    return counts.join(", ");
  }
  const shown = names.slice(0, 2).join(", ");
  return names.length > 2 ? `${shown} và ${names.length - 2} mục khác` : shown;
}

export function promotionBillCondition(
  p: Pick<PromotionsPromotionResponse, "min_bill_vnd" | "max_bill_vnd">,
): string {
  if (p.min_bill_vnd !== undefined && p.max_bill_vnd !== undefined) {
    return `Bill ${formatPlainVnd(p.min_bill_vnd)}–${formatVND(p.max_bill_vnd)}`;
  }
  if (p.min_bill_vnd !== undefined) return `Bill từ ${formatVND(p.min_bill_vnd)}`;
  if (p.max_bill_vnd !== undefined) return `Bill đến ${formatVND(p.max_bill_vnd)}`;
  return "Mọi bill";
}

export function promotionCap(p: Pick<PromotionsPromotionResponse, "max_discount_vnd">): string | null {
  return p.max_discount_vnd === undefined ? null : `Giảm tối đa ${formatVND(p.max_discount_vnd)}`;
}
