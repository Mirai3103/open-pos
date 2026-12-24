import { useState, type ReactElement } from "react";
import { RefreshCw, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Modal } from "@/components/ui/modal";
import { messageForError } from "@/lib/error-messages";
import { playErrorBuzz, playSuccessChirp } from "@/lib/sound";
import { STALE_RESTORE_MESSAGE, classifyRestoreFailure, useRestoreAvailability } from "../api/use-availability";
import { nextIntent, nextRestoreList, refsKey, type AvailabilityRef, type Intent } from "../lib/availability";

export interface RestorePanelProps {
  refs: AvailabilityRef[];
  error: string | null;
  isPending: boolean;
  onConfirm: () => void;
  onClose: () => void;
}

export function RestorePanel({ refs, error, isPending, onConfirm, onClose }: RestorePanelProps): ReactElement {
  return (
    <Modal
      labelledBy="restore-title"
      onClose={onClose}
      dismissible={!isPending}
      overlayClassName="fixed inset-0 z-50 flex items-center justify-center bg-scrim/40 p-4 backdrop-blur-xs"
      panelClassName="flex w-full max-w-md flex-col gap-4 rounded-2xl border border-border bg-card p-5 shadow-modal animate-in fade-in zoom-in-95"
    >
        <div className="flex items-start justify-between gap-3">
          <div className="flex items-center gap-3">
            <div className="flex h-10 w-10 items-center justify-center rounded-xl border border-primary/30 bg-primary-soft text-primary">
              <RefreshCw className="h-5 w-5" />
            </div>
            <div>
              <h2 id="restore-title" className="text-base font-bold text-foreground">Khôi phục tất cả Còn hàng</h2>
              <p className="text-xs text-muted-foreground">Các mục sau sẽ được mở bán lại trên POS</p>
            </div>
          </div>
          <button
            type="button"
            aria-label="Đóng"
            onClick={onClose}
            disabled={isPending}
            className="flex h-12 min-h-[48px] w-12 min-w-[48px] items-center justify-center rounded-xl text-muted-foreground hover:bg-muted hover:text-foreground"
          >
            <X className="h-5 w-5" />
          </button>
        </div>
        <ul className="max-h-72 space-y-1.5 overflow-y-auto text-sm">
          {refs.map((ref) => (
            <li
              key={`${ref.kind}:${ref.id}`}
              className="flex items-center gap-2 rounded-xl border border-destructive/30 bg-destructive-soft/60 px-3 py-2 font-medium text-foreground"
            >
              <span className="h-1.5 w-1.5 shrink-0 rounded-full bg-destructive" />
              <span>{ref.name}</span>
            </li>
          ))}
        </ul>
        {error && (
          <p role="alert" className="rounded-xl border border-destructive/30 bg-destructive-soft px-3 py-2 text-xs font-semibold text-destructive">
            {error}
          </p>
        )}
        <div className="flex justify-end gap-2 border-t border-border pt-4">
          <button
            type="button"
            onClick={onClose}
            disabled={isPending}
            className="h-12 min-h-[48px] rounded-xl border border-border bg-card px-4 text-xs font-bold text-foreground hover:bg-muted sm:text-sm"
          >
            Hủy bỏ
          </button>
          <Button
            onClick={onConfirm}
            disabled={isPending || refs.length === 0}
            className="h-12 min-h-[48px] gap-2 rounded-xl bg-primary px-6 text-xs font-bold text-primary-foreground hover:bg-primary-hover sm:text-sm"
          >
            <RefreshCw className="h-4 w-4" />
            {isPending ? "Đang khôi phục..." : `Khôi phục ${refs.length} mục`}
          </Button>
        </div>
    </Modal>
  );
}

export interface RestoreAvailabilityDialogProps {
  open: boolean;
  /** What is unavailable now; the dialog keeps the list it opened with. */
  refs: AvailabilityRef[];
  onClose: () => void;
  /** Called after the batch succeeded, before the dialog closes. */
  onRestored?: () => void;
}

export function RestoreAvailabilityDialog({ open, refs: liveRefs, onClose, onRestored }: RestoreAvailabilityDialogProps): ReactElement | null {
  const { restore, refresh, isPending } = useRestoreAvailability();
  const [error, setError] = useState<string | null>(null);
  const [intent, setIntent] = useState<Intent | null>(null);
  const [captured, setCaptured] = useState<AvailabilityRef[] | null>(null);
  // Tracked in state (not a ref) so the reset below runs as a render-time
  // state adjustment rather than a post-commit effect.
  const [wasOpen, setWasOpen] = useState(open);

  if (open !== wasOpen) {
    setWasOpen(open);
    if (!open) {
      setIntent(null);
      setError(null);
    }
  }

  const refs = nextRestoreList(captured, open, liveRefs);
  if (refs !== captured) setCaptured(refs);

  if (!open || !refs) return null;

  // Same list, same request_id across retries; a changed list is a new intent.
  const key = refsKey(refs);
  if (!intent || intent.key !== key) {
    setIntent(nextIntent(intent, key));
  }

  async function handleConfirm() {
    if (isPending || !intent || !refs) return;
    setError(null);
    try {
      await restore(refs, intent.id);
      playSuccessChirp();
      onRestored?.();
      onClose();
    } catch (err) {
      playErrorBuzz();
      if (classifyRestoreFailure(err) === "stale") {
        setError(STALE_RESTORE_MESSAGE);
        // The operator is asked to check again, so show the current list.
        setCaptured(await refresh());
      } else {
        setError(messageForError(err));
      }
    }
  }

  return <RestorePanel refs={refs} error={error} isPending={isPending} onConfirm={handleConfirm} onClose={onClose} />;
}
