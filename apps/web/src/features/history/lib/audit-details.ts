import { formatVND } from "@/lib/utils";

/**
 * Human-readable labels for the keys the slices put into `details`. Unknown keys
 * fall back to a spaced, capitalised form of the stored key.
 */
const DETAIL_LABELS: Record<string, string> = {
  applied_amount_vnd: "Số tiền áp dụng",
  amount_vnd: "Số tiền",
  charge_vnd: "Tiền hóa đơn",
  charge_before_vnd: "Tiền hóa đơn trước",
  charge_after_vnd: "Tiền hóa đơn sau",
  charge_adjustment_ids: "Mã điều chỉnh",
  check_charge_vnd: "Tiền hóa đơn",
  committed_amount_vnd: "Số tiền chốt",
  paid_vnd: "Đã thu",
  refunded_vnd: "Đã hoàn",
  outstanding_refund_vnd: "Còn phải hoàn",
  cash_tendered_vnd: "Tiền khách đưa",
  change_due_vnd: "Tiền thừa",
  price_vnd: "Giá",
  subtotal_vnd: "Tạm tính",
  discount_vnd: "Giảm giá",
  total_vnd: "Tổng cộng",
  previous_amount_vnd: "Số tiền trước",
  new_amount_vnd: "Số tiền sau",
  reason: "Lý do",
  note: "Ghi chú",
  method: "Phương thức",
  payment_method: "Phương thức thanh toán",
  transaction_reference: "Mã giao dịch",
  service_number: "Mã đơn",
  table_name: "Bàn",
  table_names: "Bàn",
  item_name: "Món",
  item_names: "Món",
  quantity: "Số lượng",
  size_name: "Size",
  modifiers: "Tuỳ chọn",
  payment_id: "Mã thanh toán",
  check_id: "Mã hóa đơn",
  order_id: "Mã đơn",
  session_id: "Mã phiên",
  staff_session_id: "Mã phiên nhân viên",
  service_session_id: "Mã phiên phục vụ",
  comp_id: "Mã miễn phí",
  refund_id: "Mã hoàn tiền",
  void_id: "Mã huỷ",
  adjustment_id: "Mã điều chỉnh",
  approver_name: "Người duyệt",
  actor_name: "Nhân viên",
  pin_ok: "PIN hợp lệ",
  prior_state: "Trạng thái trước",
  resulting_state: "Trạng thái sau",
  from_state: "Từ trạng thái",
  to_state: "Đến trạng thái",
  from_mode: "Từ hình thức",
  to_mode: "Sang hình thức",
  state: "Trạng thái",
  occurred_at: "Thời điểm",
  created_at: "Tạo lúc",
  completed_at: "Hoàn tất lúc",
  voided_at: "Huỷ lúc",
  cancelled_at: "Huỷ lúc",
  kind: "Loại",
  scope: "Phạm vi",
  target_id: "Mã mục tiêu",
  value: "Giá trị",
  previous: "Trước đó",
  order_note: "Ghi chú đơn",
  source: "Nguồn",
  target: "Đích",
  count: "Số lượng",
  operation: "Thao tác",
  entity: "Đối tượng",
  entity_id: "Mã đối tượng",
  approval: "Phê duyệt",
  denial: "Từ chối",
  refunds: "Hoàn tiền",
  payments: "Thanh toán",
  comps: "Miễn phí",
  items: "Món",
  checks: "Check",
};

export interface DetailEntry {
  key: string;
  label: string;
  value: string | DetailEntry[];
  /** The whole id when `value` shows it shortened, so the row can offer a copy. */
  fullValue?: string;
}

const UUID_PATTERN = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
// A date alone is not a moment; only a full ISO instant is rendered as local time.
const ISO_TIMESTAMP_PATTERN = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:?\d{2})$/;

/** `HH:mm:ss dd/MM/yyyy` in Asia/Ho_Chi_Minh, whatever the device timezone. */
export function formatAuditTimestamp(iso: string | undefined): string {
  if (!iso) return "";
  const at = new Date(iso);
  if (Number.isNaN(at.getTime())) return "";
  return at.toLocaleString("vi-VN", {
    hour12: false,
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
    day: "2-digit",
    month: "2-digit",
    year: "numeric",
    timeZone: "Asia/Ho_Chi_Minh",
  });
}

function detailLabel(key: string): string {
  const known = DETAIL_LABELS[key];
  if (known) return known;
  const base = key.endsWith("_vnd") ? key.slice(0, -"_vnd".length) : key;
  const words = base.split("_").filter(Boolean);
  if (words.length === 0) return key;
  return words.map((word, index) => (index === 0 ? word.charAt(0).toUpperCase() + word.slice(1) : word)).join(" ");
}

function formatDetailValue(key: string, value: unknown): string | DetailEntry[] {
  if (value === null || value === undefined) return "—";
  if (typeof value === "string") {
    if (UUID_PATTERN.test(value)) return value.slice(0, 8);
    if (ISO_TIMESTAMP_PATTERN.test(value)) {
      const formatted = formatAuditTimestamp(value);
      if (formatted) return formatted;
    }
    return value;
  }
  if (typeof value === "number") return key.endsWith("_vnd") ? formatVND(value) : String(value);
  if (typeof value === "boolean") return value ? "Có" : "Không";
  if (Array.isArray(value)) {
    return value.map((item, index) => detailEntry(String(index), `#${index + 1}`, key, item));
  }
  if (typeof value === "object") return detailEntries(value);
  return String(value);
}

/**
 * The stored `details` JSON as labelled rows, in insertion order. Money keys end
 * in `_vnd`, UUIDs shorten to eight characters (the whole id kept in
 * `fullValue` for copying), ISO instants render in local
 * time, and nested objects and arrays become sub-entries.
 */
export function detailEntries(details: unknown): DetailEntry[] {
  if (details === null || details === undefined) return [];
  if (typeof details !== "object" || Array.isArray(details)) {
    return [{ key: "value", label: "Giá trị", value: formatDetailValue("value", details) }];
  }
  return Object.entries(details).map(([key, value]) => detailEntry(key, detailLabel(key), key, value));
}

/** One row; `formatKey` is the key whose rules format the value (an array item inherits its parent's). */
function detailEntry(key: string, label: string, formatKey: string, raw: unknown): DetailEntry {
  const value = formatDetailValue(formatKey, raw);
  if (typeof raw === "string" && UUID_PATTERN.test(raw)) return { key, label, value, fullValue: raw };
  return { key, label, value };
}
