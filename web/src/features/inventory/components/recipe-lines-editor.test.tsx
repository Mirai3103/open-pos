import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import { formatVND } from "@/lib/utils";
import { toIngredientRows } from "../lib/ingredients";
import { formatUnitCost } from "../lib/units";
import { BatchCostSummary } from "./batch-recipe-section";
import { PickerResults, RecipeLinesEditor } from "./recipe-lines-editor";

const noop = () => {};
const ingredients = toIngredientRows([
  {
    id: "milk",
    name: "Sữa đặc",
    kind: "RAW",
    stock_unit: "g",
    retired: false,
    units: [{ id: "tbsp", name: "muỗng", stock_quantity: 15 }],
    cost_per_stock_unit: 0.05,
  },
  { id: "base", name: "Cốt cà phê", kind: "PREPARED", stock_unit: "ml", retired: false, units: [] },
  { id: "old", name: "Đường cũ", kind: "RAW", stock_unit: "g", retired: true, units: [], cost_per_stock_unit: 0.02 },
]);

describe("RecipeLinesEditor", () => {
  it("limits each line's unit picker to units that convert to its Stock Unit", () => {
    const html = renderToString(
      <RecipeLinesEditor
        lines={[{ ingredientId: "milk", quantity: "2", unitKey: "own:tbsp" }]}
        mode="base"
        ingredients={ingredients}
        errors={{}}
        onChange={noop}
      />,
    );
    expect(html).toContain(">g</option>");
    expect(html).toContain(">kg</option>");
    expect(html).toContain("muỗng (15 g)");
    expect(html).not.toContain(">ml</option>");
    expect(html).not.toContain(">l</option>");
  });

  it("costs each line live and marks an uncosted one", () => {
    const html = renderToString(
      <RecipeLinesEditor
        lines={[
          { ingredientId: "milk", quantity: "2", unitKey: "own:tbsp" },
          { ingredientId: "base", quantity: "40", unitKey: "sys:ml" },
        ]}
        mode="base"
        ingredients={ingredients}
        errors={{}}
        onChange={noop}
      />,
    );
    expect(html).toContain(formatVND(1.5));
    expect(html).toContain('title="Chưa có giá"');
  });

  it("keeps a retired Ingredient's existing line, labelled", () => {
    const html = renderToString(
      <RecipeLinesEditor lines={[{ ingredientId: "old", quantity: "5", unitKey: "sys:g" }]} mode="base" ingredients={ingredients} errors={{}} onChange={noop} />,
    );
    expect(html).toContain("Đường cũ");
    expect(html).toContain("Ngừng dùng");
  });

  it("shows line errors and the empty state", () => {
    expect(renderToString(<RecipeLinesEditor lines={[]} mode="delta" ingredients={ingredients} errors={{}} onChange={noop} />)).toContain(
      "Chưa có nguyên liệu nào.",
    );
    const html = renderToString(
      <RecipeLinesEditor
        lines={[{ ingredientId: "milk", quantity: "0", unitKey: "sys:g" }]}
        mode="delta"
        ingredients={ingredients}
        errors={{ milk: "Số lượng phải khác 0 (số âm để bớt)." }}
        onChange={noop}
      />,
    );
    expect(html).toContain("Số lượng phải khác 0 (số âm để bớt).");
  });
});

describe("PickerResults", () => {
  it("lists matches with their kind, or says none match", () => {
    const html = renderToString(<PickerResults rows={ingredients.slice(0, 2)} onPick={noop} />);
    expect(html).toContain("Sữa đặc");
    expect(html).toContain("Bán thành phẩm");
    expect(renderToString(<PickerResults rows={[]} onPick={noop} />)).toContain("Không tìm thấy nguyên liệu phù hợp.");
  });
});

describe("BatchCostSummary", () => {
  it("shows the derived cost per Stock Unit, or why there is none", () => {
    expect(renderToString(<BatchCostSummary stockUnit="ml" unitCost={0.05} />)).toContain(`≈ ${formatUnitCost(0.05)}/ml`);
    expect(renderToString(<BatchCostSummary stockUnit="ml" unitCost={null} />)).toContain("Chưa tính được giá");
  });
});
