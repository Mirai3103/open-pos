import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import { formatVND } from "@/lib/utils";
import { toIngredientRows } from "../lib/ingredients";
import { addReceiptLine, emptyReceiptDraft, updateReceiptLine, type ReceiptDraft } from "../lib/receipt-draft";
import { indexStock, type StockItem } from "../lib/stock";
import { ReceiptPanel } from "./receipt-dialog";

const noop = () => {};
const now = new Date(2026, 11, 6, 9, 30);
const ingredients = toIngredientRows([
  { id: "milk", name: "Sữa đặc", kind: "RAW", stock_unit: "g", retired: false, units: [{ id: "can", name: "lon", stock_quantity: 380 }] },
  { id: "sugar", name: "Đường", kind: "RAW", stock_unit: "g", retired: false, units: [] },
]);
const counted = {
  id: "milk",
  name: "Sữa đặc",
  lastSetAt: new Date(2026, 11, 5, 20, 0).toISOString(),
} as StockItem;
const props = {
  ingredients,
  stockById: indexStock([counted]),
  now,
  showErrors: false,
  busy: false,
  error: null,
  onChange: noop,
  onSubmit: noop,
  onClose: noop,
};
const render = (draft: ReceiptDraft, extra: Partial<typeof props> = {}) => renderToString(<ReceiptPanel {...props} {...extra} draft={draft} />);

describe("ReceiptPanel", () => {
  it("asks for the date bought, a note and the lines", () => {
    const html = render(emptyReceiptDraft(now));
    for (const text of ["Nhập hàng", "Hôm nay", "Hôm qua", "Chọn ngày", "Ghi chú", "Thêm nguyên liệu", "Lưu phiếu nhập"]) expect(html).toContain(text);
    expect(html).toMatch(/aria-pressed="true"[^>]*>[\s\S]*?Hôm nay/);
  });

  it("limits the date picker to the last 7 days", () => {
    const html = render({ ...emptyReceiptDraft(now), date: "pick" });
    expect(html).toContain('min="2026-11-30"');
    expect(html).toContain('max="2026-12-06"');
  });

  it("shows each line with its unit picker and a running total", () => {
    const lines = updateReceiptLine(addReceiptLine(addReceiptLine([], ingredients[0]), ingredients[1]), "milk", { quantity: "4", amount: "100000" });
    const html = render({ ...emptyReceiptDraft(now), lines: updateReceiptLine(lines, "sugar", { amount: "20.000" }) });
    for (const text of ["Sữa đặc", "Đường", "lon (380 g)", "kg"]) expect(html).toContain(text);
    expect(html).toContain(`Tổng: ${formatVND(120000)}`);
  });

  it("says when a line falls before the Ingredient's latest Tồn đúng là", () => {
    const lines = addReceiptLine([], ingredients[0]);
    expect(render({ ...emptyReceiptDraft(now), lines, date: "yesterday" })).toContain("Đã chốt tồn sau ngày mua");
    expect(render({ ...emptyReceiptDraft(now), lines })).not.toContain("Đã chốt tồn sau ngày mua");
  });

  it("shows line and form errors only after a save attempt", () => {
    const lines = addReceiptLine([], ingredients[1]);
    const draft = { ...emptyReceiptDraft(now), lines };
    expect(render(draft)).not.toContain("Nhập số lượng và số tiền.");
    expect(render(draft, { showErrors: true })).toContain("Nhập số lượng và số tiền.");
    expect(render(emptyReceiptDraft(now), { showErrors: true })).toContain("Thêm ít nhất một nguyên liệu.");
  });
});
