import { describe, expect, it, mock } from "bun:test";
import { isValidElement, type ReactElement, type ReactNode } from "react";
import { renderToString } from "react-dom/server";
import { BillDiscountControl, ItemDiscountControl } from "./manual-discount-controls";

const discount = { kind: "PERCENT" as const, value: 20, reason: "Khách quen" };

function findButtons(node: ReactNode, label: string, out: Array<(event: unknown) => void> = []) {
  if (Array.isArray(node)) {
    for (const child of node) findButtons(child, label, out);
    return out;
  }
  if (!isValidElement<{ children?: ReactNode; onClick?: (event: unknown) => void }>(node)) {
    return out;
  }
  if (node.type === "button" && node.props.children === label && typeof node.props.onClick === "function") {
    out.push(node.props.onClick);
  }
  findButtons(node.props.children, label, out);
  return out;
}

describe("BillDiscountControl", () => {
  it("renders the add trigger when no bill discount is set", () => {
    const html = renderToString(
      <BillDiscountControl discount={null} onEdit={() => {}} />,
    );
    expect(html).toContain("Chiết khấu đơn");
    expect(html).toContain("+ Giảm giá");
    expect(html).not.toContain("sửa");
  });

  it("renders the summary with edit and remove when a discount is set", () => {
    const html = renderToString(
      <BillDiscountControl discount={discount} onEdit={() => {}} onRemove={() => {}} />,
    );
    expect(html).toContain("Chiết khấu đơn 20%");
    expect(html).toContain("sửa");
    expect(html).toContain("bỏ");
  });

  it("omits remove when no onRemove is provided, and disables buttons when disabled", () => {
    const noRemove = renderToString(
      <BillDiscountControl discount={discount} onEdit={() => {}} />,
    );
    expect(noRemove).not.toContain("bỏ");

    const disabled = renderToString(
      <BillDiscountControl discount={discount} disabled onEdit={() => {}} onRemove={() => {}} />,
    );
    expect(disabled.match(/disabled=""/g)?.length).toBe(2);

    const addDisabled = renderToString(
      <BillDiscountControl discount={null} disabled onEdit={() => {}} />,
    );
    expect(addDisabled).toMatch(/<button[^>]*disabled=""[^>]*>\+ Giảm giá<\/button>/);
  });

  it("calls handlers without forwarding the click event", () => {
    const onEdit = mock(() => {});
    const onRemove = mock(() => {});
    const tree = BillDiscountControl({
      discount,
      onEdit,
      onRemove,
    }) as ReactElement;
    const fakeEvent = { type: "click", preventDefault: () => {} };
    findButtons(tree, "sửa")[0]!(fakeEvent);
    findButtons(tree, "bỏ")[0]!(fakeEvent);
    expect(onEdit.mock.calls).toEqual([[]]);
    expect(onRemove.mock.calls).toEqual([[]]);
  });
});

describe("ItemDiscountControl", () => {
  it("renders the add trigger and discounted summary states", () => {
    const add = renderToString(
      <ItemDiscountControl manualDiscount={null} onEdit={() => {}} />,
    );
    expect(add).toContain("Giảm tay");
    expect(add).toContain("+ Giảm giá");

    const current = renderToString(
      <ItemDiscountControl
        manualDiscount={{ kind: "PERCENT", value: 10 }}
        onEdit={() => {}}
        onRemove={() => {}}
      />,
    );
    expect(current).toContain("Giảm tay 10%");
    expect(current).toContain("sửa");
    expect(current).toContain("bỏ");
  });

  it("omits remove without onRemove and calls handlers without the event", () => {
    const noRemove = renderToString(
      <ItemDiscountControl manualDiscount={discount} onEdit={() => {}} />,
    );
    expect(noRemove).not.toContain("bỏ");

    const onEdit = mock(() => {});
    const onRemove = mock(() => {});
    const tree = ItemDiscountControl({
      manualDiscount: discount,
      onEdit,
      onRemove,
    }) as ReactElement;
    findButtons(tree, "sửa")[0]!({ type: "click" });
    findButtons(tree, "bỏ")[0]!({ type: "click" });
    expect(onEdit.mock.calls).toEqual([[]]);
    expect(onRemove.mock.calls).toEqual([[]]);
  });
});
