import { describe, expect, it } from "bun:test";
import { STOCK_VIEWS, STOCK_VIEW_LABEL, parseStockView } from "./stock-view";

describe("stock view", () => {
  it("names the three segments as the spec does", () => {
    expect(STOCK_VIEWS.map((v) => STOCK_VIEW_LABEL[v])).toEqual(["Tồn kho", "Phiếu nhập", "Mẻ nấu"]);
  });

  it("falls back to Tồn kho for anything unknown", () => {
    expect(parseStockView("receipts")).toBe("receipts");
    expect(parseStockView("productions")).toBe("productions");
    expect(parseStockView("nope")).toBe("stock");
    expect(parseStockView(undefined)).toBe("stock");
  });
});
