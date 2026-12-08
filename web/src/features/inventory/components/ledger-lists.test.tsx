import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import type { InventoryProductionResponse, InventoryReceiptLineResponse, InventoryReceiptResponse } from "@/api/generated/models";
import { formatVND } from "@/lib/utils";
import { ProductionList, ReceiptList } from "./ledger-lists";
import { VoidPanel, productionVoidTarget, receiptVoidTarget } from "./void-dialog";

const noop = () => {};
const milkLine: InventoryReceiptLineResponse = {
  id: "l1",
  ingredient_id: "milk",
  ingredient_name: "Sữa đặc",
  stock_unit: "g",
  quantity: 4,
  ingredient_unit_id: "can",
  ingredient_unit_name: "lon",
  stock_quantity: 1520,
  amount_vnd: 100000,
};
const receipt: InventoryReceiptResponse = {
  id: "r1",
  note: "chợ Bà Chiểu",
  occurred_at: new Date(2026, 11, 5, 9, 30).toISOString(),
  recorded_at: new Date(2026, 11, 6, 8, 0).toISOString(),
  actor_name: "Chị Mai",
  voided: false,
  total_vnd: 120000,
  lines: [
    milkLine,
    { id: "l2", ingredient_id: "sugar", ingredient_name: "Đường", stock_unit: "g", quantity: 1, unit_code: "kg", stock_quantity: 1000, amount_vnd: 20000 },
  ],
};
const voided: InventoryReceiptResponse = {
  ...receipt,
  id: "r2",
  voided: true,
  void_reason: "nhập nhầm",
  total_vnd: undefined,
  lines: [{ ...milkLine, amount_vnd: undefined }],
};
const production: InventoryProductionResponse = {
  id: "p1",
  ingredient_id: "pearl",
  ingredient_name: "Trân châu đen",
  stock_unit: "g",
  batches: 1.5,
  yield_stock_quantity: 1500,
  recorded_at: new Date(2026, 11, 6, 7, 5).toISOString(),
  actor_name: "Bé Na",
  voided: false,
  lines: [{ ingredient_id: "tapioca", ingredient_name: "bột năng", stock_unit: "g", stock_quantity: 300 }],
};

describe("ReceiptList", () => {
  it("shows each receipt with its lines, amounts and a Hủy phiếu action", () => {
    const html = renderToString(<ReceiptList receipts={[receipt]} onVoid={noop} />);
    for (const text of ["chợ Bà Chiểu", "Chị Mai", "2 nguyên liệu", "Sữa đặc", "4 lon", "1,52 kg", "1 kg", formatVND(120000), formatVND(100000), "Hủy phiếu"]) {
      expect(html).toContain(text);
    }
  });

  it("strikes through a voided receipt, shows the reason, and hides amounts the caller cannot see", () => {
    const html = renderToString(<ReceiptList receipts={[voided]} onVoid={noop} />);
    expect(html).toContain("Đã hủy");
    expect(html).toContain("nhập nhầm");
    expect(html).toContain("line-through");
    expect(html).not.toContain("Hủy phiếu");
    expect(html).not.toContain("₫");
  });

  it("shows the empty state", () => {
    expect(renderToString(<ReceiptList receipts={[]} onVoid={noop} />)).toContain("Chưa có phiếu nhập trong khoảng này.");
  });
});

describe("ProductionList", () => {
  it("shows who made what, how many batches, the yield and the inputs", () => {
    const html = renderToString(<ProductionList productions={[production]} onVoid={noop} />);
    for (const text of ["Trân châu đen", "1,5 mẻ", "1,5 kg", "Bé Na", "300 g bột năng", "Hủy"]) expect(html).toContain(text);
  });

  it("shows the empty state", () => {
    expect(renderToString(<ProductionList productions={[]} onVoid={noop} />)).toContain("Chưa có mẻ nấu trong khoảng này.");
  });
});

describe("void", () => {
  it("names what each void touches and when it was dated", () => {
    expect(receiptVoidTarget(receipt)).toEqual({
      kind: "receipt",
      id: "r1",
      title: "Hủy phiếu nhập?",
      ingredientIds: ["milk", "sugar"],
      at: receipt.occurred_at,
    });
    expect(productionVoidTarget(production)).toEqual({
      kind: "production",
      id: "p1",
      title: "Hủy mẻ Trân châu đen?",
      ingredientIds: ["pearl", "tapioca"],
      at: production.recorded_at,
    });
  });

  it("asks for a reason and shows the set-after notice", () => {
    const notice = "Đã chốt tồn sau phiếu này; tồn hiện tại của Sữa đặc không đổi.";
    const html = renderToString(
      <VoidPanel title="Hủy phiếu nhập?" notice={notice} reason="" busy={false} error={null} onChange={noop} onConfirm={noop} onClose={noop} />,
    );
    for (const text of ["Hủy phiếu nhập?", "Lý do hủy", notice]) expect(html).toContain(text);
    expect(html).toMatch(/<button[^>]*disabled=""[^>]*>Xác nhận hủy/);
  });
});
