import type {
  GuestorderConfirmGuestOrderCommand,
  GuestorderConfirmGuestOrderItemAdjustment,
  GuestorderGuestOrderRequestItemResponse,
  GuestorderRejectGuestOrderCommand,
  GuestorderStaffInboxBillRequestResponse,
  GuestorderStaffInboxOrderResponse,
  GuestorderStaffInboxResponse,
} from "@/api/generated/models";
import { messageForError } from "@/lib/error-messages";
import { ApiError } from "@/lib/unwrap";

/** Matches backend guestorder.MaxItemQuantity. */
export const MAX_GUEST_ITEM_QUANTITY = 20;

/** Matches backend guestorder.MaxRejectionNoteLength. */
export const MAX_REJECTION_NOTE_LENGTH = 500;

/** Sentinel value for the multi-session picker when staff chooses to open a brand new session. */
export const CREATE_NEW_SESSION_VALUE = "__CREATE_NEW_SESSION__";

export const REJECTION_REASONS = [
  { code: "GUEST_CHANGED_MIND", label: "Khách đổi ý" },
  { code: "ITEM_UNAVAILABLE", label: "Hết nguyên liệu" },
  { code: "WRONG_TABLE", label: "Đặt nhầm bàn" },
  { code: "OTHER", label: "Khác" },
] as const;

export type RejectionReasonCode = (typeof REJECTION_REASONS)[number]["code"];

const VALID_REJECTION_REASON_CODES = new Set<string>(REJECTION_REASONS.map((r) => r.code));

export interface TableInboxBadge {
  pendingOrders: number;
  billCallOpen: boolean;
}

export type GuestOrderConfirmInput = Omit<GuestorderConfirmGuestOrderCommand, "request_id">;
export type GuestOrderRejectInput = Omit<GuestorderRejectGuestOrderCommand, "request_id">;

export interface BuildConfirmPayloadResult {
  canConfirm: boolean;
  payload: GuestOrderConfirmInput | null;
  remainingItemCount: number;
  estimatedTotalVnd: number;
}

const GUEST_ORDER_ERROR_MESSAGES: Record<string, string> = {
  SHIFT_NOT_OPEN: "Chưa có ca bán hàng mở. Vui lòng mở ca trước khi xác nhận đơn.",
  GUEST_ORDER_DISABLED: "Tính năng gọi món QR tại bàn hiện đang tắt.",
  GUEST_ORDER_ALREADY_RESOLVED: "Yêu cầu này đã được xử lý trước đó. Danh sách sẽ được cập nhật.",
  GUEST_ORDER_NOT_FOUND: "Không tìm thấy yêu cầu gọi món này.",
  GUEST_BILL_REQUEST_NOT_FOUND: "Không tìm thấy yêu cầu gọi thanh toán này.",
  AMBIGUOUS_TABLE_SESSION:
    "Bàn đang có nhiều phiên phục vụ. Vui lòng chọn phiên để ghép đơn hoặc tạo phiên mới.",
  ITEM_UNAVAILABLE:
    "Một hoặc nhiều món/kích cỡ/topping trong đơn hiện đã tạm hết. Hãy điều chỉnh hoặc xóa món rồi thử lại.",
  EMPTY_ITEMS: "Đơn không còn món nào. Để bỏ tất cả món, hãy chọn Từ chối.",
  INVALID_REJECTION_REASON: "Vui lòng chọn lý do từ chối hợp lệ (lý do Khác cần nhập ghi chú).",
  TABLE_UNAVAILABLE: "Bàn này hiện đang tạm ngưng phục vụ.",
};

export function countInboxItems(inbox: GuestorderStaffInboxResponse | null | undefined): number {
  if (!inbox) return 0;
  return (inbox.pending_orders?.length ?? 0) + (inbox.bill_requests?.length ?? 0);
}

export function inboxBadgeForTable(
  inbox: GuestorderStaffInboxResponse | null | undefined,
  tableId: string,
): TableInboxBadge {
  if (!inbox || !tableId) {
    return { pendingOrders: 0, billCallOpen: false };
  }
  let pendingOrders = 0;
  for (const order of inbox.pending_orders ?? []) {
    if (order.table_id === tableId) pendingOrders += 1;
  }
  const billCallOpen = (inbox.bill_requests ?? []).some((req) => req.table_id === tableId);
  return { pendingOrders, billCallOpen };
}

export function buildConfirmPayload(
  originalItems: readonly GuestorderGuestOrderRequestItemResponse[],
  editedQuantities: Readonly<Record<string, number>>,
  targetSessionId?: string | null,
  createNewSession = false,
): BuildConfirmPayloadResult {
  const items: GuestorderConfirmGuestOrderItemAdjustment[] = [];
  let estimatedTotalVnd = 0;

  for (const item of originalItems) {
    if (!item.id) continue;
    const rawQty = item.id in editedQuantities ? editedQuantities[item.id] : (item.quantity ?? 0);
    if (!Number.isFinite(rawQty) || rawQty <= 0) continue;

    const quantity = Math.max(1, Math.min(Math.floor(rawQty), MAX_GUEST_ITEM_QUANTITY));
    items.push({ item_id: item.id, quantity });
    estimatedTotalVnd += (item.unit_price_vnd ?? 0) * quantity;
  }

  if (items.length === 0) {
    return {
      canConfirm: false,
      payload: null,
      remainingItemCount: 0,
      estimatedTotalVnd: 0,
    };
  }

  const payload: GuestOrderConfirmInput = {
    items,
  };

  const trimmedTarget = targetSessionId?.trim() ?? "";
  if (createNewSession || trimmedTarget === CREATE_NEW_SESSION_VALUE) {
    payload.create_new_session = true;
  } else if (trimmedTarget.length > 0) {
    payload.target_service_session_id = trimmedTarget;
  }

  return {
    canConfirm: true,
    payload,
    remainingItemCount: items.length,
    estimatedTotalVnd,
  };
}

export function filterInboxByTable(
  inbox: GuestorderStaffInboxResponse | null | undefined,
  tableId: string | null | undefined,
): {
  pendingOrders: GuestorderStaffInboxOrderResponse[];
  billRequests: GuestorderStaffInboxBillRequestResponse[];
} {
  const pending = inbox?.pending_orders ?? [];
  const bills = inbox?.bill_requests ?? [];
  if (!tableId) {
    return { pendingOrders: pending, billRequests: bills };
  }
  return {
    pendingOrders: pending.filter((o) => o.table_id === tableId),
    billRequests: bills.filter((b) => b.table_id === tableId),
  };
}

export function formatRelativeTimeVi(isoTimestamp: string | undefined, nowMs = Date.now()): string {
  if (!isoTimestamp) return "";
  const createdMs = Date.parse(isoTimestamp);
  if (Number.isNaN(createdMs)) return "";
  const diffSec = Math.max(0, Math.floor((nowMs - createdMs) / 1000));
  if (diffSec < 60) return "Vừa xong";
  const mins = Math.floor(diffSec / 60);
  if (mins < 60) return `${mins} phút trước`;
  const hours = Math.floor(mins / 60);
  const remMins = mins % 60;
  return remMins > 0 ? `${hours} giờ ${remMins} phút trước` : `${hours} giờ trước`;
}

export function formatWaitingDurationVi(isoTimestamp: string | undefined, nowMs = Date.now()): string {
  if (!isoTimestamp) return "";
  const createdMs = Date.parse(isoTimestamp);
  if (Number.isNaN(createdMs)) return "";
  const diffSec = Math.max(0, Math.floor((nowMs - createdMs) / 1000));
  if (diffSec < 60) return "Vừa gọi";
  const mins = Math.floor(diffSec / 60);
  if (mins < 60) return `Đang chờ ${mins} phút`;
  const hours = Math.floor(mins / 60);
  const remMins = mins % 60;
  return remMins > 0 ? `Đang chờ ${hours} giờ ${remMins} phút` : `Đang chờ ${hours} giờ`;
}

export function canRejectWithReason(reasonCode: string, note: string): boolean {
  if (!VALID_REJECTION_REASON_CODES.has(reasonCode)) return false;
  const trimmed = note.trim();
  if (trimmed.length > MAX_REJECTION_NOTE_LENGTH) return false;
  if (reasonCode === "OTHER") return trimmed.length > 0;
  return true;
}

export function guestOrderErrorMessage(error: unknown): string {
  if (error instanceof ApiError) {
    const specific = GUEST_ORDER_ERROR_MESSAGES[error.code];
    if (specific) return specific;
  }
  return messageForError(error);
}
