import { useRef, useState, type ReactElement } from "react";
import { Chip, INPUT_CLASS } from "@/features/catalog/components/form-bits";
import { BTN_PRIMARY, BTN_SECONDARY, FormAlert, ModalShell } from "@/features/staff/components/toggle-enabled-dialog";
import { cn } from "@/lib/utils";
import { useInventoryCommands } from "../api/use-inventory";
import {
  ADJUSTMENT_MODES,
  ADJUSTMENT_REASONS,
  adjustmentDraftFor,
  checkAdjustment,
  withIngredient,
  type AdjustmentDraft,
  type AdjustmentPreview,
} from "../lib/adjustment-draft";
import { requestIdFor, type PendingRequest } from "../lib/request-id";
import { NO_STOCK_LABEL, formatStock, indexStock, type StockItem } from "../lib/stock";
import { unitOptionsFor } from "../lib/units";
import { StockPicker } from "./stock-picker";

function PreviewLine({ draft, item, preview }: { draft: AdjustmentDraft; item: StockItem; preview: AdjustmentPreview | null }): ReactElement | null {
  if (!preview) return null;
  const show = (v: number) => formatStock(v, item.stockUnit, item.units);
  if (draft.mode === "DELTA") return <p className="text-xs font-semibold text-foreground">{`Tồn sau điều chỉnh: ${show(preview.after)}`}</p>;
  if (preview.change === null) return <p className="text-xs text-muted-foreground">Tồn kho bắt đầu tính từ số này.</p>;
  return <p className="text-xs font-semibold text-foreground">{`Thay đổi: ${preview.change > 0 ? "+" : ""}${show(preview.change)}`}</p>;
}

export interface AdjustmentPanelProps {
  draft: AdjustmentDraft;
  /** The chosen Ingredient, from the current stock read. */
  item: StockItem | undefined;
  items: StockItem[];
  /** True when opened from a row or a stock card: the Ingredient cannot be changed. */
  lockIngredient: boolean;
  busy: boolean;
  error: string | null;
  onChange: (draft: AdjustmentDraft) => void;
  onSubmit: () => void;
  onClose: () => void;
}

/** Điều chỉnh (spec §7.1). */
export function AdjustmentPanel({ draft, item, items, lockIngredient, busy, error, onChange, onSubmit, onClose }: AdjustmentPanelProps): ReactElement {
  const check = checkAdjustment(draft, item);
  const required = ADJUSTMENT_REASONS.find((r) => r.key === draft.reason)?.noteRequired === true;
  return (
    <ModalShell labelledBy="adjustment-title">
      <div>
        <h2 id="adjustment-title" className="text-base font-bold text-foreground">
          Điều chỉnh tồn kho
        </h2>
        <p className="mt-1 text-xs text-muted-foreground">Ghi lại hao hụt ngoài bán hàng, hoặc số tồn thực tế sau khi đếm.</p>
      </div>

      {!item ? (
        <StockPicker items={items} onPick={(picked) => onChange(withIngredient(draft, picked))} />
      ) : (
        <>
          <div className="flex items-center justify-between gap-2">
            <span className="text-sm font-bold text-foreground">{item.name}</span>
            {!lockIngredient && (
              <button type="button" onClick={() => onChange({ ...draft, ingredientId: null })} className="min-h-[48px] px-2 text-xs font-bold text-primary underline">
                Đổi
              </button>
            )}
          </div>

          <div role="group" aria-label="Cách điều chỉnh" className="flex flex-wrap gap-2">
            {ADJUSTMENT_MODES.map((m) => (
              <Chip key={m.key} active={draft.mode === m.key} inverse onClick={() => onChange({ ...draft, mode: m.key })}>
                {m.label}
              </Chip>
            ))}
          </div>

          <p className="text-xs text-muted-foreground">
            {`Tồn hiện tại: ${item.quantity === null ? NO_STOCK_LABEL : formatStock(item.quantity, item.stockUnit, item.units)}`}
          </p>

          <div className="flex flex-wrap items-center gap-2">
            <input
              aria-label="Số lượng"
              inputMode="decimal"
              placeholder={draft.mode === "DELTA" ? "+/−" : "0"}
              value={draft.quantity}
              onChange={(e) => onChange({ ...draft, quantity: e.target.value })}
              className={cn(INPUT_CLASS, "w-32 font-mono")}
            />
            <select aria-label="Đơn vị" value={draft.unitKey} onChange={(e) => onChange({ ...draft, unitKey: e.target.value })} className={cn(INPUT_CLASS, "w-auto")}>
              {unitOptionsFor(item.stockUnit, item.units).map((o) => (
                <option key={o.key} value={o.key}>
                  {o.label}
                </option>
              ))}
            </select>
          </div>
          <PreviewLine draft={draft} item={item} preview={check.preview} />

          <div>
            <div className="mb-1 text-xs font-bold text-foreground">Lý do</div>
            <div role="group" aria-label="Lý do" className="flex flex-wrap gap-2">
              {ADJUSTMENT_REASONS.map((r) => (
                <Chip key={r.key} active={draft.reason === r.key} onClick={() => onChange({ ...draft, reason: r.key })}>
                  {r.label}
                </Chip>
              ))}
            </div>
          </div>

          <label className="block space-y-1">
            <span className="text-xs font-bold text-foreground">{required ? "Ghi chú (bắt buộc)" : "Ghi chú"}</span>
            <input value={draft.note} onChange={(e) => onChange({ ...draft, note: e.target.value })} className={INPUT_CLASS} />
          </label>

          {!check.ok && check.error && (
            <p role="alert" className="text-xs font-semibold text-destructive">
              {check.error}
            </p>
          )}
        </>
      )}

      <FormAlert message={error} />
      <div className="flex justify-end gap-2">
        <button type="button" onClick={onClose} disabled={busy} className={BTN_SECONDARY}>
          Hủy bỏ
        </button>
        <button type="button" onClick={onSubmit} disabled={busy || !check.ok} className={BTN_PRIMARY}>
          {busy ? "Đang ghi…" : "Ghi điều chỉnh"}
        </button>
      </div>
    </ModalShell>
  );
}

/** How the dialog was opened: from the header (no Ingredient), a row's "Nhập số dư", or a stock card. */
export interface AdjustmentTarget {
  item: StockItem | null;
  opening: boolean;
  /** Remounts the dialog so each opening starts from a fresh draft. */
  key: number;
}

export function AdjustmentDialog({
  target,
  items,
  onClose,
  onSaved,
}: {
  target: AdjustmentTarget;
  items: StockItem[];
  onClose: () => void;
  onSaved: (message: string) => void;
}): ReactElement {
  const { recordAdjustment } = useInventoryCommands();
  const [draft, setDraft] = useState(() => adjustmentDraftFor(target.item, target.opening));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const pending = useRef<PendingRequest | null>(null);
  const item = draft.ingredientId ? indexStock(items).get(draft.ingredientId) : undefined;

  const submit = async () => {
    const check = checkAdjustment(draft, item);
    if (!check.ok || !item) return;
    setBusy(true);
    setError(null);
    pending.current = requestIdFor(pending.current, { ingredientId: check.ingredientId, command: check.command });
    const result = await recordAdjustment(check.ingredientId, check.command, pending.current.id);
    setBusy(false);
    if (!result.ok) {
      setError(result.message);
      return;
    }
    pending.current = null;
    onSaved(`Đã ghi điều chỉnh ${item.name}`);
    onClose();
  };

  return (
    <AdjustmentPanel
      draft={draft}
      item={item}
      items={items}
      lockIngredient={target.item !== null}
      busy={busy}
      error={error}
      onChange={setDraft}
      onSubmit={() => void submit()}
      onClose={onClose}
    />
  );
}
