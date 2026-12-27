import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import { CompletedSaleDialog } from "./completed-sale-dialog";
import type { SalesCompletedSaleResponse } from "@/api/generated/models";

const sale: SalesCompletedSaleResponse = {
  id: "sale-1",
  service_number: "012",
  completed_at: "2026-09-25T03:04:00Z",
  completed_by_display_name: "Thu Ngan A",
  checks: [
    {
      id: "c1",
      charge_vnd: 47_000,
      effective_received_vnd: 47_000,
      allocations: [
        { id: "a1", name: "Cà phê sữa đá", allocated_quantity: 2, amount_vnd: 47_000 },
      ],
      payments: [{ id: "p1", method: "CASH", cash_tendered_vnd: 50_000, change_due_vnd: 3_000 }],
    },
  ],
  preparation_units: [{ state: "FULFILLED" }, { state: "FULFILLED" }],
};

describe("CompletedSaleDialog", () => {
  it("renders nothing without a sale", () => {
    expect(renderToString(<CompletedSaleDialog sale={null} onDone={() => {}} />)).toBe("");
  });

  it("shows the frozen record of the sale", () => {
    const html = renderToString(<CompletedSaleDialog sale={sale} onDone={() => {}} />);
    expect(html).toContain("Đơn #012 đã hoàn tất");
    expect(html).toContain("Thu Ngan A");
    expect(html).toContain("Cà phê sữa đá");
    expect(html).toContain("47.000");
    expect(html).toContain("50.000");
    expect(html).toContain("3.000");
    expect(html).toContain("2 món đã giao");
    expect(html).toContain("Xong (Enter)");
    expect(html).not.toContain("In lại phiếu thanh toán");
    expect(html).not.toContain("Tạm tính");
    expect(html).not.toContain("Phải trả");
  });

  it("renders item and bill discounts for the spec example (20.000, 18.000, 162.000)", () => {
    const discountedSale: SalesCompletedSaleResponse = {
      ...sale,
      checks: [
        {
          id: "c1",
          base_charge_vnd: 200_000,
          discount_vnd: 38_000,
          charge_vnd: 162_000,
          effective_received_vnd: 162_000,
          allocations: [
            { id: "alloc-coffee", name: "Cà phê sữa", allocated_quantity: 2, amount_vnd: 100_000 },
            { id: "alloc-cake", name: "Bánh", allocated_quantity: 1, amount_vnd: 100_000 },
          ],
          discounts: [
            {
              id: "d-item",
              scope: "ITEM",
              promotion_name: "Cà phê -20%",
              amount_vnd: 20_000,
              allocations: [{ charge_allocation_id: "alloc-coffee", amount_vnd: 20_000 }],
            },
            {
              id: "d-bill",
              scope: "BILL",
              promotion_name: "Bill lớn -10%",
              amount_vnd: 18_000,
              allocations: [
                { charge_allocation_id: "alloc-coffee", amount_vnd: 8_000 },
                { charge_allocation_id: "alloc-cake", amount_vnd: 10_000 },
              ],
            },
          ],
          payments: [
            { id: "p1", method: "CASH", applied_amount_vnd: 162_000, cash_tendered_vnd: 200_000, change_due_vnd: 38_000 },
          ],
        },
      ],
    };

    const html = renderToString(<CompletedSaleDialog sale={discountedSale} onDone={() => {}} />);
    expect(html).toContain("Cà phê -20%");
    expect(html).toContain("-20.000");
    expect(html).toContain("Tạm tính");
    expect(html).toContain("200.000");
    expect(html).toContain("Bill lớn -10%");
    expect(html).toContain("-18.000");
    expect(html).toContain("Phải trả");
    expect(html).toContain("162.000");
    expect(html.indexOf("Cà phê -20%")).toBeLessThan(html.indexOf("Bánh"));
    expect(html.indexOf("Tạm tính")).toBeLessThan(html.indexOf("Bill lớn -10%"));
    expect(html.indexOf("Bill lớn -10%")).toBeLessThan(html.indexOf("Phải trả"));
  });

  it("renders In lại phiếu thanh toán above Xong (Enter) when onPrintReceipt is provided", () => {
    const html = renderToString(
      <CompletedSaleDialog sale={sale} onDone={() => {}} onPrintReceipt={() => {}} />,
    );
    const receiptIdx = html.indexOf("In lại phiếu thanh toán");
    const doneIdx = html.indexOf("Xong (Enter)");
    expect(receiptIdx).toBeGreaterThan(-1);
    expect(doneIdx).toBeGreaterThan(receiptIdx);
  });
});
