import { describe, expect, it } from "bun:test";
import type { ReactElement } from "react";
import { renderToString } from "react-dom/server";
import { visibleNavItems } from "@/components/layout/nav-items";
import { formatVND } from "@/lib/utils";
import type { SalesCompletedSaleSummaryResponse } from "@/api/generated/models";
import { HistoryTabs } from "./history-layout";
import { SalesHistoryPanel, type SalesFiltersState, type SalesHistoryPanelProps } from "./sales-history-tab";
import { SalesHistoryRow } from "./sales-history-row";

const FILTERS: SalesFiltersState = { query: "", method: "", completedBy: "", period: "today" };

function panel(props: Partial<SalesHistoryPanelProps> = {}): ReactElement {
  return (
    <SalesHistoryPanel
      role="manager"
      scope="ALL"
      filters={FILTERS}
      onFiltersChange={() => {}}
      rows={[]}
      status="ready"
      {...props}
    />
  );
}

const DINE_IN: SalesCompletedSaleSummaryResponse = {
  id: "sale-1",
  service_session_id: "session-1",
  service_number: "K7Q2M9",
  service_mode: "DINE_IN",
  table_names: ["Bàn 02"],
  completed_at: "2026-12-13T09:45:00Z",
  completed_by: { id: "u-1", display_name: "Lan" },
  sales_shift_id: "shift-1",
  item_count: 2,
  charge_vnd: 109000,
  paid_vnd: 109000,
  refunded_vnd: 0,
  methods: ["CASH"],
  has_corrections: false,
};

describe("history nav item", () => {
  it("hides Lịch sử from a barista", () => {
    expect(visibleNavItems(["preparation.operate"]).map((item) => item.to)).not.toContain("/history");
  });

  it("keeps Lịch sử for a cashier", () => {
    expect(visibleNavItems(["sales.operate"]).map((item) => item.label)).toContain("Lịch sử");
  });
});

describe("history tabs", () => {
  it("hides Nhật ký without audit.inspect", () => {
    const html = renderToString(<HistoryTabs capabilities={["sales.operate"]} activeTo="/history" />);
    expect(html).toContain("Đơn đã bán");
    expect(html).not.toContain("Nhật ký");
  });

  it("shows both tabs to a manager and marks the active one", () => {
    const html = renderToString(<HistoryTabs capabilities={["sales.operate", "audit.inspect"]} activeTo="/history/audit" />);
    expect(html).toContain("Đơn đã bán");
    expect(html).toContain("Nhật ký");
    expect(html).toMatch(/aria-current="page"[^>]*>[\s\S]*?Nhật ký/);
  });
});

describe("Shift-scoped rendering", () => {
  it("renders the fixed Ca hiện tại label and no period picker for CURRENT_SHIFT", () => {
    const html = renderToString(panel({ scope: "CURRENT_SHIFT" }));
    expect(html).toContain("Ca hiện tại");
    expect(html).not.toContain('aria-label="Khoảng thời gian"');
  });

  it("renders the period picker for an ALL-scope list", () => {
    const html = renderToString(panel({ scope: "ALL" }));
    expect(html).toContain('aria-label="Khoảng thời gian"');
    expect(html).not.toContain("Ca hiện tại");
  });

  it("offers the staff filter to a Manager only", () => {
    expect(renderToString(panel({ role: "manager" }))).toContain('aria-label="Lọc theo nhân viên"');
    expect(renderToString(panel({ role: "cashier" }))).not.toContain('aria-label="Lọc theo nhân viên"');
  });
});

describe("sales row", () => {
  it("renders a dine-in sale with its figures, methods and cashier", () => {
    const html = renderToString(<SalesHistoryRow sale={DINE_IN} />);
    for (const text of ["K7Q2M9", "Bàn 02", "2 món", formatVND(109000), "Tiền mặt", "Lan"]) {
      expect(html).toContain(text);
    }
  });

  it("marks a takeaway as Mang về, labels VietQR and shows the correction mark", () => {
    const html = renderToString(
      <SalesHistoryRow
        sale={{ ...DINE_IN, service_mode: "TAKEAWAY", table_names: [], methods: ["MANUAL_QR"], has_corrections: true }}
      />,
    );
    expect(html).toContain("Mang về");
    expect(html).toContain("VietQR");
    expect(html).toContain("↩");
  });

  it("says Tại chỗ for a dine-in sale that never had a table", () => {
    const html = renderToString(<SalesHistoryRow sale={{ ...DINE_IN, table_names: [] }} />);
    expect(html).toContain("Tại chỗ");
  });

  it("shows no correction mark on a clean sale", () => {
    expect(renderToString(<SalesHistoryRow sale={DINE_IN} />)).not.toContain("↩");
  });
});

describe("sales list states", () => {
  it("says the Shift has no sales yet", () => {
    expect(renderToString(panel({ scope: "CURRENT_SHIFT", rows: [] }))).toContain("Chưa có đơn nào trong ca này");
  });

  it("says nothing matched the filters", () => {
    expect(renderToString(panel({ scope: "ALL", rows: [] }))).toContain("Không có đơn phù hợp");
  });

  it("renders its rows", () => {
    expect(renderToString(panel({ rows: [DINE_IN] }))).toContain("K7Q2M9");
  });

  it("offers Xem thêm only when another page exists", () => {
    expect(renderToString(panel({ rows: [DINE_IN], hasNextPage: true }))).toContain("Xem thêm");
    expect(renderToString(panel({ rows: [DINE_IN], hasNextPage: false }))).not.toContain("Xem thêm");
  });

  it("surfaces a request error instead of the empty state", () => {
    const html = renderToString(panel({ status: "error", errorMessage: "Không tải được danh sách đơn" }));
    expect(html).toContain("Không tải được danh sách đơn");
    expect(html).not.toContain("Không có đơn phù hợp");
  });
});
