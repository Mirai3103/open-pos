import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import { formatVND } from "@/lib/utils";
import { emptyIngredientForm, toIngredientRows } from "../lib/ingredients";
import { formatUnitCost } from "../lib/units";
import { CreateIngredientPanel } from "./create-ingredient-modal";
import { IngredientTable } from "./ingredient-table";

const noop = () => {};
const rows = toIngredientRows([
  {
    id: "milk",
    name: "Sữa đặc",
    kind: "RAW",
    stock_unit: "g",
    retired: false,
    units: [{ id: "can", name: "lon", stock_quantity: 380 }],
    cost_per_stock_unit: 65.7895,
  },
  { id: "cup", name: "Ly nhựa", kind: "RAW", stock_unit: "piece", retired: false, units: [] },
  { id: "base", name: "Cốt cà phê", kind: "PREPARED", stock_unit: "ml", retired: true, units: [] },
]);

describe("IngredientTable", () => {
  it("shows kind, Stock Unit, and cost per Stock Unit and per its largest unit", () => {
    const html = renderToString(<IngredientTable rows={rows} />);
    for (const text of ["Sữa đặc", "Thô", "Bán thành phẩm", "cái", "ml"]) expect(html).toContain(text);
    expect(html).toContain(`${formatUnitCost(65.7895)}/g`);
    expect(html).toContain(`${formatVND(25000.01)}/lon`);
  });

  it("marks an Ingredient with no cost, and a retired one", () => {
    const html = renderToString(<IngredientTable rows={rows} />);
    expect(html).toContain("Chưa có giá");
    expect(html).toContain("Ngừng dùng");
  });

  it("offers Chi tiết only when rows can be opened", () => {
    expect(renderToString(<IngredientTable rows={rows} />)).not.toContain("Chi tiết");
    expect(renderToString(<IngredientTable rows={rows} onOpen={noop} />)).toContain("Chi tiết");
  });

  it("shows the empty state", () => {
    expect(renderToString(<IngredientTable rows={[]} />)).toContain("Chưa có nguyên liệu phù hợp");
  });
});

describe("CreateIngredientPanel", () => {
  const props = { error: null, busy: false, onChange: noop, onSubmit: noop, onClose: noop };

  it("asks for a name, a kind and a Stock Unit", () => {
    const html = renderToString(<CreateIngredientPanel form={emptyIngredientForm()} {...props} />);
    for (const text of ["Thêm nguyên liệu", "Tên nguyên liệu", "Thô", "Bán thành phẩm", "Đơn vị kho", "cái", "Tạo nguyên liệu"]) {
      expect(html).toContain(text);
    }
    expect(html).toMatch(/aria-pressed="true"[^>]*>[\s\S]*?Thô/);
  });

  it("shows the name error", () => {
    const html = renderToString(<CreateIngredientPanel form={emptyIngredientForm()} {...props} error="Đã có nguyên liệu cùng tên." />);
    expect(html).toContain("Đã có nguyên liệu cùng tên.");
  });
});
