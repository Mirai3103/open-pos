// apps/web/src/features/catalog/components/retire-dialog.tsx
import { useState, type ReactElement } from "react";
import { AlertTriangle, Trash2 } from "lucide-react";
import { Modal } from "@/components/ui/modal";
import { RETIRE_REASON_LABELS, RETIRE_REASONS, type Retirement } from "../lib/catalog-model";
import { Chip } from "./form-bits";

export const RETIRE_WARNING = "Không thể hoàn tác. Lịch sử bán hàng vẫn được giữ.";
export const NOTE_REQUIRED = "Vui lòng ghi chú lý do";

const INITIAL: Retirement = { reason: "NO_LONGER_OFFERED", note: "" };

export interface RetirePanelProps {
  name: string;
  value: Retirement;
  error: string | null;
  busy: boolean;
  /** Impact notice shown above the reasons; it never blocks confirming. */
  warning?: string | null;
  onChange: (value: Retirement) => void;
  onConfirm: () => void;
  onClose: () => void;
}

export function RetirePanel({ name, value, error, busy, warning, onChange, onConfirm, onClose }: RetirePanelProps): ReactElement {
  return (
    <Modal
      labelledBy="retire-title"
      onClose={onClose}
      dismissible={!busy}
      overlayClassName="fixed inset-0 z-[60] flex items-center justify-center bg-scrim/40 p-4 backdrop-blur-xs"
      panelClassName="flex w-full max-w-md flex-col gap-4 rounded-2xl border border-border bg-card p-5 shadow-modal animate-in fade-in zoom-in-95"
    >
        <div className="flex items-center gap-3">
          <div className="flex h-10 w-10 items-center justify-center rounded-xl border border-destructive/30 bg-destructive-soft text-destructive">
            <Trash2 className="h-5 w-5" />
          </div>
          <div>
            <h2 id="retire-title" className="text-base font-bold text-foreground">
              Ngừng bán “{name}”
            </h2>
            <p className="text-xs text-muted-foreground">{RETIRE_WARNING}</p>
          </div>
        </div>
        {warning && (
          <div className="flex items-start gap-2 rounded-xl border border-warning/30 bg-warning-soft px-3 py-2.5 text-xs font-medium text-warning">
            <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" />
            <p>{warning}</p>
          </div>
        )}
        <div className="flex flex-wrap gap-2">
          {RETIRE_REASONS.map((reason) => (
            <Chip key={reason} active={value.reason === reason} onClick={() => onChange({ ...value, reason })}>
              {RETIRE_REASON_LABELS[reason]}
            </Chip>
          ))}
        </div>
        <textarea
          aria-label="Ghi chú"
          rows={2}
          value={value.note}
          placeholder="Ghi chú (bắt buộc khi chọn Khác)"
          onChange={(e) => onChange({ ...value, note: e.target.value })}
          className="min-h-[72px] w-full resize-none rounded-xl border border-input bg-card p-3 text-xs text-foreground outline-none transition focus:border-ring focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        />
        {error && (
          <p role="alert" className="rounded-xl border border-destructive/30 bg-destructive-soft px-3 py-2 text-xs font-semibold text-destructive">
            {error}
          </p>
        )}
        <div className="flex justify-end gap-2">
          <button
            type="button"
            onClick={onClose}
            disabled={busy}
            className="h-12 min-h-[48px] rounded-xl border border-border bg-card px-5 text-xs font-bold text-foreground hover:bg-muted sm:text-sm"
          >
            Hủy bỏ
          </button>
          <button
            type="button"
            onClick={onConfirm}
            disabled={busy}
            className="h-12 min-h-[48px] rounded-xl bg-destructive px-6 text-xs font-bold text-destructive-foreground hover:bg-destructive/90 disabled:opacity-60 sm:text-sm"
          >
            {busy ? "Đang xử lý…" : "Ngừng bán"}
          </button>
        </div>
    </Modal>
  );
}

export interface RetireDialogProps {
  open: boolean;
  name: string;
  warning?: string | null;
  /** Resolves to an error message to show, or null when done. */
  onConfirm: (retirement: Retirement) => Promise<string | null> | string | null;
  onClose: () => void;
}

export function RetireDialog({ open, name, warning, onConfirm, onClose }: RetireDialogProps): ReactElement | null {
  const [value, setValue] = useState<Retirement>(INITIAL);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  if (!open) return null;

  const reset = () => {
    setValue(INITIAL);
    setError(null);
  };
  const confirm = async () => {
    if (value.reason === "OTHER" && !value.note.trim()) {
      setError(NOTE_REQUIRED);
      return;
    }
    setBusy(true);
    const failure = await onConfirm(value);
    setBusy(false);
    if (failure) setError(failure);
    else reset();
  };

  return (
    <RetirePanel
      name={name}
      value={value}
      error={error}
      busy={busy}
      warning={warning}
      onChange={(v) => {
        setValue(v);
        setError(null);
      }}
      onConfirm={() => void confirm()}
      onClose={() => {
        reset();
        onClose();
      }}
    />
  );
}
