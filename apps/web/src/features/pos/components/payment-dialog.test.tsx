import { describe, it, expect, mock } from "bun:test";
import { renderToString } from "react-dom/server";

mock.module("@tanstack/react-router", () => ({
  Link: ({ children, to, className }: { children?: React.ReactNode; to?: string; className?: string }) => (
    <a href={to} className={className}>
      {children}
    </a>
  ),
}));

import { PaymentDialog } from "./payment-dialog";

const base = {
  initialMethod: "CASH" as const,
  qr: { status: "needs-commit" } as const,
  paidMethod: null,
  onPrepareQr: () => {},
  onConfirmQr: () => {},
  isOpen: true,
  serviceNumber: "007",
  totalVnd: 47_000,
  isCommitted: false,
  isSubmitting: false,
  errorMessage: null,
  changeDueVnd: null,
  submitStatus: "idle" as const,
  submitError: null,
  onClose: () => {},
  onConfirm: () => {},
  onDone: () => {},
};

describe("PaymentDialog", () => {
  it("renders nothing while closed", () => {
    expect(renderToString(<PaymentDialog {...base} isOpen={false} />)).toBe("");
  });

  it("shows the total and the quick tender buttons", () => {
    const html = renderToString(<PaymentDialog {...base} />);
    expect(html).toContain("47.000");
    expect(html).toContain("Đúng tiền");
    expect(html).toContain("50.000");
    expect(html).toContain("100.000");
  });

  it("defaults to the takeaway wording", () => {
    const html = renderToString(<PaymentDialog {...base} />);
    expect(html).toContain("Đơn mang về #007");
  });

  it("shows the dine-in wording when collecting a seated party's bill", () => {
    const html = renderToString(<PaymentDialog {...base} modeLabel="Tại chỗ" />);
    expect(html).toContain("Tại chỗ #007");
    expect(html).not.toContain("Đơn mang về");
  });

  it("labels the confirm action for an uncommitted draft", () => {
    const html = renderToString(<PaymentDialog {...base} />);
    expect(html).toContain("Xác nhận");
  });

  it("announces the committed state when the draft is already charged", () => {
    const html = renderToString(<PaymentDialog {...base} isCommitted />);
    expect(html).toContain("Đã chốt đơn");
  });

  it("shows the change on the result screen", () => {
    const html = renderToString(<PaymentDialog {...base} changeDueVnd={3_000} />);
    expect(html).toContain("Tiền thối");
    expect(html).toContain("3.000");
    expect(html).toContain("Xong");
  });

  it("surfaces an error message", () => {
    const html = renderToString(
      <PaymentDialog {...base} errorMessage="Đơn chưa có món nào để thanh toán." />,
    );
    expect(html).toContain("Đơn chưa có món nào để thanh toán.");
  });

  it("reports the order sent to the bar on the result screen", () => {
    const html = renderToString(
      <PaymentDialog {...base} changeDueVnd={3_000} submitStatus="submitted" />,
    );
    expect(html).toContain("Đã gửi bếp");
  });

  it("reports a submit in flight", () => {
    const html = renderToString(
      <PaymentDialog {...base} changeDueVnd={3_000} submitStatus="submitting" />,
    );
    expect(html).toContain("Đang gửi bếp");
  });

  it("keeps a submit failure apart from the payment", () => {
    const html = renderToString(
      <PaymentDialog
        {...base}
        changeDueVnd={3_000}
        submitStatus="failed"
        submitError="Không kết nối được máy chủ. Kiểm tra mạng nội bộ rồi thử lại."
      />,
    );
    expect(html).toContain("Tiền thối");
    expect(html).toContain("Đã thu tiền nhưng chưa gửi được bếp");
    expect(html).toContain("Không kết nối được máy chủ");
  });
});

describe("PaymentDialog VietQR tab", () => {
  const ready = {
    status: "ready" as const,
    payload:
      "00020101021238540010A00000072701240006970422011009876543210208QRIBFTTA53037045405450005802VN62130809MAY7K3QX963043079",
    bankShortName: "MBBank",
    accountNumber: "0987654321",
    accountName: "NGUYEN THU NGAN",
    reference: "MAY7K3QX9",
    amountVnd: 45_000,
  };

  it("shows both tabs", () => {
    const html = renderToString(<PaymentDialog {...base} />);
    expect(html).toContain("Tiền mặt");
    expect(html).toContain("VietQR");
  });

  it("says when VietQR is not configured", () => {
    const html = renderToString(<PaymentDialog {...base} initialMethod="MANUAL_QR" qr={{ status: "unconfigured", canConfigure: false }} />);
    expect(html).toContain("Chưa cấu hình VietQR");
    expect(html).not.toContain("Thông tin Quán &amp; VietQR");
  });

  it("links a Manager to the store tab when unconfigured", () => {
    const html = renderToString(<PaymentDialog {...base} initialMethod="MANUAL_QR" qr={{ status: "unconfigured", canConfigure: true }} />);
    expect(html).toContain("/manage/store");
  });

  it("asks to commit before drawing the QR", () => {
    const html = renderToString(<PaymentDialog {...base} initialMethod="MANUAL_QR" qr={{ status: "needs-commit" }} />);
    expect(html).toContain("Chốt đơn &amp; tạo mã QR");
    // The dialog always carries icon SVGs; the QR is the one titled "VietQR".
    expect(html).not.toContain("<title>VietQR</title>");
  });

  it("draws the QR with the reference and the beneficiary", () => {
    const html = renderToString(<PaymentDialog {...base} isCommitted initialMethod="MANUAL_QR" qr={ready} />);
    expect(html).toContain("<title>VietQR</title>");
    expect(html).toContain("MAY7K3QX9");
    expect(html).toContain("MBBank");
    expect(html).toContain("NGUYEN THU NGAN");
    expect(html).toContain("Đã nhận tiền (Enter)");
  });

  it("shows the table name beside the reference for a seated party", () => {
    const html = renderToString(
      <PaymentDialog {...base} modeLabel="Tại chỗ" tableLabel="Bàn 5" isCommitted initialMethod="MANUAL_QR" qr={ready} />,
    );
    expect(html).toContain("Bàn 5");
    expect(html).not.toContain("Đơn #007");
  });

  it("shows the order number beside the reference for takeaway", () => {
    const html = renderToString(<PaymentDialog {...base} isCommitted initialMethod="MANUAL_QR" qr={ready} />);
    expect(html).toContain("Đơn #007");
  });

  it("keeps the transfer confirm disabled while the freshly shown QR is guarded", () => {
    const html = renderToString(<PaymentDialog {...base} isCommitted initialMethod="MANUAL_QR" qr={ready} />);
    expect(html).toMatch(/<button[^>]*disabled=""[^>]*>Đã nhận tiền \(Enter\)<\/button>/);
  });

  it("enables the transfer confirm once the guard window is over", () => {
    const html = renderToString(
      <PaymentDialog {...base} isCommitted initialMethod="MANUAL_QR" qr={ready} qrConfirmGuardMs={0} />,
    );
    expect(html).toContain("Đã nhận tiền (Enter)");
    expect(html).not.toMatch(/<button[^>]*disabled=""[^>]*>Đã nhận tiền \(Enter\)<\/button>/);
  });

  it("shows a transfer result instead of change", () => {
    const html = renderToString(<PaymentDialog {...base} isCommitted initialMethod="MANUAL_QR" qr={ready} changeDueVnd={0} paidMethod="MANUAL_QR" />);
    expect(html).toContain("Đã nhận chuyển khoản");
    expect(html).not.toContain("Tiền thối");
  });

  it("shows zero-balance settlement copy when no payment was required", () => {
    const html = renderToString(
      <PaymentDialog
        {...base}
        totalVnd={0}
        isCommitted
        changeDueVnd={0}
        paidMethod="CASH"
        paidAmountVnd={0}
        submitStatus="submitted"
      />,
    );
    expect(html).toContain("Không cần thu tiền");
    expect(html).toContain("Đã gửi bếp");
    expect(html).not.toContain("Tiền thối");
  });

  it("enables Chốt & gửi bếp for an uncommitted 0-VND estimated draft even if VietQR is selected and unconfigured", () => {
    for (const initialMethod of ["CASH", "MANUAL_QR"] as const) {
      const html = renderToString(
        <PaymentDialog
          {...base}
          totalVnd={0}
          isCommitted={false}
          isZeroBill
          initialMethod={initialMethod}
          qr={{ status: "unconfigured", canConfigure: false }}
        />,
      );
      expect(html).toContain("Chốt &amp; gửi bếp (Enter)");
      expect(html).not.toMatch(/<button[^>]*disabled=""[^>]*>Chốt &amp; gửi bếp \(Enter\)<\/button>/);
      expect(html).toContain("không cần thu tiền");
      expect(html).not.toContain("Chưa cấu hình VietQR");
      expect(html).not.toContain('id="cash-tendered"');
    }
  });
});

describe("PaymentDialog after a failed submit", () => {
  const failed = { changeDueVnd: 0, submitStatus: "failed" as const, submitError: "Mất kết nối.", isCommitted: true };

  it("does not claim money was taken for a 0 ₫ bill, on either path", () => {
    for (const paidMethod of ["CASH", "MANUAL_QR"] as const) {
      const html = renderToString(
        <PaymentDialog {...base} {...failed} totalVnd={0} paidAmountVnd={0} paidMethod={paidMethod} />,
      );
      expect(html).toContain("Đơn 0 ₫ đã chốt nhưng chưa gửi được bếp");
      expect(html).not.toContain("Đã thu tiền");
    }
  });

  it("keeps the paid wording and the change when money was taken", () => {
    const html = renderToString(
      <PaymentDialog {...base} {...failed} changeDueVnd={38_000} paidAmountVnd={162_000} paidMethod="CASH" />,
    );
    expect(html).toContain("Đã thu tiền nhưng chưa gửi được bếp");
    expect(html).toContain("38.000");
  });
});

describe("PaymentDialog customer bill printing", () => {
  it("renders In tạm tính when unpaid, committed, total > 0, and onPrintPreCheck is provided", () => {
    const html = renderToString(
      <PaymentDialog {...base} isCommitted totalVnd={47_000} onPrintPreCheck={() => {}} />,
    );
    expect(html).toContain("In tạm tính");
  });

  it("hides In tạm tính when uncommitted, total is 0, or onPrintPreCheck is omitted", () => {
    expect(
      renderToString(
        <PaymentDialog {...base} isCommitted={false} totalVnd={47_000} onPrintPreCheck={() => {}} />,
      ),
    ).not.toContain("In tạm tính");
    expect(
      renderToString(
        <PaymentDialog {...base} isCommitted totalVnd={0} onPrintPreCheck={() => {}} />,
      ),
    ).not.toContain("In tạm tính");
    expect(
      renderToString(<PaymentDialog {...base} isCommitted totalVnd={47_000} />),
    ).not.toContain("In tạm tính");
  });

  it("renders postPaymentActions unconditionally when paid for dine-in (submitStatus idle)", () => {
    const html = renderToString(
      <PaymentDialog
        {...base}
        modeLabel="Tại chỗ"
        changeDueVnd={3_000}
        submitStatus="idle"
        postPaymentActions={<button type="button">In phiếu thanh toán</button>}
        postSubmitActions={<button type="button">In phiếu bếp</button>}
      />,
    );
    expect(html).toContain("In phiếu thanh toán");
    expect(html).not.toContain("In phiếu bếp");
  });

  it("renders postPaymentActions even when takeaway submit fails, without postSubmitActions", () => {
    const html = renderToString(
      <PaymentDialog
        {...base}
        changeDueVnd={3_000}
        submitStatus="failed"
        submitError="Lỗi gửi bếp"
        postPaymentActions={<button type="button">In phiếu thanh toán</button>}
        postSubmitActions={<button type="button">In phiếu bếp</button>}
      />,
    );
    expect(html).toContain("Đã thu tiền nhưng chưa gửi được bếp");
    expect(html).toContain("In phiếu thanh toán");
    expect(html).not.toContain("In phiếu bếp");
  });

  it("renders postPaymentActions followed by postSubmitActions when submit succeeds", () => {
    const html = renderToString(
      <PaymentDialog
        {...base}
        changeDueVnd={3_000}
        submitStatus="submitted"
        postPaymentActions={<button type="button">In lại phiếu thanh toán</button>}
        postSubmitActions={<button type="button">In phiếu bếp</button>}
      />,
    );
    const receiptIdx = html.indexOf("In lại phiếu thanh toán");
    const kitchenIdx = html.indexOf("In phiếu bếp");
    expect(receiptIdx).toBeGreaterThan(-1);
    expect(kitchenIdx).toBeGreaterThan(receiptIdx);
  });
});
