import { useRef, useState, type ReactElement } from "react";
import { PackagePlus, Search, Trash2 } from "lucide-react";
import { Chip, INPUT_CLASS, ModalFrame } from "@/features/catalog/components/form-bits";
import { BTN_PRIMARY, BTN_SECONDARY, FormAlert } from "@/features/staff/components/toggle-enabled-dialog";
import { useRetryableRequestId } from "@/lib/command";
import { cn, formatVND } from "@/lib/utils";
import { useIngredients, useInventoryCommands, useStock } from "../api/use-inventory";
import { inventoryErrorMessage } from "../lib/errors";
import { indexIngredients, optionsFor, pickable, type IngredientRow } from "../lib/ingredients";
import {
  BEFORE_SET_NOTICE,
  DATE_CHOICES,
  addReceiptLine,
  checkReceipt,
  emptyReceiptDraft,
  lineBeforeSet,
  pickableDays,
  receiptTotal,
  removeReceiptLine,
  resolveOccurredAt,
  updateReceiptLine,
  type ReceiptDraft,
  type ReceiptLineDraft,
} from "../lib/receipt-draft";
import { attemptClock, type AttemptClock } from "../lib/attempt-clock";
import { indexStock, type StockItem } from "../lib/stock";
import { PickerResults } from "./recipe-lines-editor";

interface LineRowProps {
  line: ReceiptLineDraft;
  row: IngredientRow | undefined;
  notice: boolean;
  error: string | undefined;
  onChange: (patch: Partial<Omit<ReceiptLineDraft, "ingredientId">>) => void;
  onRemove: () => void;
}

function ReceiptLineRow({ line, row, notice, error, onChange, onRemove }: LineRowProps): ReactElement {
  const name = row?.name ?? "Nguyên liệu không còn";
  return (
    <li className="space-y-1 rounded-xl border border-border p-2">
      <div className="flex flex-wrap items-center gap-2">
        <div className="min-w-0 flex-1 truncate text-sm font-semibold text-foreground">{name}</div>
        <input
          aria-label={`Số lượng ${name}`}
          inputMode="decimal"
          value={line.quantity}
          onChange={(e) => onChange({ quantity: e.target.value })}
          className={cn(INPUT_CLASS, "w-24 font-mono")}
        />
        <select aria-label={`Đơn vị ${name}`} value={line.unitKey} onChange={(e) => onChange({ unitKey: e.target.value })} className={cn(INPUT_CLASS, "w-auto")}>
          {(row ? optionsFor(row) : []).map((o) => (
            <option key={o.key} value={o.key}>
              {o.label}
            </option>
          ))}
        </select>
        <input
          aria-label={`Số tiền ${name}`}
          inputMode="numeric"
          placeholder="Số tiền ₫"
          value={line.amount}
          onChange={(e) => onChange({ amount: e.target.value })}
          className={cn(INPUT_CLASS, "w-36 font-mono")}
        />
        <button
          type="button"
          aria-label={`Bỏ ${name}`}
          onClick={onRemove}
          className="flex h-12 w-12 min-w-[48px] items-center justify-center rounded-xl text-muted-foreground hover:bg-destructive-soft hover:text-destructive"
        >
          <Trash2 className="h-4 w-4" />
        </button>
      </div>
      {notice && <p className="text-2xs font-semibold text-warning">{BEFORE_SET_NOTICE}</p>}
      {error && (
        <p role="alert" className="text-2xs font-semibold text-destructive">
          {error}
        </p>
      )}
    </li>
  );
}

export interface ReceiptPanelProps {
  draft: ReceiptDraft;
  ingredients: IngredientRow[];
  stockById: ReadonlyMap<string, StockItem>;
  now: Date;
  /** Line and form errors appear after the first save attempt, not while typing. */
  showErrors: boolean;
  busy: boolean;
  error: string | null;
  onChange: (draft: ReceiptDraft) => void;
  onSubmit: () => void;
  onClose: () => void;
}

/** Nhập hàng (spec §7.1). */
export function ReceiptPanel({ draft, ingredients, stockById, now, showErrors, busy, error, onChange, onSubmit, onClose }: ReceiptPanelProps): ReactElement {
  const [query, setQuery] = useState("");
  const byId = indexIngredients(ingredients);
  const occurred = resolveOccurredAt(draft, now);
  const at = occurred.ok ? occurred.at : null;
  const check = checkReceipt(draft, byId, now);
  const days = pickableDays(now);
  const picks = query.trim() ? pickable(ingredients, { excludeIds: new Set(draft.lines.map((l) => l.ingredientId)), rawOnly: true, query }) : [];
  const setLines = (lines: ReceiptLineDraft[]) => onChange({ ...draft, lines });

  return (
    <ModalFrame
      titleId="receipt-title"
      icon={PackagePlus}
      title="Nhập hàng"
      subtitle="Mỗi dòng cũng là giá nhập mới nhất của nguyên liệu."
      wide
      busy={busy}
      onClose={onClose}
      onSave={onSubmit}
      footer={
        <>
          <div className="font-mono text-sm font-bold text-foreground">{`Tổng: ${formatVND(receiptTotal(draft.lines))}`}</div>
          <div className="flex gap-2">
            <button type="button" onClick={onClose} disabled={busy} className={BTN_SECONDARY}>
              Hủy bỏ
            </button>
            <button type="button" onClick={onSubmit} disabled={busy} className={BTN_PRIMARY}>
              {busy ? "Đang lưu…" : "Lưu phiếu nhập"}
            </button>
          </div>
        </>
      }
    >
      <div className="space-y-4">
        <div className="space-y-2">
          <div className="text-xs font-bold text-foreground">Ngày mua</div>
          <div role="group" aria-label="Ngày mua" className="flex flex-wrap items-center gap-2">
            {DATE_CHOICES.map((c) => (
              <Chip key={c.key} active={draft.date === c.key} inverse onClick={() => onChange({ ...draft, date: c.key })}>
                {c.label}
              </Chip>
            ))}
            {draft.date === "pick" && (
              <input
                type="date"
                aria-label="Ngày mua"
                min={days.min}
                max={days.max}
                value={draft.pickedDay}
                onChange={(e) => onChange({ ...draft, pickedDay: e.target.value })}
                className={cn(INPUT_CLASS, "w-auto")}
              />
            )}
          </div>
        </div>

        <label className="block space-y-1">
          <span className="text-xs font-bold text-foreground">Ghi chú</span>
          <input
            placeholder="Nơi mua, ví dụ: chợ Bà Chiểu"
            value={draft.note}
            onChange={(e) => onChange({ ...draft, note: e.target.value })}
            className={INPUT_CLASS}
          />
        </label>

        {draft.lines.length > 0 && (
          <ul className="space-y-2">
            {draft.lines.map((line) => (
              <ReceiptLineRow
                key={line.ingredientId}
                line={line}
                row={byId.get(line.ingredientId)}
                notice={lineBeforeSet(at, stockById.get(line.ingredientId))}
                error={showErrors && !check.ok ? check.lineErrors[line.ingredientId] : undefined}
                onChange={(patch) => setLines(updateReceiptLine(draft.lines, line.ingredientId, patch))}
                onRemove={() => setLines(removeReceiptLine(draft.lines, line.ingredientId))}
              />
            ))}
          </ul>
        )}

        <label className="flex h-12 min-h-[48px] items-center gap-2 rounded-xl border border-input bg-card px-3 focus-within:border-ring focus-within:ring-2 focus-within:ring-ring">
          <Search className="h-4 w-4 text-muted-foreground" />
          <input
            aria-label="Thêm nguyên liệu"
            placeholder="Tìm nguyên liệu thô để thêm…"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            className="w-full bg-transparent text-sm outline-none"
          />
        </label>
        {query.trim() !== "" && (
          <PickerResults
            rows={picks}
            onPick={(row) => {
              setLines(addReceiptLine(draft.lines, row));
              setQuery("");
            }}
          />
        )}

        {showErrors && !check.ok && <FormAlert message={check.formError} />}
        <FormAlert message={error} />
      </div>
    </ModalFrame>
  );
}

export function ReceiptDialog({ onClose, onSaved }: { onClose: () => void; onSaved: (message: string) => void }): ReactElement {
  const { rows: ingredients, error: ingredientsError } = useIngredients();
  const { snapshot } = useStock();
  const { recordReceipt } = useInventoryCommands();
  const [draft, setDraft] = useState(() => emptyReceiptDraft(new Date()));
  const [showErrors, setShowErrors] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const requestId = useRetryableRequestId();
  const clock = useRef<AttemptClock<ReceiptDraft> | null>(null);

  const submit = async () => {
    // A retry of the same draft reuses the first attempt's clock, so an earlier date bought builds the same occurred_at.
    clock.current = attemptClock(clock.current, draft);
    const check = checkReceipt(draft, indexIngredients(ingredients), clock.current.now);
    if (!check.ok) {
      setShowErrors(true);
      return;
    }
    setBusy(true);
    setError(null);
    const result = await recordReceipt(check.command, requestId.idFor(check.command));
    setBusy(false);
    if (!result.ok) {
      setError(result.message);
      return;
    }
    requestId.reset();
    clock.current = null;
    onSaved(`Đã lưu phiếu nhập ${formatVND(check.totalVnd)}`);
    onClose();
  };

  return (
    <ReceiptPanel
      draft={draft}
      ingredients={ingredients}
      stockById={indexStock(snapshot?.items ?? [])}
      now={new Date()}
      showErrors={showErrors}
      busy={busy}
      error={error ?? (ingredientsError ? inventoryErrorMessage(ingredientsError) : null)}
      onChange={setDraft}
      onSubmit={() => void submit()}
      onClose={onClose}
    />
  );
}
