import * as React from "react";
import { StickyNote } from "lucide-react";
import { cn } from "@/lib/utils";

export const MAX_ORDER_NOTE_LENGTH = 200;

export type OrderNoteValidationResult =
  | { ok: true; note: string }
  | { ok: false; error: string };

/**
 * Validates one Service Session order note matching the server rules:
 * - trimmed
 * - at most 200 Unicode code points
 * - blank clears the note (`""`)
 */
// oxlint-disable-next-line react/only-export-components
export function validateOrderNote(raw: string): OrderNoteValidationResult {
  const trimmed = raw.trim();
  if (Array.from(trimmed).length > MAX_ORDER_NOTE_LENGTH) {
    return {
      ok: false,
      error: `Ghi chú đơn tối đa ${MAX_ORDER_NOTE_LENGTH} ký tự.`,
    };
  }
  return { ok: true, note: trimmed };
}

export interface OrderNoteFieldProps {
  note: string | null | undefined;
  onSave: (note: string) => void | Promise<void>;
  isPending?: boolean;
  disabled?: boolean;
  error?: string | null;
  defaultEditing?: boolean;
  className?: string;
}

/**
 * Inline order note control for a Service Session on POS:
 * displays `Ghi chú đơn [+ Thêm]` when empty or the saved note with `Sửa`,
 * and saves only on explicit confirm (Lưu or Enter), never on every keystroke.
 */
export function OrderNoteField({
  note,
  onSave,
  isPending = false,
  disabled = false,
  error = null,
  defaultEditing = false,
  className,
}: OrderNoteFieldProps) {
  const currentNote = (note ?? "").trim();
  const [editing, setEditing] = React.useState(defaultEditing);
  const [draft, setDraft] = React.useState(currentNote);
  const [validationError, setValidationError] = React.useState<string | null>(null);
  // The parent's error stays until the next save; Hủy hides it here.
  const [dismissedError, setDismissedError] = React.useState<string | null>(null);
  const inputId = React.useId();

  const isDisabled = disabled || isPending;
  const draftCodePointLength = Array.from(draft).length;
  const trimmedLength = Array.from(draft.trim()).length;
  const isOverLimit = trimmedLength > MAX_ORDER_NOTE_LENGTH;
  const shownError = validationError ?? (error === dismissedError ? null : (error ?? null));

  const startEditing = () => {
    if (isDisabled) return;
    setDraft(currentNote);
    setValidationError(null);
    setEditing(true);
  };

  const cancelEditing = () => {
    setDraft(currentNote);
    setValidationError(null);
    setDismissedError(error ?? null);
    setEditing(false);
  };

  const handleSubmit = async (event: React.FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (isDisabled) return;
    const result = validateOrderNote(draft);
    if (!result.ok) {
      setValidationError(result.error);
      return;
    }
    setValidationError(null);
    setDismissedError(null);
    if (result.note === currentNote) {
      setEditing(false);
      return;
    }
    try {
      await onSave(result.note);
      setEditing(false);
    } catch {
      // Keep the editor open so the operator can adjust or retry; parent supplies `error`.
    }
  };

  if (editing) {
    return (
      <form
        onSubmit={(event) => void handleSubmit(event)}
        className={cn(
          "rounded-xl border border-warning/35 bg-warning-soft/60 px-3 py-2 space-y-1.5",
          className,
        )}
      >
        <div className="flex items-center justify-between gap-2 text-2xs">
          <label
            htmlFor={inputId}
            className="inline-flex items-center gap-1 font-bold text-foreground"
          >
            <StickyNote aria-hidden className="h-3.5 w-3.5 text-warning shrink-0" />
            <span>Ghi chú đơn</span>
          </label>
          <span
            className={cn(
              "font-mono tabular-nums",
              isOverLimit ? "font-bold text-destructive" : "text-muted-foreground",
            )}
          >
            {`${draftCodePointLength}/${MAX_ORDER_NOTE_LENGTH}`}
          </span>
        </div>
        <input
          id={inputId}
          type="text"
          value={draft}
          onChange={(event) => {
            setDraft(event.target.value);
            if (validationError) setValidationError(null);
          }}
          maxLength={MAX_ORDER_NOTE_LENGTH}
          disabled={isDisabled}
          placeholder="Nhập ghi chú cho toàn đơn (để trống để xóa)..."
          aria-label="Ghi chú đơn"
          aria-invalid={shownError ? true : undefined}
          className="h-9 w-full rounded-lg border border-border bg-card px-2.5 text-xs text-foreground placeholder:text-muted-foreground outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-60 pointer-coarse:h-12 pointer-coarse:min-h-[48px]"
        />
        {shownError && (
          <p role="alert" className="text-2xs font-semibold text-destructive">
            {shownError}
          </p>
        )}
        <div className="flex items-center justify-end gap-1.5">
          <button
            type="button"
            disabled={isPending}
            onClick={cancelEditing}
            className="h-8 rounded-lg border border-border bg-card px-2.5 text-2xs font-semibold text-foreground hover:bg-muted disabled:opacity-50 pointer-coarse:h-12 pointer-coarse:min-h-[48px]"
          >
            Hủy
          </button>
          <button
            type="submit"
            disabled={isDisabled || isOverLimit}
            className="h-8 rounded-lg bg-primary px-3 text-2xs font-bold text-primary-foreground hover:bg-primary-hover disabled:opacity-50 pointer-coarse:h-12 pointer-coarse:min-h-[48px]"
          >
            {isPending ? "Đang lưu..." : "Lưu"}
          </button>
        </div>
      </form>
    );
  }

  return (
    <div
      className={cn(
        "rounded-xl px-2.5 py-1.5 space-y-1",
        currentNote ? "border border-warning/30 bg-warning-soft/70" : "border border-dashed border-border bg-card/70",
        className,
      )}
    >
      <div className="flex items-start justify-between gap-2 text-xs">
        <div className="min-w-0 flex items-start gap-1.5">
          <StickyNote
            aria-hidden
            className={cn(
              "mt-0.5 h-3.5 w-3.5 shrink-0",
              currentNote ? "text-warning" : "text-muted-foreground",
            )}
          />
          <div className="min-w-0">
            <span className="font-semibold text-muted-foreground">Ghi chú đơn</span>
            {currentNote && (
              <p className="mt-0.5 break-words text-xs font-medium text-foreground">
                {currentNote}
              </p>
            )}
          </div>
        </div>
        <button
          type="button"
          disabled={isDisabled}
          onClick={startEditing}
          aria-label={currentNote ? "Sửa ghi chú đơn" : "Thêm ghi chú đơn"}
          className="inline-flex min-h-[44px] min-w-[44px] shrink-0 items-center justify-center font-semibold text-primary hover:underline disabled:cursor-not-allowed disabled:opacity-50 pointer-coarse:min-h-[48px] pointer-coarse:min-w-[48px]"
        >
          {currentNote ? "Sửa" : "+ Thêm"}
        </button>
      </div>
      {shownError && (
        <p role="alert" className="text-2xs font-semibold text-destructive">
          {shownError}
        </p>
      )}
    </div>
  );
}
