/**
 * The server's cap on a recovery note, in characters (MaxCorrectionNoteRunes
 * in internal/sales/domain.go). The plan said 200; the server allows 500.
 */
export const WITHDRAW_NOTE_MAX_LENGTH = 500;

export const WITHDRAW_REASON_OTHER = "OTHER";

/** Phase 08's reason catalog, as Bỏ đợt chưa gửi bếp offers it. */
export const WITHDRAW_REASONS = [
  { value: "SYSTEM_FAILURE", label: "Lỗi gửi bếp" },
  { value: "CUSTOMER_REQUEST", label: "Khách yêu cầu" },
  { value: "CUSTOMER_LEFT", label: "Khách đã rời đi" },
  { value: WITHDRAW_REASON_OTHER, label: "Khác" },
] as const;

export const DEFAULT_WITHDRAW_REASON = WITHDRAW_REASONS[0].value;

/** Characters the server counts: code points of the trimmed note. */
export function withdrawNoteLength(note: string): number {
  return [...note.trim()].length;
}

/**
 * Whether Bỏ đợt may be confirmed: a known reason, and for OTHER a non-blank
 * note within the server's limit.
 */
export function canConfirmWithdraw(reason: string, note: string): boolean {
  if (!WITHDRAW_REASONS.some((r) => r.value === reason)) return false;
  if (reason !== WITHDRAW_REASON_OTHER) return true;
  const length = withdrawNoteLength(note);
  return length >= 1 && length <= WITHDRAW_NOTE_MAX_LENGTH;
}
