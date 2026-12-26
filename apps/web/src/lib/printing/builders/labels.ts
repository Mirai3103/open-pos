import { formatDateTime, formatVND } from "@/lib/utils";

const PAYMENT_METHOD_LABELS: Record<string, string> = {
  CASH: "Tiền mặt",
  MANUAL_QR: "VietQR",
};

const SERVICE_MODE_LABELS: Record<string, string> = {
  DINE_IN: "Tại quán",
  TAKEAWAY: "Mang đi",
};

/** Build optional store address and hotline lines when non-empty. */
export function buildStoreLines(address?: string | null, hotline?: string | null): string[] {
  const lines: string[] = [];
  const trimmedAddress = address?.trim();
  if (trimmedAddress) {
    lines.push(trimmedAddress);
  }
  const trimmedHotline = hotline?.trim();
  if (trimmedHotline) {
    lines.push(`Hotline: ${trimmedHotline}`);
  }
  return lines;
}

/** Format the standard print footer attribution line in Vietnamese. */
export function formatPrintFooter(printedAt: Date, printedBy: string): string {
  const actor = printedBy.trim() || "Nhân viên";
  return `In lúc ${formatDateTime(printedAt)} bởi ${actor}`;
}

/** Map backend payment method codes to Vietnamese display labels. */
export function formatPaymentMethodLabel(method?: string): string {
  if (!method) return "—";
  return PAYMENT_METHOD_LABELS[method] ?? method;
}

/** Map backend service mode codes to Vietnamese display labels. */
export function formatServiceModeLabel(mode?: string): string {
  if (!mode) return "—";
  return SERVICE_MODE_LABELS[mode] ?? mode;
}

/** Format a percentage value safely without producing NaN%. */
export function formatPrintPercent(pct?: number | null): string {
  if (pct == null || !Number.isFinite(pct)) return "—";
  return `${pct.toFixed(1)}%`;
}

/** Format a nullable VND amount, falling back to an em-dash. */
export function formatNullableVND(amount?: number | null): string {
  if (amount == null || !Number.isFinite(amount)) return "—";
  return formatVND(amount);
}

/** Format a nullable signed VND difference, prefixing '+' on positive variances. */
export function formatNullableSignedVND(diff?: number | null): string {
  if (diff == null || !Number.isFinite(diff)) return "—";
  if (diff > 0) return `+${formatVND(diff)}`;
  return formatVND(diff);
}
