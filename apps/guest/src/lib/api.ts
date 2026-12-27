/**
 * Typed HTTP client and wire DTOs for public Guest QR Table Ordering endpoints
 * (`/api/v1/guest/t/:token/*`), matching `apps/server/internal/guestorder/dto.go`.
 *
 * Writes are NEVER cached or queued offline — network failures immediately
 * surface as a typed `GuestApiError`.
 */

// --- Wire DTOs (verbatim match to apps/server/internal/guestorder/dto.go) ---

export type UnavailableReason =
  | "FEATURE_DISABLED"
  | "SHIFT_CLOSED"
  | "TABLE_UNAVAILABLE"
  | (string & {});

export interface GuestMenuModifierOption {
  id: string;
  name: string;
  surcharge_vnd: number;
  available: boolean;
}

export interface GuestMenuModifierGroup {
  id: string;
  name: string;
  min_selections: number;
  max_selections: number;
  default_option_ids: string[];
  options: GuestMenuModifierOption[];
}

export interface GuestMenuSize {
  id: string;
  name: string;
  price_vnd: number;
  available: boolean;
}

export interface GuestMenuItem {
  id: string;
  name: string;
  description: string | null;
  badge: string | null;
  image_url: string | null;
  available: boolean;
  direct_price_vnd: number | null;
  sizes: GuestMenuSize[];
  modifier_groups: GuestMenuModifierGroup[];
}

export interface GuestMenuCategory {
  id: string;
  name: string;
  icon: string | null;
  items: GuestMenuItem[];
}

export interface GuestMenuResponse {
  store_name: string;
  table_name: string;
  feature_enabled: boolean;
  accepting_orders: boolean;
  unavailable_reason: UnavailableReason | null;
  categories: GuestMenuCategory[];
}

export interface SubmitGuestOrderItemInput {
  menu_item_id: string;
  size_id: string | null;
  modifier_option_ids: string[];
  quantity: number;
  preparation_note: string;
}

export interface SubmitGuestOrderInput {
  client_request_id: string;
  items: SubmitGuestOrderItemInput[];
}

export interface GuestModifierSnapshot {
  option_id: string;
  name: string;
  surcharge_vnd: number;
}

export interface GuestOrderRequestItem {
  id: string;
  menu_item_id: string;
  item_name: string;
  size_id: string | null;
  size_name: string | null;
  modifier_option_ids: string[];
  modifiers: GuestModifierSnapshot[];
  quantity: number;
  unit_price_vnd: number;
  line_total_vnd: number;
  preparation_note: string;
}

export type GuestOrderRequestState = "PENDING" | "CONFIRMED" | "REJECTED" | (string & {});

export type GuestRejectionReasonCode =
  | "GUEST_CHANGED_MIND"
  | "ITEM_UNAVAILABLE"
  | "WRONG_TABLE"
  | "OTHER"
  | (string & {});

export interface GuestOrderRequest {
  id: string;
  table_id: string;
  client_request_id: string;
  state: GuestOrderRequestState;
  estimated_total_vnd: number;
  created_at: string;
  resolved_at: string | null;
  rejection_reason_code: GuestRejectionReasonCode | null;
  rejection_note: string | null;
  service_session_id: string | null;
  order_id: string | null;
  items: GuestOrderRequestItem[];
}

export type GuestOrderRequestResponse = GuestOrderRequest;

export type GuestPreparationUnitStatus =
  | "QUEUED"
  | "IN_PREPARATION"
  | "READY"
  | "FULFILLED"
  | (string & {});

export interface GuestPreparationUnit {
  id: string;
  unit_number: number;
  status: GuestPreparationUnitStatus;
}

export interface GuestConfirmedOrderItem {
  id: string;
  item_name: string;
  size_name: string | null;
  modifiers: GuestModifierSnapshot[];
  quantity: number;
  unit_price_vnd: number;
  total_vnd: number;
  preparation_note: string;
  units: GuestPreparationUnit[];
}

export interface GuestConfirmedOrder {
  id: string;
  submitted_at: string;
  items: GuestConfirmedOrderItem[];
}

export interface GuestActiveSession {
  id: string;
  service_number: string;
  created_at: string;
  orders: GuestConfirmedOrder[];
  discounts: GuestDiscount[];
}

export interface GuestDiscount {
  promotion_name: string;
  amount_vnd: number;
}

export interface GuestTableTotals {
  confirmed_total_vnd: number;
  pending_total_vnd: number;
  discount_vnd: number;
  paid_vnd: number;
  unpaid_balance_vnd: number;
}

export interface GuestBillRequestStatus {
  open: boolean;
  created_at: string | null;
}

export interface GuestVietQR {
  bank_bin: string;
  bank_short_name: string;
  account_number: string;
  account_name: string;
  transfer_reference: string;
  amount_vnd: number;
}

export interface GuestTableStatusResponse {
  table_name: string;
  feature_enabled: boolean;
  pending_requests: GuestOrderRequest[];
  recent_rejected_requests: GuestOrderRequest[];
  active_sessions: GuestActiveSession[];
  totals: GuestTableTotals;
  bill_request: GuestBillRequestStatus;
  vietqr: GuestVietQR | null;
}

export type GuestBillRequestState = "OPEN" | "ACKNOWLEDGED" | (string & {});

export interface GuestBillRequestResponse {
  id: string;
  state: GuestBillRequestState;
  created_at: string;
}

// --- Envelope & Error Types ---

export interface ApiEnvelope<T> {
  success?: boolean;
  data?: T;
  error?: {
    code?: string;
    message?: string;
  };
}

export class GuestApiError extends Error {
  readonly status: number;
  readonly code: string;

  constructor(status: number, code: string, message: string) {
    super(message);
    this.name = "GuestApiError";
    this.status = status;
    this.code = code;
  }
}

export function isGuestApiError(error: unknown): error is GuestApiError {
  return error instanceof GuestApiError;
}

// --- HTTP Transport ---

const NETWORK_ERROR_MESSAGE =
  "Không thể kết nối đến máy chủ quán. Vui lòng kiểm tra Wi-Fi và thử lại.";

function isAbortError(error: unknown): boolean {
  return error instanceof DOMException
    ? error.name === "AbortError"
    : error instanceof Error && error.name === "AbortError";
}

async function requestJson<T>(url: string, init: RequestInit): Promise<T> {
  let response: Response;
  try {
    response = await fetch(url, {
      ...init,
      cache: "no-store",
      headers: {
        Accept: "application/json",
        ...(init.headers ?? {}),
      },
    });
  } catch (error) {
    if (isAbortError(error)) {
      throw error;
    }
    throw new GuestApiError(0, "NETWORK_ERROR", NETWORK_ERROR_MESSAGE);
  }

  let envelope: ApiEnvelope<T> | null = null;
  try {
    envelope = (await response.json()) as ApiEnvelope<T>;
  } catch {
    envelope = null;
  }

  if (!response.ok || envelope?.success === false || envelope?.error) {
    const code = envelope?.error?.code || `HTTP_${response.status}`;
    const message =
      envelope?.error?.message ||
      (response.status === 404
        ? "Mã QR không tồn tại hoặc không còn hiệu lực."
        : "Đã xảy ra lỗi khi kết nối với quán. Vui lòng thử lại.");
    throw new GuestApiError(response.status, code, message);
  }

  if (!envelope || envelope.data === undefined || envelope.data === null) {
    throw new GuestApiError(response.status, "EMPTY_RESPONSE", "Máy chủ trả về dữ liệu rỗng.");
  }

  return envelope.data;
}

function guestBasePath(token: string): string {
  return `/api/v1/guest/t/${encodeURIComponent(token)}`;
}

/** Loads store metadata, table availability, and live menu for a table QR token. */
export function fetchGuestMenu(token: string, signal?: AbortSignal): Promise<GuestMenuResponse> {
  return requestJson<GuestMenuResponse>(`${guestBasePath(token)}/menu`, {
    method: "GET",
    signal,
  });
}

/** Polls pending/rejected guest rounds, active confirmed orders, totals, bill call, and optional VietQR. */
export function fetchGuestStatus(
  token: string,
  signal?: AbortSignal,
): Promise<GuestTableStatusResponse> {
  return requestJson<GuestTableStatusResponse>(`${guestBasePath(token)}/status`, {
    method: "GET",
    signal,
  });
}

/** Submits a new pending guest ordering round idempotent on (table_id, client_request_id). */
export function submitGuestOrder(
  token: string,
  body: SubmitGuestOrderInput,
  signal?: AbortSignal,
): Promise<GuestOrderRequest> {
  return requestJson<GuestOrderRequest>(`${guestBasePath(token)}/orders`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
    signal,
  });
}

/** Idempotently opens a bill-call request for the table so staff come to settle. */
export function requestGuestBill(
  token: string,
  signal?: AbortSignal,
): Promise<GuestBillRequestResponse> {
  return requestJson<GuestBillRequestResponse>(`${guestBasePath(token)}/bill-request`, {
    method: "POST",
    signal,
  });
}
