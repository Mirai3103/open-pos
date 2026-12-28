import { describe, it, expect } from "bun:test";
import { readFileSync } from "node:fs";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { formatVND } from "@/lib/utils";
import { NoActiveShiftView } from "./no-active-shift-view";
import { OpenShiftDialog } from "./open-shift-dialog";
import { OpenShiftDashboard } from "./open-shift-dashboard";
import { CashMovementDialog } from "./cash-movement-dialog";
import { ClosingReconciliationView } from "./closing-reconciliation-view";
import { CashCountDialog } from "./cash-count-dialog";
import { QRObservationDialog } from "./qr-observation-dialog";
import { CloseShiftDialog } from "./close-shift-dialog";
import { ShiftView } from "./shift-view";

function renderWithQuery(node: React.ReactElement): string {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return renderToStaticMarkup(createElement(QueryClientProvider, { client }, node));
}

describe("shift components", () => {
  it("exports shift view and dialog component functions", () => {
    expect(typeof NoActiveShiftView).toBe("function");
    expect(typeof OpenShiftDialog).toBe("function");
    expect(typeof OpenShiftDashboard).toBe("function");
    expect(typeof CashMovementDialog).toBe("function");
    expect(typeof ClosingReconciliationView).toBe("function");
    expect(typeof CashCountDialog).toBe("function");
    expect(typeof QRObservationDialog).toBe("function");
    expect(typeof CloseShiftDialog).toBe("function");
    expect(typeof ShiftView).toBe("function");
  });

  it("CashCountDialog hides expected hint and quick-fill when guidedMode is false", () => {
    const html = renderWithQuery(
      createElement(CashCountDialog, {
        shiftId: "shift-1",
        isOpen: true,
        onClose: () => {},
        expectedCashVnd: 1_330_500,
        guidedMode: false,
      }),
    );

    expect(html).toContain("Đếm lại tiền mặt");
    expect(html).toContain("Mệnh giá");
    expect(html).not.toContain("Tiền mặt dự kiến trong két");
    expect(html).not.toContain("Điền bằng dự kiến");
    expect(html).not.toContain("Nhập tổng nhanh");
    expect(html).not.toContain(formatVND(1_330_500));
  });

  it("CashCountDialog shows expected hint, mode switcher, and exact quick-fill when guidedMode is true", () => {
    const html = renderWithQuery(
      createElement(CashCountDialog, {
        shiftId: "shift-1",
        isOpen: true,
        onClose: () => {},
        expectedCashVnd: 1_330_500,
        guidedMode: true,
      }),
    );

    expect(html).toContain("Tiền mặt dự kiến trong két");
    expect(html).toContain(formatVND(1_330_500));
    expect(html).toContain("Điền bằng dự kiến");
    expect(html).toContain("Nhập tổng nhanh");
    expect(html).toContain("Đếm theo mệnh giá");
  });

  it("QRObservationDialog hides expected hints and quick-fill when guidedMode is false", () => {
    const html = renderWithQuery(
      createElement(QRObservationDialog, {
        shiftId: "shift-1",
        isOpen: true,
        onClose: () => {},
        expectedReceivedVnd: 450_000,
        expectedRefundedVnd: 25_000,
        guidedMode: false,
      }),
    );

    expect(html).toContain("Đối soát VietQR qua ứng dụng ngân hàng");
    expect(html).not.toContain("Điền theo dự kiến");
    expect(html).not.toContain(`Dự kiến: ${formatVND(450_000)}`);
    expect(html).not.toContain(`Dự kiến: ${formatVND(25_000)}`);
  });

  it("QRObservationDialog shows expected hints and quick-fill when guidedMode is true", () => {
    const html = renderWithQuery(
      createElement(QRObservationDialog, {
        shiftId: "shift-1",
        isOpen: true,
        onClose: () => {},
        expectedReceivedVnd: 450_000,
        expectedRefundedVnd: 25_000,
        guidedMode: true,
      }),
    );

    expect(html).toContain("Điền theo dự kiến");
    expect(html).toContain(`Dự kiến: ${formatVND(450_000)}`);
    expect(html).toContain(`Dự kiến: ${formatVND(25_000)}`);
  });

  it("ClosingReconciliationView gates guidedMode behind useBlindShiftCountEnabled()", () => {
    const source = readFileSync(new URL("./closing-reconciliation-view.tsx", import.meta.url), "utf8");
    expect(source).toContain("useBlindShiftCountEnabled");
    expect(source).toContain("guidedMode={guidedMode}");
    expect(source).toContain("expectedCashVnd={recon.expected_cash_vnd}");
    expect(source).toContain("expectedReceivedVnd={recon.expected_manual_qr_received_vnd}");
    expect(source).toContain("expectedRefundedVnd={recon.manual_qr_refund_vnd}");
  });
});
