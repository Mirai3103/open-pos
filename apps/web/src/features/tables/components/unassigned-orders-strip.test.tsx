import { describe, expect, it, mock } from "bun:test";
import { isValidElement, type ReactElement, type ReactNode } from "react";
import { renderToString } from "react-dom/server";
import { UnassignedOrdersStrip } from "./unassigned-orders-strip";

function findButtons(
  node: ReactNode,
  out: Array<ReactElement<Record<string, unknown>>> = [],
): Array<ReactElement<Record<string, unknown>>> {
  if (Array.isArray(node)) {
    for (const child of node) findButtons(child, out);
    return out;
  }
  if (!isValidElement(node)) return out;
  const el = node as ReactElement<Record<string, unknown>>;
  if (el.type === "button") out.push(el);
  if (el.props.children !== undefined) findButtons(el.props.children as ReactNode, out);
  return out;
}

describe("UnassignedOrdersStrip", () => {
  it("renders nothing when there are no unassigned orders", () => {
    expect(renderToString(<UnassignedOrdersStrip orders={[]} onOpen={() => {}} />)).toBe("");
  });

  it("lists unassigned orders with ages and calls onOpen with the session id on tap", () => {
    const orders = [
      { sessionId: "s8", serviceNumber: "S00008", minutes: 12 },
      { sessionId: "s11", serviceNumber: "S00011", minutes: 0 },
    ];
    const onOpen = mock(() => {});
    const html = renderToString(<UnassignedOrdersStrip orders={orders} onOpen={onOpen} />);

    expect(html).toContain("2 đơn chưa có bàn:");
    expect(html).toContain("#S00008 · 12 phút");
    expect(html).toContain("#S00011 · vừa xong");

    const tree = UnassignedOrdersStrip({ orders, onOpen });
    const buttons = findButtons(tree);
    expect(buttons).toHaveLength(2);
    (buttons[0]!.props.onClick as () => void)();
    expect(onOpen).toHaveBeenCalledWith("s8");
    (buttons[1]!.props.onClick as () => void)();
    expect(onOpen).toHaveBeenCalledWith("s11");
  });
});
