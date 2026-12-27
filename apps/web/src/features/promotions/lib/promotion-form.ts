import type {
  PromotionsCampaignInput,
  PromotionsCampaignResponse,
  PromotionsPromotionInput,
  PromotionsPromotionResponse,
  PromotionsWindow,
} from "@/api/generated/models";
import { formatMinute, groupWindows } from "./promotion-summary";

export const PROMOTIONS_CAPABILITY = "promotions.administer";

export type PromotionBody = Omit<PromotionsPromotionInput, "request_id">;
export type CampaignBody = Omit<PromotionsCampaignInput, "request_id">;

export interface WindowFormEntry {
  weekdays: number[];
  start: string;
  end: string;
}

export interface PromotionFormState {
  name: string;
  enabled: boolean;
  scope: "ITEM" | "BILL";
  kind: "PERCENT" | "FIXED";
  value: string;
  maxDiscount: string;
  wholeMenu: boolean;
  categoryIds: string[];
  menuItemIds: string[];
  minBill: string;
  maxBill: string;
  startsOn: string;
  endsOn: string;
  windows: WindowFormEntry[];
}

export interface CampaignFormState {
  name: string;
  startsOn: string;
  endsOn: string;
  enabled: boolean;
}

export type PromotionFormErrors = Partial<Record<keyof PromotionFormState, string>>;
export type CampaignFormErrors = Partial<Record<keyof CampaignFormState, string>>;

const MAX_NAME_RUNES = 80;
const MINUTES_IN_DAY = 24 * 60;
const TIME_RE = /^(\d{2}):(\d{2})$/;
const DATE_RE = /^(\d{4})-(\d{2})-(\d{2})$/;
const PLAIN_INT_RE = /^\d+$/;
const GROUPED_INT_RE = /^\d{1,3}(?:\.\d{3})+$/;

/** Current cafe date (UTC+7) in YYYY-MM-DD format for new campaign defaults. */
export function todayInCafeTimezone(now: Date = new Date()): string {
  const shifted = new Date(now.getTime() + 7 * 60 * 60 * 1000);
  const y = shifted.getUTCFullYear();
  const m = String(shifted.getUTCMonth() + 1).padStart(2, "0");
  const d = String(shifted.getUTCDate()).padStart(2, "0");
  return `${y}-${m}-${d}`;
}

export function createEmptyCampaignForm(): CampaignFormState {
  return {
    name: "",
    startsOn: todayInCafeTimezone(),
    endsOn: "",
    enabled: true,
  };
}

export function createEmptyPromotionForm(): PromotionFormState {
  return {
    name: "",
    enabled: true,
    scope: "ITEM",
    kind: "PERCENT",
    value: "",
    maxDiscount: "",
    wholeMenu: false,
    categoryIds: [],
    menuItemIds: [],
    minBill: "",
    maxBill: "",
    startsOn: "",
    endsOn: "",
    windows: [],
  };
}

export function switchPromotionScope(form: PromotionFormState, scope: "ITEM" | "BILL"): PromotionFormState {
  if (scope === "BILL") {
    return { ...form, scope, wholeMenu: false, categoryIds: [], menuItemIds: [] };
  }
  return { ...form, scope, maxDiscount: "" };
}

export function switchPromotionKind(form: PromotionFormState, kind: "PERCENT" | "FIXED"): PromotionFormState {
  if (kind === "FIXED") {
    return { ...form, kind, maxDiscount: "" };
  }
  return { ...form, kind };
}

function parseWholeInt(raw: string): number | null {
  const trimmed = raw.trim();
  if (!trimmed) return null;
  if (PLAIN_INT_RE.test(trimmed)) return Number(trimmed);
  if (GROUPED_INT_RE.test(trimmed)) return Number(trimmed.replaceAll(".", ""));
  return null;
}

function isValidDate(value: string): boolean {
  const m = DATE_RE.exec(value);
  if (!m) return false;
  const year = Number(m[1]);
  const month = Number(m[2]);
  const day = Number(m[3]);
  const d = new Date(Date.UTC(year, month - 1, day));
  return d.getUTCFullYear() === year && d.getUTCMonth() === month - 1 && d.getUTCDate() === day;
}

export function parseTimeMinute(value: string): number | null {
  const m = TIME_RE.exec(value.trim());
  if (!m) return null;
  const hours = Number(m[1]);
  const minutes = Number(m[2]);
  if (hours === 24 && minutes === 0) return MINUTES_IN_DAY;
  if (hours < 0 || hours > 23 || minutes < 0 || minutes > 59) return null;
  return hours * 60 + minutes;
}

function sortedUnique(ids: readonly string[]): string[] {
  return Array.from(new Set(ids)).sort();
}

export function toPromotionInput(
  form: PromotionFormState,
): { ok: true; input: PromotionBody } | { ok: false; errors: PromotionFormErrors } {
  const errors: PromotionFormErrors = {};

  const name = form.name.trim();
  const nameLen = Array.from(name).length;
  if (nameLen < 1 || nameLen > MAX_NAME_RUNES) {
    errors.name = "Tên khuyến mãi phải từ 1 đến 80 ký tự";
  }

  const value = parseWholeInt(form.value);
  if (form.kind === "PERCENT") {
    if (value === null || value < 1 || value > 100) {
      errors.value = "Phần trăm giảm phải từ 1 đến 100";
    }
  } else if (value === null || value < 1) {
    errors.value = "Số tiền giảm phải lớn hơn 0";
  }

  let maxDiscountVnd: number | undefined;
  if (form.scope === "BILL" && form.kind === "PERCENT" && form.maxDiscount.trim() !== "") {
    const parsed = parseWholeInt(form.maxDiscount);
    if (parsed === null || parsed < 1) {
      errors.maxDiscount = "Giảm tối đa phải lớn hơn 0";
    } else {
      maxDiscountVnd = parsed;
    }
  }

  const isItem = form.scope === "ITEM";
  const wholeMenu = isItem ? form.wholeMenu : false;
  const categoryIds = isItem && !wholeMenu ? sortedUnique(form.categoryIds) : [];
  const menuItemIds = isItem && !wholeMenu ? sortedUnique(form.menuItemIds) : [];
  if (isItem && !wholeMenu && categoryIds.length === 0 && menuItemIds.length === 0) {
    errors.categoryIds = "Chọn toàn menu, ít nhất một danh mục hoặc một món";
  }

  let minBillVnd: number | undefined;
  if (form.minBill.trim() !== "") {
    const parsed = parseWholeInt(form.minBill);
    if (parsed === null || parsed < 0) errors.minBill = "Tổng bill tối thiểu không hợp lệ";
    else minBillVnd = parsed;
  }

  let maxBillVnd: number | undefined;
  if (form.maxBill.trim() !== "") {
    const parsed = parseWholeInt(form.maxBill);
    if (parsed === null || parsed < 0) errors.maxBill = "Tổng bill tối đa không hợp lệ";
    else maxBillVnd = parsed;
  }

  if (minBillVnd !== undefined && maxBillVnd !== undefined && minBillVnd > maxBillVnd) {
    errors.maxBill = "Tổng bill tối đa phải lớn hơn hoặc bằng tối thiểu";
  }

  const startsOn = form.startsOn.trim();
  const endsOn = form.endsOn.trim();
  if (startsOn && !isValidDate(startsOn)) {
    errors.startsOn = "Ngày bắt đầu không hợp lệ";
  }
  if (endsOn && !isValidDate(endsOn)) {
    errors.endsOn = "Ngày kết thúc không hợp lệ";
  }
  if (startsOn && endsOn && isValidDate(startsOn) && isValidDate(endsOn) && endsOn < startsOn) {
    errors.endsOn = "Ngày kết thúc phải sau hoặc bằng ngày bắt đầu";
  }

  const expanded: PromotionsWindow[] = [];
  for (const entry of form.windows) {
    if (entry.weekdays.length === 0) {
      errors.windows = "Chọn ít nhất một ngày trong tuần cho khung giờ";
      break;
    }
    const startMinute = parseTimeMinute(entry.start);
    const endMinute = parseTimeMinute(entry.end);
    if (startMinute === null || endMinute === null) {
      errors.windows = "Giờ phải đúng định dạng HH:MM";
      break;
    }
    if (startMinute >= MINUTES_IN_DAY || endMinute <= startMinute) {
      errors.windows = "Giờ kết thúc phải sau giờ bắt đầu";
      break;
    }
    for (const weekday of Array.from(new Set(entry.weekdays))) {
      if (weekday < 1 || weekday > 7) {
        errors.windows = "Ngày trong tuần không hợp lệ";
        break;
      }
      expanded.push({ weekday, start_minute: startMinute, end_minute: endMinute });
    }
    if (errors.windows) break;
  }

  if (!errors.windows) {
    expanded.sort((a, b) => (a.weekday ?? 0) - (b.weekday ?? 0) || (a.start_minute ?? 0) - (b.start_minute ?? 0));
    for (let i = 1; i < expanded.length; i += 1) {
      const prev = expanded[i - 1];
      const curr = expanded[i];
      if (prev.weekday === curr.weekday && (curr.start_minute ?? 0) < (prev.end_minute ?? 0)) {
        errors.windows = "Các khung giờ trong cùng ngày không được chồng lấn";
        break;
      }
    }
  }

  if (Object.keys(errors).length > 0) {
    return { ok: false, errors };
  }

  const input: PromotionBody = {
    name,
    enabled: form.enabled,
    scope: form.scope,
    kind: form.kind,
    value: value!,
    whole_menu: wholeMenu,
    category_ids: categoryIds,
    menu_item_ids: menuItemIds,
    windows: expanded,
  };
  if (maxDiscountVnd !== undefined) input.max_discount_vnd = maxDiscountVnd;
  if (minBillVnd !== undefined) input.min_bill_vnd = minBillVnd;
  if (maxBillVnd !== undefined) input.max_bill_vnd = maxBillVnd;
  if (startsOn) input.starts_on = startsOn;
  if (endsOn) input.ends_on = endsOn;

  return { ok: true, input };
}

export function fromPromotion(p: PromotionsPromotionResponse): PromotionFormState {
  const scope = p.scope === "BILL" ? "BILL" : "ITEM";
  const kind = p.kind === "FIXED" ? "FIXED" : "PERCENT";
  return {
    name: p.name ?? "",
    enabled: p.enabled ?? true,
    scope,
    kind,
    value: p.value !== undefined ? String(p.value) : "",
    maxDiscount:
      scope === "BILL" && kind === "PERCENT" && p.max_discount_vnd !== undefined ? String(p.max_discount_vnd) : "",
    wholeMenu: scope === "ITEM" ? Boolean(p.whole_menu) : false,
    categoryIds: scope === "ITEM" && !p.whole_menu ? sortedUnique(p.category_ids ?? []) : [],
    menuItemIds: scope === "ITEM" && !p.whole_menu ? sortedUnique(p.menu_item_ids ?? []) : [],
    minBill: p.min_bill_vnd !== undefined ? String(p.min_bill_vnd) : "",
    maxBill: p.max_bill_vnd !== undefined ? String(p.max_bill_vnd) : "",
    startsOn: p.starts_on ?? "",
    endsOn: p.ends_on ?? "",
    windows: groupWindows(p.windows).map((g) => ({
      weekdays: g.weekdays,
      start: formatMinute(g.startMinute),
      end: formatMinute(g.endMinute),
    })),
  };
}

export function toCampaignInput(
  form: CampaignFormState,
): { ok: true; input: CampaignBody } | { ok: false; errors: CampaignFormErrors } {
  const errors: CampaignFormErrors = {};
  const name = form.name.trim();
  const nameLen = Array.from(name).length;
  if (nameLen < 1 || nameLen > MAX_NAME_RUNES) {
    errors.name = "Tên chương trình phải từ 1 đến 80 ký tự";
  }

  const startsOn = form.startsOn.trim();
  const endsOn = form.endsOn.trim();
  if (!startsOn || !isValidDate(startsOn)) {
    errors.startsOn = "Vui lòng chọn ngày bắt đầu hợp lệ";
  }
  if (endsOn && !isValidDate(endsOn)) {
    errors.endsOn = "Ngày kết thúc không hợp lệ";
  }
  if (startsOn && endsOn && isValidDate(startsOn) && isValidDate(endsOn) && endsOn < startsOn) {
    errors.endsOn = "Ngày kết thúc phải sau hoặc bằng ngày bắt đầu";
  }

  if (Object.keys(errors).length > 0) {
    return { ok: false, errors };
  }

  const input: CampaignBody = { name, starts_on: startsOn, enabled: form.enabled };
  if (endsOn) input.ends_on = endsOn;
  return { ok: true, input };
}

export function fromCampaign(c: PromotionsCampaignResponse): CampaignFormState {
  return {
    name: c.name ?? "",
    startsOn: c.starts_on ?? "",
    endsOn: c.ends_on ?? "",
    enabled: c.enabled ?? true,
  };
}

/** Sends the full existing Campaign definition with `enabled` toggled. */
export function buildToggleCampaignBody(c: PromotionsCampaignResponse): CampaignBody {
  const body: CampaignBody = {
    name: c.name ?? "",
    starts_on: c.starts_on ?? "",
    enabled: !c.enabled,
  };
  if (c.ends_on) body.ends_on = c.ends_on;
  return body;
}

/** Sends the full existing Promotion definition with `enabled` toggled. */
export function buildTogglePromotionBody(p: PromotionsPromotionResponse): PromotionBody {
  const body: PromotionBody = {
    name: p.name ?? "",
    enabled: !p.enabled,
    scope: p.scope === "BILL" ? "BILL" : "ITEM",
    kind: p.kind === "FIXED" ? "FIXED" : "PERCENT",
    value: p.value ?? 0,
    whole_menu: Boolean(p.whole_menu),
    category_ids: [...(p.category_ids ?? [])],
    menu_item_ids: [...(p.menu_item_ids ?? [])],
    windows: [...(p.windows ?? [])],
  };
  if (p.max_discount_vnd !== undefined) body.max_discount_vnd = p.max_discount_vnd;
  if (p.min_bill_vnd !== undefined) body.min_bill_vnd = p.min_bill_vnd;
  if (p.max_bill_vnd !== undefined) body.max_bill_vnd = p.max_bill_vnd;
  if (p.starts_on) body.starts_on = p.starts_on;
  if (p.ends_on) body.ends_on = p.ends_on;
  return body;
}
