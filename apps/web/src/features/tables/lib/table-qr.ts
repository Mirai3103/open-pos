/** Local storage key persisting the LAN / public base URL printed into table QR codes. */
export const GUEST_QR_BASE_URL_STORAGE_KEY = "may-guest-qr-base-url";

/** Default instruction caption printed beneath every table QR code. */
export const GUEST_QR_CAPTION = "Quét mã để xem thực đơn & gọi món";

export type BaseUrlValidationResult =
  | { ok: true; url: string }
  | { ok: false; error: string };

export interface StorageLike {
  getItem(key: string): string | null;
  setItem(key: string, value: string): void;
}

const HAS_HTTP_SCHEME = /^https?:\/\//i;
const HAS_OTHER_SCHEME = /^[a-zA-Z][a-zA-Z0-9+.-]*:\/\//;
const HAS_NON_HTTP_URI = /^(?:javascript|data|mailto|file|vbscript|blob|tel):/i;
const HAS_WHITESPACE = /\s/;

/**
 * Validates and normalizes an operator-entered Base URL for guest table QR codes.
 * Prepends `http://` when no scheme is provided, strips trailing slashes, and
 * accepts only `http:` or `https:` origins (optionally with a base path).
 */
export function normalizeBaseUrl(raw: string): BaseUrlValidationResult {
  const trimmed = raw.trim();
  if (!trimmed) {
    return {
      ok: false,
      error: "Vui lòng nhập địa chỉ gốc (ví dụ: http://192.168.1.50:8080).",
    };
  }

  if (HAS_WHITESPACE.test(trimmed)) {
    return {
      ok: false,
      error: "Địa chỉ gốc không được chứa khoảng trắng.",
    };
  }

  let candidate: string;
  if (HAS_HTTP_SCHEME.test(trimmed)) {
    candidate = trimmed;
  } else if (HAS_OTHER_SCHEME.test(trimmed) || HAS_NON_HTTP_URI.test(trimmed)) {
    return {
      ok: false,
      error: "Chỉ hỗ trợ địa chỉ bắt đầu bằng http:// hoặc https://.",
    };
  } else {
    candidate = `http://${trimmed}`;
  }

  let parsed: URL;
  try {
    parsed = new URL(candidate);
  } catch {
    return {
      ok: false,
      error: "Địa chỉ không hợp lệ. Ví dụ: http://192.168.1.50:8080",
    };
  }

  if (parsed.protocol !== "http:" && parsed.protocol !== "https:") {
    return {
      ok: false,
      error: "Chỉ hỗ trợ địa chỉ bắt đầu bằng http:// hoặc https://.",
    };
  }

  if (!parsed.hostname) {
    return {
      ok: false,
      error: "Địa chỉ thiếu tên máy chủ hoặc IP.",
    };
  }

  if (parsed.search || parsed.hash) {
    return {
      ok: false,
      error: "Địa chỉ gốc không được chứa tham số (?) hoặc dấu #.",
    };
  }

  const normalized = `${parsed.origin}${parsed.pathname}`.replace(/\/+$/, "");
  return { ok: true, url: normalized };
}

/**
 * Builds the full scannable guest ordering URL `<baseUrl>/guest/t/<token>`.
 */
export function buildGuestTableUrl(baseUrl: string, token: string): string {
  const normalized = normalizeBaseUrl(baseUrl);
  const cleanBase = normalized.ok ? normalized.url : baseUrl.trim().replace(/\/+$/, "");
  return `${cleanBase}/guest/t/${encodeURIComponent(token.trim())}`;
}

/**
 * Returns true if the URL points to a loopback address that smartphones on Wi-Fi
 * cannot reach directly.
 */
export function isLocalhostUrl(url: string): boolean {
  const normalized = normalizeBaseUrl(url);
  if (!normalized.ok) return false;
  try {
    const { hostname } = new URL(normalized.url);
    return (
      hostname === "localhost" ||
      hostname === "127.0.0.1" ||
      hostname === "0.0.0.0" ||
      hostname === "::1" ||
      hostname === "[::1]"
    );
  } catch {
    return false;
  }
}

/**
 * Turns a Vietnamese table name (e.g. "Bàn 04") into a clean download filename
 * such as "qr-ban-04.png".
 */
export function slugifyTableFileName(tableName: string, fallbackId = "table"): string {
  const slug = tableName
    .normalize("NFD")
    .replace(/[\u0300-\u036f]/g, "")
    .replace(/[đĐ]/g, "d")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "");

  const safeFallback =
    fallbackId
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, "-")
      .replace(/^-+|-+$/g, "") || "table";

  return `qr-${slug || safeFallback}.png`;
}

function defaultStorage(): StorageLike | null {
  try {
    if (typeof window !== "undefined" && window.localStorage) {
      return window.localStorage;
    }
  } catch {
    // Ignore restricted storage environments.
  }
  return null;
}

/**
 * Reads the persisted guest QR base URL from localStorage, falling back to the
 * normalized current origin if absent or malformed.
 */
export function loadSavedGuestBaseUrl(
  fallbackOrigin: string,
  storage: StorageLike | null = defaultStorage(),
): string {
  const fallbackResult = normalizeBaseUrl(fallbackOrigin);
  const safeFallback = fallbackResult.ok ? fallbackResult.url : fallbackOrigin.replace(/\/+$/, "");

  if (!storage) return safeFallback;
  try {
    const saved = storage.getItem(GUEST_QR_BASE_URL_STORAGE_KEY);
    if (!saved) return safeFallback;
    const normalized = normalizeBaseUrl(saved);
    return normalized.ok ? normalized.url : safeFallback;
  } catch {
    return safeFallback;
  }
}

/**
 * Saves a valid normalized guest QR base URL to localStorage.
 */
export function saveGuestBaseUrl(
  baseUrl: string,
  storage: StorageLike | null = defaultStorage(),
): boolean {
  const normalized = normalizeBaseUrl(baseUrl);
  if (!normalized.ok) return false;
  if (!storage) return true;
  try {
    storage.setItem(GUEST_QR_BASE_URL_STORAGE_KEY, normalized.url);
    return true;
  } catch {
    return false;
  }
}

/**
 * Splits items into fixed-size print pages (default 4 = 2x2 grid per A4 page).
 */
export function chunkForPrintPages<T>(items: readonly T[], perPage = 4): T[][] {
  if (items.length === 0 || perPage <= 0) return [];
  const pages: T[][] = [];
  for (let i = 0; i < items.length; i += perPage) {
    pages.push(items.slice(i, i + perPage));
  }
  return pages;
}

/**
 * Default browser origin safe for SSR / tests where window may be undefined.
 */
export function currentBrowserOrigin(): string {
  if (typeof window !== "undefined" && window.location?.origin) {
    return window.location.origin;
  }
  return "http://localhost:8080";
}

/**
 * Copies text to the clipboard with an HTTP-LAN-safe `execCommand("copy")` fallback
 * when `navigator.clipboard` is unavailable or rejects in insecure contexts.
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
      // Fall through to legacy textarea copy (common on non-HTTPS LAN origins).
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
