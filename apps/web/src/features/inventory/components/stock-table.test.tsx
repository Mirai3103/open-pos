import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import { formatVND } from "@/lib/utils";
import { toStockSnapshot } from "../lib/stock";
import { FeatureGapBanner, StockSummary, StockTable } from "./stock-table";

const noop = () => {};
const now = new Date(2026, 11, 6, 15, 0);
const { items } = toStockSnapshot({
  rows: [
    {
      ingredient_id: "milk",
      name: "Sữa đặc",
      kind: "RAW",
      stock_unit: "g",
      quantity: 1520,
      last_movement_at: new Date(2026, 11, 6, 9, 12).toISOString(),
      units: [{ id: "can", name: "lon", stock_quantity: 380 }],
      value_vnd: 100000,
    },
    { ingredient_id: "pearl", name: "Trân châu đen", kind: "PREPARED", stock_unit: "g", quantity: -300, negative: true, units: [] },
    { ingredient_id: "sugar", name: "Đường", kind: "RAW", stock_unit: "g", units: [] },
  ],
});

describe("StockTable", () => {
  const props = { items, now, showValue: false, onOpen: noop, onOpening: noop };

  it("shows each Ingredient's stock in a readable unit, with when it last moved", () => {
    const html = renderToString(<StockTable {...props} />);
    for (const text of ["Sữa đặc", "Thô", "Bán thành phẩm", "1,52 kg", "≈ 4 lon", "hôm nay 09:12", "Thẻ kho"]) expect(html).toContain(text);
  });

  it("marks negative stock in the error colour", () => {
    const html = renderToString(<StockTable {...props} />);
    expect(html).toContain("-300 g");
    expect(html).toContain("Tồn âm");
    expect(html).toMatch(/text-destructive[^"]*"[^>]*>-300 g/);
  });

  it("offers Nhập số dư for an Ingredient with no stock yet", () => {
    const html = renderToString(<StockTable {...props} />);
    expect(html).toContain("Chưa có số dư đầu kỳ");
    expect(html).toContain("Nhập số dư");
  });

  it("shows the value column only with costs", () => {
    expect(renderToString(<StockTable {...props} />)).not.toContain("Giá trị");
    const html = renderToString(<StockTable {...props} showValue />);
    expect(html).toContain("Giá trị");
    expect(html).toContain(formatVND(100000));
  });

  it("shows the empty state", () => {
    expect(renderToString(<StockTable {...props} items={[]} />)).toContain("Chưa có nguyên liệu phù hợp");
  });
});

describe("StockSummary and FeatureGapBanner", () => {
  it("states the total value only when it is known", () => {
    expect(renderToString(<StockSummary totalValueVnd={null} />)).toBe("");
    const html = renderToString(<StockSummary totalValueVnd={2345000} />);
    expect(html).toContain("Giá trị tồn kho:");
    expect(html).toContain(formatVND(2345000));
    expect(html).toContain("(chỉ tính NL có giá)");
  });

  it("warns that stock may be overstated after the feature was off", () => {
    expect(renderToString(<FeatureGapBanner />)).toContain("Kho từng bị tắt; tồn kho có thể cao hơn thực tế.");
  });
});
