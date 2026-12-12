import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import type { InventoryCostEntryResponse } from "@/api/generated/models";
import { formatVND } from "@/lib/utils";
import { toIngredientRow } from "../lib/ingredients";
import { AMBIGUOUS_QUANTITY_ERROR, formatUnitCost } from "../lib/units";
import { CostFormPanel, CostHistory, RetirePanel, UnitsEditorPanel } from "./ingredient-sections";

const noop = () => {};
const milk = toIngredientRow({
  id: "milk",
  name: "Sữa đặc",
  kind: "RAW",
  stock_unit: "g",
  retired: false,
  units: [{ id: "can", name: "lon", stock_quantity: 380 }],
  cost_per_stock_unit: 65.7895,
});

describe("UnitsEditorPanel", () => {
  const props = { stockUnit: "g", errors: {}, formError: null, busy: false, onChange: noop, onAdd: noop, onSave: noop };

  it("shows each unit as 1 name = N Stock Units", () => {
    const html = renderToString(
      <UnitsEditorPanel {...props} drafts={[{ key: "can", id: "can", name: "lon", stockQuantity: "380" }]} />,
    );
    expect(html).toContain('value="lon"');
    expect(html).toContain('value="380"');
    expect(html).toContain("Thêm đơn vị");
    expect(html).toContain("Lưu đơn vị");
  });

  it("shows the empty state and per-row errors", () => {
    expect(renderToString(<UnitsEditorPanel {...props} drafts={[]} />)).toContain("Chưa có đơn vị riêng.");
    const html = renderToString(
      <UnitsEditorPanel {...props} drafts={[{ key: "new-0", id: null, name: "", stockQuantity: "" }]} errors={{ "new-0": "Nhập tên đơn vị." }} />,
    );
    expect(html).toContain("Nhập tên đơn vị.");
  });
});

describe("CostFormPanel", () => {
  const props = { row: milk, busy: false, error: null, onChange: noop, onSubmit: noop };

  it("offers only convertible units and previews the cost per Stock Unit", () => {
    const html = renderToString(<CostFormPanel {...props} amount="25000" quantity="1" unitKey="own:can" />);
    expect(html).toContain("Giá nhập:");
    expect(html).toContain(">kg</option>");
    expect(html).toContain("lon (380 g)");
    expect(html).not.toContain(">ml</option>");
    expect(html).toContain(`≈ ${formatUnitCost(65.7895)}/g`);
  });

  it("asks for an amount and quantity before previewing", () => {
    const html = renderToString(<CostFormPanel {...props} amount="" quantity="1" unitKey="sys:g" />);
    expect(html).toContain("Nhập số tiền và số lượng để tính giá vốn.");
    expect(html).toMatch(/<button[^>]*disabled=""[^>]*>Ghi giá nhập/);
  });

  it("refuses 1.000 as a quantity instead of previewing a cost 1000x off", () => {
    const html = renderToString(<CostFormPanel {...props} amount="25.000" quantity="1.000" unitKey="sys:kg" />);
    expect(html).toContain(AMBIGUOUS_QUANTITY_ERROR);
    expect(html).not.toContain("≈");
    expect(html).toMatch(/<button[^>]*disabled=""[^>]*>Ghi giá nhập/);
  });

  it("shows units without a thousands dot, so a label can be typed back", () => {
    const bag = toIngredientRow({ id: "sugar", name: "Đường", kind: "RAW", stock_unit: "g", retired: false, units: [{ id: "bag", name: "bao", stock_quantity: 1000 }] });
    expect(renderToString(<CostFormPanel {...props} row={bag} amount="" quantity="1" unitKey="own:bag" />)).toContain("bao (1000 g)");
  });
});

describe("CostHistory", () => {
  it("lists entries newest first with their cost per Stock Unit", () => {
    const entries: InventoryCostEntryResponse[] = [
      { id: "a", amount_vnd: 24000, quantity: 1, ingredient_unit_id: "can", cost_per_stock_unit: 63.1579, recorded_at: "2026-11-01T02:00:00Z" },
      { id: "b", amount_vnd: 25000, quantity: 1, ingredient_unit_id: "can", cost_per_stock_unit: 65.7895, recorded_at: "2026-11-20T02:00:00Z" },
    ];
    const html = renderToString(<CostHistory entries={entries} row={milk} />);
    const newer = html.indexOf(`${formatVND(25000)} cho 1 lon`);
    const older = html.indexOf(`${formatVND(24000)} cho 1 lon`);
    expect(newer).toBeGreaterThan(-1);
    expect(older).toBeGreaterThan(newer);
    expect(html).toContain(`${formatUnitCost(65.7895)}/g`);
  });

  it("says when nothing was entered yet", () => {
    expect(renderToString(<CostHistory entries={[]} row={milk} />)).toContain("Chưa có lần nhập giá nào.");
  });

  it("labels receipt entries and strikes through those of a voided receipt", () => {
    const entries: InventoryCostEntryResponse[] = [
      { id: "a", amount_vnd: 24000, quantity: 1, ingredient_unit_id: "can", cost_per_stock_unit: 63.1579, recorded_at: "2026-11-01T02:00:00Z", receipt_id: "r1", voided: true },
      { id: "b", amount_vnd: 25000, quantity: 1, ingredient_unit_id: "can", cost_per_stock_unit: 65.7895, recorded_at: "2026-11-20T02:00:00Z" },
    ];
    const html = renderToString(<CostHistory entries={entries} row={milk} />);
    expect(html).toContain("Từ phiếu nhập · phiếu đã hủy");
    expect(html).toMatch(/line-through[^>]*>[\s\S]*?24\.000/);
    expect(html.match(/line-through/g)?.length).toBe(1);
    const rows = html.split("</li>");
    expect(rows.find((r) => r.includes("24.000"))).toContain("line-through");
    expect(rows.find((r) => r.includes("25.000"))).not.toContain("line-through");
  });
});

describe("RetirePanel", () => {
  it("explains that existing Recipes keep the Ingredient", () => {
    const html = renderToString(<RetirePanel name="Sữa đặc" busy={false} error={null} onConfirm={noop} onClose={noop} />);
    expect(html).toContain("Ngừng dùng “Sữa đặc”?");
    expect(html).toContain("Các công thức đang dùng vẫn giữ và vẫn tính giá vốn.");
  });
});
