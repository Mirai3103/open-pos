import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import type { GuestTableStatusResponse } from "../lib/api";
import { TableOrdersView } from "./table-orders-view";

describe("TableOrdersView manual discounts and privacy (Spec §6)", () => {
  it("renders manual discounts by fixed names without order_note or reason", () => {
    const secretOrderNote = "SECRET_ORDER_NOTE_GUEST_MUST_NOT_SEE";
    const secretReason = "SECRET_MANUAL_REASON_GUEST_MUST_NOT_SEE";

    const status = {
      table_name: "Bàn 07",
      feature_enabled: true,
      pending_requests: [],
      recent_rejected_requests: [],
      active_sessions: [
        {
          id: "s-manual",
          service_number: "SV-99",
          created_at: "2026-12-28T04:00:00Z",
          order_note: secretOrderNote,
          orders: [
            {
              id: "o1",
              submitted_at: "2026-12-28T04:01:00Z",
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
            { promotion_name: "Giảm giá", amount_vnd: 20_000, reason: secretReason },
            { promotion_name: "Chiết khấu đơn", amount_vnd: 18_000, reason: secretReason },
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
      bill_request: { open: false, created_at: null },
      vietqr: null,
    } as unknown as GuestTableStatusResponse;

    const html = renderToString(
      <TableOrdersView
        storeName="The MAY Coffee"
        tableName="Bàn 07"
        status={status}
        requestingBill={false}
        billError={null}
        qrRevealed={false}
        onRequestBill={() => {}}
        onGoToMenu={() => {}}
      />,
    );

    expect(html).toContain("Giảm giá");
    expect(html).toContain("-20.000đ");
    expect(html).toContain("Chiết khấu đơn");
    expect(html).toContain("-18.000đ");
    expect(html).not.toContain(secretOrderNote);
    expect(html).not.toContain(secretReason);
    expect(html).not.toContain("Giảm giá tay");
  });
});
