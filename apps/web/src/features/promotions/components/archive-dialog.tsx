import { useState, type ReactElement } from "react";
import { Archive } from "lucide-react";
import { Modal } from "@/components/ui/modal";

export interface ArchivePanelProps {
  title: string;
  name: string;
  description: string;
  error: string | null;
  busy: boolean;
  onConfirm: () => void;
  onClose: () => void;
}

export function ArchivePanel({
  title,
  name,
  description,
  error,
  busy,
  onConfirm,
  onClose,
}: ArchivePanelProps): ReactElement {
  return (
    <Modal
      role="alertdialog"
      labelledBy="archive-promotion-title"
      onClose={onClose}
      dismissible={!busy}
      overlayClassName="fixed inset-0 z-[60] flex items-center justify-center bg-scrim/40 p-4 backdrop-blur-xs"
      panelClassName="flex w-full max-w-md flex-col gap-4 rounded-2xl border border-border bg-card p-5 shadow-modal animate-in fade-in zoom-in-95"
    >
      <div className="flex items-start gap-3">
        <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl border border-destructive/30 bg-destructive-soft text-destructive">
          <Archive className="h-5 w-5" />
        </div>
        <div>
          <h2 id="archive-promotion-title" className="text-base font-bold text-foreground">
            {title} “{name}”
          </h2>
          <p className="mt-0.5 text-xs text-muted-foreground">{description}</p>
        </div>
      </div>
      {error && (
        <p
          role="alert"
          className="rounded-xl border border-destructive/30 bg-destructive-soft px-3 py-2 text-xs font-semibold text-destructive"
        >
          {error}
        </p>
      )}
      <div className="flex justify-end gap-2">
        <button
          type="button"
          onClick={onClose}
          disabled={busy}
          className="h-12 min-h-[48px] rounded-xl border border-border bg-card px-5 text-xs font-bold text-foreground transition hover:bg-muted disabled:opacity-60 sm:text-sm"
        >
          Hủy bỏ
        </button>
        <button
          type="button"
          onClick={onConfirm}
          disabled={busy}
          className="h-12 min-h-[48px] rounded-xl bg-destructive px-6 text-xs font-bold text-destructive-foreground transition hover:bg-destructive/90 disabled:opacity-60 sm:text-sm"
        >
          {busy ? "Đang xử lý…" : "Lưu trữ"}
        </button>
      </div>
    </Modal>
  );
}

export interface ArchiveDialogProps {
  open: boolean;
  title: string;
  name: string;
  description: string;
  onConfirm: () => Promise<string | null>;
  onClose: () => void;
}

export function ArchiveDialog({
  open,
  title,
  name,
  description,
  onConfirm,
  onClose,
}: ArchiveDialogProps): ReactElement | null {
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  if (!open) return null;

  const confirm = async () => {
    if (busy) return;
    setBusy(true);
    setError(null);
    const failure = await onConfirm();
    setBusy(false);
    if (failure) setError(failure);
  };

  return (
    <ArchivePanel
      title={title}
      name={name}
      description={description}
      error={error}
      busy={busy}
      onConfirm={() => void confirm()}
      onClose={() => {
        setError(null);
        onClose();
      }}
    />
  );
}
