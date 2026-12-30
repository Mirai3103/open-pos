import type { InventoryReceiptLineInput, InventoryRecordReceiptCommand } from "@/api/generated/models";
import { checkCostEntry, defaultCostUnitKey, type IngredientRow } from "./ingredients";
import { dateKey, parseDateKey } from "@/lib/date-range";
import { MAX_NOTE_LENGTH, checkNote, type StockItem } from "./stock";
import { parseAmount } from "./units";

/** As MaxReceiptLines on the server. */
export const MAX_RECEIPT_LINES = 50;

/**
 * Days before today the picker offers. The server allows 7 days back
 * (MaxReceiptBackdate). Stopping at 6 keeps an earlier day, taken at the
 * current clock time, inside that window when the request arrives.
 */
export const RECEIPT_BACKDATE_DAYS = 6;

export type DateChoice = "today" | "yesterday" | "pick";

export const DATE_CHOICES: readonly { key: DateChoice; label: string }[] = [
  { key: "today", label: "Hôm nay" },
  { key: "yesterday", label: "Hôm qua" },
  { key: "pick", label: "Chọn ngày" },
];

/** One purchased Ingredient. At most one per Ingredient, so ingredientId is its key. */
export interface ReceiptLineDraft {
  ingredientId: string;
  quantity: string;
  unitKey: string;
  amount: string;
}

export interface ReceiptDraft {
  date: DateChoice;
  /** yyyy-mm-dd, used when date is "pick". */
  pickedDay: string;
  note: string;
  lines: ReceiptLineDraft[];
}

export function emptyReceiptDraft(now: Date): ReceiptDraft {
  return { date: "today", pickedDay: dateKey(now), note: "", lines: [] };
}

/** In the Ingredient's largest unit, as the cost form starts (spec §7.1). */
export function addReceiptLine(lines: ReceiptLineDraft[], row: IngredientRow): ReceiptLineDraft[] {
  if (lines.some((l) => l.ingredientId === row.id)) return lines;
  return [...lines, { ingredientId: row.id, quantity: "1", unitKey: defaultCostUnitKey(row), amount: "" }];
}

export function updateReceiptLine(
  lines: ReceiptLineDraft[],
  ingredientId: string,
  patch: Partial<Omit<ReceiptLineDraft, "ingredientId">>,
): ReceiptLineDraft[] {
  return lines.map((l) => (l.ingredientId === ingredientId ? { ...l, ...patch } : l));
}

export function removeReceiptLine(lines: ReceiptLineDraft[], ingredientId: string): ReceiptLineDraft[] {
  return lines.filter((l) => l.ingredientId !== ingredientId);
}

const startOfDay = (d: Date) => new Date(d.getFullYear(), d.getMonth(), d.getDate());

export function pickableDays(now: Date): { min: string; max: string } {
  return { min: dateKey(new Date(now.getFullYear(), now.getMonth(), now.getDate() - RECEIPT_BACKDATE_DAYS)), max: dateKey(now) };
}

export type OccurredAt = { ok: true; at: Date | null } | { ok: false; error: string };

function daysBefore(key: string, now: Date): number | null {
  const day = parseDateKey(key);
  return day ? Math.round((startOfDay(now).getTime() - day.getTime()) / 86_400_000) : null;
}

/**
 * The date bought (spec §3.2). Today is left to the server, which stamps its
 * own now. An earlier day keeps the current clock time, so "Hôm qua" means
 * this time yesterday.
 */
export function resolveOccurredAt(draft: Pick<ReceiptDraft, "date" | "pickedDay">, now: Date): OccurredAt {
  const back = draft.date === "today" ? 0 : draft.date === "yesterday" ? 1 : daysBefore(draft.pickedDay, now);
  if (back === null || back < 0 || back > RECEIPT_BACKDATE_DAYS) return { ok: false, error: "Ngày mua phải trong 7 ngày gần đây." };
  if (back === 0) return { ok: true, at: null };
  return {
    ok: true,
    at: new Date(now.getFullYear(), now.getMonth(), now.getDate() - back, now.getHours(), now.getMinutes(), now.getSeconds()),
  };
}

export const BEFORE_SET_NOTICE = "Đã chốt tồn sau ngày mua: dòng này không làm đổi tồn hiện tại.";

/** A line dated before the Ingredient's latest "Tồn đúng là" does not move its Current Stock (spec §3.1, §3.2). */
export function lineBeforeSet(at: Date | null, item: StockItem | undefined): boolean {
  return at !== null && !!item?.lastSetAt && at.getTime() < new Date(item.lastSetAt).getTime();
}

/** The running total: every amount that reads as a positive whole VND. */
export function receiptTotal(lines: readonly ReceiptLineDraft[]): number {
  return lines.reduce((sum, l) => {
    const amount = parseAmount(l.amount);
    return amount !== null && amount > 0 ? sum + amount : sum;
  }, 0);
}

export type ReceiptCommand = Omit<InventoryRecordReceiptCommand, "request_id">;

export type ReceiptCheck =
  | { ok: true; command: ReceiptCommand; totalVnd: number }
  | { ok: false; lineErrors: Record<string, string>; formError: string | null };

/** A line is a purchase and a cost entry at once, so it is checked as the cost form is (INV-1 §8.2). */
function checkLine(
  line: ReceiptLineDraft,
  row: IngredientRow | undefined,
): { ok: true; input: InventoryReceiptLineInput } | { ok: false; error: string } {
  if (!row) return { ok: false, error: "Nguyên liệu không còn tồn tại." };
  if (row.kind !== "RAW") return { ok: false, error: "Bán thành phẩm không nhập hàng; ghi mẻ nấu ở màn hình pha chế." };
  if (row.retired) return { ok: false, error: "Nguyên liệu đã ngừng dùng." };
  const check = checkCostEntry(row, { amount: line.amount, quantity: line.quantity, unitKey: line.unitKey });
  if (!check.ok) return { ok: false, error: check.error ?? "Nhập số lượng và số tiền." };
  return { ok: true, input: { ingredient_id: row.id, quantity: check.quantity, unit: check.unit.ref, amount_vnd: check.amountVnd } };
}

export function checkReceipt(draft: ReceiptDraft, byId: ReadonlyMap<string, IngredientRow>, now: Date): ReceiptCheck {
  const lineErrors: Record<string, string> = {};
  const inputs: InventoryReceiptLineInput[] = [];
  for (const line of draft.lines) {
    const result = checkLine(line, byId.get(line.ingredientId));
    if (result.ok) inputs.push(result.input);
    else lineErrors[line.ingredientId] = result.error;
  }
  const occurred = resolveOccurredAt(draft, now);
  const note = checkNote(draft.note, null);

  let formError: string | null = null;
  if (draft.lines.length === 0) formError = "Thêm ít nhất một nguyên liệu.";
  else if (draft.lines.length > MAX_RECEIPT_LINES) formError = `Phiếu nhập tối đa ${MAX_RECEIPT_LINES} dòng.`;
  else if (!note.ok) formError = `Ghi chú tối đa ${MAX_NOTE_LENGTH} ký tự.`;
  else if (!occurred.ok) formError = occurred.error;

  if (formError !== null || !occurred.ok || !note.ok || Object.keys(lineErrors).length > 0) {
    return { ok: false, lineErrors, formError };
  }

  const command: ReceiptCommand = { lines: inputs };
  if (occurred.at) command.occurred_at = occurred.at.toISOString();
  if (note.value) command.note = note.value;
  return { ok: true, command, totalVnd: inputs.reduce((sum, l) => sum + (l.amount_vnd ?? 0), 0) };
}
