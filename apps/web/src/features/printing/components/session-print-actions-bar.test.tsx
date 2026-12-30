import { describe, expect, it } from "bun:test";
import { isValidElement, type ReactElement, type ReactNode } from "react";
import { renderToString } from "react-dom/server";
import type { SalesServiceSessionResponse } from "@/api/generated/models";
import { PrintActionMenu } from "./print-action-menu";
import { SessionPrintActionsBar } from "./session-print-actions-bar";
import type { SessionPrintHandle } from "../pos-print";
import type { PosPhase } from "@/features/pos/lib/phase";

function makeSession(
  overrides: Partial<SalesServiceSessionResponse> = {},
): SalesServiceSessionResponse {
  return {
    id: "sess-1",
    service_number: "042",
    service_mode: "TAKEAWAY",
    state: "ACTIVE",
    tables: [],
    checks: [],
    orders: [{ id: "o1", submitted_at: "2026-12-27T09:15:00Z", items: [] }],
    preparation_units: [],
    ...overrides,
  };
}

function makeHandle(overrides: Partial<SessionPrintHandle> = {}) {
  const calls: Array<{ method: string; args: unknown[] }> = [];
  const handle: SessionPrintHandle = {
    canPrintKitchen: true,
    canPrintLabels: true,
    splitByStation: false,
    stationOrder: [],
    printOrderKitchenTickets: (session, orderId, opts) => {
      calls.push({ method: "printOrderKitchenTickets", args: [session, orderId, opts] });
      return Promise.resolve({ printed: true, count: 1 });
    },
    printOrderCupLabels: (session, orderId) => {
      calls.push({ method: "printOrderCupLabels", args: [session, orderId] });
      return Promise.resolve({ printed: true, count: 1 });
    },
    printPreCheck: (session, opts) => {
      calls.push({ method: "printPreCheck", args: [session, opts] });
      return Promise.resolve({ printed: true, count: 1 });
    },
    printSessionReceipt: (session, opts) => {
      calls.push({ method: "printSessionReceipt", args: [session, opts] });
      return Promise.resolve({ printed: true, count: 1 });
    },
    ...overrides,
  };
  return { handle, calls };
}

function collectByType(
  node: ReactNode,
  predicate: (element: ReactElement<Record<string, unknown>>) => boolean,
  out: ReactElement<Record<string, unknown>>[] = [],
): ReactElement<Record<string, unknown>>[] {
  if (Array.isArray(node)) {
    for (const child of node) collectByType(child, predicate, out);
    return out;
  }
  if (!isValidElement(node)) return out;
  const element = node as ReactElement<Record<string, unknown>>;
  if (predicate(element)) out.push(element);
  collectByType(element.props.children as ReactNode, predicate, out);
  return out;
}

function findButtonByText(tree: ReactNode, text: string): ReactElement<{ onClick?: () => void }> {
  const matches = collectByType(
    tree,
    (el) =>
      el.type === "button" &&
      collectByType(el.props.children as ReactNode, () => false).length === 0 &&
      JSON.stringify(el.props.children ?? "").includes(text),
  );
  const button = matches[0] as unknown as ReactElement<{ onClick?: () => void }> | undefined;
  if (!button) throw new Error(`Button not found: ${text}`);
  return button;
}

function renderBar(
  props: Partial<Parameters<typeof SessionPrintActionsBar>[0]> & {
    session: SalesServiceSessionResponse | null | undefined;
    phase: PosPhase;
    print: SessionPrintHandle;
  },
) {
  return renderToString(<SessionPrintActionsBar {...props} />);
}

describe("SessionPrintActionsBar", () => {
  it("renders nothing when the derivation reports no actions", () => {
    const { handle } = makeHandle();
    expect(
      renderBar({
        session: makeSession({ orders: [] }),
        phase: "DRAFTING",
        print: handle,
      }),
    ).toBe("");
    expect(
      renderBar({
        session: makeSession({
          orders: [],
          checks: [{ id: "c1", state: "OPEN", balance_vnd: 0 }],
        }),
        phase: "AWAITING_PAYMENT",
        print: handle,
      }),
    ).toBe("");
    expect(
      renderBar({
        session: null,
        phase: "NO_SESSION",
        print: handle,
      }),
    ).toBe("");
  });

  it("renders In tạm tính only for a collectible open check and calls printPreCheck", () => {
    const session = makeSession({
      orders: [],
      checks: [{ id: "c1", state: "OPEN", balance_vnd: 45_000, created_at: "2026-12-27T09:00:00Z" }],
    });
    const { handle, calls } = makeHandle();
    const html = renderBar({ session, phase: "AWAITING_PAYMENT", print: handle });
    expect(html).toContain("In tạm tính");

    const withDraft = makeSession({
      ...session,
      draft: { state: "EDITABLE", items: [{ id: "i1", quantity: 1 }] },
    });
    expect(renderBar({ session: withDraft, phase: "AWAITING_PAYMENT", print: handle })).not.toContain(
      "In tạm tính",
    );

    const multiOpen = makeSession({
      orders: [],
      checks: [
        { id: "c1", state: "OPEN", balance_vnd: 20_000 },
        { id: "c2", state: "OPEN", balance_vnd: 30_000 },
      ],
    });
    expect(renderBar({ session: multiOpen, phase: "AWAITING_PAYMENT", print: handle })).not.toContain(
      "In tạm tính",
    );

    const tree = SessionPrintActionsBar({ session, phase: "AWAITING_PAYMENT", print: handle });
    findButtonByText(tree, "In tạm tính").props.onClick?.();
    expect(calls).toEqual([{ method: "printPreCheck", args: [session, undefined] }]);
  });

  it("renders receipt reprint only for eligible settled checks and respects labels/isReprint", () => {
    const settled = makeSession({
      orders: [],
      checks: [{ id: "c1", state: "SETTLED", balance_vnd: 0, payments: [] }],
    });
    const { handle, calls } = makeHandle();
    const html = renderBar({ session: settled, phase: "READY_TO_CLOSE", print: handle });
    expect(html).toContain("In lại phiếu thanh toán");

    const zeroUnsettled = makeSession({
      orders: [],
      checks: [{ id: "c1", state: "OPEN", balance_vnd: 0, payments: [] }],
    });
    expect(
      renderBar({ session: zeroUnsettled, phase: "READY_TO_CLOSE", print: handle }),
    ).not.toContain("In lại phiếu thanh toán");

    const paid = makeSession({
      orders: [],
      checks: [
        {
          id: "c1",
          state: "OPEN",
          balance_vnd: 0,
          payments: [{ id: "p1", method: "CASH", applied_amount_vnd: 30_000 }],
        },
      ],
    });
    const comp = makeSession({
      orders: [],
      checks: [
        {
          id: "c1",
          state: "OPEN",
          balance_vnd: 0,
          charge_adjustments: [{ id: "adj1", kind: "COMP", amount_vnd: 30_000 }],
        },
      ],
    });
    expect(renderBar({ session: paid, phase: "IN_PREPARATION", print: handle })).toContain(
      "In lại phiếu thanh toán",
    );
    expect(renderBar({ session: comp, phase: "IN_PREPARATION", print: handle })).toContain(
      "In lại phiếu thanh toán",
    );

    const tree = SessionPrintActionsBar({
      session: settled,
      phase: "READY_TO_CLOSE",
      print: handle,
      receiptLabel: "In lại hóa đơn",
    });
    findButtonByText(tree, "In lại hóa đơn").props.onClick?.();
    expect(calls).toEqual([
      { method: "printSessionReceipt", args: [settled, { isReprint: true }] },
    ]);

    const firstPrintTree = SessionPrintActionsBar({
      session: settled,
      phase: "READY_TO_CLOSE",
      print: handle,
      receiptPrinted: false,
    });
    const firstPrintHtml = renderToString(firstPrintTree);
    expect(firstPrintHtml).toContain("In phiếu thanh toán");
    findButtonByText(firstPrintTree, "In phiếu thanh toán").props.onClick?.();
    expect(calls.at(-1)).toEqual({
      method: "printSessionReceipt",
      args: [settled, { isReprint: false }],
    });
  });

  it("renders per-order kitchen picker and label reprint wired to the handle", () => {
    const session = makeSession({
      orders: [
        { id: "o1", submitted_at: "2026-12-27T09:15:00Z", items: [] },
        { id: "o2", submitted_at: "2026-12-27T09:25:00Z", items: [] },
      ],
      preparation_units: [
        {
          id: "u1",
          order_item_id: "oi1",
          item_name: "Cà phê",
          station_name: "Quầy Cà phê",
          skip_kitchen_ticket: false,
          print_label: true,
          state: "QUEUED",
        },
      ],
    });
    const { handle, calls } = makeHandle({ splitByStation: true, stationOrder: ["Quầy Cà phê"] });
    const tree = SessionPrintActionsBar({ session, phase: "IN_PREPARATION", print: handle });
    const html = renderToString(tree);
    expect(html).toContain("In lại phiếu bếp");
    expect(html).toContain("In lại tem");
    expect(html).toContain("Lượt 1");
    expect(html).toContain("Lượt 2");
    expect(html).not.toContain("Chọn quầy");

    const menus = collectByType(tree, (el) => el.type === PrintActionMenu);
    expect(menus).toHaveLength(2);
    (menus[0]!.props.onPrint as (filter: string | null) => void)("Quầy Cà phê");
    expect(calls.at(-1)).toEqual({
      method: "printOrderKitchenTickets",
      args: [session, "o1", { isReprint: true, stationFilter: "Quầy Cà phê" }],
    });

    findButtonByText(tree, "In lại tem").props.onClick?.();
    expect(calls.at(-1)).toEqual({
      method: "printOrderCupLabels",
      args: [session, "o1"],
    });

    const kitchenOff = makeHandle({ canPrintKitchen: false, canPrintLabels: true });
    const kitchenOffHtml = renderBar({
      session,
      phase: "IN_PREPARATION",
      print: kitchenOff.handle,
    });
    expect(kitchenOffHtml).not.toContain("In lại phiếu bếp");
    expect(kitchenOffHtml).toContain("In lại tem");

    const labelsOff = makeHandle({ canPrintKitchen: true, canPrintLabels: false });
    const labelsOffHtml = renderBar({
      session,
      phase: "IN_PREPARATION",
      print: labelsOff.handle,
    });
    expect(labelsOffHtml).toContain("In lại phiếu bếp");
    expect(labelsOffHtml).not.toContain("In lại tem");
  });
});
