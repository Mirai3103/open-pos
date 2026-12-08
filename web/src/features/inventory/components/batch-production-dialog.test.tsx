import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import { toBatchOptions } from "../lib/batch-production";
import { BatchProductionPanel } from "./batch-production-dialog";

const noop = () => {};
const options = toBatchOptions([
  {
    ingredient_id: "pearl",
    name: "Trân châu đen",
    stock_unit: "g",
    yield_stock_quantity: 1000,
    lines: [
      { ingredient_id: "tapioca", ingredient_name: "bột năng", stock_unit: "g", stock_quantity: 200 },
      { ingredient_id: "sugar", ingredient_name: "đường", stock_unit: "g", stock_quantity: 100 },
    ],
    stock: -300,
  },
  { ingredient_id: "base", name: "Cốt cà phê", stock_unit: "ml", yield_stock_quantity: 1000, lines: [] },
]);
const props = { options, loading: false, selectedId: null, batches: 1, busy: false, error: null, onSelect: noop, onStep: noop, onConfirm: noop, onClose: noop };

describe("BatchProductionPanel", () => {
  it("offers each prepared Ingredient as a large button", () => {
    const html = renderToString(<BatchProductionPanel {...props} />);
    for (const text of ["Nấu mẻ", "Trân châu đen", "Cốt cà phê"]) expect(html).toContain(text);
    expect(html).toMatch(/<button[^>]*disabled=""[^>]*>Xác nhận/);
  });

  it("previews batches, yield, inputs and stock for the chosen one, with no cost", () => {
    const html = renderToString(<BatchProductionPanel {...props} selectedId="pearl" batches={1.5} />);
    for (const text of ["Số mẻ:", "1,5", "Được:", "1,5 kg Trân châu đen", "Dùng:", "300 g bột năng, 150 g đường", "Tồn hiện tại:", "-300 g → 1,2 kg"]) {
      expect(html).toContain(text);
    }
    expect(html).not.toContain("₫");
    expect(html).not.toMatch(/<button[^>]*disabled=""[^>]*>Xác nhận/);
  });

  it("disables − at 0.5 batches", () => {
    const html = renderToString(<BatchProductionPanel {...props} selectedId="pearl" batches={0.5} />);
    expect(html).toMatch(/<button[^>]*aria-label="Bớt nửa mẻ"[^>]*disabled=""/);
  });

  it("explains an empty list", () => {
    expect(renderToString(<BatchProductionPanel {...props} options={[]} />)).toContain("Chưa có bán thành phẩm nào có công thức mẻ.");
  });

  it("shows the load error instead of the empty-list copy when loading failed", () => {
    const html = renderToString(<BatchProductionPanel {...props} options={[]} error="Không tải được danh sách mẻ" />);
    expect(html).toContain("Không tải được danh sách mẻ");
    expect(html).not.toContain("Chưa có bán thành phẩm nào có công thức mẻ");
  });
});
