import * as React from "react";
import type { SalesPreparationUnitResponse } from "@/api/generated/models";
import { Modal } from "@/components/ui/modal";
import { CANCEL_UNIT_REASONS } from "../api/session-corrections";

export interface CancelUnitDialogProps {
  unit: SalesPreparationUnitResponse | null;
  isPending: boolean;
  onConfirm: (reason: string, note?: string) => void;
  onClose: () => void;
}

/** Asks for a cancellation reason before cancelling one QUEUED preparation unit. */
export function CancelUnitDialog({
  unit,
  isPending,
  onConfirm,
  onClose,
}: CancelUnitDialogProps) {
  if (!unit) return null;
  return (
    <CancelUnitForm
      key={unit.id ?? unit.item_name}
      unit={unit}
      isPending={isPending}
      onConfirm={onConfirm}
      onClose={onClose}
    />
  );
}

function CancelUnitForm({
  unit,
  isPending,
  onConfirm,
  onClose,
}: {
  unit: SalesPreparationUnitResponse;
  isPending: boolean;
  onConfirm: (reason: string, note?: string) => void;
  onClose: () => void;
}) {
  const [reason, setReason] = React.useState<string>(CANCEL_UNIT_REASONS[0].value);
  const [note, setNote] = React.useState("");
  const isOther = reason === "OTHER";
  const canConfirm = (!isOther || note.trim().length > 0) && !isPending;

  return (
    <Modal
      labelledBy="cancel-unit-title"
      onClose={onClose}
      dismissible={!isPending}
      overlayClassName="fixed inset-0 z-50 flex items-center justify-center bg-scrim/60 p-4 backdrop-blur-xs animate-in fade-in duration-150"
      panelClassName="flex w-full max-w-sm flex-col gap-4 rounded-2xl border border-border bg-card p-6 shadow-xl"
    >
      <div>
        <h2 id="cancel-unit-title" className="text-base font-bold text-foreground">
          Hủy món đã gửi bếp
        </h2>
        <p className="text-xs text-muted-foreground mt-0.5">
          {`${unit.item_name ?? ""}${unit.size_name ? ` (${unit.size_name})` : ""}`}
        </p>
      </div>

      <fieldset className="flex flex-col gap-1.5" disabled={isPending}>
        <legend className="sr-only">Lý do hủy món</legend>
        {CANCEL_UNIT_REASONS.map((r) => (
          <label
            key={r.value}
            className="flex min-h-[44px] cursor-pointer items-center gap-3 rounded-xl border border-border px-3 text-sm font-semibold text-foreground has-checked:border-primary has-checked:bg-primary-soft"
          >
            <input
              type="radio"
              name="cancel-unit-reason"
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
        <textarea
          value={note}
          onChange={(event) => setNote(event.target.value)}
          disabled={isPending}
          rows={3}
          maxLength={500}
          aria-label="Ghi chú lý do hủy món"
          placeholder="Nhập lý do hủy món (bắt buộc)"
          className="w-full resize-none rounded-xl border border-border bg-background p-3 text-sm text-foreground"
        />
      )}

      <div className="grid grid-cols-2 gap-2.5">
        <button
          type="button"
          autoFocus
          onClick={onClose}
          disabled={isPending}
          className="min-h-[48px] h-12 rounded-xl border border-border bg-card text-sm font-bold text-foreground hover:bg-muted disabled:opacity-50 select-none active:scale-[0.98] transition"
        >
          Giữ lại
        </button>
        <button
          type="button"
          onClick={() => onConfirm(reason, isOther ? note.trim() : undefined)}
          disabled={!canConfirm}
          className="min-h-[48px] h-12 rounded-xl bg-destructive text-sm font-bold text-destructive-foreground hover:bg-destructive/90 disabled:opacity-50 select-none active:scale-[0.98] transition"
        >
          {isPending ? "Đang xử lý..." : "Xác nhận hủy"}
        </button>
      </div>
    </Modal>
  );
}
