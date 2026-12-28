import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import type { SalesServiceSessionResponse } from "@/api/generated/models";
import { buildPendingOrderCards } from "../lib/line-items";
import { PendingOrderCard } from "./pending-order-card";

function makeSession(
  overrides: Partial<SalesServiceSessionResponse> = {},
): SalesServiceSessionResponse {
  return {
    id: "sess-note-1",
    service_number: "042",
    service_mode: "DINE_IN",
    state: "ACTIVE",
    created_at: "2026-12-28T03:00:00Z",
    tables: [{ id: "t-1", name: "Bàn 3" }],
    checks: [
      {
        id: "chk-1",
        state: "OPEN",
        charge_vnd: 45_000,
        balance_vnd: 45_000,
        allocations: [
          {
            id: "alloc-1",
            name: "Cà phê sữa",
            allocated_quantity: 1,
            submitted: true,
            withdrawn: false,
          },
        ],
      },
    ],
    orders: [{ id: "ord-1", submitted_at: "2026-12-28T03:01:00Z", items: [{ id: "oi-1" }] }],
    preparation_units: [
      { id: "u-1", order_item_id: "oi-1", state: "QUEUED", item_name: "Cà phê sữa" },
    ],
    ...overrides,
  };
}

const noop = () => {};

describe("PendingOrderCard", () => {
  it("renders order_note when present on the session", () => {
    const [card] = buildPendingOrderCards([
      makeSession({ order_note: "Khách cần xuất nước trước bánh" }),
    ]);
    const html = renderToString(
      <PendingOrderCard
        card={card!}
        kdsEnabled
        nowMs={Date.parse("2026-12-28T03:05:00Z")}
        onFulfillUnits={noop}
        onCloseSession={noop}
        onOpenPos={noop}
      />,
    );
    expect(html).toContain("Ghi chú đơn");
    expect(html).toContain("Khách cần xuất nước trước bánh");
  });

  it("omits the order note row when order_note is blank or absent", () => {
    const [card] = buildPendingOrderCards([makeSession({ order_note: "   " })]);
    const html = renderToString(
      <PendingOrderCard
        card={card!}
        kdsEnabled
        nowMs={Date.parse("2026-12-28T03:05:00Z")}
        onFulfillUnits={noop}
        onCloseSession={noop}
        onOpenPos={noop}
      />,
    );
    expect(html).not.toContain("Ghi chú đơn");
  });
});
