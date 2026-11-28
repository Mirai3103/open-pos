import { useState, type ReactElement } from "react";
import { Wheat } from "lucide-react";
import { Chip, Field, FormFooter, INPUT_CLASS, ModalFrame } from "@/features/catalog/components/form-bits";
import { useInventoryCommands } from "../api/use-inventory";
import {
  KIND_LABEL,
  MAX_INGREDIENT_NAME,
  checkIngredientName,
  emptyIngredientForm,
  type CreateIngredientForm,
  type IngredientKind,
  type IngredientRow,
} from "../lib/ingredients";
import { STOCK_UNITS, unitLabel } from "../lib/units";

const KINDS: readonly IngredientKind[] = ["RAW", "PREPARED"];

export interface CreateIngredientPanelProps {
  form: CreateIngredientForm;
  error: string | null;
  busy: boolean;
  onChange: (patch: Partial<CreateIngredientForm>) => void;
  onSubmit: () => void;
  onClose: () => void;
}

export function CreateIngredientPanel({ form, error, busy, onChange, onSubmit, onClose }: CreateIngredientPanelProps): ReactElement {
  return (
    <ModalFrame
      titleId="create-ingredient-title"
      icon={Wheat}
      title="Thêm nguyên liệu"
      subtitle="Đơn vị kho không đổi được sau khi nguyên liệu đã được dùng."
      busy={busy}
      onClose={onClose}
      onSave={onSubmit}
      footer={<FormFooter retireLabel="" onClose={onClose} onSave={onSubmit} saveLabel="Tạo nguyên liệu" busy={busy} />}
    >
      <div className="space-y-4">
        <Field label="Tên nguyên liệu" htmlFor="ingredient-name" required error={error ?? undefined}>
          <input
            id="ingredient-name"
            value={form.name}
            maxLength={MAX_INGREDIENT_NAME}
            placeholder="Sữa đặc, cốt cà phê, trân châu…"
            onChange={(e) => onChange({ name: e.target.value })}
            className={INPUT_CLASS}
          />
        </Field>
        <Field label="Loại" hint="Bán thành phẩm được làm theo mẻ từ nguyên liệu thô, ví dụ cốt cà phê.">
          <div className="flex flex-wrap gap-2">
            {KINDS.map((k) => (
              <Chip key={k} active={form.kind === k} onClick={() => onChange({ kind: k })}>
                {KIND_LABEL[k]}
              </Chip>
            ))}
          </div>
        </Field>
        <Field label="Đơn vị kho" hint="Mọi số lượng và giá vốn của nguyên liệu được quy về đơn vị này.">
          <div className="flex flex-wrap gap-2">
            {STOCK_UNITS.map((u) => (
              <Chip key={u} active={form.stockUnit === u} onClick={() => onChange({ stockUnit: u })}>
                {unitLabel(u)}
              </Chip>
            ))}
          </div>
        </Field>
      </div>
    </ModalFrame>
  );
}

export function CreateIngredientModal({
  onClose,
  onCreated,
}: {
  onClose: () => void;
  onCreated?: (row: IngredientRow) => void;
}): ReactElement {
  const { createIngredient } = useInventoryCommands();
  const [form, setForm] = useState<CreateIngredientForm>(emptyIngredientForm);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const submit = async () => {
    if (busy) return;
    const name = checkIngredientName(form.name);
    if (!name.ok) {
      setError(name.error);
      return;
    }
    setBusy(true);
    setError(null);
    const result = await createIngredient({ ...form, name: name.value });
    setBusy(false);
    if (!result.ok) {
      setError(result.message);
      return;
    }
    onClose();
    onCreated?.(result.value);
  };

  return (
    <CreateIngredientPanel
      form={form}
      error={error}
      busy={busy}
      onChange={(patch) => setForm((f) => ({ ...f, ...patch }))}
      onSubmit={() => void submit()}
      onClose={onClose}
    />
  );
}
