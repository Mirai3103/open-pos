// apps/web/src/features/catalog/components/form-bits.tsx
import type { ReactElement, ReactNode } from "react";
import { Trash2, X, type LucideIcon } from "lucide-react";
import { useHotkeys } from "react-hotkeys-hook";
import { Modal } from "@/components/ui/modal";
import { cn } from "@/lib/utils";

export const INPUT_CLASS =
  "h-12 min-h-[48px] w-full rounded-xl border border-input bg-card px-4 text-xs font-semibold text-foreground outline-none transition focus:border-ring focus:ring-2 focus:ring-ring sm:text-sm";

export const MONEY_INPUT_CLASS = cn(INPUT_CLASS, "font-mono text-base font-bold text-success placeholder:text-muted-foreground");

/** An empty number input reads as 0 so validation reports it. */
export function readNumber(value: string): number {
  const n = Number(value);
  return Number.isNaN(n) ? 0 : n;
}

export interface ModalFrameProps {
  titleId: string;
  icon: LucideIcon;
  title: string;
  subtitle: string;
  wide?: boolean;
  /** Disables Esc and Ctrl+S while saving or while a child dialog is open. */
  busy: boolean;
  onClose: () => void;
  onSave: () => void;
  footer: ReactNode;
  children: ReactNode;
}

/** The prototype's modal chrome (settings.html #modal-item-form). */
export function ModalFrame({
  titleId,
  icon: Icon,
  title,
  subtitle,
  wide = false,
  busy,
  onClose,
  onSave,
  footer,
  children,
}: ModalFrameProps): ReactElement {
  useHotkeys(
    "mod+s",
    (event) => {
      event.preventDefault();
      onSave();
    },
    { enabled: !busy, enableOnFormTags: true },
  );
  return (
    <Modal
      labelledBy={titleId}
      onClose={onClose}
      dismissible={!busy}
      overlayClassName="fixed inset-0 z-50 flex items-center justify-center overflow-y-auto bg-scrim/40 p-3 backdrop-blur-xs sm:p-4"
      panelClassName={cn(
        "flex max-h-[92vh] w-full flex-col overflow-hidden rounded-2xl border border-border bg-card shadow-modal animate-in fade-in zoom-in-95",
        wide ? "max-w-4xl" : "max-w-xl",
      )}
    >
      <div className="flex items-start justify-between gap-3 border-b border-border p-4 sm:p-5">
          <div className="flex items-center gap-3">
            <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl border border-primary/30 bg-primary-soft text-primary shadow-2xs">
              <Icon className="h-5 w-5" />
            </div>
            <div>
              <h2 id={titleId} className="text-base leading-tight font-bold text-foreground sm:text-lg">
                {title}
              </h2>
              <p className="mt-0.5 text-xs text-muted-foreground">{subtitle}</p>
            </div>
          </div>
          <button
            type="button"
            aria-label="Đóng"
            onClick={onClose}
            className="flex h-12 min-h-[48px] w-12 min-w-[48px] shrink-0 items-center justify-center rounded-xl text-muted-foreground transition hover:bg-muted hover:text-foreground"
          >
            <X className="h-5 w-5" />
          </button>
        </div>
        <div className="flex-1 overflow-y-auto p-4 sm:p-5">{children}</div>
      <div className="flex flex-wrap items-center justify-between gap-3 border-t border-border bg-muted/60 p-4">
        {footer}
      </div>
    </Modal>
  );
}

export interface FieldProps {
  label: string;
  htmlFor?: string;
  required?: boolean;
  error?: string;
  hint?: string;
  children: ReactNode;
}

export function Field({ label, htmlFor, required, error, hint, children }: FieldProps): ReactElement {
  return (
    <div className="space-y-1.5">
      <label htmlFor={htmlFor} className="text-xs font-bold text-foreground">
        {label}
        {required && <span className="ml-0.5 text-destructive">*</span>}
      </label>
      {children}
      {error ? (
        <p role="alert" className="text-2xs font-semibold text-destructive">
          {error}
        </p>
      ) : hint ? (
        <p className="text-2xs text-muted-foreground">{hint}</p>
      ) : null}
    </div>
  );
}

export interface ChipProps {
  active: boolean;
  disabled?: boolean;
  title?: string;
  /** Show the active chip as Inverse, for a segment choice (one of N) where the brand tint is too close to the unselected chips. */
  inverse?: boolean;
  onClick: () => void;
  children: ReactNode;
}

export function Chip({ active, disabled, title, inverse = false, onClick, children }: ChipProps): ReactElement {
  return (
    <button
      type="button"
      aria-pressed={active}
      disabled={disabled}
      title={title}
      onClick={onClick}
      className={cn(
        "flex h-12 min-h-[48px] items-center gap-2 rounded-xl border px-3.5 text-xs font-semibold transition select-none outline-none focus-visible:ring-2 focus-visible:ring-ring active:scale-[0.98] disabled:cursor-not-allowed disabled:opacity-50",
        active
          ? inverse
            ? "border-selected bg-selected text-selected-foreground"
            : "border-primary bg-primary-soft text-foreground ring-2 ring-primary"
          : "border-border bg-card text-foreground hover:bg-muted",
      )}
    >
      {children}
    </button>
  );
}

export interface FormFooterProps {
  retireLabel: string;
  onRetire?: () => void;
  onClose: () => void;
  onSave: () => void;
  saveLabel: string;
  busy: boolean;
}

export function FormFooter({ retireLabel, onRetire, onClose, onSave, saveLabel, busy }: FormFooterProps): ReactElement {
  return (
    <>
      <div>
        {onRetire && (
          <button
            type="button"
            onClick={onRetire}
            disabled={busy}
            className="flex h-12 min-h-[48px] items-center gap-2 rounded-xl border border-destructive/30 bg-destructive-soft/60 px-4 text-xs font-bold text-destructive transition hover:border-destructive/60 hover:bg-destructive-soft active:scale-[0.98] sm:text-sm"
          >
            <Trash2 className="h-4 w-4" />
            {retireLabel}
          </button>
        )}
      </div>
      <div className="flex items-center gap-2">
        <button
          type="button"
          onClick={onClose}
          disabled={busy}
          className="h-12 min-h-[48px] rounded-xl border border-border bg-card px-5 text-xs font-bold text-foreground transition hover:bg-muted active:scale-[0.98] sm:text-sm"
        >
          Hủy bỏ
        </button>
        <button
          type="button"
          onClick={onSave}
          disabled={busy}
          className="flex h-12 min-h-[48px] items-center gap-2 rounded-xl bg-primary px-6 text-xs font-bold text-primary-foreground shadow-sm transition hover:bg-primary-hover active:scale-[0.98] disabled:opacity-60 sm:text-sm"
        >
          {busy ? "Đang lưu…" : saveLabel}
        </button>
      </div>
    </>
  );
}
