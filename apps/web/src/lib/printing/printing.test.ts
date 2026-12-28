import { readFileSync } from "node:fs";
import { describe, expect, it } from "bun:test";
import type {
  ReportsOverviewReportResponse,
  ReportsProductsReportResponse,
  ReportsShiftHandoverResponse,
} from "@/api/generated/models";
import {
  buildBusinessReportDocument,
  buildPromotionsReportDocument,
} from "./builders/business-report";
import { buildShiftHandoverDocument } from "./builders/shift-handover";
import {
  createPrintService,
  HANDOVER_PAPER_STORAGE_KEY,
  type PrintStorage,
} from "./service";
import {
  BrowserPrintTransport,
  renderPrintBatchHTML,
  renderPrintDocumentHTML,
} from "./transports/browser-print";
import type {
  PrintDocument,
  PrintOptions,
  PrintPaperSize,
  PrintTransport,
} from "./types";

function makeClosedHandoverFixture(): ReportsShiftHandoverResponse {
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
    sales_summary: {
      completed_sales_count: 42,
      units_sold: 68,
      gross_sales_vnd: 3_500_000,
      discount_vnd: 120_000,
      comp_vnd: 150_000,
      net_revenue_vnd: 3_230_000,
      cancelled_units: 2,
      cancelled_vnd: 90_000,
      wasted_units: 1,
      remake_units: 3,
      refunded_vnd: 50_000,
    },
    reconciliation: {
      opening_float_vnd: 1_000_000,
      cash_payment_vnd: 2_100_000,
      cash_payment_void_vnd: 45_000,
      pay_in_vnd: 200_000,
      pay_out_vnd: 100_000,
      cash_refund_vnd: 50_000,
      expected_cash_vnd: 3_105_000,
      observed_cash_vnd: 3_095_000,
      cash_difference_vnd: -10_000,
      manual_qr_payment_vnd: 1_250_000,
      manual_qr_payment_void_vnd: 0,
      expected_manual_qr_received_vnd: 1_250_000,
      observed_manual_qr_received_vnd: 1_250_000,
      manual_qr_received_difference_vnd: 0,
      manual_qr_refund_vnd: 30_000,
      observed_manual_qr_refunded_vnd: 20_000,
      manual_qr_refunded_difference_vnd: -10_000,
    },
    cash_movements: [
      {
        id: "m1",
        occurred_at: "2026-12-26T02:15:00Z",
        method: "PAY_IN",
        amount_vnd: 200_000,
        reason: "ADD_CHANGE_FUND",
        note: "Đổi tiền lẻ đầu trưa",
      },
      {
        id: "m2",
        occurred_at: "2026-12-26T05:40:00Z",
        method: "PAY_OUT",
        amount_vnd: 100_000,
        reason: "OTHER",
        note: "Mua đá viên gấp",
      },
    ],
    discrepancies: [
      {
        dimension: "CASH",
        expected_vnd: 3_105_000,
        observed_vnd: 3_095_000,
        difference_vnd: -10_000,
        reason: "CASH_COUNT_DIFFERENCE",
        note: "Thiếu 1 tờ 10k",
      },
    ],
  };
}

function makeClosingHandoverFixture(): ReportsShiftHandoverResponse {
  return {
    store: {
      store_name: "The MAY Coffee",
      address: "",
      hotline: "",
    },
    shift: {
      id: "ff001122-3344-5566-7788-99aabbccdde0",
      state: "CLOSING",
      opened_at: "2026-12-26T06:00:00Z",
      opener: { id: "u1", display_name: "Thu Ngân Ca Chiều", login_code: "tn2" },
    },
    sales_summary: {
      completed_sales_count: 5,
      units_sold: 7,
      gross_sales_vnd: 350_000,
      comp_vnd: 0,
      net_revenue_vnd: 350_000,
      cancelled_units: 0,
      wasted_units: 0,
      remake_units: 0,
      refunded_vnd: 0,
    },
    reconciliation: {
      opening_float_vnd: 500_000,
      cash_payment_vnd: 250_000,
      cash_payment_void_vnd: 0,
      pay_in_vnd: 0,
      pay_out_vnd: 0,
      cash_refund_vnd: 0,
      expected_cash_vnd: 750_000,
      observed_cash_vnd: undefined,
      cash_difference_vnd: undefined,
      expected_manual_qr_received_vnd: 100_000,
      observed_manual_qr_received_vnd: null as unknown as number,
      manual_qr_received_difference_vnd: null as unknown as number,
      manual_qr_refund_vnd: 0,
      observed_manual_qr_refunded_vnd: undefined,
      manual_qr_refunded_difference_vnd: undefined,
    },
    cash_movements: [],
    discrepancies: [],
  };
}

function makeOverviewFixture(): ReportsOverviewReportResponse {
  return {
    from: "2026-12-20",
    to: "2026-12-26",
    totals: {
      completed_sales_count: 120,
      units_sold: 215,
      gross_sales_vnd: 10_500_000,
      discount_vnd: 250_000,
      comp_vnd: 300_000,
      net_revenue_vnd: 9_950_000,
      average_order_value_vnd: 85_000,
      cancelled_vnd: 150_000,
      refunded_vnd: 100_000,
      total_net_collected_vnd: 9_850_000,
    },
    payment_methods: [
      {
        method: "CASH",
        received_vnd: 6_100_000,
        received_count: 75,
        refunded_vnd: 100_000,
        refunded_count: 2,
        net_collected_vnd: 6_000_000,
        share_pct: 59.4,
      },
      {
        method: "MANUAL_QR",
        received_vnd: 4_100_000,
        received_count: 45,
        refunded_vnd: 0,
        refunded_count: 0,
        net_collected_vnd: 4_100_000,
        share_pct: 40.6,
      },
    ],
    service_modes: [
      {
        service_mode: "DINE_IN",
        sales_count: 80,
        units_sold: 150,
        net_revenue_vnd: 7_000_000,
        average_order_value_vnd: 87_500,
        share_pct: 68.6,
      },
      {
        service_mode: "TAKEAWAY",
        sales_count: 40,
        units_sold: 65,
        net_revenue_vnd: 3_200_000,
        average_order_value_vnd: 80_000,
        share_pct: 31.4,
      },
    ],
    days: [
      {
        date: "2026-12-25",
        sales_count: 55,
        units_sold: 95,
        cash_net_vnd: 2_800_000,
        manual_qr_net_vnd: 1_900_000,
        refunded_vnd: 50_000,
        discount_vnd: 110_000,
        comp_vnd: 100_000,
        net_revenue_vnd: 4_590_000,
      },
      {
        date: "2026-12-26",
        sales_count: 65,
        units_sold: 120,
        cash_net_vnd: 3_200_000,
        manual_qr_net_vnd: 2_200_000,
        refunded_vnd: 50_000,
        discount_vnd: 140_000,
        comp_vnd: 200_000,
        net_revenue_vnd: 5_360_000,
      },
    ],
  };
}

function makeProductsFixture(): ReportsProductsReportResponse {
  const items = Array.from({ length: 18 }, (_, idx) => ({
    menu_item_id: `item-${idx + 1}`,
    category_name: idx % 2 === 0 ? "Cà phê" : "Trà sữa",
    item_name: `Món số ${idx + 1}`,
    units_sold: idx < 16 ? 20 - idx : 0,
    gross_revenue_vnd: idx < 16 ? (20 - idx) * 45_000 : 0,
    comp_vnd: 0,
    net_revenue_vnd: idx < 16 ? (20 - idx) * 45_000 : 0,
    share_pct: idx < 16 ? 6.25 : 0,
  }));
  return {
    from: "2026-12-20",
    to: "2026-12-26",
    items,
    total_units_sold: 200,
    total_net_revenue_vnd: 9_000_000,
  };
}

describe("buildShiftHandoverDocument", () => {
  it("builds a complete 80mm handover document for CLOSED shift with movements and discrepancies", () => {
    const doc = buildShiftHandoverDocument(
      makeClosedHandoverFixture(),
      "Lê Quản Lý",
      new Date("2026-12-26T08:05:00Z"),
    );

    expect(doc.defaultPaper).toBe("80mm");
    expect(doc.id).toContain("a1b2c3d4");

    const header = doc.blocks.find((b) => b.type === "header");
    expect(header).toEqual({
      type: "header",
      storeName: "The MAY Coffee - Nguyễn Huệ",
      title: "PHIẾU KẾT CA",
      lines: ["123 Nguyễn Huệ, Q.1, TP.HCM", "Hotline: 0909 123 456"],
    });

    const meta = doc.blocks.find((b) => b.type === "meta");
    expect(meta?.type).toBe("meta");
    if (meta?.type === "meta") {
      expect(meta.items.some((i) => i.label === "Trạng thái" && i.value === "Đã đóng")).toBe(true);
      expect(meta.items.some((i) => i.label === "Người duyệt" && i.value === "Lê Quản Lý")).toBe(
        true,
      );
      expect(meta.items.some((i) => i.label === "Mã ca" && i.value.startsWith("A1B2C3D4"))).toBe(
        true,
      );
    }

    const kvBlocks = doc.blocks.filter((b) => b.type === "kv");
    const allKvRows = kvBlocks.flatMap((b) => (b.type === "kv" ? b.rows : []));

    const discountRow = allKvRows.find((r) => r.label === "Giảm giá");
    expect(discountRow?.value).toBe("120.000\u00a0₫");

    const cashDiffRow = allKvRows.find((r) => r.label === "Chênh lệch tiền mặt");
    expect(cashDiffRow?.emphasis).toBe("danger");
    expect(cashDiffRow?.value).toContain("-");

    const cashVoidRow = allKvRows.find((r) => r.label === "Hủy bút toán tiền mặt");
    expect(cashVoidRow).toBeDefined();

    const qrReceivedDiffRow = allKvRows.find((r) => r.label === "Chênh lệch QR nhận");
    expect(qrReceivedDiffRow?.emphasis).not.toBe("danger");

    const qrRefundDiffRow = allKvRows.find((r) => r.label === "Chênh lệch QR hoàn");
    expect(qrRefundDiffRow?.emphasis).toBe("danger");

    const sectionTitles = doc.blocks
      .filter((b) => b.type === "section")
      .map((b) => (b.type === "section" ? b.title : ""));
    expect(sectionTitles).toContain("Tổng quan bán hàng trong ca");
    expect(sectionTitles).toContain("Đối soát quỹ tiền mặt");
    expect(sectionTitles).toContain("Đối soát chuyển khoản VietQR");
    expect(sectionTitles).toContain("Thu / Chi trong ca");
    expect(sectionTitles).toContain("Ghi chú chênh lệch");

    const signatures = doc.blocks.find((b) => b.type === "signatures");
    expect(signatures).toEqual({
      type: "signatures",
      labels: ["Thu ngân bàn giao", "Quản lý xác nhận"],
    });

    const footer = doc.blocks.find((b) => b.type === "footer");
    expect(footer?.type).toBe("footer");
    if (footer?.type === "footer") {
      expect(footer.text).toContain("In lúc");
      expect(footer.text).toContain("bởi Lê Quản Lý");
    }
  });

  it("renders '—' for nullable observed values and omits empty optional sections on CLOSING shift", () => {
    const doc = buildShiftHandoverDocument(
      makeClosingHandoverFixture(),
      "Thu Ngân",
      new Date("2026-12-26T09:00:00Z"),
    );

    const header = doc.blocks.find((b) => b.type === "header");
    if (header?.type === "header") {
      expect(header.lines).toEqual([]);
    }

    const meta = doc.blocks.find((b) => b.type === "meta");
    if (meta?.type === "meta") {
      expect(
        meta.items.some((i) => i.label === "Trạng thái" && i.value === "Đang đối soát"),
      ).toBe(true);
      expect(meta.items.some((i) => i.label === "Người duyệt")).toBe(false);
    }

    const allKvRows = doc.blocks
      .filter((b) => b.type === "kv")
      .flatMap((b) => (b.type === "kv" ? b.rows : []));

    expect(allKvRows.find((r) => r.label === "Tiền mặt thực kiểm")?.value).toBe("—");
    expect(allKvRows.find((r) => r.label === "Chênh lệch tiền mặt")?.value).toBe("—");
    expect(allKvRows.find((r) => r.label === "QR nhận thực kiểm")?.value).toBe("—");
    expect(allKvRows.find((r) => r.label === "Chênh lệch QR nhận")?.value).toBe("—");
    expect(allKvRows.find((r) => r.label === "QR hoàn thực kiểm")?.value).toBe("—");
    expect(allKvRows.find((r) => r.label === "Hủy bút toán tiền mặt")).toBeUndefined();

    const sectionTitles = doc.blocks
      .filter((b) => b.type === "section")
      .map((b) => (b.type === "section" ? b.title : ""));
    expect(sectionTitles).not.toContain("Thu / Chi trong ca");
    expect(sectionTitles).not.toContain("Ghi chú chênh lệch");
  });
});

describe("buildBusinessReportDocument", () => {
  it("builds an A4 business report with KPI summary, payment/service tables, daily totals, and top 15 items", () => {
    const doc = buildBusinessReportDocument({
      storeName: "The MAY Coffee",
      storeAddress: "123 Nguyễn Huệ",
      storeHotline: "0909 123 456",
      periodLabel: "20/12/2026 – 26/12/2026",
      printedBy: "Quản Lý",
      printedAt: new Date("2026-12-26T10:00:00Z"),
      overview: makeOverviewFixture(),
      products: makeProductsFixture(),
    });

    expect(doc.defaultPaper).toBe("a4");

    const header = doc.blocks.find((b) => b.type === "header");
    expect(header).toEqual({
      type: "header",
      storeName: "The MAY Coffee",
      title: "BÁO CÁO KINH DOANH",
      lines: ["123 Nguyễn Huệ", "Hotline: 0909 123 456"],
    });

    const summaryKvRows = doc.blocks
      .filter((b) => b.type === "kv")
      .flatMap((b) => (b.type === "kv" ? b.rows : []));
    expect(summaryKvRows.find((r) => r.label === "Giảm giá")?.value).toBe("250.000\u00a0₫");

    const tables = doc.blocks.filter((b) => b.type === "table");
    // Payment methods, Service modes, Daily breakdown, Top 15 items
    expect(tables).toHaveLength(4);

    const dailyTable = tables[2];
    if (dailyTable?.type === "table") {
      expect(dailyTable.columns.map((c) => c.label)).toEqual([
        "Ngày",
        "Số đơn",
        "Số món",
        "Tiền mặt ròng",
        "VietQR ròng",
        "Giảm giá",
        "Miễn phí",
        "Hoàn tiền",
        "Doanh thu thuần",
      ]);
      expect(dailyTable.rows).toHaveLength(2);
      expect(dailyTable.rows[0]?.[5]).toBe("110.000\u00a0₫");
      expect(dailyTable.rows[0]?.[6]).toBe("100.000\u00a0₫");
      expect(dailyTable.rows[0]?.[7]).toBe("50.000\u00a0₫");
      expect(dailyTable.footerRow?.[0]).toBe("Tổng cộng");
      expect(dailyTable.footerRow?.[5]).toBe("250.000\u00a0₫");
      expect(dailyTable.footerRow?.[6]).toBe("300.000\u00a0₫");
      expect(dailyTable.footerRow?.[7]).toBe("100.000\u00a0₫");
    }

    const topItemsTable = tables[3];
    if (topItemsTable?.type === "table") {
      expect(topItemsTable.rows).toHaveLength(15);
      expect(topItemsTable.rows[0]?.[1]).toBe("Món số 1");
      expect(topItemsTable.rows[14]?.[1]).toBe("Món số 15");
    }
  });

  it("omits top items table when products is absent or all items have 0 units sold", () => {
    const docNoProducts = buildBusinessReportDocument({
      storeName: "The MAY Coffee",
      periodLabel: "Hôm nay",
      printedBy: "Quản Lý",
      overview: makeOverviewFixture(),
    });
    expect(docNoProducts.blocks.filter((b) => b.type === "table")).toHaveLength(3);

    const docZeroProducts = buildBusinessReportDocument({
      storeName: "The MAY Coffee",
      periodLabel: "Hôm nay",
      printedBy: "Quản Lý",
      overview: makeOverviewFixture(),
      products: {
        items: [{ menu_item_id: "1", item_name: "Cà phê", category_name: "Cà phê", units_sold: 0 }],
      },
    });
    expect(docZeroProducts.blocks.filter((b) => b.type === "table")).toHaveLength(3);
  });
});

describe("buildPromotionsReportDocument", () => {
  it("builds an A4 promotions report with summary kv and nested Campaign/Promotion rows", () => {
    const doc = buildPromotionsReportDocument({
      storeName: "The MAY Coffee",
      periodLabel: "20/12/2026 – 26/12/2026",
      printedBy: "Quản Lý",
      printedAt: new Date("2026-12-26T10:00:00Z"),
      report: {
        from: "2026-12-20",
        to: "2026-12-26",
        total_discount_vnd: 90_000,
        bill_count: 4,
        campaigns: [
          {
            campaign_id: "camp-1",
            campaign_name: "Mừng khai trương",
            bill_count: 4,
            discount_vnd: 90_000,
            promotions: [
              {
                promotion_id: "promo-1",
                promotion_name: "Cà phê -20%",
                bill_count: 3,
                discount_vnd: 60_000,
              },
              {
                promotion_id: "promo-2",
                promotion_name: "Bill lớn -10%",
                bill_count: 2,
                discount_vnd: 30_000,
              },
            ],
          },
        ],
      },
    });

    expect(doc.defaultPaper).toBe("a4");
    const kvRows = doc.blocks
      .filter((b) => b.type === "kv")
      .flatMap((b) => (b.type === "kv" ? b.rows : []));
    expect(kvRows.find((r) => r.label === "Tổng giảm giá")?.value).toBe("90.000\u00a0₫");
    expect(kvRows.find((r) => r.label === "Số bill được giảm")?.value).toBe("4");

    const table = doc.blocks.find((b) => b.type === "table");
    expect(table?.type).toBe("table");
    if (table?.type === "table") {
      expect(table.rows).toHaveLength(3);
      expect(table.rows[0]).toEqual(["Mừng khai trương", "4", "90.000\u00a0₫"]);
      expect(table.rows[1]?.[0]).toContain("Cà phê -20%");
      expect(table.rows[2]?.[0]).toContain("Bill lớn -10%");
      expect(table.footerRow).toEqual(["Tổng cộng", "4", "90.000\u00a0₫"]);
    }
  });

  it("prints empty state note when there are no discounted bills", () => {
    const doc = buildPromotionsReportDocument({
      storeName: "The MAY Coffee",
      periodLabel: "Hôm nay",
      printedBy: "Quản Lý",
      report: { total_discount_vnd: 0, bill_count: 0, campaigns: [] },
    });

    expect(doc.blocks.filter((b) => b.type === "table")).toHaveLength(0);
    const note = doc.blocks.find((b) => b.type === "note");
    expect(note?.type).toBe("note");
    if (note?.type === "note") {
      expect(note.lines).toContain("Không có bill nào được giảm giá trong kỳ này");
    }
  });
});

describe("renderPrintDocumentHTML", () => {
  it("escapes HTML entities across all fields and emits data-paper attributes", () => {
    const doc: PrintDocument = {
      id: 'doc-"1"&<x>',
      title: "<script>alert(1)</script>",
      defaultPaper: "80mm",
      blocks: [
        {
          type: "header",
          storeName: `Quán <script>alert("xss")</script> & 'Bạn'`,
          title: `PHIẾU "TEST"`,
          lines: [`<img src=x onerror=alert(1)>`],
        },
        {
          type: "meta",
          items: [{ label: "Người <in>", value: `"Admin" & 'Staff'` }],
        },
        { type: "section", title: "Mục & <chi tiết>" },
        {
          type: "kv",
          rows: [{ label: "Chênh <lệch>", value: "-10.000 ₫", emphasis: "danger" }],
        },
        {
          type: "table",
          columns: [{ label: "Món <1>", align: "left" }],
          rows: [[`<script>bad()</script> & "quote"`]],
          footerRow: [`Tổng & '1'`],
        },
        { type: "note", title: "Ghi <chú>", lines: [`Dòng '1' & "2"`] },
        { type: "signatures", labels: [`Thu <ngân>`] },
        { type: "footer", text: `In bởi <bạn>` },
      ],
    };

    const html80 = renderPrintDocumentHTML(doc, "80mm");
    expect(html80).toContain('data-paper="80mm"');
    expect(html80).toContain('data-emphasis="danger"');
    expect(html80).not.toContain("<script>");
    expect(html80).not.toContain("<img");
    expect(html80).toContain("&lt;script&gt;alert(&quot;xss&quot;)&lt;/script&gt;");
    expect(html80).toContain("&amp; &#39;Bạn&#39;");
    expect(html80).toContain("&lt;img src=x onerror=alert(1)&gt;");

    const htmlA4 = renderPrintDocumentHTML(doc, "a4");
    expect(htmlA4).toContain('data-paper="a4"');
  });
});

describe("createPrintService", () => {
  it("delegates printing to active mock transport and supports swapping transports", async () => {
    const printed: Array<{ doc: PrintDocument; options: PrintOptions }> = [];
    const mock80Transport: PrintTransport = {
      id: "escpos-mock",
      supportedPapers: ["80mm"],
      async print(doc, options) {
        printed.push({ doc, options });
      },
      async printBatch(docs, options) {
        for (const doc of docs) {
          printed.push({ doc, options });
        }
      },
    };
    const mockA4Transport: PrintTransport = {
      id: "a4-mock",
      supportedPapers: ["80mm", "a4"],
      async print(doc, options) {
        printed.push({ doc, options });
      },
      async printBatch(docs, options) {
        for (const doc of docs) {
          printed.push({ doc, options });
        }
      },
    };

    const service = createPrintService(mock80Transport);
    expect(service.getActiveTransport().id).toBe("escpos-mock");
    expect(service.listTransports().map((t) => t.id)).toEqual(["escpos-mock"]);

    const doc = buildShiftHandoverDocument(makeClosingHandoverFixture(), "An");
    await service.print(doc);
    expect(printed).toHaveLength(1);
    expect(printed[0]?.options.paper).toBe("80mm");

    await expect(service.print(doc, "a4")).rejects.toThrow();

    service.registerTransport(mockA4Transport);
    service.setActiveTransport("a4-mock");
    expect(service.getActiveTransport().id).toBe("a4-mock");
    await service.print(doc, "a4");
    expect(printed).toHaveLength(2);
    expect(printed[1]?.options.paper).toBe("a4");

    expect(() => service.setActiveTransport("nonexistent")).toThrow();
  });

  it("persists and reads handoverPaper safely across valid, invalid, and throwing storage", () => {
    const map = new Map<string, string>();
    const memoryStorage: PrintStorage = {
      getItem: (key) => map.get(key) ?? null,
      setItem: (key, val) => {
        map.set(key, val);
      },
    };
    const dummyTransport: PrintTransport = {
      id: "dummy",
      supportedPapers: ["80mm", "a4"],
      async print() {},
      async printBatch() {},
    };

    const svc = createPrintService(dummyTransport, memoryStorage);
    expect(svc.getHandoverPaper()).toBe("80mm");

    svc.setHandoverPaper("a4");
    expect(map.get(HANDOVER_PAPER_STORAGE_KEY)).toBe("a4");
    expect(svc.getHandoverPaper()).toBe("a4");

    map.set(HANDOVER_PAPER_STORAGE_KEY, "letter" as PrintPaperSize);
    expect(svc.getHandoverPaper()).toBe("80mm");

    const throwingStorage: PrintStorage = {
      getItem() {
        throw new Error("SecurityError");
      },
      setItem() {
        throw new Error("QuotaExceededError");
      },
    };
    const safeSvc = createPrintService(dummyTransport, throwingStorage);
    expect(safeSvc.getHandoverPaper()).toBe("80mm");
    expect(() => safeSvc.setHandoverPaper("a4")).not.toThrow();
  });

  it("routes printBatch to active transport, defaults paper from docs[0], validates paper support, and no-ops on empty batch", async () => {
    const batches: Array<{ docs: readonly PrintDocument[]; options: PrintOptions }> = [];
    const labelTransport: PrintTransport = {
      id: "label-mock",
      supportedPapers: ["80mm", "58mm", "label_50x30"],
      async print() {},
      async printBatch(docs, options) {
        batches.push({ docs, options });
      },
    };

    const service = createPrintService(labelTransport);

    // Empty batch is a clean no-op
    await service.printBatch([], "label_40x30");
    expect(batches).toHaveLength(0);

    const cupLabelDoc: PrintDocument = {
      id: "cup-1",
      title: "Tem ly #1",
      kind: "cup_label",
      defaultPaper: "label_50x30",
      blocks: [
        {
          type: "cup-label",
          serviceBadge: "Bàn 05",
          indexText: "1/2",
          timeText: "10:15",
          itemName: "Cà phê sữa đá",
          sizeName: "L",
          modifiersText: "Ít đường, Ít đá",
          note: "Không ống hút",
          priceText: "39.000 ₫",
        },
      ],
    };

    await service.printBatch([cupLabelDoc], "label_50x30");
    expect(batches).toHaveLength(1);
    expect(batches[0]?.options.paper).toBe("label_50x30");
    expect(batches[0]?.docs).toHaveLength(1);

    // Default paper falls back to docs[0].defaultPaper
    await service.printBatch([cupLabelDoc]);
    expect(batches).toHaveLength(2);
    expect(batches[1]?.options.paper).toBe("label_50x30");

    // Unsupported paper rejects
    await expect(service.printBatch([cupLabelDoc], "label_40x30")).rejects.toThrow();
  });
});

interface FakeElement {
  tagName: string;
  id: string;
  innerHTML: string;
  textContent: string | null;
  scrollHeight: number;
  style: Record<string, string>;
  attributes: Map<string, string>;
  removed: boolean;
  setAttribute(name: string, value: string): void;
  getAttribute(name: string): string | null;
  removeAttribute(name: string): void;
  remove(): void;
}

function createFakeElement(tagName: string, scrollHeight = 0): FakeElement {
  const attributes = new Map<string, string>();
  const el: FakeElement = {
    tagName,
    id: "",
    innerHTML: "",
    textContent: null,
    scrollHeight,
    style: {},
    attributes,
    removed: false,
    setAttribute(name: string, value: string) {
      attributes.set(name, value);
    },
    getAttribute(name: string) {
      return attributes.get(name) ?? null;
    },
    removeAttribute(name: string) {
      attributes.delete(name);
    },
    remove() {
      el.removed = true;
    },
  };
  return el;
}

function withMockBrowserDOM<T>(
  run: (env: {
    bodyChildren: FakeElement[];
    headChildren: FakeElement[];
    getPrintCalls: () => number;
    fireAfterPrint: () => void;
    getTitle: () => string;
  }) => Promise<T>,
  scrollHeight = 400,
): Promise<T> {
  const originalWindow = (globalThis as Record<string, unknown>).window;
  const originalDocument = (globalThis as Record<string, unknown>).document;

  const bodyChildren: FakeElement[] = [];
  const headChildren: FakeElement[] = [];
  const afterPrintListeners: Array<() => void> = [];
  let printCalls = 0;

  const fakeDocument = {
    title: "Open POS",
    createElement(tag: string) {
      return createFakeElement(tag, scrollHeight);
    },
    body: {
      appendChild(el: FakeElement) {
        bodyChildren.push(el);
        return el;
      },
    },
    head: {
      appendChild(el: FakeElement) {
        headChildren.push(el);
        return el;
      },
    },
  };

  const fakeWindow = {
    print() {
      printCalls += 1;
    },
    addEventListener(event: string, listener: () => void) {
      if (event === "afterprint") {
        afterPrintListeners.push(listener);
      }
    },
    removeEventListener(event: string, listener: () => void) {
      if (event === "afterprint") {
        const idx = afterPrintListeners.indexOf(listener);
        if (idx >= 0) afterPrintListeners.splice(idx, 1);
      }
    },
  };

  (globalThis as Record<string, unknown>).window = fakeWindow;
  (globalThis as Record<string, unknown>).document = fakeDocument;

  const restore = () => {
    if (originalWindow === undefined) {
      delete (globalThis as Record<string, unknown>).window;
    } else {
      (globalThis as Record<string, unknown>).window = originalWindow;
    }
    if (originalDocument === undefined) {
      delete (globalThis as Record<string, unknown>).document;
    } else {
      (globalThis as Record<string, unknown>).document = originalDocument;
    }
  };

  return run({
    bodyChildren,
    headChildren,
    getPrintCalls: () => printCalls,
    fireAfterPrint: () => {
      const listeners = afterPrintListeners.splice(0);
      for (const fn of listeners) fn();
    },
    getTitle: () => fakeDocument.title,
  }).finally(restore);
}

function makeKitchenTicketFixture(idx: number, total: number, paper: PrintPaperSize): PrintDocument {
  return {
    id: `ticket-${idx}`,
    title: `Phiếu bếp ${idx}/${total}`,
    kind: "kitchen_ticket",
    stationName: `Quầy ${idx}`,
    cutAfter: true,
    defaultPaper: paper,
    blocks: [
      {
        type: "banner",
        text: idx === 1 ? `BAR <script>alert("xss")</script>` : `BẾP ${idx}`,
        counter: `${idx}/${total}`,
        tone: idx === 3 ? "alert" : "station",
      },
      {
        type: "ticket-items",
        items: [
          {
            quantity: 2,
            itemName: idx === 1 ? `Trà sữa <img src=x onerror=1>` : `Bánh mì #${idx}`,
            sizeName: "L",
            modifiers: [`Ít đá & <script>bad()</script>`, "Thêm trân châu"],
            note: `Ghi chú <script>note()</script>`,
            badge: idx === 3 ? "REMAKE" : idx === 2 ? "CANCELLED" : undefined,
          },
        ],
      },
    ],
  };
}

describe("renderPrintBatchHTML", () => {
  it("renders cut dividers between consecutive 80mm and 58mm kitchen tickets, none after final doc, and escapes XSS across banner, ticket-items, and cup-label blocks", () => {
    for (const paper of ["80mm", "58mm"] as const) {
      const docs: PrintDocument[] = [
        makeKitchenTicketFixture(1, 3, paper),
        makeKitchenTicketFixture(2, 3, paper),
        makeKitchenTicketFixture(3, 3, paper),
      ];

      const html = renderPrintBatchHTML(docs, paper);

      // Cut dividers between 0->1 and 1->2 only (exactly 2)
      const dividerMatches = html.match(/open-pos-print-cut-divider/g) ?? [];
      expect(dividerMatches).toHaveLength(2);
      expect(html.endsWith("</article>")).toBe(true);

      // Final doc has data-batch-last="true", earlier docs do not
      const batchLastMatches = html.match(/data-batch-last="true"/g) ?? [];
      expect(batchLastMatches).toHaveLength(1);
      expect(html).toContain('data-doc-id="ticket-3"');
      expect(html).toContain(`data-paper="${paper}"`);

      // Banner counter & tone rendered, ticket badges localized to Vietnamese while preserving data-badge
      expect(html).toContain("1/3");
      expect(html).toContain('data-tone="alert"');
      expect(html).toContain('<span class="open-pos-print-ticket-badge" data-badge="REMAKE">LÀM LẠI</span>');
      expect(html).toContain('<span class="open-pos-print-ticket-badge" data-badge="CANCELLED">HỦY</span>');
      expect(html).not.toContain(">REMAKE<");
      expect(html).not.toContain(">CANCELLED<");

      // Strict HTML escaping
      expect(html).not.toContain("<script>");
      expect(html).not.toContain("<img");
      expect(html).toContain("&lt;script&gt;alert(&quot;xss&quot;)&lt;/script&gt;");
      expect(html).toContain("&lt;img src=x onerror=1&gt;");
      expect(html).toContain("&lt;script&gt;bad()&lt;/script&gt;");
      expect(html).toContain("&lt;script&gt;note()&lt;/script&gt;");
    }

    // Cup label batch: NO cut dividers, data-batch-last only on final sticker, strict escaping
    const labels: PrintDocument[] = [
      {
        id: "label-1",
        title: "Tem 1",
        kind: "cup_label",
        defaultPaper: "label_50x30",
        blocks: [
          {
            type: "cup-label",
            serviceBadge: `Bàn <script>1</script>`,
            indexText: "1/2",
            timeText: "09:45",
            itemName: `Matcha <img src=x>`,
            sizeName: `L & "Nóng"`,
            modifiersText: `<script>mod()</script>`,
            note: `Không đường <script>n()</script>`,
            priceText: "55.000 ₫",
            isRemake: true,
          },
        ],
      },
      {
        id: "label-2",
        title: "Tem 2",
        kind: "cup_label",
        defaultPaper: "label_50x30",
        blocks: [
          {
            type: "cup-label",
            serviceBadge: "Mang về",
            indexText: "2/2",
            timeText: "09:45",
            itemName: "Cà phê đen",
          },
        ],
      },
    ];

    const labelHtml = renderPrintBatchHTML(labels, "label_50x30");
    expect(labelHtml).not.toContain("open-pos-print-cut-divider");
    expect(labelHtml.match(/data-batch-last="true"/g) ?? []).toHaveLength(1);
    expect(labelHtml).toContain('data-paper="label_50x30"');
    expect(labelHtml).not.toContain("<script>");
    expect(labelHtml).not.toContain("<img");
    expect(labelHtml).toContain("&lt;script&gt;1&lt;/script&gt;");
    expect(labelHtml).toContain("&lt;img src=x&gt;");
    expect(labelHtml).toContain("&lt;script&gt;mod()&lt;/script&gt;");
    expect(labelHtml).toContain("&lt;script&gt;n()&lt;/script&gt;");
    // Remake badge must be a flex sibling outside .open-pos-print-cup-label-service so ellipsis never clips it
    expect(labelHtml).toContain(
      '<span class="open-pos-print-cup-label-service">Bàn &lt;script&gt;1&lt;/script&gt;</span><span class="open-pos-print-cup-label-remake">LÀM LẠI</span><span class="open-pos-print-cup-label-index">1/2</span>',
    );
  });
});

describe("BrowserPrintTransport.printBatch", () => {
  it("sets accurate @page rules for 58mm, label_50x30, and label_40x30", async () => {
    const transport = new BrowserPrintTransport();

    await withMockBrowserDOM(async (env) => {
      const doc58 = makeKitchenTicketFixture(1, 1, "58mm");
      await transport.printBatch([doc58], { paper: "58mm" });
      expect(env.getPrintCalls()).toBe(1);
      const style58 = env.headChildren.at(-1)?.textContent ?? "";
      expect(style58).toMatch(/^@page \{ size: 58mm \d+mm; margin: 3mm; \}$/);
      env.fireAfterPrint();

      const doc50x30: PrintDocument = {
        id: "lbl-50",
        title: "Tem 50x30",
        kind: "cup_label",
        defaultPaper: "label_50x30",
        blocks: [
          {
            type: "cup-label",
            serviceBadge: "Bàn 02",
            indexText: "1/1",
            timeText: "11:00",
            itemName: "Bạc xỉu",
          },
        ],
      };
      await transport.printBatch([doc50x30], { paper: "label_50x30" });
      expect(env.getPrintCalls()).toBe(2);
      expect(env.headChildren.at(-1)?.textContent).toBe(
        "@page { size: 50mm 30mm; margin: 0; }",
      );
      env.fireAfterPrint();

      const doc40x30: PrintDocument = { ...doc50x30, id: "lbl-40", defaultPaper: "label_40x30" };
      await transport.printBatch([doc40x30], { paper: "label_40x30" });
      expect(env.getPrintCalls()).toBe(3);
      expect(env.headChildren.at(-1)?.textContent).toBe(
        "@page { size: 40mm 30mm; margin: 0; }",
      );
      env.fireAfterPrint();
    });
  });

  it("is a clean no-op when given an empty docs array and does not invoke window.print()", async () => {
    const transport = new BrowserPrintTransport();

    await withMockBrowserDOM(async (env) => {
      await transport.printBatch([], { paper: "80mm" });
      expect(env.getPrintCalls()).toBe(0);
      expect(env.bodyChildren).toHaveLength(0);
      expect(env.headChildren).toHaveLength(0);
    });
  });
});

describe("print.css batch page-break scoping", () => {
  it("scopes break-after: page to label and A4 papers, keeps 80mm/58mm continuous, and exposes print layout styles for off-screen height measurement", () => {
    const css = readFileSync(new URL("./print.css", import.meta.url), "utf8");

    expect(css).toContain('.open-pos-print-doc[data-paper="label_50x30"]:not([data-batch-last="true"])');
    expect(css).toContain('.open-pos-print-doc[data-paper="label_40x30"]:not([data-batch-last="true"])');
    expect(css).toContain('.open-pos-print-doc[data-paper="a4"]:not([data-batch-last="true"])');
    expect(css).not.toMatch(/\.open-pos-print-doc:not\(\[data-batch-last="true"\]\)/);
    expect(css).toMatch(/\.open-pos-print-cup-label-remake\s*\{[^}]*flex-shrink:\s*0/);

    // Layout styles live outside @media print (scoped under #open-pos-print-root) so
    // measureThermalHeightMm measures the actual print font metrics instead of default 16px text.
    const mediaPrintEnd = css.indexOf("\n}\n");
    expect(mediaPrintEnd).toBeGreaterThan(0);
    const outsideMediaPrint = css.slice(mediaPrintEnd);
    expect(outsideMediaPrint).toContain("#open-pos-print-root .open-pos-print-doc[data-paper=\"80mm\"]");
    expect(outsideMediaPrint).toContain("#open-pos-print-root .open-pos-print-ticket-items");
    expect(outsideMediaPrint).toContain("#open-pos-print-root .open-pos-print-receipt-items");
    expect(outsideMediaPrint).toContain("#open-pos-print-root .open-pos-print-qr");
  });
});

describe("receipt-items and qr printing blocks", () => {
  it("renders receipt-items block with stacked layout and escapes XSS", () => {
    const doc: PrintDocument = {
      id: "receipt-1",
      title: "PHIẾU THANH TOÁN",
      defaultPaper: "80mm",
      kind: "payment_receipt",
      blocks: [
        {
          type: "receipt-items",
          items: [
            {
              quantity: 2,
              itemName: "Cà phê <script>",
              sizeName: "L",
              modifiers: ["Trân châu (+5.000₫)", "Ít đá & <img src=x>"],
              note: "Mang ly riêng <script>n()</script>",
              unitPriceText: "40.000₫",
              lineTotalText: "80.000₫",
            },
            {
              quantity: 1,
              itemName: "Trà đào",
              modifiers: [],
              unitPriceText: "35.000₫",
              lineTotalText: "35.000₫",
            },
          ],
        },
      ],
    };

    const html = renderPrintDocumentHTML(doc, "80mm");
    expect(html).toContain('data-kind="payment_receipt"');
    expect(html).toContain("open-pos-print-receipt-items");
    expect(html).toContain("open-pos-print-receipt-item");
    expect(html).toContain("Cà phê &lt;script&gt;");
    expect(html).toContain("(L)");
    expect(html).not.toContain("<script>");
    expect(html).not.toContain("<img");
    expect(html).toContain("2 × 40.000₫");
    expect(html).toContain("80.000₫");
    expect(html).toContain("+ Trân châu (+5.000₫)");
    expect(html).toContain("+ Ít đá &amp; &lt;img src=x&gt;");
    expect(html).toContain("Ghi chú: Mang ly riêng &lt;script&gt;n()&lt;/script&gt;");
    expect(html).toContain("Trà đào");
    expect(html).toContain("1 × 35.000₫");
  });

  it("renders qr block as inline SVG sized by paper (120px on 58mm, 144px on 80mm) and skips empty payload", () => {
    const doc: PrintDocument = {
      id: "precheck-1",
      title: "PHIẾU TẠM TÍNH",
      defaultPaper: "58mm",
      kind: "pre_check",
      blocks: [
        {
          type: "qr",
          payload:
            "00020101021238570010A00000072701270006970422011009876543210208QRIBFTTA53037045405450005802VN62110807MAY00016304ABCD",
          title: "Quét VietQR để thanh toán <script>",
          lines: ["MBBank · 0987654321", "Nội dung CK: MAY0001 & <b>safe</b>"],
        },
        {
          type: "qr",
          payload: "   ",
          title: "Should not render",
        },
      ],
    };

    const html58 = renderPrintDocumentHTML(doc, "58mm");
    expect(html58).toContain('data-kind="pre_check"');
    expect(html58).toContain("open-pos-print-qr");
    expect(html58).toContain("<svg");
    expect(html58).toContain('width="120"');
    expect(html58).toContain('height="120"');
    expect(html58).toContain("Quét VietQR để thanh toán &lt;script&gt;");
    expect(html58).toContain("MBBank · 0987654321");
    expect(html58).toContain("Nội dung CK: MAY0001 &amp; &lt;b&gt;safe&lt;/b&gt;");
    expect(html58).not.toContain("<script>");
    expect(html58).not.toContain("Should not render");

    const html80 = renderPrintDocumentHTML(doc, "80mm");
    expect(html80).toContain('width="144"');
    expect(html80).toContain('height="144"');
  });

  it("renders payment_receipt + kitchen_ticket thermal batch with cut divider", () => {
    const receipt: PrintDocument = {
      id: "r-1",
      title: "PHIẾU THANH TOÁN",
      defaultPaper: "80mm",
      kind: "payment_receipt",
      cutAfter: true,
      blocks: [{ type: "footer", text: "Phiếu nội bộ" }],
    };
    const kitchen: PrintDocument = {
      id: "k-1",
      title: "PHIẾU BẾP",
      defaultPaper: "80mm",
      kind: "kitchen_ticket",
      cutAfter: true,
      blocks: [{ type: "banner", text: "QUẦY CÀ PHÊ" }],
    };

    const html = renderPrintBatchHTML([receipt, kitchen], "80mm");
    expect(html).toContain("open-pos-print-cut-divider");
    expect(html).toContain('data-kind="payment_receipt"');
    expect(html).toContain('data-kind="kitchen_ticket"');
  });

  it("preserves leading indentation spaces on left-aligned table body cells in print.css", () => {
    const css = readFileSync(new URL("./print.css", import.meta.url), "utf8");
    expect(css).toMatch(
      /#open-pos-print-root\s+\.open-pos-print-table\s+td\[data-align="left"\]\s*\{[^}]*white-space:\s*pre-wrap;/,
    );
  });
});
