import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import type { SalesServiceSessionResponse } from "@/api/generated/models";
import { CheckPanel } from "./check-panel";
import { DineInPanel } from "./dine-in-panel";
import { DraftPanel } from "./draft-panel";
import { deriveDineInStatus } from "../lib/dine-in";

const noop = () => {};

const draftSession = {
  id: "s1",
  service_number: "012",
  service_mode: "TAKEAWAY",
  state: "ACTIVE",
  order_note: "Ghi chú mang về",
  draft: { state: "EDITABLE", items: [] },
} as SalesServiceSessionResponse;

const paidDineIn = {
  id: "s2",
  service_number: "013",
  service_mode: "DINE_IN",
  state: "ACTIVE",
  order_note: "Khách đã trả tiền, chờ mang bánh",
  tables: [{ id: "t1", name: "Bàn 01" }],
  checks: [
    {
      id: "c1",
      state: "SETTLED",
      charge_vnd: 50_000,
      balance_vnd: 0,
      total_applied_vnd: 50_000,
      effective_received_vnd: 50_000,
      payments: [{ id: "p1", method: "CASH", applied_amount_vnd: 50_000 }],
      allocations: [
        { id: "a1", name: "Bánh", allocated_quantity: 1, amount_vnd: 50_000, submitted: true },
      ],
    },
  ],
} as SalesServiceSessionResponse;

const paidTakeaway = {
  ...paidDineIn,
  service_mode: "TAKEAWAY",
  tables: [],
} as SalesServiceSessionResponse;

function renderDineIn(session: SalesServiceSessionResponse, isShiftOpen = true) {
  return renderToString(
    <DineInPanel
      session={session}
      status={deriveDineInStatus(session)}
      isShiftOpen={isShiftOpen}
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
      onSaveOrderNote={async () => {}}
    />,
  );
}

function renderCheck(session: SalesServiceSessionResponse, isShiftOpen = true) {
  return renderToString(
    <CheckPanel
      session={session}
      phase="IN_PREPARATION"
      onCollect={noop}
      onSubmit={noop}
      onClose={noop}
      onNextCustomer={noop}
      isSubmitting={false}
      isClosing={false}
      submitError={null}
      isShiftOpen={isShiftOpen}
      onSaveOrderNote={async () => {}}
    />,
  );
}

function renderDraft(session: SalesServiceSessionResponse) {
  return renderToString(
    <DraftPanel
      session={session}
      isShiftOpen
      onEditItem={noop}
      onQuantityChange={noop}
      onRemoveItem={noop}
      onCheckout={noop}
      canCheckout
      onSaveOrderNote={async () => {}}
    />,
  );
}

describe("panel order note visibility", () => {
  it("shows editable order note on takeaway draft, dine-in, and post-payment active sessions", () => {
    const draftHtml = renderDraft(draftSession);
    expect(draftHtml).toContain("Ghi chú đơn");
    expect(draftHtml).toContain("Ghi chú mang về");
    expect(draftHtml).toContain("Sửa");

    const dineInHtml = renderDineIn(paidDineIn);
    expect(dineInHtml).toContain("Ghi chú đơn");
    expect(dineInHtml).toContain("Khách đã trả tiền, chờ mang bánh");
    expect(dineInHtml).not.toMatch(/<button[^>]*aria-label="Sửa ghi chú đơn"[^>]*disabled=""/);

    const checkHtml = renderCheck(paidTakeaway);
    expect(checkHtml).toContain("Ghi chú đơn");
    expect(checkHtml).toContain("Khách đã trả tiền, chờ mang bánh");
    expect(checkHtml).not.toMatch(/<button[^>]*aria-label="Sửa ghi chú đơn"[^>]*disabled=""/);
  });

  it("keeps order_note visible with disabled action when shift is closed", () => {
    const dineInSession = {
      ...paidDineIn,
      id: "s3",
      service_number: "014",
      order_note: "Ghi chú bàn ca trước",
      checks: [
        {
          id: "c1",
          state: "OPEN",
          charge_vnd: 40_000,
          balance_vnd: 40_000,
          allocations: [
            { id: "a1", name: "Trà", allocated_quantity: 1, amount_vnd: 40_000, submitted: true },
          ],
        },
      ],
    } as SalesServiceSessionResponse;

    const dineInHtml = renderDineIn(dineInSession, false);
    expect(dineInHtml).toContain("Ghi chú đơn");
    expect(dineInHtml).toContain("Ghi chú bàn ca trước");
    expect(dineInHtml).toMatch(/<button[^>]*disabled=""[^>]*aria-label="Sửa ghi chú đơn"/);

    const checkSession = {
      ...paidTakeaway,
      id: "s4",
      order_note: "",
    } as SalesServiceSessionResponse;
    const checkHtml = renderCheck(checkSession, false);
    expect(checkHtml).toContain("Ghi chú đơn");
    expect(checkHtml).toMatch(/<button[^>]*disabled=""[^>]*aria-label="Thêm ghi chú đơn"/);
  });
});
