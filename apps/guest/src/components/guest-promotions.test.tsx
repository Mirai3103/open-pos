import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import type { GuestTableStatusResponse } from "../lib/api";
import type { CartItem } from "../lib/cart-store";
import { CartView } from "./cart-view";
import { TableOrdersView } from "./table-orders-view";

const cartItem: CartItem = {
  key: "k1",
  menuItemId: "m1",
  itemName: "Cà phê sữa",
  sizeId: null,
  sizeName: null,
  modifierOptionIds: [],
  modifiers: [],
  preparationNote: "",
  unitPriceVnd: 50_000,
  quantity: 2,
};

function statusBase(): GuestTableStatusResponse {
  return {
    table_name: "Bàn 04",
    feature_enabled: true,
    pending_requests: [],
    recent_rejected_requests: [],
    active_sessions: [],
    totals: {
      confirmed_total_vnd: 0,
      pending_total_vnd: 0,
      discount_vnd: 0,
      paid_vnd: 0,
      unpaid_balance_vnd: 0,
    },
    bill_request: { open: false, created_at: null },
    vietqr: null,
  };
}

describe("CartView promotions copy", () => {
  it("labels cart subtotal as Giá trước khuyến mãi", () => {
    const html = renderToString(
      <CartView
        tableName="Bàn 04"
        items={[cartItem]}
        acceptingOrders
        submitting={false}
        submitError={null}
        canEditItem={() => true}
        onBack={() => {}}
        onEditItem={() => {}}
        onUpdateQuantity={() => {}}
        onSubmit={() => {}}
      />,
    );
    expect(html).toContain("Giá trước khuyến mãi");
    expect(html).toContain("100.000đ");
  });
});

describe("TableOrdersView promotions copy", () => {
  it("labels pending rounds as Giá trước khuyến mãi", () => {
    const status: GuestTableStatusResponse = {
      ...statusBase(),
      pending_requests: [
        {
          id: "req-1",
          table_id: "t1",
          client_request_id: "c1",
          state: "PENDING",
          estimated_total_vnd: 70_000,
          created_at: "2026-12-27T04:00:00Z",
          resolved_at: null,
          rejection_reason_code: null,
          rejection_note: null,
          service_session_id: null,
          order_id: null,
          items: [
            {
              id: "ri-1",
              menu_item_id: "m1",
              item_name: "Cà phê sữa",
              size_id: null,
              size_name: null,
              modifier_option_ids: [],
              modifiers: [],
              quantity: 2,
              unit_price_vnd: 35_000,
              line_total_vnd: 70_000,
              preparation_note: "",
            },
          ],
        },
      ],
      totals: {
        confirmed_total_vnd: 0,
        pending_total_vnd: 70_000,
        discount_vnd: 0,
        paid_vnd: 0,
        unpaid_balance_vnd: 0,
      },
    };

    const html = renderToString(
      <TableOrdersView
        storeName="The MAY Coffee"
        tableName="Bàn 04"
        status={status}
        requestingBill={false}
        billError={null}
        qrRevealed={false}
        onRequestBill={() => {}}
        onGoToMenu={() => {}}
      />,
    );
    expect(html).toContain("Giá trước khuyến mãi");
    expect(html).toContain("70.000đ");
    expect(html).not.toContain("Đã bao gồm giảm giá");
  });

  it("shows discount lines and discounted confirmed total once accepted", () => {
    const status: GuestTableStatusResponse = {
      ...statusBase(),
      active_sessions: [
        {
          id: "s1",
          service_number: "SV-01",
          created_at: "2026-12-27T04:00:00Z",
          orders: [
            {
              id: "o1",
              submitted_at: "2026-12-27T04:01:00Z",
              items: [
                {
                  id: "ci-1",
                  item_name: "Cà phê sữa",
                  size_name: null,
                  modifiers: [],
                  quantity: 2,
                  unit_price_vnd: 50_000,
                  total_vnd: 100_000,
                  preparation_note: "",
                  units: [{ id: "u1", unit_number: 1, status: "QUEUED" }],
                },
                {
                  id: "ci-2",
                  item_name: "Bánh",
                  size_name: null,
                  modifiers: [],
                  quantity: 1,
                  unit_price_vnd: 100_000,
                  total_vnd: 100_000,
                  preparation_note: "",
                  units: [{ id: "u2", unit_number: 1, status: "QUEUED" }],
                },
              ],
            },
          ],
          discounts: [
            { promotion_name: "Cà phê -20%", amount_vnd: 20_000 },
            { promotion_name: "Bill lớn -10%", amount_vnd: 18_000 },
          ],
        },
      ],
      totals: {
        confirmed_total_vnd: 162_000,
        pending_total_vnd: 0,
        discount_vnd: 38_000,
        paid_vnd: 0,
        unpaid_balance_vnd: 162_000,
      },
    };

    const html = renderToString(
      <TableOrdersView
        storeName="The MAY Coffee"
        tableName="Bàn 04"
        status={status}
        requestingBill={false}
        billError={null}
        qrRevealed={false}
        onRequestBill={() => {}}
        onGoToMenu={() => {}}
      />,
    );
    expect(html).toContain("Cà phê -20%");
    expect(html).toContain("-20.000đ");
    expect(html).toContain("Bill lớn -10%");
    expect(html).toContain("-18.000đ");
    // 162.000 is already net: the total discount is stated as included, never
    // as something still to subtract.
    expect(html).toContain("Đã bao gồm giảm giá");
    expect(html).toContain("38.000đ");
    expect(html).not.toContain("-38.000đ");
    expect(html).not.toContain("Đã giảm");
    expect(html).toContain("162.000đ");
  });
});
