import type { PaymentQr } from "./payment-qr";

/**
 * How long "Đã nhận tiền" stays disabled after a QR first appears. A manual
 * QR payment attests the money arrived, which cannot be true before the
 * customer has had a chance to scan, so an Enter burst that committed the
 * order must not also record the transfer.
 */
export const QR_CONFIRM_GUARD_MS = 1000;

export type QrAction = "prepare" | "confirm" | "ignore";

/**
 * What a confirm press (button or Enter) does on the VietQR tab. A held key
 * (auto-repeat) never acts, and the transfer cannot be recorded while the
 * freshly drawn QR is still guarded.
 */
export function decideQrAction({
  status,
  isCommitted,
  guarded,
  repeat,
}: {
  status: PaymentQr["status"];
  isCommitted: boolean;
  guarded: boolean;
  repeat: boolean;
}): QrAction {
  if (repeat) return "ignore";
  if (status === "needs-commit" && !isCommitted) return "prepare";
  if (status === "ready" && !guarded) return "confirm";
  return "ignore";
}
