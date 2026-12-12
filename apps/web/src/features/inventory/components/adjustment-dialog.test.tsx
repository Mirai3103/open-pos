import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import { adjustmentDraftFor, type AdjustmentDraft } from "../lib/adjustment-draft";
import type { StockItem } from "../lib/stock";
import { AdjustmentPanel } from "./adjustment-dialog";

const noop = () => {};
const milk: StockItem = {
  id: "milk",
  name: "Sữa đặc",
  kind: "RAW",
  stockUnit: "g",
  retired: false,
  units: [{ id: "can", name: "lon", stockQuantity: 380 }],
  quantity: 1520,
  negative: false,
  lastMovementAt: null,
  lastSetAt: null,
  featureGap: false,
  valueVnd: null,
};
const props = { items: [milk], lockIngredient: true, busy: false, error: null, onChange: noop, onSubmit: noop, onClose: noop };
const render = (draft: AdjustmentDraft, item: StockItem | null = milk, extra: Partial<typeof props> = {}) =>
  renderToString(<AdjustmentPanel {...props} {...extra} draft={draft} item={item ?? undefined} />);

describe("AdjustmentPanel", () => {
  it("asks for an Ingredient first when none is given", () => {
    const html = render(adjustmentDraftFor(null), null, { lockIngredient: false });
    expect(html).toContain("Tìm nguyên liệu…");
    expect(html).not.toContain("Tồn đúng là");
  });

  it("offers both modes with Tồn đúng là selected, the reasons, and the current stock", () => {
    const html = render(adjustmentDraftFor(milk));
    for (const text of ["Điều chỉnh tồn kho", "Sữa đặc", "Tồn đúng là", "Thêm/bớt", "Số dư đầu kỳ", "Hư hỏng / đổ vỡ", "Hết hạn", "Sửa sai sót", "Khác"]) {
      expect(html).toContain(text);
    }
    expect(html).toMatch(/aria-pressed="true"[^>]*>[\s\S]*?Tồn đúng là/);
    expect(html).toContain("Tồn hiện tại: 1,52 kg ≈ 4 lon");
  });

  it("previews the resulting change of a Tồn đúng là", () => {
    const html = render({ ...adjustmentDraftFor(milk), quantity: "3", unitKey: "own:can", reason: "DAMAGED" });
    expect(html).toContain("Thay đổi: -380 g ≈ -1 lon");
  });

  it("previews the new stock of a Thêm/bớt", () => {
    const html = render({ ...adjustmentDraftFor(milk), mode: "DELTA", quantity: "-2", unitKey: "own:can", reason: "DAMAGED" });
    expect(html).toContain("Tồn sau điều chỉnh: 760 g ≈ 2 lon");
  });

  it("marks the note required for Sửa sai sót and keeps save disabled until it is filled", () => {
    const html = render({ ...adjustmentDraftFor(milk), quantity: "1000", reason: "CORRECTION" });
    expect(html).toContain("Ghi chú (bắt buộc)");
    expect(html).toContain("Lý do này cần ghi chú.");
    expect(html).toMatch(/<button[^>]*disabled=""[^>]*>Ghi điều chỉnh/);
  });

  it("shows a server error", () => {
    expect(render(adjustmentDraftFor(milk), milk, { error: "Không tìm thấy nguyên liệu." })).toContain("Không tìm thấy nguyên liệu.");
  });
});
