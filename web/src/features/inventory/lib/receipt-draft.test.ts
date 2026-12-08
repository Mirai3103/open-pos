import { describe, expect, it } from "bun:test";
import { indexIngredients, toIngredientRows } from "./ingredients";
import {
  BEFORE_SET_NOTICE,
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
} from "./receipt-draft";
import type { StockItem } from "./stock";

const rows = toIngredientRows([
  { id: "milk", name: "Sữa đặc", kind: "RAW", stock_unit: "g", retired: false, units: [{ id: "can", name: "lon", stock_quantity: 380 }] },
  { id: "sugar", name: "Đường", kind: "RAW", stock_unit: "g", retired: false, units: [] },
  { id: "pearl", name: "Trân châu", kind: "PREPARED", stock_unit: "g", retired: false, units: [] },
  { id: "old", name: "Bột cũ", kind: "RAW", stock_unit: "g", retired: true, units: [] },
]);
const byId = indexIngredients(rows);
const [milk, sugar] = rows;
const now = new Date(2026, 11, 6, 9, 30, 15);

function draftWith(lines: ReceiptDraft["lines"], patch: Partial<ReceiptDraft> = {}): ReceiptDraft {
  return { ...emptyReceiptDraft(now), lines, ...patch };
}

describe("lines", () => {
  it("starts empty on today", () => {
    expect(emptyReceiptDraft(now)).toEqual({ date: "today", pickedDay: "2026-12-06", note: "", lines: [] });
  });

  it("adds one line per Ingredient in its largest unit, quantity 1", () => {
    const lines = addReceiptLine(addReceiptLine([], milk), sugar);
    expect(lines).toEqual([
      { ingredientId: "milk", quantity: "1", unitKey: "own:can", amount: "" },
      { ingredientId: "sugar", quantity: "1", unitKey: "sys:g", amount: "" },
    ]);
    expect(addReceiptLine(lines, milk)).toBe(lines);
  });

  it("updates and removes a line by Ingredient", () => {
    const lines = addReceiptLine([], milk);
    expect(updateReceiptLine(lines, "milk", { amount: "25000" })[0].amount).toBe("25000");
    expect(removeReceiptLine(lines, "milk")).toEqual([]);
  });
});

describe("date bought", () => {
  it("leaves today to the server", () => {
    expect(resolveOccurredAt({ date: "today", pickedDay: "" }, now)).toEqual({ ok: true, at: null });
    expect(resolveOccurredAt({ date: "pick", pickedDay: "2026-12-06" }, now)).toEqual({ ok: true, at: null });
  });

  it("keeps the clock time on an earlier day", () => {
    expect(resolveOccurredAt({ date: "yesterday", pickedDay: "" }, now)).toEqual({ ok: true, at: new Date(2026, 11, 5, 9, 30, 15) });
    expect(resolveOccurredAt({ date: "pick", pickedDay: "2026-11-30" }, now)).toEqual({ ok: true, at: new Date(2026, 10, 30, 9, 30, 15) });
  });

  it("refuses a day more than 6 days back, in the future, or unreadable", () => {
    const error = { ok: false, error: "Ngày mua phải trong 7 ngày gần đây." };
    expect(resolveOccurredAt({ date: "pick", pickedDay: "2026-11-29" }, now)).toEqual(error);
    expect(resolveOccurredAt({ date: "pick", pickedDay: "2026-12-07" }, now)).toEqual(error);
    expect(resolveOccurredAt({ date: "pick", pickedDay: "" }, now)).toEqual(error);
  });

  it("offers today and the 6 days before it", () => {
    expect(pickableDays(now)).toEqual({ min: "2026-11-30", max: "2026-12-06" });
  });

  it("warns when a line falls before the Ingredient's latest Tồn đúng là", () => {
    const counted = { lastSetAt: new Date(2026, 11, 5, 20, 0).toISOString() } as StockItem;
    expect(lineBeforeSet(new Date(2026, 11, 5, 9, 0), counted)).toBe(true);
    expect(lineBeforeSet(new Date(2026, 11, 5, 21, 0), counted)).toBe(false);
    expect(lineBeforeSet(null, counted)).toBe(false);
    expect(lineBeforeSet(new Date(2026, 11, 5, 9, 0), { lastSetAt: null } as StockItem)).toBe(false);
    expect(BEFORE_SET_NOTICE).toBe("Đã chốt tồn sau ngày mua: dòng này không làm đổi tồn hiện tại.");
  });
});

describe("receiptTotal", () => {
  it("sums the amounts that read as whole VND", () => {
    expect(
      receiptTotal([
        { ingredientId: "a", quantity: "1", unitKey: "", amount: "25.000" },
        { ingredientId: "b", quantity: "1", unitKey: "", amount: "12000" },
        { ingredientId: "c", quantity: "1", unitKey: "", amount: "abc" },
      ]),
    ).toBe(37000);
  });
});

describe("checkReceipt", () => {
  it("builds the command with the date, the trimmed note and each line", () => {
    const lines = updateReceiptLine(addReceiptLine([], milk), "milk", { quantity: "4", amount: "100000" });
    const result = checkReceipt(draftWith(lines, { date: "yesterday", note: "  chợ Bà Chiểu " }), byId, now);
    expect(result).toEqual({
      ok: true,
      totalVnd: 100000,
      command: {
        occurred_at: new Date(2026, 11, 5, 9, 30, 15).toISOString(),
        note: "chợ Bà Chiểu",
        lines: [{ ingredient_id: "milk", quantity: 4, unit: { ingredient_unit_id: "can" }, amount_vnd: 100000 }],
      },
    });
  });

  it("omits occurred_at and note when they are today and empty", () => {
    const lines = updateReceiptLine(addReceiptLine([], sugar), "sugar", { quantity: "1000", amount: "20000" });
    const result = checkReceipt(draftWith(lines), byId, now);
    expect(result.ok && result.command).toEqual({
      lines: [{ ingredient_id: "sugar", quantity: 1000, unit: { unit_code: "g" }, amount_vnd: 20000 }],
    });
  });

  it("reports each bad line by Ingredient", () => {
    const lines = [
      { ingredientId: "milk", quantity: "1", unitKey: "own:can", amount: "" },
      { ingredientId: "pearl", quantity: "1", unitKey: "sys:g", amount: "1000" },
      { ingredientId: "old", quantity: "1", unitKey: "sys:g", amount: "1000" },
      { ingredientId: "sugar", quantity: "1.000", unitKey: "sys:g", amount: "1000" },
    ];
    const result = checkReceipt(draftWith(lines), byId, now);
    expect(result.ok).toBe(false);
    if (result.ok) return;
    expect(result.lineErrors.milk).toBe("Nhập số lượng và số tiền.");
    expect(result.lineErrors.pearl).toBe("Bán thành phẩm không nhập hàng; ghi mẻ nấu ở màn hình pha chế.");
    expect(result.lineErrors.old).toBe("Nguyên liệu đã ngừng dùng.");
    expect(result.lineErrors.sugar).toContain("Không rõ là số nghìn hay số lẻ");
    expect(result.formError).toBeNull();
  });

  it("needs at least one line, a short note and a day in range", () => {
    const one = updateReceiptLine(addReceiptLine([], sugar), "sugar", { amount: "1000" });
    expect(checkReceipt(draftWith([]), byId, now)).toEqual({ ok: false, lineErrors: {}, formError: "Thêm ít nhất một nguyên liệu." });
    expect(checkReceipt(draftWith(one, { note: "x".repeat(201) }), byId, now)).toMatchObject({ formError: "Ghi chú tối đa 200 ký tự." });
    expect(checkReceipt(draftWith(one, { date: "pick", pickedDay: "2026-11-01" }), byId, now)).toMatchObject({
      formError: "Ngày mua phải trong 7 ngày gần đây.",
    });
  });
});
