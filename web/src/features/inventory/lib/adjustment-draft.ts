import type { InventoryRecordAdjustmentCommand } from "@/api/generated/models";
import { checkNote, type StockItem } from "./stock";
import {
  AMBIGUOUS_QUANTITY_ERROR,
  MAX_STOCK_QUANTITY,
  isAmbiguousDecimal,
  parseDecimal,
  round3,
  systemUnitKey,
  toStockQuantity,
  unitOptionsFor,
} from "./units";

export type AdjustmentMode = "SET" | "DELTA";

/** "Tồn đúng là" is the default (spec §7.1). */
export const ADJUSTMENT_MODES: readonly { key: AdjustmentMode; label: string }[] = [
  { key: "SET", label: "Tồn đúng là" },
  { key: "DELTA", label: "Thêm/bớt" },
];

export type AdjustmentReason = "OPENING" | "DAMAGED" | "EXPIRED" | "CORRECTION" | "OTHER";

/** Spec §3.4. */
export const ADJUSTMENT_REASONS: readonly { key: AdjustmentReason; label: string; noteRequired: boolean }[] = [
  { key: "OPENING", label: "Số dư đầu kỳ", noteRequired: false },
  { key: "DAMAGED", label: "Hư hỏng / đổ vỡ", noteRequired: false },
  { key: "EXPIRED", label: "Hết hạn", noteRequired: false },
  { key: "CORRECTION", label: "Sửa sai sót", noteRequired: true },
  { key: "OTHER", label: "Khác", noteRequired: true },
];

export function reasonLabel(code: string): string {
  return ADJUSTMENT_REASONS.find((r) => r.key === code)?.label ?? code;
}

export interface AdjustmentDraft {
  ingredientId: string | null;
  mode: AdjustmentMode;
  quantity: string;
  unitKey: string;
  /** Null until chosen, except for an opening balance. */
  reason: AdjustmentReason | null;
  note: string;
}

/** An Ingredient with no stock yet, or "Nhập số dư", starts on Số dư đầu kỳ (spec §3.4, §11.7). */
export function adjustmentDraftFor(item: StockItem | null, opening = false): AdjustmentDraft {
  return {
    ingredientId: item?.id ?? null,
    mode: "SET",
    quantity: "",
    unitKey: item ? systemUnitKey(item.stockUnit) : "",
    reason: opening || (item !== null && item.quantity === null) ? "OPENING" : null,
    note: "",
  };
}

export function withIngredient(draft: AdjustmentDraft, item: StockItem): AdjustmentDraft {
  return {
    ...draft,
    ingredientId: item.id,
    unitKey: systemUnitKey(item.stockUnit),
    reason: draft.reason ?? (item.quantity === null ? "OPENING" : null),
  };
}

/** In Stock Units. before is null when the Ingredient has no stock; a SET then shows no change. */
export interface AdjustmentPreview {
  before: number | null;
  after: number;
  change: number | null;
}

export type AdjustmentCommand = Omit<InventoryRecordAdjustmentCommand, "request_id">;

export type AdjustmentCheck =
  | { ok: true; ingredientId: string; command: AdjustmentCommand; preview: AdjustmentPreview }
  /** error is null while no quantity is typed yet. */
  | { ok: false; error: string | null; preview: AdjustmentPreview | null };

export function checkAdjustment(draft: AdjustmentDraft, item: StockItem | undefined): AdjustmentCheck {
  const fail = (error: string | null, preview: AdjustmentPreview | null = null): AdjustmentCheck => ({ ok: false, error, preview });
  if (!draft.ingredientId || !item) return fail("Chọn nguyên liệu.");
  if (draft.quantity.trim() === "") return fail(null);
  if (isAmbiguousDecimal(draft.quantity)) return fail(AMBIGUOUS_QUANTITY_ERROR);
  const parsed = parseDecimal(draft.quantity);
  if (parsed === null) return fail("Số lượng không hợp lệ.");
  const quantity = round3(parsed);
  if (draft.mode === "SET" && quantity < 0) return fail("Số lượng tồn không được âm.");
  if (draft.mode === "DELTA" && quantity === 0) return fail("Số lượng phải khác 0 (số âm để bớt).");
  const unit = unitOptionsFor(item.stockUnit, item.units).find((o) => o.key === draft.unitKey);
  if (!unit) return fail("Chọn đơn vị.");
  const stockQty = toStockQuantity(quantity, unit.factor);
  if (Math.abs(stockQty) > MAX_STOCK_QUANTITY) return fail("Số lượng quá lớn với đơn vị này.");
  if (draft.mode === "DELTA" && stockQty === 0) return fail("Số lượng quá nhỏ với đơn vị này.");

  const before = item.quantity;
  const preview: AdjustmentPreview =
    draft.mode === "SET"
      ? { before, after: stockQty, change: before === null ? null : round3(stockQty - before) }
      : { before, after: round3((before ?? 0) + stockQty), change: stockQty };

  if (draft.reason === null) return fail("Chọn lý do.", preview);
  const required = ADJUSTMENT_REASONS.find((r) => r.key === draft.reason)?.noteRequired === true;
  const note = checkNote(draft.note, required ? "Lý do này cần ghi chú." : null);
  if (!note.ok) return fail(note.error, preview);

  const command: AdjustmentCommand = { mode: draft.mode, quantity, unit: unit.ref, reason: draft.reason };
  if (note.value) command.note = note.value;
  return { ok: true, ingredientId: item.id, command, preview };
}
