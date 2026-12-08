import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import { toStockCard } from "../lib/stock-card";
import { StockCardPanel } from "./stock-card-sheet";

const noop = () => {};
const card = toStockCard({
  ingredient_id: "milk",
  name: "Sữa đặc",
  stock_unit: "g",
  units: [{ id: "can", name: "lon", stock_quantity: 380 }],
  opening: 760,
  closing: 1140,
  entries: [
    { at: new Date(2026, 11, 2, 8, 0).toISOString(), kind: "RECEIPT", ref_id: "r1", quantity: 760, voided: false, balance: 1520, note: "chợ", actor_name: "Chị Mai" },
    { at: new Date(2026, 11, 3, 9, 5).toISOString(), kind: "RECEIPT", ref_id: "r2", quantity: 380, voided: true, balance: 1520, note: "nhập nhầm", actor_name: "Chị Mai" },
    { at: new Date(2026, 11, 3, 23, 59).toISOString(), kind: "SALES_DAY", ref_id: "s", quantity: -380, voided: false, balance: 1140 },
  ],
});

describe("StockCardPanel", () => {
  it("shows opening and closing stock and an Điều chỉnh action", () => {
    const html = renderToString(<StockCardPanel card={card} onAdjust={noop} />);
    for (const text of ["Đầu kỳ", "760 g ≈ 2 lon", "Cuối kỳ", "1,14 kg ≈ 3 lon", "Điều chỉnh"]) expect(html).toContain(text);
  });

  it("lists entries with daily sales, and strikes through voided ones", () => {
    const html = renderToString(<StockCardPanel card={card} onAdjust={noop} />);
    for (const text of ["Nhập hàng", "Bán hàng", "+760 g", "-380 g", "chợ", "Chị Mai", "02/12 08:00", "03/12"]) expect(html).toContain(text);
    expect(html).toMatch(/line-through[^>]*>[\s\S]*?Đã hủy: nhập nhầm/);
  });

  it("says when nothing moved", () => {
    expect(renderToString(<StockCardPanel card={{ ...card, rows: [] }} onAdjust={noop} />)).toContain("Không có biến động trong khoảng này.");
  });
});
