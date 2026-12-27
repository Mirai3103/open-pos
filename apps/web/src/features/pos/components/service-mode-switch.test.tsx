import { describe, expect, it, mock } from "bun:test";
import { isValidElement, type ReactElement, type ReactNode } from "react";
import { renderToString } from "react-dom/server";
import { ServiceModeSwitch } from "./service-mode-switch";

function findElements(
  node: ReactNode,
  predicate: (el: ReactElement<Record<string, unknown>>) => boolean,
  out: Array<ReactElement<Record<string, unknown>>> = [],
): Array<ReactElement<Record<string, unknown>>> {
  if (Array.isArray(node)) {
    for (const child of node) findElements(child, predicate, out);
    return out;
  }
  if (!isValidElement(node)) return out;
  const el = node as ReactElement<Record<string, unknown>>;
  if (predicate(el)) out.push(el);
  if (el.props.children !== undefined) {
    findElements(el.props.children as ReactNode, predicate, out);
  }
  return out;
}

describe("ServiceModeSwitch", () => {
  it("renders both segments as buttons with aria-pressed and no link to /tables", () => {
    const html = renderToString(
      <ServiceModeSwitch mode="TAKEAWAY" onChange={() => {}} locked={false} />,
    );
    expect(html).toContain("Tại chỗ");
    expect(html).toContain("Mang về");
    expect(html).toContain('aria-pressed="false"');
    expect(html).toContain('aria-pressed="true"');
    expect(html).not.toContain('href="/tables"');
    expect(html).not.toContain("<a ");
  });

  it("calls onChange when tapping the other segment", () => {
    const onChange = mock(() => {});
    const tree = ServiceModeSwitch({ mode: "TAKEAWAY", onChange, locked: false });
    const buttons = findElements(tree, (el) => el.type === "button");
    expect(buttons).toHaveLength(2);
    const dineInBtn = buttons[0]!;
    expect(dineInBtn.props["aria-pressed"]).toBe(false);
    (dineInBtn.props.onClick as () => void)();
    expect(onChange).toHaveBeenCalledWith("DINE_IN");

    const onChangeBack = mock(() => {});
    const dineInTree = ServiceModeSwitch({ mode: "DINE_IN", onChange: onChangeBack, locked: false });
    const dineInButtons = findElements(dineInTree, (el) => el.type === "button");
    const takeawayBtn = dineInButtons[1]!;
    expect(takeawayBtn.props["aria-pressed"]).toBe(false);
    (takeawayBtn.props.onClick as () => void)();
    expect(onChangeBack).toHaveBeenCalledWith("TAKEAWAY");
  });

  it("disables the other segment with locked title when locked is true", () => {
    const html = renderToString(
      <ServiceModeSwitch mode="DINE_IN" onChange={() => {}} locked={true} />,
    );
    expect(html).toContain('title="Đơn đã chốt hoặc đã gửi bếp, không đổi hình thức được"');
    expect(html).toMatch(/<button[^>]*disabled=""[^>]*>.*Mang về/s);
  });
});
