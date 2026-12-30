import { afterAll, afterEach, describe, expect, it, mock } from "bun:test";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderToStaticMarkup } from "react-dom/server";
import type { ClosingShift, ShiftReconciliation } from "@/features/shift/lib/shift-reconciliation";
import { useSessionStore, type SessionSnapshot } from "@/stores/use-session-store";

const realStoreFeatures = { ...(await import("@/features/store-features/api/use-store-features")) };
let isolated = true;

mock.module("@/features/store-features/api/use-store-features", () => ({
  ...realStoreFeatures,
  useBlindShiftCountEnabled: () =>
    isolated ? true : realStoreFeatures.useBlindShiftCountEnabled(),
}));

// mock.module must register before the component imports the mocked hook.
const { ClosingReconciliationView } = await import("./closing-reconciliation-view");

afterAll(() => {
  isolated = false;
  Object.assign(useSessionStore.getInitialState(), originalSession);
});

const initialSession = useSessionStore.getInitialState();
const originalSession = { ...initialSession };

function withSession(session: Partial<SessionSnapshot>) {
  Object.assign(initialSession, session);
}

afterEach(() => {
  Object.assign(initialSession, originalSession);
});

function closingShift(): ClosingShift {
  const reconciliation: ShiftReconciliation = {
    starter: { id: "staff-starter", display_name: "Minh", login_code: "MINH" },
    started_at: "2026-12-30T02:00:00Z",
    opening_float_vnd: 200_000,
    pay_in_vnd: 50_000,
    pay_out_vnd: 10_000,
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
        { dimension: "CASH", expected_vnd: 500_000, observed_vnd: 500_000, difference_vnd: 0 },
        {
          dimension: "MANUAL_QR_RECEIVED",
          expected_vnd: 100_000,
          observed_vnd: 100_000,
          difference_vnd: 0,
        },
        { dimension: "MANUAL_QR_REFUNDED", expected_vnd: 0, observed_vnd: 0, difference_vnd: 0 },
      ],
    },
  };
  return {
    id: "shift-closing-1",
    state: "CLOSING",
    opened_at: "2026-12-30T01:00:00Z",
    opener: { id: "staff-opener", display_name: "Lan", login_code: "LAN" },
    reconciliation,
  };
}

function renderView(session: Partial<SessionSnapshot>): string {
  withSession({
    state: "authenticated",
    token: "token-test",
    roles: ["CASHIER"],
    ...session,
  });
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return renderToStaticMarkup(
    <QueryClientProvider client={client}>
      <ClosingReconciliationView shift={closingShift()} />
    </QueryClientProvider>,
  );
}

describe("ClosingReconciliationView handover authorization", () => {
  it("shows the handover print control to a Manager with reports.view", () => {
    const html = renderView({
      staffId: "staff-manager",
      capabilities: ["sales_shift.operate", "reports.view"],
    });

    expect(html).toContain("Tiền mặt");
    expect(html).toContain("VietQR Đã Nhận");
    expect(html).toContain("VietQR Hoàn Tiền");
    expect(html).toContain("In phiếu kết ca");
  });

  it("shows the handover print control to the Cashier who opened the shift", () => {
    const html = renderView({ staffId: "staff-opener", capabilities: ["sales_shift.operate"] });
    expect(html).toContain("In phiếu kết ca");
  });

  it("shows the handover print control to the Cashier who started reconciling", () => {
    const html = renderView({ staffId: "staff-starter", capabilities: ["sales_shift.operate"] });
    expect(html).toContain("In phiếu kết ca");
  });

  it("hides the handover print control from a Cashier who neither opened nor started the shift", () => {
    const html = renderView({ staffId: "staff-other", capabilities: ["sales_shift.operate"] });
    expect(html).not.toContain("In phiếu kết ca");
  });
});
