import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import { ManualDiscountDialog } from "./manual-discount-dialog";
import { ZeroDiscountConfirmDialog } from "./zero-discount-confirm-dialog";

const noop = () => {};

describe("ManualDiscountDialog", () => {
  it("renders nothing when closed", () => {
    const html = renderToString(
      <ManualDiscountDialog
        open={false}
        scope="ITEM"
        current={null}
        onSubmit={noop}
        onRemove={noop}
        onClose={noop}
      />,
    );
    expect(html).toBe("");
  });

  it("disables submit until both value and reason are valid, and hides Bỏ giảm giá when current is absent", () => {
    const html = renderToString(
      <ManualDiscountDialog
        open
        scope="BILL"
        current={null}
        onSubmit={noop}
        onRemove={noop}
        onClose={noop}
      />,
    );
    expect(html).toContain("Chiết khấu đơn");
    expect(html).toContain("%");
    expect(html).toContain("đ");
    expect(html).not.toContain("Bỏ giảm giá");
    expect(html).toMatch(/<button[^>]*type="submit"[^>]*disabled=""/);
  });

  it("shows Bỏ giảm giá and enables submit when current is valid", () => {
    const html = renderToString(
      <ManualDiscountDialog
        open
        scope="ITEM"
        current={{ kind: "PERCENT", value: 20, reason: "Bạn chủ quán" }}
        onSubmit={noop}
        onRemove={noop}
        onClose={noop}
      />,
    );
    expect(html).toContain("Giảm tay");
    expect(html).toContain("Bỏ giảm giá");
    expect(html).toContain("20");
    expect(html).toContain("Bạn chủ quán");
    expect(html).not.toMatch(/<button[^>]*type="submit"[^>]*disabled=""/);
  });

  it("renders error feedback when provided", () => {
    const html = renderToString(
      <ManualDiscountDialog
        open
        scope="BILL"
        current={{ kind: "FIXED", value: 10_000, reason: "Voucher" }}
        error="Hóa đơn đã khóa"
        onSubmit={noop}
        onRemove={noop}
        onClose={noop}
      />,
    );
    expect(html).toContain("Hóa đơn đã khóa");
  });
});

describe("ZeroDiscountConfirmDialog", () => {
  it("states the discount amount, remaining 0₫, and that the bill cannot be reopened", () => {
    const html = renderToString(
      <ZeroDiscountConfirmDialog
        open
        discountAmountVnd={65_000}
        onConfirm={noop}
        onClose={noop}
      />,
    );
    expect(html).toContain("65.000");
    expect(html).toContain("0");
    expect(html).toContain("không thể mở lại");
    expect(html).toContain("Xác nhận");
  });

  it("renders nothing when closed", () => {
    const html = renderToString(
      <ZeroDiscountConfirmDialog
        open={false}
        discountAmountVnd={65_000}
        onConfirm={noop}
        onClose={noop}
      />,
    );
    expect(html).toBe("");
  });
});
