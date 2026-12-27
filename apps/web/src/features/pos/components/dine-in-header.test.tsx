import { describe, expect, it, mock } from "bun:test";
import { isValidElement, type ReactElement, type ReactNode } from "react";
import { renderToString } from "react-dom/server";
import type { SalesServiceSessionResponse } from "@/api/generated/models";
import { DineInHeader } from "./dine-in-header";

const session = {
  id: "s4",
  state: "ACTIVE",
  service_mode: "DINE_IN",
  service_number: 4,
  tables: [{ id: "t4", name: "Bàn 4" }],
} as SalesServiceSessionResponse;

const noop = () => {};

function findNewOrderButton(node: ReactNode): ReactElement<Record<string, unknown>> | null {
  if (Array.isArray(node)) {
    for (const child of node) {
      const found = findNewOrderButton(child);
      if (found) return found;
    }
    return null;
  }
  if (!isValidElement(node)) return null;
  const el = node as ReactElement<Record<string, unknown>>;
  if (el.type === "button" && JSON.stringify(el.props.children).includes("Đơn mới")) {
    return el;
  }
  if (el.props.children !== undefined) {
    return findNewOrderButton(el.props.children as ReactNode);
  }
  return null;
}

describe("DineInHeader", () => {
  it("offers Gộp bàn beside Đổi bàn", () => {
    const html = renderToString(
      <DineInHeader
        session={session}
        mode="DINE_IN"
        onModeChange={noop}
        modeLocked={false}
        onChangeTables={noop}
        onMerge={noop}
        onNewOrder={noop}
      />,
    );
    expect(html).toContain("Đổi bàn");
    expect(html).toContain("Gộp bàn");
    expect(html.indexOf("Đổi bàn")).toBeLessThan(html.indexOf("Gộp bàn"));
  });

  it("keeps the mode switch, the table chip and the service number", () => {
    const html = renderToString(
      <DineInHeader
        session={session}
        mode="DINE_IN"
        onModeChange={noop}
        modeLocked={false}
        onChangeTables={noop}
        onMerge={noop}
        onNewOrder={noop}
      />,
    );
    expect(html).toContain("Mang về");
    expect(html).toContain('aria-label="Đổi bàn (Bàn 4)"');
    expect(html).toContain("#4 · Khách dùng tại chỗ");
  });

  it("keeps room for the caption when merged tables make a long chip", () => {
    const merged = {
      ...session,
      tables: [4, 5, 6, 7, 8].map((n) => ({ id: `t${n}`, name: `Bàn ${n}` })),
    } as SalesServiceSessionResponse;
    const html = renderToString(
      <DineInHeader
        session={merged}
        mode="DINE_IN"
        onModeChange={noop}
        modeLocked={false}
        onChangeTables={noop}
        onMerge={noop}
        onNewOrder={noop}
      />,
    );
    // Without a minimum the caption shrinks to 0px and its text spills over Gộp bàn.
    expect(html).toMatch(/<p class="[^"]*\bmin-w-24\b[^"]*">#4 · Khách dùng tại chỗ<\/p>/);
  });

  it("shows Chọn bàn, the number, and Đơn mới when the session has no table, and Đơn mới calls onNewOrder", () => {
    const noTables = { ...session, tables: [] } as SalesServiceSessionResponse;
    const onNewOrder = mock(() => {});
    const html = renderToString(
      <DineInHeader
        session={noTables}
        mode="DINE_IN"
        onModeChange={noop}
        modeLocked={false}
        onChangeTables={noop}
        onMerge={noop}
        onNewOrder={onNewOrder}
      />,
    );
    expect(html).toContain("Chọn bàn");
    expect(html).toContain("#4");
    expect(html).toContain("Đơn mới");

    const tree = DineInHeader({
      session: noTables,
      mode: "DINE_IN",
      onModeChange: noop,
      modeLocked: false,
      onChangeTables: noop,
      onMerge: noop,
      onNewOrder,
    });
    const newOrderBtn = findNewOrderButton(tree);
    expect(newOrderBtn).not.toBeNull();
    (newOrderBtn!.props.onClick as () => void)();
    expect(onNewOrder).toHaveBeenCalledTimes(1);
  });
});
