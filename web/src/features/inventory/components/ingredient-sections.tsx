import { useState, type ReactElement, type ReactNode } from "react";
import { Plus, Trash2 } from "lucide-react";
import type { InventoryCostEntryResponse } from "@/api/generated/models";
import { INPUT_CLASS } from "@/features/catalog/components/form-bits";
import { BTN_DANGER, BTN_PRIMARY, BTN_SECONDARY, FormAlert, ModalShell } from "@/features/staff/components/toggle-enabled-dialog";
import { cn, formatDateTime } from "@/lib/utils";
import { useInventoryCommands } from "../api/use-inventory";
import {
  MAX_INGREDIENT_NAME,
  checkCostEntry,
  checkIngredientName,
  costEntryLabel,
  costSourceLabel,
  defaultCostUnitKey,
  effectiveUnitKey,
  optionsFor,
  type IngredientRow,
} from "../lib/ingredients";
import { MAX_UNIT_NAME, checkUnitDrafts, newUnitDraft, unitDraftsFrom, type UnitDraft } from "../lib/unit-drafts";
import { formatUnitCost, unitLabel } from "../lib/units";

export function SheetSection({ title, hint, children }: { title: string; hint?: string; children: ReactNode }): ReactElement {
  return (
    <section className="space-y-3 rounded-2xl border border-border p-4">
      <div>
        <h3 className="text-sm font-bold text-foreground">{title}</h3>
        {hint && <p className="text-xs text-muted-foreground">{hint}</p>}
      </div>
      {children}
    </section>
  );
}

/* ---------- Rename ---------- */

export function RenameSection({ row }: { row: IngredientRow }): ReactElement {
  const { rename } = useInventoryCommands();
  const [name, setName] = useState(row.name);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const save = async () => {
    const check = checkIngredientName(name);
    if (!check.ok) {
      setError(check.error);
      return;
    }
    setBusy(true);
    setError(null);
    const result = await rename(row.id, check.value);
    setBusy(false);
    if (!result.ok) setError(result.message);
  };

  return (
    <SheetSection title="Tên nguyên liệu">
      <div className="flex gap-2">
        <input
          aria-label="Tên nguyên liệu"
          value={name}
          maxLength={MAX_INGREDIENT_NAME}
          onChange={(e) => setName(e.target.value)}
          className={INPUT_CLASS}
        />
        <button type="button" disabled={busy || name.trim() === row.name} onClick={() => void save()} className={BTN_SECONDARY}>
          {busy ? "Đang lưu…" : "Lưu tên"}
        </button>
      </div>
      <FormAlert message={error} />
    </SheetSection>
  );
}

/* ---------- Ingredient Units ---------- */

export interface UnitsEditorPanelProps {
  stockUnit: string;
  drafts: UnitDraft[];
  errors: Record<string, string>;
  formError: string | null;
  busy: boolean;
  onChange: (drafts: UnitDraft[]) => void;
  onAdd: () => void;
  onSave: () => void;
}

export function UnitsEditorPanel({ stockUnit, drafts, errors, formError, busy, onChange, onAdd, onSave }: UnitsEditorPanelProps): ReactElement {
  const stock = unitLabel(stockUnit);
  const patch = (key: string, change: Partial<UnitDraft>) => onChange(drafts.map((d) => (d.key === key ? { ...d, ...change } : d)));
  return (
    <SheetSection title="Đơn vị riêng" hint={`Ví dụ: 1 lon = 380 ${stock}. Đổi quy đổi chỉ áp dụng cho các lần bán sau.`}>
      {drafts.length === 0 && <p className="text-xs text-muted-foreground">Chưa có đơn vị riêng.</p>}
      {drafts.map((d) => (
        <div key={d.key} className="space-y-1">
          <div className="flex items-center gap-2">
            <span className="text-sm font-semibold text-muted-foreground">1</span>
            <input
              aria-label="Tên đơn vị"
              placeholder="lon, muỗng, gói…"
              value={d.name}
              maxLength={MAX_UNIT_NAME}
              onChange={(e) => patch(d.key, { name: e.target.value })}
              className={INPUT_CLASS}
            />
            <span className="text-sm font-semibold text-muted-foreground">=</span>
            <input
              aria-label={`Số ${stock} trong một đơn vị`}
              inputMode="decimal"
              value={d.stockQuantity}
              onChange={(e) => patch(d.key, { stockQuantity: e.target.value })}
              className={cn(INPUT_CLASS, "w-28 font-mono")}
            />
            <span className="w-10 text-sm font-semibold text-muted-foreground">{stock}</span>
            <button
              type="button"
              aria-label={`Xoá đơn vị ${d.name}`}
              onClick={() => onChange(drafts.filter((x) => x.key !== d.key))}
              className="flex h-12 w-12 min-w-[48px] shrink-0 items-center justify-center rounded-xl text-muted-foreground hover:bg-destructive-soft hover:text-destructive"
            >
              <Trash2 className="h-4 w-4" />
            </button>
          </div>
          {errors[d.key] && (
            <p role="alert" className="text-2xs font-semibold text-destructive">
              {errors[d.key]}
            </p>
          )}
        </div>
      ))}
      <FormAlert message={formError} />
      <div className="flex justify-between gap-2">
        <button type="button" onClick={onAdd} className={BTN_SECONDARY}>
          <span className="flex items-center gap-2">
            <Plus className="h-4 w-4" />
            Thêm đơn vị
          </span>
        </button>
        <button type="button" disabled={busy} onClick={onSave} className={BTN_PRIMARY}>
          {busy ? "Đang lưu…" : "Lưu đơn vị"}
        </button>
      </div>
    </SheetSection>
  );
}

export function UnitsSection({ row }: { row: IngredientRow }): ReactElement {
  const { setUnits } = useInventoryCommands();
  const [drafts, setDrafts] = useState<UnitDraft[]>(() => unitDraftsFrom(row.units));
  const [seq, setSeq] = useState(0);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [formError, setFormError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const save = async () => {
    const check = checkUnitDrafts(drafts);
    setErrors(check.errors);
    if (Object.keys(check.errors).length > 0) return;
    setBusy(true);
    setFormError(null);
    const result = await setUnits(row.id, check.inputs);
    setBusy(false);
    if (!result.ok) setFormError(result.message);
  };

  return (
    <UnitsEditorPanel
      stockUnit={row.stockUnit}
      drafts={drafts}
      errors={errors}
      formError={formError}
      busy={busy}
      onChange={setDrafts}
      onAdd={() => {
        setDrafts((d) => [...d, newUnitDraft(seq)]);
        setSeq((s) => s + 1);
      }}
      onSave={() => void save()}
    />
  );
}

/* ---------- Cost ---------- */

export interface CostForm {
  amount: string;
  quantity: string;
  unitKey: string;
}

export interface CostFormPanelProps extends CostForm {
  row: IngredientRow;
  busy: boolean;
  error: string | null;
  onChange: (patch: Partial<CostForm>) => void;
  onSubmit: () => void;
}

/** "Giá nhập: [amount] cho [qty] [unit]" (spec §8.2). */
export function CostFormPanel({ row, amount, quantity, unitKey, busy, error, onChange, onSubmit }: CostFormPanelProps): ReactElement {
  const options = optionsFor(row);
  const check = checkCostEntry(row, { amount, quantity, unitKey });
  return (
    <div className="space-y-2">
      <div className="flex flex-wrap items-center gap-2 text-sm font-semibold text-foreground">
        <span>Giá nhập:</span>
        <input
          aria-label="Số tiền"
          inputMode="numeric"
          placeholder="25000"
          value={amount}
          onChange={(e) => onChange({ amount: e.target.value })}
          className={cn(INPUT_CLASS, "w-36 font-mono")}
        />
        <span>₫ cho</span>
        <input
          aria-label="Số lượng"
          inputMode="decimal"
          value={quantity}
          onChange={(e) => onChange({ quantity: e.target.value })}
          className={cn(INPUT_CLASS, "w-24 font-mono")}
        />
        <select aria-label="Đơn vị" value={unitKey} onChange={(e) => onChange({ unitKey: e.target.value })} className={cn(INPUT_CLASS, "w-auto")}>
          {options.map((o) => (
            <option key={o.key} value={o.key}>
              {o.label}
            </option>
          ))}
        </select>
      </div>
      {check.ok ? (
        <p className="text-xs text-muted-foreground">{`≈ ${formatUnitCost(check.costPerStockUnit)}/${unitLabel(row.stockUnit)}`}</p>
      ) : check.error === null ? (
        <p className="text-xs text-muted-foreground">Nhập số tiền và số lượng để tính giá vốn.</p>
      ) : (
        <p role="alert" className="text-xs font-semibold text-destructive">
          {check.error}
        </p>
      )}
      <FormAlert message={error} />
      <button type="button" disabled={busy || !check.ok} onClick={onSubmit} className={BTN_PRIMARY}>
        {busy ? "Đang ghi…" : "Ghi giá nhập"}
      </button>
    </div>
  );
}

export function CostHistory({ entries, row }: { entries: InventoryCostEntryResponse[]; row: IngredientRow }): ReactElement {
  if (entries.length === 0) return <p className="text-xs text-muted-foreground">Chưa có lần nhập giá nào.</p>;
  const sorted = [...entries].sort((a, b) => (b.recorded_at ?? "").localeCompare(a.recorded_at ?? ""));
  return (
    <ul className="divide-y divide-border">
      {sorted.map((e) => (
        <li key={e.id} className={cn("flex items-center justify-between gap-3 py-2 text-xs", e.voided && "text-muted-foreground line-through")}>
          <div>
            <div className={cn("font-semibold", e.voided ? "text-muted-foreground" : "text-foreground")}>{costEntryLabel(e, row)}</div>
            <div className="text-muted-foreground">
              {[e.recorded_at ? formatDateTime(e.recorded_at) : "", costSourceLabel(e)].filter(Boolean).join(" · ")}
            </div>
          </div>
          <div className={cn("font-mono font-bold", e.voided ? "text-muted-foreground" : "text-foreground")}>
            {typeof e.cost_per_stock_unit === "number" ? `${formatUnitCost(e.cost_per_stock_unit)}/${unitLabel(row.stockUnit)}` : ""}
          </div>
        </li>
      ))}
    </ul>
  );
}

export function CostSection({ row, history }: { row: IngredientRow; history: InventoryCostEntryResponse[] }): ReactElement {
  const { recordCost } = useInventoryCommands();
  const [state, setForm] = useState<CostForm>(() => ({ amount: "", quantity: "1", unitKey: defaultCostUnitKey(row) }));
  // A units save can delete the selected unit; fall back rather than keep a key the picker no longer offers.
  const form: CostForm = { ...state, unitKey: effectiveUnitKey(row, state.unitKey) };
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const submit = async () => {
    const check = checkCostEntry(row, form);
    if (!check.ok) {
      setError(check.error ?? "Nhập số tiền và số lượng để tính giá vốn.");
      return;
    }
    setBusy(true);
    setError(null);
    const result = await recordCost(row.id, { amountVnd: check.amountVnd, quantity: check.quantity, unit: check.unit.ref });
    setBusy(false);
    if (result.ok) setForm((f) => ({ ...f, amount: "" }));
    else setError(result.message);
  };

  return (
    <SheetSection title="Giá nhập" hint="Mỗi lần nhập được lưu lại. Giá vốn dùng lần nhập mới nhất.">
      {!row.retired && (
        <CostFormPanel
          row={row}
          {...form}
          busy={busy}
          error={error}
          onChange={(patch) => setForm((f) => ({ ...f, ...patch }))}
          onSubmit={() => void submit()}
        />
      )}
      <CostHistory entries={history} row={row} />
    </SheetSection>
  );
}

/* ---------- Retire ---------- */

export interface RetirePanelProps {
  name: string;
  busy: boolean;
  error: string | null;
  onConfirm: () => void;
  onClose: () => void;
}

export function RetirePanel({ name, busy, error, onConfirm, onClose }: RetirePanelProps): ReactElement {
  return (
    <ModalShell labelledBy="retire-ingredient-title">
      <div>
        <h2 id="retire-ingredient-title" className="text-base font-bold text-foreground">
          {`Ngừng dùng “${name}”?`}
        </h2>
        <p className="mt-1 text-xs text-muted-foreground">
          Không thêm được vào công thức mới. Các công thức đang dùng vẫn giữ và vẫn tính giá vốn.
        </p>
      </div>
      <FormAlert message={error} />
      <div className="flex justify-end gap-2">
        <button type="button" onClick={onClose} disabled={busy} className={BTN_SECONDARY}>
          Hủy bỏ
        </button>
        <button type="button" onClick={onConfirm} disabled={busy} className={BTN_DANGER}>
          {busy ? "Đang xử lý…" : "Ngừng dùng"}
        </button>
      </div>
    </ModalShell>
  );
}

export function RetireSection({ row }: { row: IngredientRow }): ReactElement {
  const { retire } = useInventoryCommands();
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const confirm = async () => {
    setBusy(true);
    setError(null);
    const result = await retire(row.id);
    setBusy(false);
    if (result.ok) setOpen(false);
    else setError(result.message);
  };

  return (
    <>
      <button type="button" onClick={() => setOpen(true)} className={BTN_SECONDARY}>
        Ngừng dùng nguyên liệu
      </button>
      {open && <RetirePanel name={row.name} busy={busy} error={error} onConfirm={() => void confirm()} onClose={() => setOpen(false)} />}
    </>
  );
}
