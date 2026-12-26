import { describe, expect, it } from "bun:test";
import type {
  InventoryGrossProfitResponse,
  InventoryPurchasingReportResponse,
  InventoryShrinkageReportResponse,
  InventoryStockMovementReportResponse,
} from "@/api/generated/models";
import {
  buildGrossProfitPrintDocument,
  buildPurchasingPrintDocument,
  buildShrinkagePrintDocument,
  buildStockMovementPrintDocument,
} from "./builders/inventory-report";
import type { PrintBlock, PrintNoteBlock, PrintTableBlock } from "./types";

function getNotesText(blocks: readonly PrintBlock[]): string {
  return blocks
    .filter((b): b is PrintNoteBlock => b.type === "note")
    .flatMap((n) => [n.title ?? "", ...n.lines])
    .join("\n");
}

function getTables(blocks: readonly PrintBlock[]): PrintTableBlock[] {
  return blocks.filter((b): b is PrintTableBlock => b.type === "table");
}

function assertStandardA4Chrome(
  blocks: readonly PrintBlock[],
  expectedTitle: string,
  printedBy: string,
): void {
  const header = blocks.find((b) => b.type === "header");
  expect(header).toEqual({
    type: "header",
    storeName: "The MAY Coffee",
    title: expectedTitle,
    lines: ["123 Nguyễn Huệ, Q.1", "Hotline: 0909 123 456"],
  });

  const meta = blocks.find((b) => b.type === "meta");
  expect(meta?.type).toBe("meta");
  if (meta?.type === "meta") {
    expect(meta.items.some((i) => i.label === "Kỳ báo cáo" && i.value === "20/12/2026 – 26/12/2026")).toBe(true);
    expect(meta.items.some((i) => i.label === "Ngày in" && i.value.length > 0)).toBe(true);
    expect(meta.items.some((i) => i.label === "Người in" && i.value === printedBy)).toBe(true);
  }

  const kv = blocks.find((b) => b.type === "kv");
  expect(kv?.type).toBe("kv");

  const footer = blocks.find((b) => b.type === "footer");
  expect(footer?.type).toBe("footer");
  if (footer?.type === "footer") {
    expect(footer.text).toContain("In lúc");
    expect(footer.text).toContain(`bởi ${printedBy}`);
  }
}

function makeStockMovementFixture(): InventoryStockMovementReportResponse {
  return {
    from: "2026-12-20",
    to: "2026-12-26",
    totals: {
      opening_value_vnd: 2_000_000,
      receipt_in_value_vnd: 1_500_000,
      sale_out_value_vnd: 900_000,
      closing_value_vnd: 2_600_000,
      tracked_ingredient_count: 3,
      negative_stock_count: 1,
      uncosted_ingredient_count: 1,
      uncosted_sale_lines: 0,
    },
    disabled_intervals: [
      { from: "2026-12-21T02:00:00Z", to: "2026-12-21T04:00:00Z" },
    ],
    rows: [
      {
        ingredient_id: "ing-1",
        name: "Hạt Arabica",
        kind: "RAW",
        stock_unit: "g",
        opening_qty: 1250,
        receipt_in_qty: 500,
        production_in_qty: 0,
        production_out_qty: 0,
        sale_out_qty: 400,
        adjustment_net_qty: -12.5,
        closing_qty: 1337.5,
        closing_value_vnd: 2_600_000,
        closing_negative: false,
      },
      {
        ingredient_id: "ing-2",
        name: "Sữa tươi",
        kind: "RAW",
        stock_unit: "ml",
        opening_qty: null as unknown as number,
        receipt_in_qty: 0,
        production_in_qty: 0,
        production_out_qty: 0,
        sale_out_qty: 200,
        adjustment_net_qty: -0,
        closing_qty: -200,
        closing_value_vnd: null as unknown as number,
        closing_negative: true,
      },
      {
        ingredient_id: "ing-3",
        name: "Ly nhựa 500ml",
        kind: "RAW",
        stock_unit: "piece",
        opening_qty: 100,
        receipt_in_qty: 0,
        production_in_qty: 0,
        production_out_qty: 0,
        sale_out_qty: 10,
        adjustment_net_qty: -0.0001,
        closing_qty: undefined,
        closing_value_vnd: undefined,
        closing_negative: false,
      },
    ],
  };
}

function makeGrossProfitFixture(): InventoryGrossProfitResponse {
  return {
    from: "2026-12-20",
    to: "2026-12-26",
    totals: {
      revenue_vnd: 5_000_000,
      cost_vnd: 1_800_000,
      gross_profit_vnd: 3_200_000,
      gross_margin_pct: 64.0,
      waste_cost_vnd: 120_000,
      units: 100,
      units_cost_none: 3,
      units_cost_partial: 2,
    },
    disabled_intervals: [
      { from: "2026-12-22T01:00:00Z", to: "2026-12-22T03:00:00Z" },
    ],
    items: [
      {
        menu_item_id: "m1",
        item_name: "Cà phê sữa đá",
        figures: {
          units: 60,
          revenue_vnd: 3_000_000,
          cost_vnd: 1_000_000,
          gross_profit_vnd: 2_000_000,
          gross_margin_pct: 66.7,
          waste_cost_vnd: 80_000,
        },
        sizes: [
          {
            size_name: "Size M",
            figures: {
              units: 40,
              revenue_vnd: 1_800_000,
              cost_vnd: 600_000,
              gross_profit_vnd: 1_200_000,
              gross_margin_pct: 66.7,
              waste_cost_vnd: 50_000,
            },
          },
          {
            size_name: "Size L",
            figures: {
              units: 20,
              revenue_vnd: 1_200_000,
              cost_vnd: 400_000,
              gross_profit_vnd: 800_000,
              gross_margin_pct: 66.7,
              waste_cost_vnd: 30_000,
            },
          },
        ],
      },
      {
        menu_item_id: "m2",
        item_name: "Bạc xỉu",
        figures: {
          units: 40,
          revenue_vnd: 2_000_000,
          cost_vnd: 800_000,
          gross_profit_vnd: 1_200_000,
          gross_margin_pct: 60.0,
          waste_cost_vnd: 40_000,
        },
        sizes: [],
      },
    ],
    days: [
      {
        date: "2026-12-25",
        figures: {
          units: 45,
          revenue_vnd: 2_250_000,
          cost_vnd: 810_000,
          gross_profit_vnd: 1_440_000,
          gross_margin_pct: 64.0,
          waste_cost_vnd: 50_000,
        },
      },
      {
        date: "2026-12-26",
        figures: {
          units: 55,
          revenue_vnd: 2_750_000,
          cost_vnd: 990_000,
          gross_profit_vnd: 1_760_000,
          gross_margin_pct: 64.0,
          waste_cost_vnd: 70_000,
        },
      },
    ],
  };
}

function makePurchasingFixture(): InventoryPurchasingReportResponse {
  return {
    from: "2026-12-20",
    to: "2026-12-26",
    summary: {
      total_spend_vnd: 4_200_000,
      receipt_count: 4,
      line_count: 10,
      unique_ingredients: 3,
      avg_receipt_vnd: 1_050_000,
      voided_receipt_count: 1,
      voided_amount_vnd: 350_000,
    },
    disabled_intervals: [
      { from: "2026-12-23T05:00:00Z", to: "2026-12-23T06:00:00Z" },
    ],
    ingredients: [
      {
        ingredient_id: "i1",
        ingredient_name: "Hạt Arabica",
        stock_unit: "g",
        receipt_count: 3,
        total_stock_qty: 5000,
        total_spend_vnd: 2_500_000,
        spend_share_pct: 59.5,
        avg_unit_cost_vnd: 500,
        latest_unit_cost_vnd: 530,
        price_change_pct: 5.9,
      },
      {
        ingredient_id: "i2",
        ingredient_name: "Sữa đặc",
        stock_unit: "ml",
        receipt_count: 2,
        total_stock_qty: 10000,
        total_spend_vnd: 1_200_000,
        spend_share_pct: 28.6,
        avg_unit_cost_vnd: 120,
        latest_unit_cost_vnd: 117.6,
        price_change_pct: -2.0,
      },
      {
        ingredient_id: "i3",
        ingredient_name: "Trân châu đen",
        stock_unit: "g",
        receipt_count: 1,
        total_stock_qty: 2000,
        total_spend_vnd: 500_000,
        spend_share_pct: 11.9,
        avg_unit_cost_vnd: 250,
        latest_unit_cost_vnd: 250,
        price_change_pct: null as unknown as number,
      },
    ],
    daily: [
      { date: "2026-12-21", receipt_count: 2, spend_vnd: 2_200_000 },
      { date: "2026-12-24", receipt_count: 2, spend_vnd: 2_000_000 },
    ],
  };
}

function makeShrinkageFixture(): InventoryShrinkageReportResponse {
  return {
    from: "2026-12-20",
    to: "2026-12-26",
    summary: {
      total_loss_value_vnd: 485_000,
      brew_waste_cost_vnd: 120_000,
      wasted_unit_count: 4,
      damaged_loss_value_vnd: 150_000,
      expired_loss_value_vnd: 115_000,
      other_loss_value_vnd: 100_000,
      adjustment_gain_value_vnd: 40_000,
      adjustment_entry_count: 5,
      uncosted_entries_count: 1,
    },
    disabled_intervals: [
      { from: "2026-12-24T00:00:00Z", to: "2026-12-24T02:00:00Z" },
    ],
    by_reason: [
      {
        reason: "WASTED",
        entry_count: 4,
        negative_count: 4,
        positive_count: 0,
        loss_value_vnd: 120_000,
        gain_value_vnd: 0,
        net_value_vnd: -120_000,
      },
      {
        reason: "DAMAGED",
        entry_count: 1,
        negative_count: 1,
        positive_count: 0,
        loss_value_vnd: 150_000,
        gain_value_vnd: 0,
        net_value_vnd: -150_000,
      },
      {
        reason: "EXPIRED",
        entry_count: 1,
        negative_count: 1,
        positive_count: 0,
        loss_value_vnd: 115_000,
        gain_value_vnd: 0,
        net_value_vnd: -115_000,
      },
      {
        reason: "CORRECTION",
        entry_count: 2,
        negative_count: 1,
        positive_count: 1,
        loss_value_vnd: 70_000,
        gain_value_vnd: 40_000,
        net_value_vnd: -30_000,
      },
      {
        reason: "OTHER",
        entry_count: 1,
        negative_count: 1,
        positive_count: 0,
        loss_value_vnd: 30_000,
        gain_value_vnd: 0,
        net_value_vnd: -30_000,
      },
    ],
    by_ingredient: [
      {
        ingredient_id: "i1",
        ingredient_name: "Sữa tươi",
        stock_unit: "ml",
        brew_waste_qty: 400,
        damaged_qty: 500,
        expired_qty: 1000,
        other_loss_qty: 200,
        gain_qty: 100,
        total_loss_value_vnd: 250_000,
      },
    ],
  };
}

describe("buildStockMovementPrintDocument", () => {
  it("builds an A4 document with KPIs, valuation note, disabled_intervals note, null-safe cells, and clean quantities", () => {
    const doc = buildStockMovementPrintDocument({
      storeName: "The MAY Coffee",
      storeAddress: "123 Nguyễn Huệ, Q.1",
      storeHotline: "0909 123 456",
      periodLabel: "20/12/2026 – 26/12/2026",
      printedBy: "Quản Lý",
      printedAt: new Date("2026-12-26T10:00:00Z"),
      report: makeStockMovementFixture(),
    });

    expect(doc.defaultPaper).toBe("a4");
    assertStandardA4Chrome(doc.blocks, "BÁO CÁO NHẬP – XUẤT – TỒN KHO", "Quản Lý");

    const kvRows = doc.blocks
      .filter((b) => b.type === "kv")
      .flatMap((b) => (b.type === "kv" ? b.rows : []));
    expect(kvRows.find((r) => r.label === "Giá trị tồn cuối kỳ")?.emphasis).toBe("strong");
    expect(kvRows.find((r) => r.label === "NL tồn âm")?.emphasis).toBe("danger");

    const tables = getTables(doc.blocks);
    expect(tables).toHaveLength(1);
    const table = tables[0]!;
    expect(table.rows).toHaveLength(3);

    // Row 0: 1250 -> "1.250", -12.5 -> "-12,5", 1337.5 -> "1.337,5"
    expect(table.rows[0]?.[0]).toBe("Hạt Arabica");
    expect(table.rows[0]?.[2]).toBe("1.250");
    expect(table.rows[0]?.[7]).toBe("-12,5");
    expect(table.rows[0]?.[8]).toBe("1.337,5");

    // Row 1: null opening_qty and null closing_value_vnd must render "—", never "0"
    expect(table.rows[1]?.[2]).toBe("—");
    expect(table.rows[1]?.[7]).toBe("0");
    expect(table.rows[1]?.[9]).toBe("—");

    // Row 2: piece -> "cái", -0.0001 -> "0" (never "-0"), undefined closing -> "—"
    expect(table.rows[2]?.[1]).toBe("cái");
    expect(table.rows[2]?.[7]).toBe("0");
    expect(table.rows[2]?.[8]).toBe("—");
    expect(table.rows[2]?.[9]).toBe("—");

    expect(table.footerRow?.[0]).toBe("Tổng cộng");
    expect(table.footerRow?.[9]).toContain("2.600.000");

    const notesText = getNotesText(doc.blocks);
    expect(notesText).toContain("ước tính theo đơn giá hiện tại");
    expect(notesText).toContain("tồn âm");
    expect(notesText).toContain("Kho tắt từ");
  });

  it("supports filteredRows, filterSummary, empty rows, and fallback store/actor names", () => {
    const baseReport = makeStockMovementFixture();
    const filteredDoc = buildStockMovementPrintDocument({
      storeName: "   ",
      periodLabel: "Hôm nay",
      printedBy: "  ",
      report: baseReport,
      filteredRows: [baseReport.rows![0]!],
      filterSummary: "Chỉ hiển thị nguyên liệu tồn dương",
    });

    const header = filteredDoc.blocks.find((b) => b.type === "header");
    if (header?.type === "header") {
      expect(header.storeName).toBe("Cửa hàng");
      expect(header.lines).toEqual([]);
    }
    const footer = filteredDoc.blocks.find((b) => b.type === "footer");
    if (footer?.type === "footer") {
      expect(footer.text).toContain("bởi Nhân viên");
    }

    const tables = getTables(filteredDoc.blocks);
    expect(tables[0]?.rows).toHaveLength(1);
    expect(getNotesText(filteredDoc.blocks)).toContain("Chỉ hiển thị nguyên liệu tồn dương");

    const emptyDoc = buildStockMovementPrintDocument({
      storeName: "The MAY Coffee",
      periodLabel: "Hôm nay",
      printedBy: "An",
      report: { from: "2026-12-26", to: "2026-12-26", rows: [], disabled_intervals: [] },
    });
    expect(getTables(emptyDoc.blocks)).toHaveLength(0);
    expect(getNotesText(emptyDoc.blocks)).toContain("Không có dữ liệu");
    expect(getNotesText(emptyDoc.blocks)).not.toContain("Kho tắt từ");
  });
});

describe("buildGrossProfitPrintDocument", () => {
  it("builds an A4 gross profit report with item/size rows, daily table, and required disclosures", () => {
    const doc = buildGrossProfitPrintDocument({
      storeName: "The MAY Coffee",
      storeAddress: "123 Nguyễn Huệ, Q.1",
      storeHotline: "0909 123 456",
      periodLabel: "20/12/2026 – 26/12/2026",
      printedBy: "Quản Lý",
      printedAt: new Date("2026-12-26T10:00:00Z"),
      report: makeGrossProfitFixture(),
    });

    expect(doc.defaultPaper).toBe("a4");
    assertStandardA4Chrome(doc.blocks, "BÁO CÁO LÃI GỘP & GIÁ VỐN", "Quản Lý");

    const kvRows = doc.blocks
      .filter((b) => b.type === "kv")
      .flatMap((b) => (b.type === "kv" ? b.rows : []));
    expect(kvRows.find((r) => r.label === "Lãi gộp")?.emphasis).toBe("strong");
    expect(kvRows.find((r) => r.label === "Chưa tính đủ giá vốn")?.value).toContain("5");

    const tables = getTables(doc.blocks);
    expect(tables).toHaveLength(2);

    const itemTable = tables[0]!;
    expect(itemTable.rows).toHaveLength(4);
    expect(itemTable.rows[0]?.[0]).toBe("Cà phê sữa đá");
    expect(itemTable.rows[1]?.[0]).toBe("  Size M");
    expect(itemTable.rows[2]?.[0]).toBe("  Size L");
    expect(itemTable.rows[3]?.[0]).toBe("Bạc xỉu");
    expect(itemTable.footerRow?.[0]).toBe("Tổng cộng");
    expect(itemTable.footerRow?.[1]).toBe("100");

    const dailyTable = tables[1]!;
    expect(dailyTable.rows).toHaveLength(2);
    expect(dailyTable.rows[0]?.[0]).toBe("25/12/2026");
    expect(dailyTable.footerRow?.[0]).toBe("Tổng cộng");

    const notesText = getNotesText(doc.blocks);
    expect(notesText).toContain("chưa trừ hoàn tiền");
    expect(notesText).toContain("3 phần chưa có công thức");
    expect(notesText).toContain("2 phần thiếu giá nguyên liệu");
    expect(notesText).toContain("Kho tắt từ");
  });

  it("handles empty items and empty days gracefully while omitting optional warnings when clean", () => {
    const doc = buildGrossProfitPrintDocument({
      storeName: "The MAY Coffee",
      periodLabel: "Hôm nay",
      printedBy: "Quản Lý",
      report: {
        from: "2026-12-26",
        to: "2026-12-26",
        totals: { units: 0, units_cost_none: 0, units_cost_partial: 0 },
        items: [],
        days: [],
        disabled_intervals: [],
      },
    });

    expect(getTables(doc.blocks)).toHaveLength(0);
    const notesText = getNotesText(doc.blocks);
    expect(notesText).toContain("Không có món nào");
    expect(notesText).toContain("chưa trừ hoàn tiền");
    expect(notesText).not.toContain("chưa có công thức");
    expect(notesText).not.toContain("Kho tắt từ");
  });
});

describe("buildPurchasingPrintDocument", () => {
  it("builds an A4 purchasing report with voided receipt note, signed price changes, and daily table", () => {
    const doc = buildPurchasingPrintDocument({
      storeName: "The MAY Coffee",
      storeAddress: "123 Nguyễn Huệ, Q.1",
      storeHotline: "0909 123 456",
      periodLabel: "20/12/2026 – 26/12/2026",
      printedBy: "Quản Lý",
      printedAt: new Date("2026-12-26T10:00:00Z"),
      report: makePurchasingFixture(),
    });

    expect(doc.defaultPaper).toBe("a4");
    assertStandardA4Chrome(doc.blocks, "BÁO CÁO CHI PHÍ NHẬP HÀNG", "Quản Lý");

    const kvRows = doc.blocks
      .filter((b) => b.type === "kv")
      .flatMap((b) => (b.type === "kv" ? b.rows : []));
    expect(kvRows.find((r) => r.label === "Tổng chi nhập hàng")?.emphasis).toBe("strong");
    expect(kvRows.find((r) => r.label === "Phiếu nhập đã hủy")?.value).toContain("1 phiếu");

    const tables = getTables(doc.blocks);
    expect(tables).toHaveLength(2);

    const ingTable = tables[0]!;
    expect(ingTable.rows).toHaveLength(3);
    expect(ingTable.rows[0]?.[8]).toBe("+5.9%");
    expect(ingTable.rows[1]?.[8]).toBe("-2.0%");
    expect(ingTable.rows[2]?.[8]).toBe("—");
    expect(ingTable.footerRow?.[0]).toBe("Tổng cộng");
    expect(ingTable.footerRow?.[5]).toBe("100.0%");

    const dailyTable = tables[1]!;
    expect(dailyTable.rows).toHaveLength(2);
    expect(dailyTable.rows[0]?.[0]).toBe("21/12/2026");
    expect(dailyTable.footerRow?.[1]).toBe("4");

    const notesText = getNotesText(doc.blocks);
    expect(notesText).toContain("phiếu nhập đã hủy");
    expect(notesText).toContain("Kho tắt từ");
  });

  it("omits voided receipt note when voided_receipt_count is 0 and handles empty arrays", () => {
    const doc = buildPurchasingPrintDocument({
      storeName: "The MAY Coffee",
      periodLabel: "Hôm nay",
      printedBy: "Quản Lý",
      report: {
        from: "2026-12-26",
        to: "2026-12-26",
        summary: {
          total_spend_vnd: 0,
          receipt_count: 0,
          line_count: 0,
          unique_ingredients: 0,
          voided_receipt_count: 0,
          voided_amount_vnd: 0,
        },
        ingredients: [],
        daily: [],
        disabled_intervals: [],
      },
    });

    expect(getTables(doc.blocks)).toHaveLength(0);
    const kvRows = doc.blocks
      .filter((b) => b.type === "kv")
      .flatMap((b) => (b.type === "kv" ? b.rows : []));
    expect(kvRows.find((r) => r.label === "Phiếu nhập đã hủy")?.value).toBe("0 phiếu");

    const notesText = getNotesText(doc.blocks);
    expect(notesText).not.toContain("Lưu ý phiếu nhập đã hủy");
    expect(notesText).not.toContain("Kho tắt từ");
  });
});

describe("buildShrinkagePrintDocument", () => {
  it("builds an A4 shrinkage report mapping all 5 reason codes, ingredient loss table, and valuation note", () => {
    const doc = buildShrinkagePrintDocument({
      storeName: "The MAY Coffee",
      storeAddress: "123 Nguyễn Huệ, Q.1",
      storeHotline: "0909 123 456",
      periodLabel: "20/12/2026 – 26/12/2026",
      printedBy: "Quản Lý",
      printedAt: new Date("2026-12-26T10:00:00Z"),
      report: makeShrinkageFixture(),
    });

    expect(doc.defaultPaper).toBe("a4");
    assertStandardA4Chrome(doc.blocks, "BÁO CÁO HAO HỤT & KIỂM KÊ", "Quản Lý");

    const kvRows = doc.blocks
      .filter((b) => b.type === "kv")
      .flatMap((b) => (b.type === "kv" ? b.rows : []));
    expect(kvRows.find((r) => r.label === "Tổng giá trị hao hụt")?.emphasis).toBe("danger");
    expect(kvRows.find((r) => r.label === "Hao hụt pha chế")?.value).toContain("4 phần");

    const tables = getTables(doc.blocks);
    expect(tables).toHaveLength(2);

    const reasonTable = tables[0]!;
    expect(reasonTable.rows.map((r) => r[0])).toEqual([
      "Hao hụt pha chế",
      "Hư hỏng",
      "Hết hạn",
      "Chênh lệch kiểm kê",
      "Khác",
    ]);

    const ingTable = tables[1]!;
    expect(ingTable.rows).toHaveLength(1);
    expect(ingTable.rows[0]?.[0]).toBe("Sữa tươi");
    expect(ingTable.rows[0]?.[2]).toBe("400");
    expect(ingTable.rows[0]?.[3]).toBe("500");
    expect(ingTable.rows[0]?.[4]).toBe("1.000");

    const notesText = getNotesText(doc.blocks);
    expect(notesText).toContain("Hao hụt pha chế");
    expect(notesText).toContain("đơn giá hiện tại");
    expect(notesText).toContain("Kho tắt từ");
  });

  it("handles empty shrinkage arrays with empty-state notes", () => {
    const doc = buildShrinkagePrintDocument({
      storeName: "The MAY Coffee",
      periodLabel: "Hôm nay",
      printedBy: "Quản Lý",
      report: {
        from: "2026-12-26",
        to: "2026-12-26",
        summary: { total_loss_value_vnd: 0 },
        by_reason: [],
        by_ingredient: [],
        disabled_intervals: [],
      },
    });

    expect(getTables(doc.blocks)).toHaveLength(0);
    const notesText = getNotesText(doc.blocks);
    expect(notesText).toContain("Không có nguyên liệu nào phát sinh hao hụt");
    expect(notesText).toContain("đơn giá hiện tại");
    expect(notesText).not.toContain("Kho tắt từ");
  });

  it("annotates top-25 truncation when by_ingredient exceeds 25 rows", () => {
    const byIngredient = Array.from({ length: 27 }, (_, idx) => ({
      ingredient_id: `ing-${idx + 1}`,
      ingredient_name: `Nguyên liệu ${idx + 1}`,
      stock_unit: "g",
      brew_waste_qty: 10,
      damaged_qty: 0,
      expired_qty: 0,
      other_loss_qty: 0,
      gain_qty: 0,
      total_loss_value_vnd: 10_000,
    }));
    const doc = buildShrinkagePrintDocument({
      storeName: "The MAY Coffee",
      periodLabel: "Tháng này",
      printedBy: "Quản Lý",
      report: {
        from: "2026-12-01",
        to: "2026-12-26",
        summary: { total_loss_value_vnd: 270_000 },
        by_reason: [],
        by_ingredient: byIngredient,
        disabled_intervals: [],
      },
    });

    const tables = getTables(doc.blocks);
    expect(tables).toHaveLength(1);
    expect(tables[0]?.rows).toHaveLength(25);
    expect(tables[0]?.footerRow?.[0]).toBe("Tổng (top 25)");
    expect(getNotesText(doc.blocks)).toContain("Hiển thị 25/27 nguyên liệu");
  });
});
