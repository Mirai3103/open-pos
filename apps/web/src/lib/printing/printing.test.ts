import { describe, expect, it } from "bun:test";
import type {
  ReportsOverviewReportResponse,
  ReportsProductsReportResponse,
  ReportsShiftHandoverResponse,
} from "@/api/generated/models";
import { buildBusinessReportDocument } from "./builders/business-report";
import { buildShiftHandoverDocument } from "./builders/shift-handover";
import {
  createPrintService,
  HANDOVER_PAPER_STORAGE_KEY,
  type PrintStorage,
} from "./service";
import { renderPrintDocumentHTML } from "./transports/browser-print";
import type { PrintDocument, PrintOptions, PrintPaperSize, PrintTransport } from "./types";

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
      comp_vnd: 150_000,
      net_revenue_vnd: 3_350_000,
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
      comp_vnd: 300_000,
      net_revenue_vnd: 10_200_000,
      average_order_value_vnd: 85_000,
      cancelled_vnd: 150_000,
      refunded_vnd: 100_000,
      total_net_collected_vnd: 10_100_000,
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
        comp_vnd: 100_000,
        net_revenue_vnd: 4_700_000,
      },
      {
        date: "2026-12-26",
        sales_count: 65,
        units_sold: 120,
        cash_net_vnd: 3_200_000,
        manual_qr_net_vnd: 2_200_000,
        refunded_vnd: 50_000,
        comp_vnd: 200_000,
        net_revenue_vnd: 5_500_000,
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
        "Comp",
        "Hoàn tiền",
        "Doanh thu thuần",
      ]);
      expect(dailyTable.rows).toHaveLength(2);
      expect(dailyTable.rows[0]?.[5]).toBe("100.000\u00a0₫");
      expect(dailyTable.rows[0]?.[6]).toBe("50.000\u00a0₫");
      expect(dailyTable.footerRow?.[0]).toBe("Tổng cộng");
      expect(dailyTable.footerRow?.[5]).toBe("300.000\u00a0₫");
      expect(dailyTable.footerRow?.[6]).toBe("100.000\u00a0₫");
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
    };
    const mockA4Transport: PrintTransport = {
      id: "a4-mock",
      supportedPapers: ["80mm", "a4"],
      async print(doc, options) {
        printed.push({ doc, options });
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
});
