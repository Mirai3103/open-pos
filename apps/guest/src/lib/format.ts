import type { GuestPreparationUnitStatus, GuestRejectionReasonCode } from "./api";

const vndNumberFormatter = new Intl.NumberFormat("vi-VN", {
  maximumFractionDigits: 0,
});

/** Formats a whole-VND integer amount using Vietnamese dot grouping (e.g. `45.000đ`). */
export function formatVND(amountVnd: number): string {
  const whole = Number.isFinite(amountVnd) ? Math.trunc(amountVnd) : 0;
  return `${vndNumberFormatter.format(whole)}đ`;
}

/** Formats a positive whole-VND modifier surcharge (e.g. `+8.000đ`), or `""` when zero. */
export function formatSurchargeVND(surchargeVnd: number): string {
  const whole = Number.isFinite(surchargeVnd) ? Math.trunc(surchargeVnd) : 0;
  if (whole <= 0) {
    return "";
  }
  return `+${formatVND(whole)}`;
}

/** Formats an ISO timestamp or Date as 24-hour `HH:MM` local time (e.g. `14:28`). */
export function formatTimeHHMM(value: string | Date): string {
  const date = value instanceof Date ? value : new Date(value);
  if (Number.isNaN(date.getTime())) {
    return "";
  }
  return new Intl.DateTimeFormat("vi-VN", {
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
  }).format(date);
}

/** Maps a guest-facing KDS preparation unit status to its Vietnamese display label. */
export function formatPreparationUnitStatus(status: GuestPreparationUnitStatus): string {
  switch (status) {
    case "QUEUED":
      return "Chờ pha chế";
    case "IN_PREPARATION":
      return "Đang pha chế";
    case "READY":
      return "Sẵn sàng";
    case "FULFILLED":
      return "Đã phục vụ";
    default:
      return status;
  }
}

/** Maps a staff rejection reason code (and optional note) to a concise Vietnamese label. */
export function formatRejectionReason(
  code: GuestRejectionReasonCode | null,
  note?: string | null,
): string {
  const trimmedNote = note?.trim() ?? "";
  switch (code) {
    case "GUEST_CHANGED_MIND":
      return trimmedNote ? `Khách đổi ý (${trimmedNote})` : "Khách đổi ý";
    case "ITEM_UNAVAILABLE":
      return trimmedNote ? `Hết nguyên liệu (${trimmedNote})` : "Hết nguyên liệu";
    case "WRONG_TABLE":
      return trimmedNote ? `Đặt nhầm bàn (${trimmedNote})` : "Đặt nhầm bàn";
    case "OTHER":
      return trimmedNote || "Khác";
    default:
      return trimmedNote || "Yêu cầu chưa được xác nhận";
  }
}
