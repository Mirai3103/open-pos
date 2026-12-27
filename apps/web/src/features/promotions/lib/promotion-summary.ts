import type {
  PromotionsCampaignResponse,
  PromotionsCampaignResponseStatus,
  PromotionsPromotionResponse,
  PromotionsWindow,
} from "@/api/generated/models";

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

function formatWindowGroup(group: GroupedWindow): string {
  const days = group.weekdays.map((d) => WEEKDAY_LABELS[d] ?? String(d)).join(", ");
  return `${days} ${formatMinute(group.startMinute)}–${formatMinute(group.endMinute)}`;
}

function formatShortDate(iso: string): string {
  const parts = iso.split("-");
  if (parts.length !== 3) return iso;
  return `${parts[2]}/${parts[1]}`;
}

export function formatCampaignDates(campaign: Pick<PromotionsCampaignResponse, "starts_on" | "ends_on">): string {
  const start = campaign.starts_on ? formatShortDate(campaign.starts_on) : "";
  const end = campaign.ends_on ? formatShortDate(campaign.ends_on) : "";
  if (start && end) return `${start} – ${end}`;
  if (start) return `Từ ${start}`;
  if (end) return `Đến ${end}`;
  return "";
}

export function formatPromotionValue(p: Pick<PromotionsPromotionResponse, "kind" | "value">): string {
  const val = p.value ?? 0;
  return p.kind === "PERCENT" ? `-${val}%` : `-${formatPlainVnd(val)}đ`;
}

export function campaignStatusLabel(status: PromotionsCampaignResponseStatus | undefined): string {
  if (!status) return CAMPAIGN_STATUS_LABELS.DISABLED;
  return CAMPAIGN_STATUS_LABELS[status] ?? CAMPAIGN_STATUS_LABELS.DISABLED;
}

/**
 * Concise summary matching spec §5.1:
 *   "Món · T4 11:00–15:00"
 *   "Bill · 150.000–500.000, tối đa 50.000"
 */
export function promotionSummary(p: PromotionsPromotionResponse): string {
  const parts: string[] = [p.scope === "BILL" ? "Bill" : "Món"];

  const moneyBits: string[] = [];
  if (p.min_bill_vnd !== undefined && p.max_bill_vnd !== undefined) {
    moneyBits.push(`${formatPlainVnd(p.min_bill_vnd)}–${formatPlainVnd(p.max_bill_vnd)}`);
  } else if (p.min_bill_vnd !== undefined) {
    moneyBits.push(`từ ${formatPlainVnd(p.min_bill_vnd)}`);
  } else if (p.max_bill_vnd !== undefined) {
    moneyBits.push(`đến ${formatPlainVnd(p.max_bill_vnd)}`);
  }
  if (p.max_discount_vnd !== undefined) {
    moneyBits.push(`tối đa ${formatPlainVnd(p.max_discount_vnd)}`);
  }
  if (moneyBits.length > 0) parts.push(moneyBits.join(", "));

  const grouped = groupWindows(p.windows);
  if (grouped.length > 0) {
    parts.push(grouped.map(formatWindowGroup).join(", "));
  }

  return parts.join(" · ");
}
