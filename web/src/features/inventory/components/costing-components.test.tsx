import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import type { InventoryItemCosting } from "@/api/generated/models";
import { formatVND } from "@/lib/utils";
import { toCostingCategories, toOptionGroups, toPreparedRows } from "../lib/costing";
import { formatUnitCost } from "../lib/units";
import { CostingSummaryBar, CostingTable } from "./costing-table";
import { OptionCostingTable, PreparedCostingList } from "./option-costing";

const noop = () => {};
const categories = toCostingCategories([
  { menu_item_id: "cf", item_name: "Cà phê sữa", category_id: "c1", category_name: "Cà phê", size_id: null, size_name: null, price_vnd: 25000, cost_vnd: 6200, margin_vnd: 18800, margin_pct: 75.2, cost_status: "COMPLETE", item_recipe_ignored: false },
  { menu_item_id: "ts", item_name: "Trà sữa", category_id: "c2", category_name: "Trà sữa", size_id: "m", size_name: "M", price_vnd: 30000, cost_vnd: 9000, margin_vnd: 21000, margin_pct: 70, cost_status: "PARTIAL", item_recipe_ignored: true },
  { menu_item_id: "ts", item_name: "Trà sữa", category_id: "c2", category_name: "Trà sữa", size_id: "l", size_name: "L", price_vnd: 35000, cost_vnd: 0, margin_vnd: 35000, margin_pct: 100, cost_status: "NONE", item_recipe_ignored: true },
] as unknown as InventoryItemCosting[]);

describe("CostingTable", () => {
  it("shows price, cost, margin and % per item or Size, grouped by Category", () => {
    const html = renderToString(<CostingTable categories={categories} />);
    for (const text of ["Cà phê", "Cà phê sữa", "Trà sữa", "Size M", "Size L", formatVND(25000), formatVND(6200), formatVND(18800), "75,2%"]) {
      expect(html).toContain(text);
    }
  });

  it("badges the incomplete rows and shows no cost for a row without a Recipe", () => {
    const html = renderToString(<CostingTable categories={categories} />);
    expect(html).toContain("Thiếu giá NL");
    expect(html).toContain("Chưa có công thức");
    expect(html).not.toContain(`>${formatVND(0)}<`);
  });

  it("shows a missing Recipe as destructive, and a negative margin in destructive", () => {
    const none = renderToString(<CostingTable categories={categories} />);
    expect(none).toMatch(/text-destructive[^"]*">Chưa có công thức</);
    const loss = toCostingCategories([
      { menu_item_id: "x", item_name: "Bánh", category_id: "c3", category_name: "Bánh", size_id: null, size_name: null, price_vnd: 20000, cost_vnd: 25000, margin_vnd: -5000, margin_pct: -25, cost_status: "COMPLETE", item_recipe_ignored: false },
    ] as unknown as InventoryItemCosting[]);
    const html = renderToString(<CostingTable categories={loss} />);
    expect(html).toContain(`text-destructive">${formatVND(-5000)}<`);
    expect(html).toContain('text-destructive">-25%<');
  });

  it("flags an ignored item Recipe and offers to clear it", () => {
    expect(renderToString(<CostingTable categories={categories} />)).toContain("công thức cũ của món bị bỏ qua");
    expect(renderToString(<CostingTable categories={categories} onClearIgnored={noop} />)).toContain("Xoá công thức cũ");
  });

  it("offers Công thức only when rows can be edited, and an empty state", () => {
    expect(renderToString(<CostingTable categories={categories} />)).not.toContain(">Công thức<");
    expect(renderToString(<CostingTable categories={categories} onEdit={noop} />)).toContain(">Công thức<");
    expect(renderToString(<CostingTable categories={[]} />)).toContain("Không có món phù hợp");
  });
});

describe("CostingSummaryBar", () => {
  it("counts what still needs a Recipe or a cost", () => {
    const html = renderToString(<CostingSummaryBar summary={{ rows: 3, noRecipe: 1, missingCost: 1, pricedWithoutRecipe: 2 }} />);
    expect(html).toContain("3 món / size");
    expect(html).toContain("1 chưa có công thức");
    expect(html).toContain("1 thiếu giá NL");
    expect(html).toContain("2 topping có phụ thu chưa có công thức");
  });
});

describe("OptionCostingTable", () => {
  const groups = toOptionGroups([
    { modifier_option_id: "pearl", option_name: "Trân châu", group_id: "g1", group_name: "Topping", surcharge_vnd: 5000, has_recipe: false, cost_delta_vnd: 0, complete: true, priced_without_recipe: true },
    { modifier_option_id: "shot", option_name: "Thêm shot", group_id: "g1", group_name: "Topping", surcharge_vnd: 8000, has_recipe: true, cost_delta_vnd: 2400, complete: true, priced_without_recipe: false },
  ]);

  it("lists Options under Topping / Tuỳ chọn with a signed cost delta", () => {
    const html = renderToString(<OptionCostingTable groups={groups} onEdit={noop} />);
    expect(html).toContain("Topping / Tuỳ chọn");
    expect(html).toContain(`+${formatVND(2400)}`);
    expect(html).toContain("Có phụ thu nhưng chưa có công thức");
    expect(html).toContain(">Công thức<");
  });
});

describe("PreparedCostingList", () => {
  it("shows each prepared Ingredient's derived cost, or no cost", () => {
    const html = renderToString(
      <PreparedCostingList
        rows={toPreparedRows([
          { ingredient_id: "b", name: "Cốt cà phê", stock_unit: "ml", cost_per_stock_unit: 0.4 },
          { ingredient_id: "p", name: "Trân châu nấu", stock_unit: "g" },
        ])}
      />,
    );
    expect(html).toContain(`${formatUnitCost(0.4)}/ml`);
    expect(html).toContain("Chưa có giá");
  });
});
