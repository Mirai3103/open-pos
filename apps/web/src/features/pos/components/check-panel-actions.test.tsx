import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import { CheckPanelActions } from "./check-panel-actions";

const noop = () => {};

function render(props: Partial<Parameters<typeof CheckPanelActions>[0]> = {}) {
  return renderToString(
    <CheckPanelActions
      phase="AWAITING_PAYMENT"
      canCollect
      isSubmitting={false}
      isClosing={false}
      onCollect={noop}
      onSubmit={noop}
      onClose={noop}
      onNextCustomer={noop}
      {...props}
    />,
  );
}

describe("CheckPanelActions cancel", () => {
  it("offers Hủy đơn for an abandonable takeaway", () => {
    expect(render({ cancelAction: "abandon-takeaway", onCancelAction: noop })).toContain("Hủy đơn");
  });

  it("offers nothing when there is no cancel action", () => {
    expect(render({ cancelAction: null })).not.toContain("Hủy đơn");
    expect(render()).not.toContain("Hủy đơn");
  });

  it("shows Hủy đơn disabled with the refund-first hint when a paid takeaway cannot be abandoned", () => {
    const html = render({ phase: "AWAITING_SUBMIT", cancelAction: null, cancelBlocked: true });
    expect(html).toContain("Hủy đơn");
    expect(html).toContain('title="Hoàn tiền cho khách trước khi hủy đơn"');
    expect(html).toContain('disabled=""');
    // Visible text too: a title never shows on a touch screen.
    expect(html).toContain("<p");
  });

  it("shows no hint when nothing blocks the cancel", () => {
    expect(render({ phase: "AWAITING_SUBMIT", cancelAction: null })).not.toContain("Hoàn tiền cho khách");
  });

  it("disables Hủy đơn while the shift is closed", () => {
    const html = render({ cancelAction: "abandon-takeaway", onCancelAction: noop, isShiftOpen: false });
    expect(html).toContain('disabled=""');
  });
});
