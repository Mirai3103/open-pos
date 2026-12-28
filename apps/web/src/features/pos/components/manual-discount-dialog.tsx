import * as React from "react";
import type { SalesManualDiscountResponse } from "@/api/generated/models";
import { Modal } from "@/components/ui/modal";
import {
  MAX_MANUAL_DISCOUNT_REASON_LENGTH,
  validateManualDiscount,
  type ManualDiscountKind,
  type ManualDiscountScope,
} from "../lib/manual-discount";

export interface ManualDiscountDialogProps {
  open: boolean;
  scope: ManualDiscountScope;
  current: SalesManualDiscountResponse | null | undefined;
  onSubmit: (input: { kind: ManualDiscountKind; value: number; reason: string }) => void;
  onRemove: () => void;
  onClose: () => void;
  isPending?: boolean;
  error?: string | null;
}

function initialKind(current: SalesManualDiscountResponse | null | undefined): ManualDiscountKind {
  return current?.kind === "FIXED" ? "FIXED" : "PERCENT";
}

function initialValue(current: SalesManualDiscountResponse | null | undefined): string {
  return typeof current?.value === "number" && current.value > 0 ? String(current.value) : "";
}

function ManualDiscountForm({
  scope,
  current,
  onSubmit,
  onRemove,
  onClose,
  isPending = false,
  error = null,
}: Omit<ManualDiscountDialogProps, "open">) {
  const [kind, setKind] = React.useState<ManualDiscountKind>(() => initialKind(current));
  const [rawValue, setRawValue] = React.useState<string>(() => initialValue(current));
  const [reason, setReason] = React.useState<string>(() => current?.reason ?? "");
  const [touched, setTouched] = React.useState(false);

  const validation = validateManualDiscount(kind, rawValue, reason);
  const title = scope === "BILL" ? "Chiết khấu đơn" : "Giảm tay";

  const handleSubmit = (event: React.FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    setTouched(true);
    if (!validation.ok || isPending) return;
    onSubmit({ kind, value: validation.value, reason: validation.reason });
  };

  return (
    <Modal
      labelledBy="manual-discount-title"
      onClose={onClose}
      dismissible={!isPending}
      overlayClassName="fixed inset-0 z-50 flex items-center justify-center bg-scrim/60 p-4 backdrop-blur-xs animate-in fade-in duration-150"
      panelClassName="flex w-full max-w-sm flex-col gap-4 rounded-2xl border border-border bg-card p-6 shadow-xl"
    >
      <h2 id="manual-discount-title" className="text-base font-bold text-foreground">
        {title}
      </h2>

      <form onSubmit={handleSubmit} className="space-y-4">
        <div className="grid grid-cols-2 gap-1.5 rounded-xl border border-border bg-muted p-1">
          {(["PERCENT", "FIXED"] as const).map((option) => (
            <button
              key={option}
              type="button"
              aria-pressed={kind === option}
              onClick={() => {
                setKind(option);
                setTouched(false);
              }}
              className={`min-h-[44px] rounded-lg text-sm font-bold transition ${
                kind === option
                  ? "bg-card text-foreground shadow-2xs"
                  : "text-muted-foreground hover:text-foreground"
              }`}
            >
              {option === "PERCENT" ? "%" : "đ"}
            </button>
          ))}
        </div>

        <label className="block space-y-1">
          <span className="text-xs font-semibold text-muted-foreground">
            {kind === "PERCENT" ? "Phần trăm giảm (1–100%)" : "Số tiền giảm (VNĐ)"}
          </span>
          <input
            type="text"
            inputMode="numeric"
            autoFocus
            value={rawValue}
            onChange={(e) => {
              setRawValue(e.target.value);
              setTouched(true);
            }}
            placeholder={kind === "PERCENT" ? "Ví dụ: 20" : "Ví dụ: 15000"}
            className="h-12 w-full rounded-xl border border-border bg-background px-3 font-mono text-base font-bold text-foreground tabular-nums outline-none focus-visible:ring-2 focus-visible:ring-ring"
          />
        </label>

        <label className="block space-y-1">
          <span className="text-xs font-semibold text-muted-foreground">
            Lý do giảm giá (bắt buộc)
          </span>
          <textarea
            rows={2}
            value={reason}
            maxLength={MAX_MANUAL_DISCOUNT_REASON_LENGTH + 20}
            onChange={(e) => {
              setReason(e.target.value);
              setTouched(true);
            }}
            placeholder="Ví dụ: Bạn chủ quán, khách quen..."
            className="w-full resize-none rounded-xl border border-border bg-background px-3 py-2 text-sm text-foreground outline-none focus-visible:ring-2 focus-visible:ring-ring"
          />
        </label>

        {touched && !validation.ok && (
          <p role="alert" className="text-xs font-medium text-destructive">
            {validation.error}
          </p>
        )}

        {error && (
          <p
            role="alert"
            className="rounded-xl bg-destructive-soft px-3 py-2 text-xs font-semibold text-destructive"
          >
            {error}
          </p>
        )}

        <div className="flex flex-col gap-2 pt-1">
          <div className="grid grid-cols-2 gap-2.5">
            <button
              type="button"
              onClick={onClose}
              disabled={isPending}
              className="h-12 min-h-[48px] rounded-xl border border-border bg-card text-sm font-bold text-foreground hover:bg-muted disabled:opacity-50"
            >
              Đóng
            </button>
            <button
              type="submit"
              disabled={!validation.ok || isPending}
              className="h-12 min-h-[48px] rounded-xl bg-primary text-sm font-bold text-primary-foreground hover:bg-primary-hover disabled:cursor-not-allowed disabled:bg-muted disabled:text-muted-foreground"
            >
              {isPending ? "Đang lưu..." : "Áp dụng"}
            </button>
          </div>

          {current && (
            <button
              type="button"
              onClick={onRemove}
              disabled={isPending}
              className="h-11 min-h-[44px] w-full rounded-xl border border-destructive/30 bg-destructive-soft text-sm font-bold text-destructive hover:bg-destructive/15 disabled:opacity-50"
            >
              Bỏ giảm giá
            </button>
          )}
        </div>
      </form>
    </Modal>
  );
}

/**
 * Shared dialog for adding, editing, or removing a manual discount on either a
 * line item (`ITEM`) or the whole bill (`BILL`).
 */
export function ManualDiscountDialog(props: ManualDiscountDialogProps) {
  if (!props.open) return null;
  const resetKey = `${props.scope}:${props.current?.kind ?? ""}:${props.current?.value ?? ""}:${props.current?.reason ?? ""}`;
  return <ManualDiscountForm key={resetKey} {...props} />;
}
