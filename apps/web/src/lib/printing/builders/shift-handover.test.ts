import { describe, expect, it } from "bun:test";
import type { ReportsShiftHandoverResponse } from "@/api/generated/models";
import { formatVND } from "@/lib/utils";
import type {
  PrintDocument,
  PrintKeyValueBlock,
  PrintSectionBlock,
  PrintTableBlock,
} from "../types";
import { buildShiftHandoverDocument } from "./shift-handover";

const PRINTED_AT = new Date("2026-12-26T08:05:00Z");

function getSectionTitles(doc: PrintDocument): string[] {
  return doc.blocks
    .filter((b): b is PrintSectionBlock => b.type === "section")
    .map((b) => b.title);
}

function getBlockAfterSection<T extends PrintDocument["blocks"][number]>(
  doc: PrintDocument,
  title: string,
  expectedType: T["type"],
): T | undefined {
  const idx = doc.blocks.findIndex((b) => b.type === "section" && b.title === title);
  if (idx === -1) return undefined;
  const next = doc.blocks[idx + 1];
  if (next?.type !== expectedType) return undefined;
  return next as T;
}

function makeBaseHandover(): ReportsShiftHandoverResponse {
  return {
    store: {
      store_name: "The MAY Coffee - Nguyễn Huệ",
      address: "123 Nguyễn Huệ, Q.1, TP.HCM",
      hotline: "0909 123 456",
    },
    shift: {
      id: "a1b2c3d4-e5f6-4789-abcd-0123456789ef",
      state: "CLOSED",
      opened_at: "2026-12-26T00:30:00Z",
      closed_at: "2026-12-26T08:00:00Z",
      opener: { id: "u1", display_name: "Nguyễn Văn An", login_code: "an.nv" },
      closer: { id: "u2", display_name: "Trần Thị Bình", login_code: "binh.tt" },
      approver: { id: "u3", display_name: "Lê Quản Lý", login_code: "ql.le" },
    },
    reconciliation: {
      opening_float_vnd: 1_000_000,
      cash_payment_vnd: 200_000,
      cash_payment_void_vnd: 0,
      pay_in_vnd: 0,
      pay_out_vnd: 0,
      cash_refund_vnd: 0,
      expected_cash_vnd: 1_200_000,
      observed_cash_vnd: 1_200_000,
      cash_difference_vnd: 0,
      expected_manual_qr_received_vnd: 150_000,
      observed_manual_qr_received_vnd: 150_000,
      manual_qr_received_difference_vnd: 0,
      manual_qr_refund_vnd: 0,
      observed_manual_qr_refunded_vnd: 0,
      manual_qr_refunded_difference_vnd: 0,
    },
    cash_movements: [],
    discrepancies: [],
  };
}

describe("buildShiftHandoverDocument (extended handover slip)", () => {
  it("prints average order value, payment methods, nested categories/items, service modes, and promotions in exact order", () => {
    const data: ReportsShiftHandoverResponse = {
      ...makeBaseHandover(),
      sales_summary: {
        completed_sales_count: 5,
        average_order_value_vnd: 70_000,
        units_sold: 8,
        gross_sales_vnd: 400_000,
        discount_vnd: 50_000,
        comp_vnd: 0,
        net_revenue_vnd: 350_000,
        cancelled_units: 0,
        wasted_units: 0,
        remake_units: 0,
        refunded_vnd: 0,
      },
      payment_methods: [
        {
          method: "CASH",
          received_count: 3,
          received_vnd: 200_000,
          refunded_vnd: 0,
          net_collected_vnd: 200_000,
        },
        {
          method: "MANUAL_QR",
          received_count: 2,
          received_vnd: 150_000,
          refunded_vnd: 0,
          net_collected_vnd: 150_000,
        },
      ],
      categories: [
        {
          category_name: "Cà phê",
          units_sold: 5,
          net_revenue_vnd: 210_000,
          items: [
            { item_name: "Cà phê sữa đá", units_sold: 3, net_revenue_vnd: 120_000 },
            { item_name: "Bạc xỉu", units_sold: 2, net_revenue_vnd: 90_000 },
          ],
        },
        {
          category_name: "Trà trái cây",
          units_sold: 3,
          net_revenue_vnd: 140_000,
          items: [{ item_name: "Trà đào cam sả", units_sold: 3, net_revenue_vnd: 140_000 }],
        },
      ],
      service_modes: [
        { service_mode: "DINE_IN", sales_count: 3, net_revenue_vnd: 220_000 },
        { service_mode: "TAKEAWAY", sales_count: 2, net_revenue_vnd: 130_000 },
      ],
      promotions: {
        promotions: [
          {
            promotion_id: "promo-1",
            promotion_name: "Giảm 15% giờ vàng",
            bill_count: 2,
            discount_vnd: 50_000,
          },
        ],
        no_promotion_sales_count: 3,
        no_promotion_net_revenue_vnd: 210_000,
      },
      cash_movements: [
        {
          id: "m1",
          occurred_at: "2026-12-26T02:15:00Z",
          method: "PAY_IN",
          amount_vnd: 100_000,
          reason: "ADD_CHANGE_FUND",
        },
      ],
      discrepancies: [
        {
          dimension: "CASH",
          expected_vnd: 1_200_000,
          observed_vnd: 1_190_000,
          difference_vnd: -10_000,
          reason: "CASH_COUNT_DIFFERENCE",
        },
      ],
    };

    const doc = buildShiftHandoverDocument(data, "Lê Quản Lý", PRINTED_AT);

    // Exact block section order per Spec §5.3E
    expect(getSectionTitles(doc)).toEqual([
      "Tổng quan bán hàng trong ca",
      "Phương thức thanh toán",
      "Đối soát quỹ tiền mặt",
      "Đối soát chuyển khoản VietQR",
      "Món và Nhóm món",
      "Nguồn đơn hàng",
      "Chương trình khuyến mãi",
      "Thu / Chi trong ca",
      "Ghi chú chênh lệch",
    ]);

    // 1. Sales summary includes Trung bình hóa đơn
    const salesKv = getBlockAfterSection<PrintKeyValueBlock>(
      doc,
      "Tổng quan bán hàng trong ca",
      "kv",
    );
    expect(salesKv?.rows).toContainEqual({
      label: "Trung bình hóa đơn",
      value: formatVND(70_000),
    });

    // 2. Payment methods kv
    const paymentKv = getBlockAfterSection<PrintKeyValueBlock>(
      doc,
      "Phương thức thanh toán",
      "kv",
    );
    expect(paymentKv?.rows).toEqual([
      { label: "+Tiền mặt (3)", value: formatVND(200_000) },
      { label: "+VietQR (2)", value: formatVND(150_000) },
    ]);

    // 3. Categories + nested items 3-column table
    const categoryTable = getBlockAfterSection<PrintTableBlock>(doc, "Món và Nhóm món", "table");
    expect(categoryTable).toEqual({
      type: "table",
      columns: [
        { label: "Tên", align: "left" },
        { label: "SL", align: "right" },
        { label: "Doanh thu", align: "right" },
      ],
      rows: [
        ["CÀ PHÊ", "5", formatVND(210_000)],
        ["  Cà phê sữa đá", "3", formatVND(120_000)],
        ["  Bạc xỉu", "2", formatVND(90_000)],
        ["TRÀ TRÁI CÂY", "3", formatVND(140_000)],
        ["  Trà đào cam sả", "3", formatVND(140_000)],
      ],
    });

    // 4. Service modes 3-column table
    const serviceTable = getBlockAfterSection<PrintTableBlock>(doc, "Nguồn đơn hàng", "table");
    expect(serviceTable).toEqual({
      type: "table",
      columns: [
        { label: "Tên", align: "left" },
        { label: "Số HĐ", align: "right" },
        { label: "Doanh thu", align: "right" },
      ],
      rows: [
        ["Tại chỗ", "3", formatVND(220_000)],
        ["Mang về", "2", formatVND(130_000)],
      ],
    });

    // 5. Promotions 3-column table with applied promo + Không có CTKM
    const promoTable = getBlockAfterSection<PrintTableBlock>(
      doc,
      "Chương trình khuyến mãi",
      "table",
    );
    expect(promoTable).toEqual({
      type: "table",
      columns: [
        { label: "Tên", align: "left" },
        { label: "Số HĐ", align: "right" },
        { label: "Giá trị", align: "right" },
      ],
      rows: [
        ["Giảm 15% giờ vàng", "2", `-${formatVND(50_000)}`],
        ["Không có CTKM", "3", formatVND(210_000)],
      ],
    });

    // No forbidden non-existent domain placeholders
    const serialized = JSON.stringify(doc);
    expect(serialized).not.toContain("VAT");
    expect(serialized).not.toContain("Phí phục vụ");
    expect(serialized).not.toContain("Phí giao hàng");
    expect(serialized).not.toContain("Hoa hồng");
    expect(serialized).not.toContain("Số khách");
    expect(serialized).not.toContain("Phiếu thu nợ");
  });

  it("handles empty shift safely: omits categories, formats null AOV as '—', prints Không có CTKM row with 0", () => {
    const data: ReportsShiftHandoverResponse = {
      ...makeBaseHandover(),
      sales_summary: {
        completed_sales_count: 0,
        average_order_value_vnd: null as unknown as number,
        units_sold: 0,
        gross_sales_vnd: 0,
        discount_vnd: 0,
        comp_vnd: 0,
        net_revenue_vnd: 0,
        cancelled_units: 0,
        wasted_units: 0,
        remake_units: 0,
        refunded_vnd: 0,
      },
      payment_methods: [
        { method: "CASH", received_count: 0, net_collected_vnd: 0 },
        { method: "MANUAL_QR", received_count: 0, net_collected_vnd: 0 },
      ],
      categories: [],
      service_modes: [
        { service_mode: "DINE_IN", sales_count: 0, net_revenue_vnd: 0 },
        { service_mode: "TAKEAWAY", sales_count: 0, net_revenue_vnd: 0 },
      ],
      promotions: {
        promotions: [],
        no_promotion_sales_count: 0,
        no_promotion_net_revenue_vnd: 0,
      },
    };

    const doc = buildShiftHandoverDocument(data, "Thu Ngân", PRINTED_AT);

    expect(getSectionTitles(doc)).toEqual([
      "Tổng quan bán hàng trong ca",
      "Phương thức thanh toán",
      "Đối soát quỹ tiền mặt",
      "Đối soát chuyển khoản VietQR",
      "Nguồn đơn hàng",
      "Chương trình khuyến mãi",
    ]);

    const salesKv = getBlockAfterSection<PrintKeyValueBlock>(
      doc,
      "Tổng quan bán hàng trong ca",
      "kv",
    );
    const aovRow = salesKv?.rows.find((r) => r.label === "Trung bình hóa đơn");
    expect(aovRow).toEqual({ label: "Trung bình hóa đơn", value: "—" });
    expect(JSON.stringify(doc)).not.toContain("NaN");

    const paymentKv = getBlockAfterSection<PrintKeyValueBlock>(
      doc,
      "Phương thức thanh toán",
      "kv",
    );
    expect(paymentKv?.rows).toEqual([
      { label: "+Tiền mặt (0)", value: formatVND(0) },
      { label: "+VietQR (0)", value: formatVND(0) },
    ]);

    const promoTable = getBlockAfterSection<PrintTableBlock>(
      doc,
      "Chương trình khuyến mãi",
      "table",
    );
    expect(promoTable?.rows).toEqual([["Không có CTKM", "0", formatVND(0)]]);
  });

  it("omits Không có CTKM row when all orders used promotions", () => {
    const data: ReportsShiftHandoverResponse = {
      ...makeBaseHandover(),
      sales_summary: {
        completed_sales_count: 2,
        average_order_value_vnd: 50_000,
        units_sold: 2,
        gross_sales_vnd: 120_000,
        discount_vnd: 20_000,
        comp_vnd: 0,
        net_revenue_vnd: 100_000,
      },
      promotions: {
        promotions: [
          {
            promotion_id: "promo-all",
            promotion_name: "Đồng giá sáng",
            bill_count: 2,
            discount_vnd: 20_000,
          },
        ],
        no_promotion_sales_count: 0,
        no_promotion_net_revenue_vnd: 0,
      },
    };

    const doc = buildShiftHandoverDocument(data, "Thu Ngân", PRINTED_AT);

    const promoTable = getBlockAfterSection<PrintTableBlock>(
      doc,
      "Chương trình khuyến mãi",
      "table",
    );
    expect(promoTable?.rows).toEqual([["Đồng giá sáng", "2", `-${formatVND(20_000)}`]]);
    expect(JSON.stringify(promoTable)).not.toContain("Không có CTKM");
  });

  it("falls back to raw method and service mode strings for unknown codes", () => {
    const data: ReportsShiftHandoverResponse = {
      ...makeBaseHandover(),
      payment_methods: [{ method: "CARD", received_count: 1, net_collected_vnd: 80_000 }],
      service_modes: [{ service_mode: "DELIVERY", sales_count: 1, net_revenue_vnd: 80_000 }],
    };

    const doc = buildShiftHandoverDocument(data, "Thu Ngân", PRINTED_AT);

    const paymentKv = getBlockAfterSection<PrintKeyValueBlock>(
      doc,
      "Phương thức thanh toán",
      "kv",
    );
    expect(paymentKv?.rows).toEqual([{ label: "+CARD (1)", value: formatVND(80_000) }]);

    const serviceTable = getBlockAfterSection<PrintTableBlock>(doc, "Nguồn đơn hàng", "table");
    expect(serviceTable?.rows).toEqual([["DELIVERY", "1", formatVND(80_000)]]);
  });
});
