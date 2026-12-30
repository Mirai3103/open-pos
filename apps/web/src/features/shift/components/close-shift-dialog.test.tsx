import { describe, expect, it } from "bun:test";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderToStaticMarkup } from "react-dom/server";
import type {
  ClosingShift,
  ShiftReconciliation,
  ShiftReconciliationPreviewEntry,
} from "@/features/shift/lib/shift-reconciliation";
import { CloseShiftDialog } from "./close-shift-dialog";

function dimension(
  dim: ShiftReconciliationPreviewEntry["dimension"],
  expected: number,
  observed: number,
  difference: number,
): ShiftReconciliationPreviewEntry {
  return {
    dimension: dim,
    expected_vnd: expected,
    observed_vnd: observed,
    difference_vnd: difference,
    recheck_required: difference !== 0,
  };
}

function closingShift(overrides: Partial<ShiftReconciliation> = {}): ClosingShift {
  return {
    id: "shift-1",
    state: "CLOSING",
    opened_at: "2026-12-30T01:00:00Z",
    opener: { id: "staff-1", display_name: "Lan", login_code: "LAN" },
    reconciliation: {
      starter: { id: "staff-1", display_name: "Lan", login_code: "LAN" },
      expected_cash_vnd: 500_000,
      expected_manual_qr_received_vnd: 100_000,
      manual_qr_refund_vnd: 0,
      cash_counts: [{ id: "cc-1", sequence: 1, counted_cash_vnd: 500_000 }],
      qr_observations: [
        { id: "qr-1", sequence: 1, observed_received_vnd: 100_000, observed_refunded_vnd: 0 },
      ],
      preview: {
        can_close: true,
        dimensions: [
          dimension("CASH", 500_000, 500_000, 0),
          dimension("MANUAL_QR_RECEIVED", 100_000, 100_000, 0),
          dimension("MANUAL_QR_REFUNDED", 0, 0, 0),
        ],
      },
      ...overrides,
    },
  };
}

function renderWithQuery(node: React.ReactElement): string {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
  return renderToStaticMarkup(
    <QueryClientProvider client={client}>{node}</QueryClientProvider>,
  );
}

function buttonTagFor(html: string, label: string): string {
  const labelIndex = html.indexOf(label);
  expect(labelIndex).toBeGreaterThanOrEqual(0);
  const start = html.lastIndexOf("<button", labelIndex);
  const end = html.indexOf(">", start);
  return html.slice(start, end + 1);
}

function renderDialog(reconciliation: ShiftReconciliation = closingShift().reconciliation) {
  return renderWithQuery(
    <CloseShiftDialog
      shift={closingShift(reconciliation)}
      isOpen
      onClose={() => {}}
    />,
  );
}

describe("CloseShiftDialog closure readiness", () => {
  it("blocks a cash discrepancy at sequence 1 with the recount warning and disabled close", () => {
    const html = renderDialog(
      closingShift({
        cash_counts: [{ id: "cc-1", sequence: 1, counted_cash_vnd: 490_000 }],
        preview: {
          can_close: false,
          dimensions: [
            dimension("CASH", 500_000, 490_000, -10_000),
            dimension("MANUAL_QR_RECEIVED", 100_000, 100_000, 0),
            dimension("MANUAL_QR_REFUNDED", 0, 0, 0),
          ],
        },
      }).reconciliation,
    );

    expect(html).toContain("Yêu cầu đếm lại tiền mặt");
    expect(html).not.toContain("Yêu cầu xác nhận VietQR lần 2");
    const submit = buttonTagFor(html, "Yêu cầu Quản lý duyệt đóng ca");
    expect(submit).toContain('disabled=""');
  });

  it("blocks a QR discrepancy at sequence 1 with the recheck warning and disabled close", () => {
    const html = renderDialog(
      closingShift({
        qr_observations: [
          { id: "qr-1", sequence: 1, observed_received_vnd: 90_000, observed_refunded_vnd: 0 },
        ],
        preview: {
          can_close: false,
          dimensions: [
            dimension("CASH", 500_000, 500_000, 0),
            dimension("MANUAL_QR_RECEIVED", 100_000, 90_000, -10_000),
            dimension("MANUAL_QR_REFUNDED", 0, 0, 0),
          ],
        },
      }).reconciliation,
    );

    expect(html).toContain("Yêu cầu xác nhận VietQR lần 2");
    expect(html).not.toContain("Yêu cầu đếm lại tiền mặt");
    const submit = buttonTagFor(html, "Yêu cầu Quản lý duyệt đóng ca");
    expect(submit).toContain('disabled=""');
  });

  it("allows a cash discrepancy once a second cash count attempt exists", () => {
    const html = renderDialog(
      closingShift({
        cash_counts: [
          { id: "cc-1", sequence: 1, counted_cash_vnd: 490_000 },
          { id: "cc-2", sequence: 2, counted_cash_vnd: 490_000 },
        ],
        preview: {
          can_close: false,
          dimensions: [
            dimension("CASH", 500_000, 490_000, -10_000),
            dimension("MANUAL_QR_RECEIVED", 100_000, 100_000, 0),
            dimension("MANUAL_QR_REFUNDED", 0, 0, 0),
          ],
        },
      }).reconciliation,
    );

    expect(html).not.toContain("Yêu cầu đếm lại tiền mặt");
    const submit = buttonTagFor(html, "Yêu cầu Quản lý duyệt đóng ca");
    expect(submit).not.toContain('disabled=""');
  });

  it("allows a QR discrepancy once a second QR observation attempt exists", () => {
    const html = renderDialog(
      closingShift({
        qr_observations: [
          { id: "qr-1", sequence: 1, observed_received_vnd: 90_000, observed_refunded_vnd: 0 },
          { id: "qr-2", sequence: 2, observed_received_vnd: 90_000, observed_refunded_vnd: 0 },
        ],
        preview: {
          can_close: false,
          dimensions: [
            dimension("CASH", 500_000, 500_000, 0),
            dimension("MANUAL_QR_RECEIVED", 100_000, 90_000, -10_000),
            dimension("MANUAL_QR_REFUNDED", 0, 0, 0),
          ],
        },
      }).reconciliation,
    );

    expect(html).not.toContain("Yêu cầu xác nhận VietQR lần 2");
    const submit = buttonTagFor(html, "Yêu cầu Quản lý duyệt đóng ca");
    expect(submit).not.toContain('disabled=""');
  });

  it("offers the exact close path when every dimension matches", () => {
    const html = renderDialog();

    expect(html).toContain("Số liệu khớp 100%!");
    const submit = buttonTagFor(html, "Kết ca ngay");
    expect(submit).not.toContain('disabled=""');
  });
});
