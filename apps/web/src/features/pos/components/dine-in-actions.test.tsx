import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import { DineInActions } from "./dine-in-actions";
import type { DineInStatus } from "../lib/dine-in";
import type { CancelAction } from "../lib/session-actions";

const idle: DineInStatus = {
  draftItemCount: 0,
  hasEditableDraft: true,
  hasUnsubmittedWork: false,
  openCheck: null,
  hasMultipleOpenChecks: false,
  progress: { done: 0, total: 0 },
  canClose: false,
  canOrder: true,
};

const noop = () => {};
function render(status: DineInStatus, cancelAction: CancelAction = null) {
  return renderToString(
    <DineInActions status={status} isShiftOpen isSending={false} isClosing={false} cancelAction={cancelAction} onCancelAction={noop} onSend={noop} onCollect={noop} onClose={noop} onLeave={noop} />,
  );
}

describe("DineInActions", () => {
  it("always offers the way back to the floor", () => {
    const html = render(idle);
    expect(html).toContain("Về sơ đồ bàn");
    expect(html).not.toContain("Gửi bếp");
    expect(html).not.toContain("Thu tiền");
    expect(html).not.toContain("Hoàn tất");
  });

  it("offers Gửi bếp for a drafted round", () => {
    expect(render({ ...idle, draftItemCount: 2 })).toContain("Gửi bếp (F9)");
  });

  it("disables Thu tiền while the draft has items, and says why", () => {
    const html = render({ ...idle, draftItemCount: 1, openCheck: { id: "c1", balance_vnd: 30_000 } });
    expect(html).toContain("Thu tiền");
    expect(html).toContain("Gửi bếp hoặc xóa món đang soạn trước khi thu tiền");
  });

  it("offers Thu tiền as the primary action once everything is sent", () => {
    expect(render({ ...idle, openCheck: { id: "c1", balance_vnd: 30_000 } })).toContain("Thu tiền (F9)");
  });

  it("offers Hoàn tất when the Session can close", () => {
    expect(render({ ...idle, canClose: true })).toContain("Hoàn tất (F9)");
  });

  it("offers Hủy bàn when the table can be abandoned, and Hủy cả đơn when there is no table", () => {
    expect(render(idle, "abandon-table")).toContain("Hủy bàn");
    const noTableHtml = renderToString(
      <DineInActions
        status={idle}
        isShiftOpen
        isSending={false}
        isClosing={false}
        hasTables={false}
        cancelAction="abandon-table"
        onCancelAction={noop}
        onSend={noop}
        onCollect={noop}
        onClose={noop}
        onLeave={noop}
      />,
    );
    expect(noTableHtml).toContain("Hủy cả đơn");
    expect(noTableHtml).not.toContain("Hủy bàn");
  });

  it("does not offer Hủy bàn otherwise", () => {
    expect(render(idle, null)).not.toContain("Hủy bàn");
  });

  it("disables Hủy bàn while the shift is closed", () => {
    const html = renderToString(
      <DineInActions status={idle} isShiftOpen={false} isSending={false} isClosing={false} cancelAction="abandon-table" onCancelAction={noop} onSend={noop} onCollect={noop} onClose={noop} onLeave={noop} />,
    );
    expect(html).toMatch(/<button[^>]*disabled=""[^>]*>(?:(?!<\/button>).)*Hủy bàn/s);
  });

  describe("pre-check and receipt buttons", () => {
    const openCheckStatus: DineInStatus = {
      ...idle,
      openCheck: { id: "c1", balance_vnd: 30_000 },
    };

    it("renders In tạm tính enabled when an open check is collectible", () => {
      const html = renderToString(
        <DineInActions
          status={openCheckStatus}
          isShiftOpen
          isSending={false}
          isClosing={false}
          onSend={noop}
          onCollect={noop}
          onClose={noop}
          onLeave={noop}
          onPrintPreCheck={noop}
        />,
      );
      expect(html).toContain("In tạm tính");
      expect(html).not.toMatch(/<button[^>]*disabled=""[^>]*>(?:(?!<\/button>).)*In tạm tính/s);
    });

    it("disables In tạm tính when draft items exist", () => {
      const html = renderToString(
        <DineInActions
          status={{ ...openCheckStatus, draftItemCount: 2 }}
          isShiftOpen
          isSending={false}
          isClosing={false}
          onSend={noop}
          onCollect={noop}
          onClose={noop}
          onLeave={noop}
          onPrintPreCheck={noop}
        />,
      );
      expect(html).toMatch(/<button[^>]*disabled=""[^>]*>(?:(?!<\/button>).)*In tạm tính/s);
    });

    it("renders In phiếu thanh toán when settled and not yet printed", () => {
      const html = renderToString(
        <DineInActions
          status={idle}
          isShiftOpen
          isSending={false}
          isClosing={false}
          onSend={noop}
          onCollect={noop}
          onClose={noop}
          onLeave={noop}
          hasSettledCheck
          receiptPrinted={false}
          onPrintReceipt={noop}
        />,
      );
      expect(html).toContain("In phiếu thanh toán");
      expect(html).not.toContain("In lại phiếu thanh toán");
    });

    it("renders In lại phiếu thanh toán when settled and already printed", () => {
      const html = renderToString(
        <DineInActions
          status={idle}
          isShiftOpen
          isSending={false}
          isClosing={false}
          onSend={noop}
          onCollect={noop}
          onClose={noop}
          onLeave={noop}
          hasSettledCheck
          receiptPrinted
          onPrintReceipt={noop}
        />,
      );
      expect(html).toContain("In lại phiếu thanh toán");
    });

    it("hides receipt button while an open check can still be collected", () => {
      const html = renderToString(
        <DineInActions
          status={openCheckStatus}
          isShiftOpen
          isSending={false}
          isClosing={false}
          onSend={noop}
          onCollect={noop}
          onClose={noop}
          onLeave={noop}
          hasSettledCheck
          onPrintReceipt={noop}
        />,
      );
      expect(html).not.toContain("In phiếu thanh toán");
      expect(html).not.toContain("In lại phiếu thanh toán");
    });
  });
});
