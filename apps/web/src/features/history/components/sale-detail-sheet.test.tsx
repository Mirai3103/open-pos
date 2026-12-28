import { describe, expect, it } from "bun:test";
import { isValidElement } from "react";
import { renderToString } from "react-dom/server";
import type { SalesCompletedSaleResponse } from "@/api/generated/models";
import { formatVND } from "@/lib/utils";
import { SaleDetailContent, SaleDetailSheet } from "./sale-detail-sheet";

const SALE: SalesCompletedSaleResponse = {
  id: "sale-1",
  service_session_id: "session-1",
  service_number: "K7Q2M9",
  service_mode: "DINE_IN",
  table_names: ["Bàn 02", "Bàn 05"],
  completed_at: "2026-12-13T09:45:00Z",
  completed_by_display_name: "Lan",
  checks: [
    {
      id: "check-1",
      charge_vnd: 65_000,
      effective_received_vnd: 65_000,
      allocations: [
        {
          id: "alloc-1",
          name: "Cà phê sữa đá",
          size_name: "L",
          allocated_quantity: 2,
          amount_vnd: 55_000,
          preparation_note: "Không ống hút",
          modifiers: [
            { group_id: "g1", group_name: "Đường", option_id: "o1", option_name: "Ít đường" },
            { group_id: "g2", group_name: "Đá", option_id: "o2", option_name: "Ít đá" },
          ],
        },
        { id: "alloc-2", name: "Bánh mì", allocated_quantity: 1, amount_vnd: 10_000 },
        {
          id: "alloc-withdrawn",
          name: "Trà sữa đã huỷ",
          allocated_quantity: 1,
          amount_vnd: 30_000,
          withdrawn: true,
        },
      ],
      payments: [
        {
          id: "p1",
          method: "CASH",
          applied_amount_vnd: 40_000,
          cash_tendered_vnd: 50_000,
          change_due_vnd: 10_000,
        },
        {
          id: "p2",
          method: "MANUAL_QR",
          applied_amount_vnd: 25_000,
          transaction_reference: "FT2401",
          void: {
            id: "void-1",
            amount_vnd: 25_000,
            reason: "WRONG_METHOD",
            occurred_at: "2026-12-13T09:46:00Z",
          },
        },
      ],
      refunds: [],
      charge_adjustments: [{ id: "adj-1", kind: "COMP", amount_vnd: 18_000 }],
    },
    {
      id: "check-2",
      charge_vnd: 44_000,
      allocations: [
        { id: "alloc-3", name: "Trà đào", size_name: "M", allocated_quantity: 1, amount_vnd: 44_000 },
      ],
      payments: [
        { id: "p3", method: "MANUAL_QR", applied_amount_vnd: 44_000, transaction_reference: "FT2402" },
      ],
      refunds: [
        {
          id: "refund-1",
          amount_vnd: 14_000,
          method: "CASH",
          reason: "CAFE_ERROR",
          state: "COMPLETED",
          completion: {
            id: "refund-completion-1",
            completed_at: "2026-12-13T10:05:00Z",
            transaction_reference: "RF2401",
          },
        },
      ],
    },
  ],
  post_sale_corrections: [
    {
      comp: {
        id: "comp-1",
        amount_vnd: 20_000,
        reason: "SERVICE_RECOVERY",
        note: "Tặng bánh",
      },
      refunds: [
        {
          id: "post-sale-refund-1",
          amount_vnd: 15_000,
          method: "MANUAL_QR",
          state: "COMPLETED",
          completion: {
            id: "post-sale-refund-completion-1",
            completed_at: "2026-12-13T10:20:00Z",
            transaction_reference: "RF2402",
          },
        },
      ],
      outstanding_refund_vnd: 5_000,
    },
  ],
  preparation_units: [
    { id: "unit-1", item_name: "Cà phê sữa đá", state: "FULFILLED" },
    { id: "unit-2", item_name: "Trà đào", state: "FULFILLED" },
  ],
  preparation_history: [
    {
      id: "transition-1",
      preparation_unit_id: "unit-1",
      prior_state: "READY",
      resulting_state: "FULFILLED",
      occurred_at: "2026-12-13T09:40:00Z",
    },
    {
      id: "transition-2",
      preparation_unit_id: "unit-2",
      prior_state: "READY",
      resulting_state: "FULFILLED",
      occurred_at: "2026-12-13T09:42:00Z",
    },
  ],
};

type Props = Record<string, unknown> & { children?: unknown };

/** Depth-first search of a hook-free component's own element tree. */
function findElement(node: unknown, match: (props: Props) => boolean): { props: Props } {
  const found = (function walk(current: unknown): { props: Props } | undefined {
    if (Array.isArray(current)) {
      for (const child of current) {
        const hit = walk(child);
        if (hit) return hit;
      }
      return undefined;
    }
    if (!isValidElement(current)) return undefined;
    const element = current as { props: Props };
    if (match(element.props)) return element;
    return walk(element.props.children);
  })(node);
  if (!found) throw new Error("element not found");
  return found;
}

function render(canInspectAudit = true) {
  return renderToString(<SaleDetailContent sale={SALE} canInspectAudit={canInspectAudit} />);
}

describe("SaleDetailContent", () => {
  it("renders the header: number, tables, local time and cashier", () => {
    const html = render();
    expect(html).toContain("K7Q2M9");
    expect(html).toContain("Bàn 02");
    expect(html).toContain("Bàn 05");
    // 09:45 UTC is 16:45 in Asia/Ho_Chi_Minh.
    expect(html).toContain("16:45");
    expect(html).toContain("Lan");
  });

  it("renders Mang về for a takeaway sale instead of tables", () => {
    const html = renderToString(
      <SaleDetailContent sale={{ ...SALE, service_mode: "TAKEAWAY" }} canInspectAudit={false} />,
    );
    expect(html).toContain("Mang về");
    expect(html).not.toContain("Bàn 02");
  });

  it("says Tại chỗ for a dine-in sale that never had a table", () => {
    const html = renderToString(
      <SaleDetailContent sale={{ ...SALE, table_names: [] }} canInspectAudit={false} />,
    );
    expect(html).toContain("Tại chỗ");
  });

  it("renders every item with size, quantity, modifiers, note and line amount", () => {
    const html = render();
    expect(html).toContain("Cà phê sữa đá");
    expect(html).toContain("Bánh mì");
    expect(html).toContain("Trà đào");
    expect(html).toContain("L");
    expect(html).toContain("M");
    expect(html).toContain("2×");
    expect(html).toContain("Đường");
    expect(html).toContain("Ít đường");
    expect(html).toContain("Đá");
    expect(html).toContain("Ít đá");
    expect(html).toContain("Không ống hút");
    expect(html).toContain(formatVND(55_000));
    expect(html).toContain(formatVND(44_000));
  });

  it("never renders a withdrawn allocation as a sold item", () => {
    const html = render();
    expect(html).not.toContain("Trà sữa đã huỷ");
    expect(html).not.toContain(formatVND(30_000));
  });

  it("renders each Check's charge", () => {
    const html = render();
    expect(html).toContain(`Thu ${formatVND(65_000)}`);
    expect(html).toContain(`Thu ${formatVND(44_000)}`);
  });

  it("renders payments with method and transaction reference", () => {
    const html = render();
    expect(html).toContain("Tiền mặt");
    expect(html).toContain("VietQR");
    expect(html).toContain("FT2401");
    expect(html).toContain("FT2402");
    expect(html).toContain(formatVND(40_000));
  });

  it("strikes through a voided payment and shows the void fact", () => {
    const html = render();
    expect(html).toMatch(/line-through[^>]*>[\s\S]*?VietQR/);
    expect(html).toContain("Đã huỷ · Sai phương thức");
    expect(html).not.toContain("WRONG_METHOD");
  });

  it("renders refunds with amount, method and completion state", () => {
    const html = render();
    expect(html).toContain("Hoàn tiền");
    expect(html).toContain(formatVND(14_000));
    expect(html).toContain("RF2401");
    expect(html).toContain("RF2402");
    expect(html).toContain(formatVND(15_000));
    expect(html).toContain("Đã hoàn · Lỗi của quán");
    expect(html).not.toContain("CAFE_ERROR");
  });

  it("renders the live-Check comp and the post-sale comp as distinct lines", () => {
    const html = render();
    // The live Check comp has no reason and a unique amount.
    expect(html).toMatch(/Miễn phí<\/span>[\s\S]{0,200}?18\.000/);
    // The post-sale comp keeps its reason and note.
    expect(html).toMatch(/Miễn phí sau bán[\s\S]{0,300}?20\.000/);
    expect(html).toContain("Bù đắp phục vụ");
    expect(html).not.toContain("SERVICE_RECOVERY");
    expect(html).toContain("Tặng bánh");
    expect(html).toMatch(/Còn phải hoàn[\s\S]*?5\.000/);
  });

  it("renders the preparation timeline with local times and resulting states", () => {
    const html = render();
    expect(html).toContain("Chuẩn bị");
    expect(html).toContain("Đã giao");
    // 09:40 and 09:42 UTC are 16:40 and 16:42 in Asia/Ho_Chi_Minh.
    expect(html).toContain("16:40");
    expect(html).toContain("16:42");
    expect(html).toContain("Cà phê sữa đá");
    expect(html).toContain("Trà đào");
  });

  it("shows the audit link only when the viewer can inspect audit", () => {
    const html = render(true);
    expect(html).toContain("Xem nhật ký của đơn này");
    expect(html).toContain('href="/history/audit?session=session-1&amp;number=K7Q2M9"');

    const withoutAudit = render(false);
    expect(withoutAudit).not.toContain("Xem nhật ký của đơn này");
    expect(withoutAudit).not.toContain("/history/audit?session=");
  });

  it("opens the audit link in-app instead of reloading the page", () => {
    const opened: [string, string][] = [];
    const tree = SaleDetailContent({
      sale: SALE,
      canInspectAudit: true,
      onOpenAudit: (session, number) => opened.push([session, number]),
    });
    const link = findElement(tree, (props) => typeof props.href === "string" && props.href.startsWith("/history/audit"));
    let prevented = false;
    (link.props.onClick as (event: { preventDefault: () => void }) => void)({
      preventDefault: () => {
        prevented = true;
      },
    });
    expect(prevented).toBe(true);
    expect(opened).toEqual([["session-1", "K7Q2M9"]]);
  });

  it("renders 'In lại phiếu thanh toán' for both Cashier and Manager when onPrintReceipt is provided and invokes it with the sale", () => {
    for (const canInspectAudit of [false, true]) {
      const printed: SalesCompletedSaleResponse[] = [];
      const onPrintReceipt = (target: SalesCompletedSaleResponse) => {
        printed.push(target);
      };

      const html = renderToString(
        <SaleDetailContent
          sale={SALE}
          canInspectAudit={canInspectAudit}
          onPrintReceipt={onPrintReceipt}
        />,
      );
      expect(html).toContain("In lại phiếu thanh toán");

      const tree = SaleDetailContent({
        sale: SALE,
        canInspectAudit,
        onPrintReceipt,
      });
      const button = findElement(
        tree,
        (props) =>
          props.type === "button" &&
          Array.isArray(props.children) &&
          props.children.includes("In lại phiếu thanh toán"),
      );
      (button.props.onClick as () => void)();
      expect(printed).toEqual([SALE]);
    }
  });

  it("omits 'In lại phiếu thanh toán' when onPrintReceipt is not provided", () => {
    expect(render(false)).not.toContain("In lại phiếu thanh toán");
    expect(render(true)).not.toContain("In lại phiếu thanh toán");
  });
});

describe("SaleDetailSheet", () => {
  it("renders nothing without a sale id", () => {
    expect(renderToString(<SaleDetailSheet saleId={undefined} onClose={() => {}} canInspectAudit />)).toBe("");
  });
});

describe("SaleDetailContent promotions and zero-value adjustments", () => {
  it("renders item and bill discounts for the spec example (20.000, 18.000, 162.000)", () => {
    const discountedSale: SalesCompletedSaleResponse = {
      id: "sale-spec",
      service_session_id: "session-spec",
      service_number: "SPEC01",
      service_mode: "TAKEAWAY",
      completed_at: "2026-12-27T04:00:00Z",
      checks: [
        {
          id: "check-spec",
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

    const html = renderToString(<SaleDetailContent sale={discountedSale} canInspectAudit={false} />);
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

  it("omits Tạm tính and Phải trả on undiscounted sales", () => {
    const html = render(false);
    expect(html).not.toContain("Tạm tính");
    expect(html).not.toContain("Phải trả");
  });

  it("displays 0 VND live and post-sale adjustments without dropping them", () => {
    const zeroAdjSale: SalesCompletedSaleResponse = {
      id: "sale-zero-adj",
      service_number: "Z01",
      service_mode: "TAKEAWAY",
      checks: [
        {
          id: "c1",
          charge_vnd: 0,
          allocations: [{ id: "a1", name: "Cà phê", allocated_quantity: 1, amount_vnd: 30_000 }],
          charge_adjustments: [{ id: "adj-zero", kind: "COMP", amount_vnd: 0 }],
        },
      ],
      post_sale_corrections: [
        {
          comp: { id: "comp-zero", amount_vnd: 0, reason: "CAFE_ERROR", note: "Đã giảm 100%" },
          outstanding_refund_vnd: 0,
        },
      ],
    };

    const html = renderToString(<SaleDetailContent sale={zeroAdjSale} canInspectAudit={false} />);
    expect(html).toMatch(/Miễn phí<\/span>[\s\S]{0,200}?0\s*₫/);
    expect(html).toMatch(/Miễn phí sau bán[\s\S]{0,300}?0\s*₫/);
    expect(html).not.toContain("Còn phải hoàn");
  });
});

describe("SaleDetailContent shows each comp once", () => {
  const saleWithComp = (compVnd: number, discounted: boolean): SalesCompletedSaleResponse => {
    const discountVnd = discounted ? 20_000 : 0;
    return {
      id: "sale-comp",
      service_number: "C01",
      service_mode: "TAKEAWAY",
      checks: [
        {
          id: "c1",
          base_charge_vnd: 100_000,
          discount_vnd: discountVnd,
          charge_vnd: 100_000 - discountVnd - compVnd,
          allocations: [{ id: "a1", name: "Cà phê", allocated_quantity: 2, amount_vnd: 100_000 }],
          discounts: discounted
            ? [{ id: "d1", scope: "BILL", promotion_name: "Giảm 20k", amount_vnd: discountVnd }]
            : [],
          charge_adjustments: [{ id: "j1", kind: "COMP", amount_vnd: compVnd }],
        },
      ],
    };
  };
  const html = (compVnd: number, discounted: boolean) =>
    renderToString(<SaleDetailContent sale={saleWithComp(compVnd, discounted)} canInspectAudit={false} />);
  const compCard = /Miễn phí<\/span>/;

  it("lists a comp on a discounted Check in the summary only", () => {
    const out = html(33_000, true);
    expect(out).toContain("Miễn tính tiền");
    expect(out.split(formatVND(33_000))).toHaveLength(2);
    expect(out).not.toMatch(compCard);
  });

  it("keeps the comp card on an undiscounted Check", () => {
    const out = html(33_000, false);
    expect(out).toMatch(compCard);
    expect(out.split(formatVND(33_000))).toHaveLength(2);
  });

  it("keeps the card of a 0 ₫ comp on a discounted Check", () => {
    const out = html(0, true);
    expect(out).not.toContain("Miễn tính tiền");
    expect(out).toMatch(compCard);
  });
});

describe("SaleDetailContent order note", () => {
  it("renders order_note when present on the completed sale", () => {
    const html = renderToString(
      <SaleDetailContent
        sale={{ ...SALE, order_note: "Khách hẹn quay lại lấy hóa đơn" }}
        canInspectAudit={false}
      />,
    );
    expect(html).toContain("Ghi chú đơn");
    expect(html).toContain("Khách hẹn quay lại lấy hóa đơn");
  });

  it("omits Ghi chú đơn when order_note is blank or absent", () => {
    const html = renderToString(
      <SaleDetailContent sale={{ ...SALE, order_note: "   " }} canInspectAudit={false} />,
    );
    expect(html).not.toContain("Ghi chú đơn");
  });
});
