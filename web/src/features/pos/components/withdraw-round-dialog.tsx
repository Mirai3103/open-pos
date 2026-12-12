import * as React from "react";
import { useHotkeys } from "react-hotkeys-hook";
import {
  canConfirmWithdraw,
  DEFAULT_WITHDRAW_REASON,
  WITHDRAW_NOTE_MAX_LENGTH,
  WITHDRAW_REASONS,
  WITHDRAW_REASON_OTHER,
  withdrawNoteLength,
} from "../lib/withdraw-round";

export interface WithdrawRoundDialogProps {
  open: boolean;
  /** The round being withdrawn was already paid for. */
  isPaid: boolean;
  isPending: boolean;
  onConfirm: (reason: string, note?: string) => void;
  onClose: () => void;
}

/**
 * Asks why a round that never reached the bar is being withdrawn. It only
 * collects the reason; the caller runs Withdraw Round.
 */
export function WithdrawRoundDialog({ open, isPaid, isPending, onConfirm, onClose }: WithdrawRoundDialogProps) {
  useHotkeys(
    "escape",
    (event) => {
      event.preventDefault();
      if (!isPending) onClose();
    },
    { enabled: open, enableOnFormTags: true },
  );

  if (!open) return null;
  // The form mounts per opening, so a reopened dialog starts from the default.
  return <WithdrawRoundForm isPaid={isPaid} isPending={isPending} onConfirm={onConfirm} onClose={onClose} />;
}

function WithdrawRoundForm({ isPaid, isPending, onConfirm, onClose }: Omit<WithdrawRoundDialogProps, "open">) {
  const [reason, setReason] = React.useState<string>(DEFAULT_WITHDRAW_REASON);
  const [note, setNote] = React.useState("");
  const isOther = reason === WITHDRAW_REASON_OTHER;
  const canConfirm = canConfirmWithdraw(reason, note) && !isPending;

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-scrim/60 p-4 backdrop-blur-xs animate-in fade-in duration-150">
      <div
        role="dialog"
        aria-modal="true"
        aria-labelledby="withdraw-round-title"
        className="flex w-full max-w-sm flex-col gap-4 rounded-2xl border border-border bg-card p-6 shadow-xl"
      >
        <h2 id="withdraw-round-title" className="text-base font-bold text-foreground">
          Bỏ đợt chưa gửi bếp
        </h2>

        {isPaid && (
          <p role="alert" className="rounded-xl bg-warning-soft px-3 py-2.5 text-xs font-semibold text-warning">
            Đợt này đã thu tiền. Sau khi bỏ, cần hoàn tiền cho khách.
          </p>
        )}

        <fieldset className="flex flex-col gap-1.5" disabled={isPending}>
          <legend className="sr-only">Lý do</legend>
          {WITHDRAW_REASONS.map((r) => (
            <label
              key={r.value}
              className="flex min-h-[48px] cursor-pointer items-center gap-3 rounded-xl border border-border px-3 text-sm font-semibold text-foreground has-checked:border-primary has-checked:bg-primary-soft"
            >
              <input
                type="radio"
                name="withdraw-reason"
                value={r.value}
                checked={reason === r.value}
                onChange={() => setReason(r.value)}
                className="h-4 w-4"
              />
              {r.label}
            </label>
          ))}
        </fieldset>

        {isOther && (
          <div className="flex flex-col gap-1">
            <textarea
              value={note}
              onChange={(event) => setNote(event.target.value)}
              disabled={isPending}
              rows={3}
              aria-label="Ghi chú"
              placeholder="Ghi chú lý do"
              className="w-full resize-none rounded-xl border border-border bg-background p-3 text-sm text-foreground"
            />
            <span
              className={`text-right font-mono text-2xs tabular-nums ${
                withdrawNoteLength(note) > WITHDRAW_NOTE_MAX_LENGTH ? "text-destructive" : "text-muted-foreground"
              }`}
            >
              {`${withdrawNoteLength(note)}/${WITHDRAW_NOTE_MAX_LENGTH}`}
            </span>
          </div>
        )}

        <div className="grid grid-cols-2 gap-2.5">
          <button
            type="button"
            autoFocus
            onClick={onClose}
            disabled={isPending}
            className="min-h-[48px] h-12 rounded-xl border border-border bg-card text-sm font-bold text-foreground hover:bg-muted disabled:opacity-50 disabled:cursor-not-allowed select-none active:scale-[0.98] transition"
          >
            Giữ lại
          </button>
          <button
            type="button"
            onClick={() => onConfirm(reason, isOther ? note.trim() : undefined)}
            disabled={!canConfirm}
            className="min-h-[48px] h-12 rounded-xl bg-destructive text-sm font-bold text-destructive-foreground hover:bg-destructive/90 disabled:opacity-50 disabled:cursor-not-allowed select-none active:scale-[0.98] transition"
          >
            {isPending ? "Đang xử lý..." : "Bỏ đợt"}
          </button>
        </div>
      </div>
    </div>
  );
}
