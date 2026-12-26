import { describe, expect, it } from "bun:test";
import { renderToStaticMarkup } from "react-dom/server";
import { formatVND } from "@/lib/utils";
import { formatDurationSeconds, resolveReportRange } from "../lib/period";
import { OverviewPanel } from "./overview-view";
import { OperationsPanel } from "./operations-view";
import { PrintHandoverButton } from "./print-handover-button";
import { ProductsPanel } from "./products-view";
import { ShiftsPanel } from "./shifts-view";

function makeRange(preset: "today" | "7d") {
  const resolved = resolveReportRange({ preset }, new Date(2026, 11, 26, 12, 0));
  if (!resolved.ok) throw new Error("expected valid range");
  return resolved.range;
}

describe("OverviewPanel", () => {
  it("renders KPIs, live active banner, and avoids NaN% on missing shares", () => {
    const html = renderToStaticMarkup(
      <OverviewPanel
        range={makeRange("today")}
        report={{
          totals: {
            gross_sales_vnd: 600_000,
            comp_vnd: 25_000,
            cancelled_vnd: 15_000,
            refunded_vnd: 10_000,
            net_revenue_vnd: 575_000,
            total_net_collected_vnd: 565_000,
            completed_sales_count: 8,
            units_sold: 14,
            average_order_value_vnd: 71_875,
          },
          previous_totals: {
            net_revenue_vnd: 0,
            completed_sales_count: 4,
          },
          live_active: {
            active_sessions_count: 2,
            open_checks_charge_vnd: 120_000,
            payments_received_vnd: 50_000,
          },
          days: [{ date: "2026-12-26", net_revenue_vnd: 575_000, sales_count: 8, units_sold: 14 }],
          hours: [{ hour: 9, net_revenue_vnd: 200_000, sales_count: 3, units_sold: 5 }],
          payment_methods: [
            { method: "CASH", received_vnd: 300_000, refunded_vnd: 0, net_collected_vnd: 300_000, share_pct: undefined },
          ],
          service_modes: [
            { service_mode: "DINE_IN", sales_count: 5, units_sold: 9, net_revenue_vnd: 400_000, share_pct: Number.NaN },
          ],
        }}
      />,
    );

    expect(html).toContain("Doanh thu theo giờ");
    expect(html).toContain("Đang có 2 bàn/đơn đang mở chưa kết thúc.");
    expect(html).toContain(formatVND(575_000));
    expect(html).toContain("+100% so với kỳ trước");
    expect(html).not.toContain("NaN%");
    expect(html).not.toContain("NaN");
  });
});

describe("ProductsPanel", () => {
  it("renders category shares, zero-mover badge, expanded size rows, and modifiers table", () => {
    const html = renderToStaticMarkup(
      <ProductsPanel
        report={{
          total_units_sold: 12,
          total_net_revenue_vnd: 540_000,
          categories: [
            {
              category_name: "Cà phê",
              units_sold: 12,
              gross_revenue_vnd: 560_000,
              comp_vnd: 20_000,
              net_revenue_vnd: 540_000,
              share_pct: 100,
            },
            {
              category_name: "Trà trái cây",
              units_sold: 0,
              net_revenue_vnd: 0,
              share_pct: Number.NaN,
            },
          ],
          items: [
            {
              menu_item_id: "item-1",
              item_name: "Cà phê sữa đá",
              category_name: "Cà phê",
              units_sold: 12,
              gross_revenue_vnd: 560_000,
              comp_vnd: 20_000,
              net_revenue_vnd: 540_000,
              share_pct: 100,
              sizes: [
                { size_name: "Cỡ M", units_sold: 8, net_revenue_vnd: 320_000 },
                { size_name: "Cỡ L", units_sold: 4, net_revenue_vnd: 220_000 },
              ],
            },
            {
              menu_item_id: "item-2",
              item_name: "Trà đào cam sả",
              category_name: "Trà trái cây",
              units_sold: 0,
              gross_revenue_vnd: 0,
              comp_vnd: 0,
              net_revenue_vnd: 0,
              share_pct: 0,
              sizes: [],
            },
          ],
          modifiers: [
            {
              group_name: "Topping",
              option_name: "Trân châu trắng",
              selection_count: 6,
              surcharge_total_vnd: 60_000,
            },
          ],
        }}
        defaultExpandedIds={["item-1\0Cà phê\0Cà phê sữa đá"]}
      />,
    );

    expect(html).toContain("Cà phê");
    expect(html).toContain("100%");
    expect(html).toContain("Cà phê sữa đá");
    expect(html).toContain("Cỡ M");
    expect(html).toContain("Cỡ L");
    expect(html).toContain("Trà đào cam sả");
    expect(html).toContain("Chưa bán");
    expect(html).toContain("Trân châu trắng");
    expect(html).toContain(formatVND(60_000));
    expect(html).toContain("Tìm món…");
    expect(html).not.toContain("NaN%");
    expect(html).not.toContain("NaN");
  });

  it("keeps distinct row keys when the same menu_item_id was renamed mid-period", () => {
    const html = renderToStaticMarkup(
      <ProductsPanel
        report={{
          total_units_sold: 5,
          total_net_revenue_vnd: 250_000,
          categories: [],
          items: [
            {
              menu_item_id: "item-renamed",
              item_name: "Cà phê cũ",
              category_name: "Cà phê",
              units_sold: 2,
              gross_revenue_vnd: 100_000,
              comp_vnd: 0,
              net_revenue_vnd: 100_000,
              share_pct: 40,
              sizes: [{ size_name: "Size Cũ", units_sold: 2, net_revenue_vnd: 100_000 }],
            },
            {
              menu_item_id: "item-renamed",
              item_name: "Cà phê mới",
              category_name: "Cà phê",
              units_sold: 3,
              gross_revenue_vnd: 150_000,
              comp_vnd: 0,
              net_revenue_vnd: 150_000,
              share_pct: 60,
              sizes: [{ size_name: "Size Mới", units_sold: 3, net_revenue_vnd: 150_000 }],
            },
          ],
          modifiers: [],
        }}
        defaultExpandedIds={["item-renamed\0Cà phê\0Cà phê mới"]}
      />,
    );

    expect(html).toContain("Cà phê cũ");
    expect(html).toContain("Cà phê mới");
    expect(html).toContain("Size Mới");
    expect(html).not.toContain("Size Cũ");
  });

  it("renders empty states when no items, categories, or modifiers exist", () => {
    const html = renderToStaticMarkup(
      <ProductsPanel
        report={{
          total_units_sold: 0,
          total_net_revenue_vnd: 0,
          categories: [],
          items: [],
          modifiers: [],
        }}
      />,
    );

    expect(html).toContain("Chưa có dữ liệu nhóm món trong kỳ.");
    expect(html).toContain("Chưa có món nào khớp bộ lọc.");
    expect(html).toContain("Chưa có topping/tùy chọn nào được chọn trong kỳ.");
  });
});

describe("ShiftsPanel", () => {
  it("renders active shift banner, KPI cards, and closed shifts with discrepancy badges", () => {
    const html = renderToStaticMarkup(
      <ShiftsPanel
        report={{
          active_shift: {
            id: "active-shift-12345678",
            state: "OPEN",
            opened_at: "2026-12-26T01:00:00Z",
            opener: { display_name: "Lan" },
            opening_float_vnd: 500_000,
          },
          summary: {
            closed_shifts_count: 2,
            discrepancy_shifts_count: 1,
            total_net_cash_sales_vnd: 1_200_000,
            total_net_qr_sales_vnd: 800_000,
            total_pay_in_vnd: 200_000,
            total_pay_out_vnd: 100_000,
            total_cash_difference_vnd: -20_000,
            total_qr_received_difference_vnd: 0,
            total_qr_refunded_difference_vnd: 0,
          },
          shifts: [
            {
              shift_id: "shift-ok-1",
              opened_at: "2026-12-25T01:00:00Z",
              closed_at: "2026-12-25T09:00:00Z",
              opener: { display_name: "An" },
              closer: { display_name: "An" },
              opening_float_vnd: 500_000,
              expected_cash_vnd: 1_000_000,
              observed_cash_vnd: 1_000_000,
              cash_difference_vnd: 0,
              expected_manual_qr_received_vnd: 400_000,
              observed_manual_qr_received_vnd: 400_000,
              manual_qr_received_difference_vnd: 0,
              has_discrepancy: false,
            },
            {
              shift_id: "shift-diff-2",
              opened_at: "2026-12-25T09:30:00Z",
              closed_at: "2026-12-25T16:00:00Z",
              opener: { display_name: "Minh" },
              closer: { display_name: "Hùng" },
              opening_float_vnd: 500_000,
              expected_cash_vnd: 1_100_000,
              observed_cash_vnd: 1_080_000,
              cash_difference_vnd: -20_000,
              expected_manual_qr_received_vnd: 400_000,
              observed_manual_qr_received_vnd: 400_000,
              manual_qr_received_difference_vnd: 0,
              has_discrepancy: true,
            },
          ],
        }}
      />,
    );

    expect(html).toContain('href="/shift"');
    expect(html).toContain("Lan");
    expect(html).toContain("Số ca đã đóng");
    expect(html).toContain("1 ca có chênh lệch");
    expect(html).toContain("Khớp");
    expect(html).toContain("Có lệch");
    expect(html).toContain(formatVND(1_200_000));
    expect(html).toContain(formatVND(800_000));
    expect(html).toContain(`-${formatVND(20_000)}`);
    expect(html).not.toContain("NaN");
  });

  it("shows VietQR received and refunded discrepancies separately without offsetting to 0", () => {
    const html = renderToStaticMarkup(
      <ShiftsPanel
        report={{
          summary: {
            closed_shifts_count: 2,
            discrepancy_shifts_count: 1,
            total_cash_difference_vnd: 0,
            total_qr_received_difference_vnd: 50_000,
            total_qr_refunded_difference_vnd: -50_000,
          },
          shifts: [],
        }}
      />,
    );

    const qrStart = html.indexOf("Tổng chênh lệch VietQR");
    expect(qrStart).toBeGreaterThan(-1);
    const qrCardHtml = html.slice(qrStart, qrStart + 320);

    expect(qrCardHtml).toContain(`Nhận: +${formatVND(50_000)}`);
    expect(qrCardHtml).toContain(`Hoàn: -${formatVND(50_000)}`);
    expect(qrCardHtml).toContain("text-destructive");
    expect(qrCardHtml).not.toContain("text-success");
    expect(qrCardHtml).not.toContain(`Nhận: ${formatVND(0)}`);
  });

  it("renders manual_qr_refunded_difference_vnd in destructive tone and null diffs as muted", () => {
    const html = renderToStaticMarkup(
      <ShiftsPanel
        report={{
          summary: {
            closed_shifts_count: 2,
            discrepancy_shifts_count: 1,
            total_cash_difference_vnd: 0,
            total_qr_received_difference_vnd: 0,
            total_qr_refunded_difference_vnd: -20_000,
          },
          shifts: [
            {
              shift_id: "shift-qr-refund-diff",
              opened_at: "2026-12-26T01:00:00Z",
              closed_at: "2026-12-26T09:00:00Z",
              opener: { display_name: "An" },
              closer: { display_name: "Bình" },
              opening_float_vnd: 500_000,
              expected_cash_vnd: 1_000_000,
              observed_cash_vnd: 1_000_000,
              cash_difference_vnd: 0,
              expected_manual_qr_received_vnd: 400_000,
              observed_manual_qr_received_vnd: 400_000,
              manual_qr_received_difference_vnd: 0,
              manual_qr_refunded_difference_vnd: -20_000,
              has_discrepancy: true,
            },
            {
              shift_id: "shift-null-diff",
              opened_at: "2026-12-25T01:00:00Z",
              closed_at: "2026-12-25T09:00:00Z",
              opener: { display_name: "Chi" },
              closer: { display_name: "Dung" },
              opening_float_vnd: 500_000,
              cash_difference_vnd: undefined,
              manual_qr_received_difference_vnd: undefined,
              manual_qr_refunded_difference_vnd: undefined,
              has_discrepancy: false,
            },
          ],
        }}
      />,
    );

    const diffRowStart = html.indexOf("Bình");
    const nullRowStart = html.indexOf("Dung");
    expect(diffRowStart).toBeGreaterThan(-1);
    expect(nullRowStart).toBeGreaterThan(diffRowStart);

    const diffRowHtml = html.slice(diffRowStart, nullRowStart);
    expect(diffRowHtml).toContain(`Nhận: ${formatVND(0)}`);
    expect(diffRowHtml).toContain(`class="font-bold text-destructive">Hoàn: -${formatVND(20_000)}</div>`);
    expect(diffRowHtml).toContain("Có lệch");

    const nullRowHtml = html.slice(nullRowStart);
    expect(nullRowHtml).toContain('class="font-bold text-muted-foreground">—</div>');
    expect(nullRowHtml).toContain('class="font-bold text-muted-foreground">Nhận: —</div>');
    expect(nullRowHtml).toContain('class="font-bold text-muted-foreground">Hoàn: —</div>');
    expect(nullRowHtml).not.toContain('class="font-bold text-success">—</div>');
  });

  it("renders empty state when there are no closed shifts", () => {
    const html = renderToStaticMarkup(
      <ShiftsPanel
        report={{
          summary: {
            closed_shifts_count: 0,
            discrepancy_shifts_count: 0,
          },
          shifts: [],
        }}
      />,
    );

    expect(html).toContain("Chưa có ca làm việc nào đã đóng trong kỳ.");
  });
});

describe("OperationsPanel", () => {
  it("formats duration values cleanly with em-dash for null/invalid", () => {
    expect(formatDurationSeconds(null)).toBe("—");
    expect(formatDurationSeconds(undefined)).toBe("—");
    expect(formatDurationSeconds(Number.NaN)).toBe("—");
    expect(formatDurationSeconds(18.4)).toBe("18 giây");
    expect(formatDurationSeconds(95.1)).toBe("01:35");
    expect(formatDurationSeconds(180)).toBe("03:00");
  });

  it("renders losses, reason breakdown, KDS speeds, staff roles, and audit link for incidents", () => {
    const html = renderToStaticMarkup(
      <OperationsPanel
        canInspectAudit
        report={{
          losses: {
            cancellations: { count: 2, amount_vnd: 80_000 },
            wastes: { count: 1, amount_vnd: 50_000 },
            remakes: { count: 3, amount_vnd: 120_000 },
            comps: { count: 1, amount_vnd: 40_000 },
            refunds: { count: 1, amount_vnd: 30_000 },
            payment_voids: { count: 1, amount_vnd: 60_000 },
          },
          by_reason: [
            { kind: "CANCELLATION", reason: "ORDER_ENTRY_ERROR", count: 1, amount_vnd: 35_000 },
            { kind: "CANCELLATION", reason: "ITEM_UNAVAILABLE", count: 1, amount_vnd: 45_000 },
            { kind: "WASTE", reason: "PREPARATION_ERROR", count: 1, amount_vnd: 50_000 },
            { kind: "PAYMENT_VOID", reason: "WRONG_METHOD", count: 1, amount_vnd: 60_000 },
          ],
          kds: {
            total_units: 25,
            fulfilled_units: 18,
            cancelled_units: 5,
            wasted_units: 2,
            remake_units: 3,
            waste_rate_pct: 10,
            avg_wait_seconds: 18.5,
            avg_prep_seconds: 95.1,
            avg_total_seconds: 113.6,
            p90_total_seconds: 180,
            avg_handoff_seconds: undefined,
          },
          staff: [
            {
              staff_id: "staff-1",
              display_name: "Minh",
              login_code: "MINH",
              roles: ["CASHIER", "MANAGER"],
              completed_sales_count: 15,
              payments_collected_vnd: 950_000,
              units_prepared_count: 4,
              cancellations_count: 1,
              wastes_count: 0,
              refunds_count: 1,
              payment_voids_count: 1,
            },
          ],
          recent_incidents: [
            {
              occurred_at: "2026-12-26T04:00:00Z",
              kind: "WASTE",
              item_or_label: "Iced Latte",
              amount_vnd: 50_000,
              reason: "PREPARATION_ERROR",
              note: "Đổ tại quầy",
              actor_name: "An",
              approver_name: "Hùng",
              service_session_id: "session-abc-123",
            },
          ],
        }}
      />,
    );

    expect(html).toContain("Làm lại (Remake — tham khảo)");
    expect(html).toContain("Nhập sai đơn");
    expect(html).toContain("Hết món / nguyên liệu");
    expect(html).toContain("Lỗi pha chế");
    expect(html).toContain("Sai phương thức");
    expect(html).toContain("10%");
    expect(html).toContain("19 giây");
    expect(html).toContain("01:35");
    expect(html).toContain("01:54");
    expect(html).toContain("03:00");
    expect(html).toContain("Thu ngân, Quản lý");
    expect(html).toContain("Iced Latte");
    expect(html).toContain("Đổ tại quầy");
    expect(html).toContain("/history/audit?session=session-abc-123");
    expect(html).not.toContain("NaN%");
    expect(html).not.toContain("NaN");
  });

  it("hides audit links when user lacks audit.inspect and renders empty states cleanly", () => {
    const html = renderToStaticMarkup(
      <OperationsPanel
        canInspectAudit={false}
        report={{
          losses: {},
          by_reason: [],
          kds: {
            total_units: 0,
            fulfilled_units: 0,
            waste_rate_pct: undefined,
            avg_wait_seconds: undefined,
            avg_prep_seconds: undefined,
            avg_total_seconds: undefined,
            p90_total_seconds: undefined,
            avg_handoff_seconds: undefined,
          },
          staff: [],
          recent_incidents: [
            {
              occurred_at: "2026-12-26T04:00:00Z",
              kind: "COMP",
              item_or_label: "A001",
              amount_vnd: 30_000,
              reason: "CAFE_ERROR",
              actor_name: "An",
              service_session_id: "session-hidden",
            },
          ],
        }}
      />,
    );

    expect(html).not.toContain("/history/audit");
    expect(html).toContain("Chưa có dữ liệu thất thoát theo lý do trong kỳ.");
    expect(html).toContain("Chưa có hoạt động nhân viên trong kỳ.");
    expect(html).toContain("Lỗi của quán");
    expect(html).not.toContain("NaN%");
  });
});

describe("PrintHandoverButton", () => {
  it("renders 80mm/A4 paper toggle and handover print button", () => {
    const html = renderToStaticMarkup(<PrintHandoverButton shiftId="shift-123" />);

    expect(html).toContain("80mm");
    expect(html).toContain("A4");
    expect(html).toContain("In phiếu kết ca");
    expect(html).toContain('aria-pressed="true"');
  });

  it("supports custom label and compact styling", () => {
    const html = renderToStaticMarkup(
      <PrintHandoverButton shiftId="shift-123" label="In lại phiếu" compact />,
    );

    expect(html).toContain("In lại phiếu");
    expect(html).toContain("80mm");
    expect(html).toContain("A4");
  });
});
