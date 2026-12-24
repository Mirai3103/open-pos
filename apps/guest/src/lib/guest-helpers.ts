import type {
  GuestModifierSnapshot,
  GuestPreparationUnit,
  GuestPreparationUnitStatus,
  GuestRejectionReasonCode,
  GuestTableStatusResponse,
} from "./api";
import type { StateScreenKind } from "../components/state-screen";
import { isGuestApiError } from "./api";
import { formatPreparationUnitStatus } from "./format";

export interface CryptoLike {
  getRandomValues?: <T extends ArrayBufferView>(array: T) => T;
}

const GUEST_PATH_REGEX = /^\/guest\/t\/([^/?#]+)\/?$/;

/**
 * Extracts and validates the table QR token from a browser pathname such as
 * `/guest/t/<token>` or `/guest/t/<token>/`. Returns `null` when missing or malformed.
 */
export function parseGuestTokenFromPath(pathname: string): string | null {
  const match = GUEST_PATH_REGEX.exec(pathname);
  if (!match) {
    return null;
  }

  let decoded: string;
  try {
    decoded = decodeURIComponent(match[1]);
  } catch {
    return null;
  }

  const trimmed = decoded.trim();
  if (!trimmed || trimmed !== decoded || /\s|\//.test(trimmed)) {
    return null;
  }
  return trimmed;
}

function formatUuidV7Bytes(bytes: Uint8Array, nowMs: number): string {
  const timestamp = Math.max(0, Math.floor(nowMs));
  const high = Math.floor(timestamp / 0x100000000);
  const low = timestamp >>> 0;

  bytes[0] = (high >>> 8) & 0xff;
  bytes[1] = high & 0xff;
  bytes[2] = (low >>> 24) & 0xff;
  bytes[3] = (low >>> 16) & 0xff;
  bytes[4] = (low >>> 8) & 0xff;
  bytes[5] = low & 0xff;

  // RFC 9562 version 7 & variant 10xx
  bytes[6] = (bytes[6] & 0x0f) | 0x70;
  bytes[8] = (bytes[8] & 0x3f) | 0x80;

  const hex: string[] = [];
  for (let i = 0; i < bytes.length; i += 1) {
    hex.push(bytes[i].toString(16).padStart(2, "0"));
  }
  return `${hex.slice(0, 4).join("")}-${hex.slice(4, 6).join("")}-${hex.slice(6, 8).join("")}-${hex.slice(8, 10).join("")}-${hex.slice(10, 16).join("")}`;
}

/**
 * Generates an RFC 9562 UUIDv7 for idempotent `client_request_id` submission.
 *
 * Uses `crypto.getRandomValues` (available on both HTTPS and HTTP LAN origins)
 * with a `Math.random` fallback when Web Crypto is unavailable.
 */
export function generateClientRequestId(cryptoSource?: CryptoLike | null, nowMs = Date.now()): string {
  const source =
    cryptoSource === undefined
      ? typeof globalThis !== "undefined" && "crypto" in globalThis
        ? (globalThis.crypto as CryptoLike)
        : null
      : cryptoSource;

  const bytes = new Uint8Array(16);
  if (source && typeof source.getRandomValues === "function") {
    source.getRandomValues(bytes);
    return formatUuidV7Bytes(bytes, nowMs);
  }

  for (let i = 6; i < bytes.length; i += 1) {
    bytes[i] = Math.floor(Math.random() * 256);
  }
  return formatUuidV7Bytes(bytes, nowMs);
}

/**
 * Copies text to the clipboard with an HTTP-LAN-safe `execCommand("copy")` fallback
 * when `navigator.clipboard` is unavailable in insecure contexts.
 */
export async function copyTextWithFallback(text: string): Promise<boolean> {
  if (
    typeof navigator !== "undefined" &&
    navigator.clipboard &&
    typeof navigator.clipboard.writeText === "function"
  ) {
    try {
      await navigator.clipboard.writeText(text);
      return true;
    } catch {
      // Fall through to legacy textarea copy (common on iOS Safari / HTTP LAN).
    }
  }

  if (typeof document === "undefined" || !document.body) {
    return false;
  }

  const textarea = document.createElement("textarea");
  textarea.value = text;
  textarea.setAttribute("readonly", "");
  textarea.style.position = "fixed";
  textarea.style.top = "-9999px";
  textarea.style.left = "-9999px";
  textarea.style.opacity = "0";
  document.body.appendChild(textarea);

  try {
    textarea.focus();
    textarea.select();
    textarea.setSelectionRange(0, text.length);
    return document.execCommand("copy");
  } catch {
    return false;
  } finally {
    document.body.removeChild(textarea);
  }
}

/** Formats size, modifiers, and optional barista note into a single Zen Specialty summary line. */
export function formatOrderItemDetails(
  sizeName: string | null,
  modifiers: readonly Pick<GuestModifierSnapshot, "name">[],
  preparationNote: string,
): string {
  const parts: string[] = [];
  const trimmedSize = sizeName?.trim();
  if (trimmedSize) {
    parts.push(trimmedSize);
  }
  for (const mod of modifiers) {
    const trimmedMod = mod.name.trim();
    if (trimmedMod) {
      parts.push(trimmedMod);
    }
  }
  const trimmedNote = preparationNote.trim();
  if (trimmedNote) {
    parts.push(`Ghi chú: ${trimmedNote}`);
  }
  return parts.join(" · ");
}

export interface GuestRejectionDisplay {
  label: string;
  note: string | null;
}

/**
 * Maps a rejection reason code and optional staff note to calm Vietnamese guest copy.
 * (`ITEM_UNAVAILABLE` -> "Món tạm hết", etc.)
 */
export function formatGuestRejectionReason(
  code: GuestRejectionReasonCode | null,
  note?: string | null,
): GuestRejectionDisplay {
  const trimmedNote = note?.trim() || null;

  switch (code) {
    case "GUEST_CHANGED_MIND":
      return { label: "Khách đổi ý", note: trimmedNote };
    case "ITEM_UNAVAILABLE":
      return { label: "Món tạm hết", note: trimmedNote };
    case "WRONG_TABLE":
      return { label: "Đặt nhầm bàn", note: trimmedNote };
    case "OTHER":
      return { label: "Khác", note: trimmedNote };
    default:
      return { label: "Chưa được xác nhận", note: trimmedNote };
  }
}

export type PreparationBadgeTone = "neutral" | "warning" | "info" | "success";

export interface PreparationUnitSummary {
  status: GuestPreparationUnitStatus;
  label: string;
  count: number;
  tone: PreparationBadgeTone;
}

const PREPARATION_STATUS_ORDER: readonly GuestPreparationUnitStatus[] = [
  "QUEUED",
  "IN_PREPARATION",
  "READY",
  "FULFILLED",
];

function toneForPreparationStatus(status: GuestPreparationUnitStatus): PreparationBadgeTone {
  switch (status) {
    case "FULFILLED":
      return "success";
    case "READY":
      return "info";
    case "IN_PREPARATION":
      return "warning";
    case "QUEUED":
    default:
      return "neutral";
  }
}

/**
 * Aggregates per-unit preparation statuses in canonical KDS progression order so
 * single-status lines show one calm pill and mixed multi-unit lines show exact counts.
 */
export function summarizePreparationUnits(
  units: readonly GuestPreparationUnit[],
): PreparationUnitSummary[] {
  if (units.length === 0) {
    return [];
  }

  const counts = new Map<GuestPreparationUnitStatus, number>();
  for (const unit of units) {
    counts.set(unit.status, (counts.get(unit.status) ?? 0) + 1);
  }

  const orderedStatuses: GuestPreparationUnitStatus[] = [];
  for (const status of PREPARATION_STATUS_ORDER) {
    if (counts.has(status)) {
      orderedStatuses.push(status);
    }
  }
  for (const status of counts.keys()) {
    if (!orderedStatuses.includes(status)) {
      orderedStatuses.push(status);
    }
  }

  return orderedStatuses.map((status) => ({
    status,
    label: formatPreparationUnitStatus(status),
    count: counts.get(status) ?? 0,
    tone: toneForPreparationStatus(status),
  }));
}

/** Counts total pending + confirmed active item units on the table for the `Đơn của bàn` badge. */
export function countTableOrderUnits(status: GuestTableStatusResponse | null): number {
  if (!status) {
    return 0;
  }

  let total = 0;
  for (const req of status.pending_requests) {
    for (const item of req.items) {
      total += item.quantity;
    }
  }
  for (const session of status.active_sessions) {
    for (const order of session.orders) {
      for (const item of order.items) {
        total += item.quantity;
      }
    }
  }
  return total;
}

/** Translates guest write errors into calm, actionable Vietnamese inline copy without losing cart state. */
export function formatSubmitOrderError(error: unknown): string {
  if (!isGuestApiError(error)) {
    return "Không thể gửi yêu cầu lúc này. Vui lòng thử lại sau giây lát.";
  }

  switch (error.code) {
    case "ITEM_UNAVAILABLE":
      return "Một số món hoặc tùy chọn trong giỏ hiện tạm hết. Vui lòng kiểm tra và điều chỉnh lại giỏ hàng.";
    case "INVALID_SELECTION":
      return "Tùy chọn của một số món đã thay đổi. Vui lòng chỉnh sửa lại món trong giỏ hàng.";
    case "TOO_MANY_PENDING_REQUESTS":
      return "Bàn đang có quá nhiều lượt chờ xác nhận. Vui lòng chờ phục vụ xác nhận trước khi gửi thêm.";
    case "TOO_MANY_ITEMS":
      return "Mỗi lượt gọi tối đa 30 món. Vui lòng giảm số lượng trước khi gửi.";
    case "RATE_LIMITED":
      return "Bạn gửi yêu cầu hơi nhanh, vui lòng chờ vài giây rồi thử lại.";
    case "SHIFT_NOT_OPEN":
    case "SHIFT_CLOSED":
      return "Quán hiện tạm nghỉ nhận đơn. Vui lòng gọi trực tiếp nhân viên phục vụ.";
    case "GUEST_ORDER_DISABLED":
      return "Đặt món qua mã QR hiện đang tạm ngưng. Vui lòng gọi nhân viên phục vụ tại bàn.";
    case "TABLE_UNAVAILABLE":
      return "Bàn này hiện chưa sẵn sàng nhận đơn. Vui lòng liên hệ nhân viên hỗ trợ.";
    case "GUEST_TABLE_NOT_FOUND":
      return "Mã QR không còn hiệu lực. Vui lòng quét lại mã QR đặt trên bàn.";
    case "NETWORK_ERROR":
      return "Không thể kết nối đến máy chủ quán. Giỏ hàng vẫn được giữ nguyên — hãy kiểm tra Wi-Fi và thử gửi lại.";
    default:
      return error.message || "Không thể gửi yêu cầu lúc này. Vui lòng thử lại.";
  }
}

/** Translates guest bill-request errors into calm, actionable Vietnamese inline copy. */
export function formatBillRequestError(error: unknown): string {
  if (!isGuestApiError(error)) {
    return "Không thể gửi yêu cầu thanh toán lúc này. Vui lòng thử lại hoặc báo trực tiếp nhân viên.";
  }

  switch (error.code) {
    case "RATE_LIMITED":
      return "Bạn gửi yêu cầu hơi nhanh, vui lòng chờ vài giây rồi thử lại.";
    case "GUEST_ORDER_DISABLED":
      return "Đặt món qua mã QR hiện đang tạm ngưng. Vui lòng gọi trực tiếp nhân viên thanh toán tại bàn.";
    case "TABLE_UNAVAILABLE":
      return "Bàn này hiện chưa sẵn sàng. Vui lòng gọi trực tiếp nhân viên thanh toán.";
    case "GUEST_TABLE_NOT_FOUND":
      return "Mã QR không còn hiệu lực. Vui lòng quét lại mã QR đặt trên bàn.";
    case "NETWORK_ERROR":
      return "Không thể kết nối đến máy chủ quán. Hãy kiểm tra Wi-Fi và thử gọi thanh toán lại, hoặc báo trực tiếp nhân viên.";
    default:
      return (
        error.message ||
        "Không thể gửi yêu cầu thanh toán lúc này. Vui lòng thử lại hoặc báo trực tiếp nhân viên."
      );
  }
}

/** The full-page state to show when the first load of a table page fails. */
export function initialLoadFailure(error: unknown): StateScreenKind {
  if (isGuestApiError(error)) {
    if (error.status === 404 || error.code === "GUEST_TABLE_NOT_FOUND") return "invalid_token";
    if (error.code === "GUEST_ORDER_DISABLED") return "feature_disabled";
    if (error.code === "TABLE_UNAVAILABLE") return "table_unavailable";
    if (error.code === "RATE_LIMITED") return "busy";
  }
  return "network_error";
}
