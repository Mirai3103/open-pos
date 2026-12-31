import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import type { GuestTableStatusResponse } from "../lib/api";
import { TableOrdersView } from "./table-orders-view";

const vietqr = {
  bank_bin: "970422",
  bank_short_name: "MB",
  account_number: "0123456789",
  account_name: "QUAN CA PHE",
  transfer_reference: "TT8K2M",
  amount_vnd: 85_000,
};

function render({ open = false, qrRevealed = false, hasQr = true, paidVnd = 0 } = {}) {
  const status: GuestTableStatusResponse = {
    table_name: "Bàn 07",
    feature_enabled: true,
    pending_requests: [],
    recent_rejected_requests: [],
    active_sessions: [
      {
        id: "s1",
        service_number: "SV-1",
        created_at: "2026-12-28T04:00:00Z",
        orders: [
          {
            id: "o1",
            submitted_at: "2026-12-28T04:01:00Z",
            items: [
              {
                id: "i1",
                item_name: "Cà phê sữa",
                size_name: null,
                modifiers: [],
                quantity: 1,
                unit_price_vnd: 85_000,
                total_vnd: 85_000,
                preparation_note: "",
                units: [],
              },
            ],
          },
        ],
        discounts: [],
      },
    ],
    totals: {
      confirmed_total_vnd: 85_000,
      pending_total_vnd: 0,
      discount_vnd: 0,
      paid_vnd: paidVnd,
      unpaid_balance_vnd: 85_000 - paidVnd,
    },
    bill_request: { open, created_at: open ? "2026-12-28T05:00:00Z" : null },
    vietqr: hasQr ? vietqr : null,
  };
  return renderToString(
    <TableOrdersView
      storeName="Quán"
      tableName="Bàn 07"
      status={status}
      requestingBill={false}
      billError={null}
      qrRevealed={qrRevealed}
      onRequestBill={() => {}}
      onGoToMenu={() => {}}
    />,
  );
}

describe("bill request and VietQR as one step", () => {
  it("offers one pay button and keeps the QR hidden before it is tapped", () => {
    const html = render();

    expect(html).toContain("Thanh toán");
    expect(html).toContain("Hiện mã QR và báo nhân viên tới xác nhận");
    expect(html).not.toContain("Lưu mã QR");
  });

  it("shows the QR while the bill request is open", () => {
    const html = render({ open: true });

    expect(html).toContain("Lưu mã QR");
    expect(html).toContain("Đã báo nhân viên tới xác nhận");
  });

  it("keeps the QR after staff acknowledge and lets the guest call again", () => {
    const html = render({ qrRevealed: true });

    expect(html).toContain("Lưu mã QR");
    expect(html).toContain("Gọi lại nhân viên");
  });

  it("only calls staff when no QR is available", () => {
    const html = render({ hasQr: false });

    expect(html).toContain("Gọi nhân viên thanh toán");
    expect(html).not.toContain("Hiện mã QR");
  });

  it("confirms payment instead of calling staff once the bill is fully paid", () => {
    for (const open of [false, true]) {
      const html = render({ open, hasQr: false, paidVnd: 85_000 });

      expect(html).toContain("Đã thanh toán đủ");
      expect(html).not.toContain("Gọi nhân viên thanh toán");
      expect(html).not.toContain("Đã báo nhân viên");
    }
  });

  it("still lets the guest call staff when only part of the bill is paid", () => {
    const html = render({ hasQr: false, paidVnd: 40_000 });

    expect(html).toContain("Gọi nhân viên thanh toán");
    expect(html).not.toContain("Đã thanh toán đủ");
  });
});
