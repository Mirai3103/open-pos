import { describe, expect, it } from "bun:test";
import type { ReactElement } from "react";
import { renderToString } from "react-dom/server";
import type { SalesCheckResponse, SalesServiceSessionResponse } from "@/api/generated/models";
import { SaleDetailContent } from "@/features/history/components/sale-detail-sheet";
import { CheckPanel } from "./check-panel";
import { CompletedSaleDialog } from "./completed-sale-dialog";
import { DineInPanel } from "./dine-in-panel";
import { DiscountLines } from "./discount-lines";
import { summaryDeductions } from "@/lib/discounts";
import { deriveDineInStatus } from "../lib/dine-in";

const noop = () => {};

const discount = (scope: "ITEM" | "BILL", name: string, amount: number) => ({
  id: name,
  scope,
  promotion_name: name,
  amount_vnd: amount,
  allocations: [{ charge_allocation_id: "a1", amount_vnd: amount }],
});

const check = (over: Partial<SalesCheckResponse>): SalesCheckResponse => ({
  id: "c1",
  state: "OPEN",
  payments: [],
  allocations: [{ id: "a1", name: "Cà phê sữa", allocated_quantity: 2, amount_vnd: 200_000, submitted: true }],
  ...over,
});

/** Each bill: what the server stores, and the rows the summary must list. */
const BILLS = [
  {
    name: "locked: 200.000, item -20.000, bill -18.000, cancelled at net 90.000",
    check: check({
      base_charge_vnd: 200_000,
      charge_vnd: 72_000,
      balance_vnd: 72_000,
      discounts: [discount("ITEM", "Cà phê -20%", 20_000), discount("BILL", "Bill lớn -10%", 18_000)],
      charge_adjustments: [{ id: "j1", kind: "CANCELLATION", amount_vnd: 90_000 }],
    }),
    rows: ["Giảm giá món", "Bill lớn -10%", "Hủy món"],
  },
  {
    // Unlocked: the adjustment holds menu price and the discounts were recalculated.
    name: "unlocked: a cancelled unit",
    check: check({
      base_charge_vnd: 150_000,
      charge_vnd: 90_000,
      balance_vnd: 90_000,
      discounts: [discount("BILL", "Bill lớn -10%", 10_000)],
      charge_adjustments: [{ id: "j1", kind: "CANCELLATION", amount_vnd: 50_000 }],
    }),
    rows: ["Bill lớn -10%", "Hủy món"],
  },
  {
    name: "a comped unit beside a withdrawn round, with a zero adjustment",
    check: check({
      base_charge_vnd: 200_000,
      charge_vnd: 110_000,
      balance_vnd: 110_000,
      discounts: [discount("ITEM", "Cà phê -20%", 20_000)],
      charge_adjustments: [
        { id: "j1", kind: "COMP", amount_vnd: 40_000 },
        { id: "j2", kind: "WITHDRAWAL", amount_vnd: 30_000 },
        { id: "j3", kind: "CANCELLATION", amount_vnd: 0 },
      ],
    }),
    rows: ["Giảm giá món", "Miễn tính tiền", "Bỏ đợt chưa gửi bếp"],
  },
];

const session = (c: SalesCheckResponse): SalesServiceSessionResponse => ({
  id: "s1",
  service_number: "012",
  service_mode: "DINE_IN",
  state: "ACTIVE",
  tables: [{ id: "t1", name: "Bàn 1" }],
  checks: [c],
  orders: [],
  preparation_units: [],
});

const SCREENS: Record<string, (c: SalesCheckResponse) => ReactElement> = {
  CheckPanel: (c) => (
    <CheckPanel
      session={session(c)}
      phase="AWAITING_PAYMENT"
      onCollect={noop}
      onSubmit={noop}
      onClose={noop}
      onNextCustomer={noop}
      isSubmitting={false}
      isClosing={false}
      submitError={null}
    />
  ),
  DineInPanel: (c) => (
    <DineInPanel
      session={session(c)}
      status={deriveDineInStatus(session(c))}
      isShiftOpen
      sendError={null}
      isSending={false}
      isClosing={false}
      onEditItem={noop}
      onQuantityChange={noop}
      onRemoveItem={noop}
      onSend={noop}
      onCollect={noop}
      onClose={noop}
      onLeave={noop}
      onChangeTables={noop}
      onMerge={noop}
      mode="DINE_IN"
      onModeChange={noop}
      modeLocked={false}
      onNewOrder={noop}
    />
  ),
  CompletedSaleDialog: (c) => <CompletedSaleDialog sale={{ id: "x", checks: [c] }} onDone={noop} />,
  SaleDetailContent: (c) => <SaleDetailContent sale={{ id: "x", checks: [c] }} canInspectAudit={false} />,
};

/** The amounts between "Tạm tính" and "Phải trả", as the reader sees them. */
function summaryOf(html: string) {
  const text = html.replace(/<!-- -->/g, "");
  const block = text.slice(text.indexOf("Tạm tính"), text.indexOf("Phải trả"));
  const amount = (s: string) => Number(s.replace(/\./g, ""));
  const all = [...block.matchAll(/(-?)([\d.]+)\s*₫/g)];
  const [subtotal, ...rows] = all.map((m) => (m[1] ? -amount(m[2]) : amount(m[2])));
  return { block, subtotal, rows };
}

describe("discounted bill summaries add up", () => {
  for (const [screen, render] of Object.entries(SCREENS)) {
    for (const bill of BILLS) {
      it(`${screen}: ${bill.name}`, () => {
        const { block, subtotal, rows } = summaryOf(renderToString(render(bill.check)));
        expect(subtotal).toBe(bill.check.base_charge_vnd!);
        expect(subtotal + rows.reduce((sum, row) => sum + row, 0)).toBe(bill.check.charge_vnd!);
        for (const label of bill.rows) expect(block).toContain(label);
        expect(rows).toHaveLength(bill.rows.length);
      });
    }
  }
});

describe("discount line colours", () => {
  /** The class list of the row that carries `label`. */
  const rowClass = (html: string, label: string) =>
    new RegExp(`<div class="([^"]*)"><span class="truncate">${label}</span>`).exec(html)?.[1] ?? "";

  it("paints promotions green and Charge Adjustments neutral", () => {
    const html = renderToString(
      <DiscountLines
        lines={summaryDeductions([
          check({
            discounts: [discount("ITEM", "Cà phê -20%", 20_000), discount("BILL", "Bill lớn -10%", 18_000)],
            charge_adjustments: [
              { id: "j1", kind: "CANCELLATION", amount_vnd: 30_000 },
              { id: "j2", kind: "COMP", amount_vnd: 20_000 },
              { id: "j3", kind: "WITHDRAWAL", amount_vnd: 10_000 },
            ],
          }),
        ])}
      />,
    );
    for (const promotion of ["Giảm giá món", "Bill lớn -10%"]) {
      expect(rowClass(html, promotion)).toContain("text-success");
    }
    for (const adjustment of ["Hủy món", "Miễn tính tiền", "Bỏ đợt chưa gửi bếp"]) {
      expect(rowClass(html, adjustment)).toContain("text-muted-foreground");
      expect(rowClass(html, adjustment)).not.toContain("text-success");
    }
  });
});
