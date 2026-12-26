import type {
  FeaturesInterval,
  InventoryGrossProfitFigures,
  InventoryGrossProfitResponse,
  InventoryPurchasingReportResponse,
  InventoryShrinkageReportResponse,
  InventoryStockMovementReportResponse,
  InventoryStockMovementRow,
} from "@/api/generated/models";
import { formatDateTime, formatVND } from "@/lib/utils";
import type { PrintBlock, PrintDocument, PrintNoteBlock } from "../types";
import {
  buildStoreLines,
  formatNullableSignedVND,
  formatNullableVND,
  formatPrintFooter,
  formatPrintPercent,
} from "./labels";

/** Shared store and print-attribution metadata for A4 inventory report documents. */
export interface InventoryPrintBaseInput {
  storeName: string;
  storeAddress?: string;
  storeHotline?: string;
  periodLabel: string;
  printedBy: string;
  printedAt?: Date;
}

/** Input payload for building a printable stock movement (nhập – xuất – tồn) report. */
export interface StockMovementPrintInput extends InventoryPrintBaseInput {
  report: InventoryStockMovementReportResponse;
  filteredRows?: readonly InventoryStockMovementRow[];
  filterSummary?: string;
}

/** Input payload for building a printable gross profit & COGS report. */
export interface GrossProfitPrintInput extends InventoryPrintBaseInput {
  report: InventoryGrossProfitResponse;
}

/** Input payload for building a printable purchasing spend report. */
export interface PurchasingPrintInput extends InventoryPrintBaseInput {
  report: InventoryPurchasingReportResponse;
}

/** Input payload for building a printable shrinkage & stock-adjustment report. */
export interface ShrinkagePrintInput extends InventoryPrintBaseInput {
  report: InventoryShrinkageReportResponse;
}

const MAX_SHRINKAGE_INGREDIENTS = 25;

const UNIT_LABELS: Record<string, string> = {
  piece: "cái",
};

const SHRINKAGE_REASON_LABELS: Record<string, string> = {
  WASTED: "Hao hụt pha chế",
  DAMAGED: "Hư hỏng",
  EXPIRED: "Hết hạn",
  CORRECTION: "Chênh lệch kiểm kê",
  OTHER: "Khác",
};

const qtyFormatter = new Intl.NumberFormat("vi-VN", {
  maximumFractionDigits: 3,
});

const unitCostFormatter = new Intl.NumberFormat("vi-VN", {
  style: "currency",
  currency: "VND",
  maximumFractionDigits: 2,
});

function formatDayKey(dateKey?: string): string {
  if (!dateKey) return "—";
  const parts = dateKey.split("-");
  if (parts.length !== 3) return dateKey;
  return `${parts[2]}/${parts[1]}/${parts[0]}`;
}

function safeFormatDateTime(value?: string): string {
  if (!value) return "—";
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return value;
  return formatDateTime(d);
}

function formatPrintQty(qty?: number | null): string {
  if (qty == null || !Number.isFinite(qty)) return "—";
  const rounded = Math.round(qty * 1000) / 1000;
  // Normalize -0 after rounding so small negative residuals never display as "-0".
  const normalized = rounded === 0 ? 0 : rounded;
  return qtyFormatter.format(normalized);
}

function formatUnitLabel(unit?: string): string {
  const trimmed = unit?.trim();
  if (!trimmed) return "—";
  return UNIT_LABELS[trimmed] ?? trimmed;
}

function formatUnitCostVND(amount?: number | null): string {
  if (amount == null || !Number.isFinite(amount)) return "—";
  const normalized = amount === 0 ? 0 : amount;
  return unitCostFormatter.format(normalized);
}

function formatSignedPrintPercent(pct?: number | null): string {
  if (pct == null || !Number.isFinite(pct)) return "—";
  const rounded = Math.round(pct * 10) / 10;
  const normalized = rounded === 0 ? 0 : rounded;
  const prefix = normalized > 0 ? "+" : "";
  return `${prefix}${normalized.toFixed(1)}%`;
}

function formatShrinkageReasonLabel(reason?: string): string {
  const trimmed = reason?.trim();
  if (!trimmed) return "—";
  return SHRINKAGE_REASON_LABELS[trimmed] ?? trimmed;
}

function buildBaseHeaderBlocks(
  input: InventoryPrintBaseInput,
  headerTitle: string,
  printedAt: Date,
): PrintBlock[] {
  return [
    {
      type: "header",
      storeName: input.storeName.trim() || "Cửa hàng",
      title: headerTitle,
      lines: buildStoreLines(input.storeAddress, input.storeHotline),
    },
    {
      type: "meta",
      items: [
        { label: "Kỳ báo cáo", value: input.periodLabel.trim() || "—" },
        { label: "Ngày in", value: formatDateTime(printedAt) },
        { label: "Người in", value: input.printedBy.trim() || "Nhân viên" },
      ],
    },
    { type: "divider", style: "solid" },
  ];
}

function buildDisabledIntervalsNote(
  intervals?: readonly FeaturesInterval[] | null,
): PrintNoteBlock | null {
  if (!intervals || intervals.length === 0) return null;
  return {
    type: "note",
    title: "Lưu ý khoảng thời gian tắt tính năng kho",
    lines: intervals.map(
      (interval) =>
        `Kho tắt từ ${safeFormatDateTime(interval.from)} đến ${safeFormatDateTime(interval.to)}, số liệu trong khoảng này không đầy đủ.`,
    ),
  };
}

function sumPositiveStockClosingValue(rows: readonly InventoryStockMovementRow[]): number {
  let total = 0;
  for (const row of rows) {
    if (row.closing_value_vnd != null && !row.closing_negative && row.closing_value_vnd > 0) {
      total += row.closing_value_vnd;
    }
  }
  return total;
}

function grossProfitFigureCells(f?: InventoryGrossProfitFigures): string[] {
  return [
    `${f?.units ?? 0}`,
    formatVND(f?.revenue_vnd ?? 0),
    formatVND(f?.cost_vnd ?? 0),
    formatVND(f?.gross_profit_vnd ?? 0),
    formatPrintPercent(f?.gross_margin_pct),
    formatVND(f?.waste_cost_vnd ?? 0),
  ];
}

function sumGrossProfitFigures(
  figuresList: readonly (InventoryGrossProfitFigures | undefined)[],
): InventoryGrossProfitFigures {
  let units = 0;
  let revenue = 0;
  let cost = 0;
  let grossProfit = 0;
  let wasteCost = 0;
  for (const f of figuresList) {
    units += f?.units ?? 0;
    revenue += f?.revenue_vnd ?? 0;
    cost += f?.cost_vnd ?? 0;
    grossProfit += f?.gross_profit_vnd ?? 0;
    wasteCost += f?.waste_cost_vnd ?? 0;
  }
  return {
    units,
    revenue_vnd: revenue,
    cost_vnd: cost,
    gross_profit_vnd: grossProfit,
    gross_margin_pct: revenue > 0 ? (grossProfit / revenue) * 100 : undefined,
    waste_cost_vnd: wasteCost,
  };
}

/**
 * Build a transport-agnostic {@link PrintDocument} AST for the inventory stock movement report.
 * Defaults to A4 portrait layout.
 */
export function buildStockMovementPrintDocument(
  input: StockMovementPrintInput,
): PrintDocument {
  const printedAt = input.printedAt ?? new Date();
  const { report } = input;
  const totals = report.totals;
  const allRows = report.rows ?? [];
  const rows = input.filteredRows ? [...input.filteredRows] : allRows;
  const negativeCount = totals?.negative_stock_count ?? 0;

  const blocks: PrintBlock[] = [
    ...buildBaseHeaderBlocks(input, "BÁO CÁO NHẬP – XUẤT – TỒN KHO", printedAt),
    { type: "section", title: "Tổng quan tồn kho" },
    {
      type: "kv",
      rows: [
        { label: "Giá trị tồn đầu kỳ", value: formatVND(totals?.opening_value_vnd ?? 0) },
        { label: "Tổng chi nhập kho", value: formatVND(totals?.receipt_in_value_vnd ?? 0) },
        { label: "Giá vốn xuất bán", value: formatVND(totals?.sale_out_value_vnd ?? 0) },
        {
          label: "Giá trị tồn cuối kỳ",
          value: formatVND(totals?.closing_value_vnd ?? 0),
          emphasis: "strong",
        },
        { label: "Nguyên liệu theo dõi", value: `${totals?.tracked_ingredient_count ?? 0}` },
        {
          label: "NL tồn âm",
          value: `${negativeCount}`,
          emphasis: negativeCount > 0 ? "danger" : "normal",
        },
        { label: "NL chưa có đơn giá", value: `${totals?.uncosted_ingredient_count ?? 0}` },
      ],
    },
    { type: "section", title: "Chi tiết nhập – xuất – tồn" },
  ];

  const filterNote = input.filterSummary?.trim();
  if (input.filteredRows && (filterNote || rows.length !== allRows.length)) {
    const line = filterNote
      ? `${filterNote} (${rows.length}/${allRows.length} nguyên liệu).`
      : `Đang áp dụng bộ lọc: hiển thị ${rows.length}/${allRows.length} nguyên liệu.`;
    blocks.push({ type: "note", lines: [line] });
  }

  if (rows.length > 0) {
    const footerClosingValue = input.filteredRows
      ? sumPositiveStockClosingValue(rows)
      : (totals?.closing_value_vnd ?? sumPositiveStockClosingValue(rows));
    const hasReconciliationDelta =
      (totals?.reconciliation_delta_count ?? 0) > 0 ||
      rows.some((row) => (row.reconciliation_delta_qty ?? 0) !== 0);

    blocks.push({
      type: "table",
      columns: [
        { label: "Nguyên liệu", align: "left" },
        { label: "ĐVT", align: "left" },
        { label: "Tồn đầu", align: "right" },
        { label: "Nhập", align: "right" },
        { label: "SX vào", align: "right" },
        { label: "Xuất SX", align: "right" },
        { label: "Xuất bán", align: "right" },
        { label: "Điều chỉnh", align: "right" },
        ...(hasReconciliationDelta
          ? [{ label: "Lệch đối chiếu", align: "right" as const }]
          : []),
        { label: "Tồn cuối", align: "right" },
        { label: "Giá trị cuối", align: "right" },
      ],
      rows: rows.map((row) => [
        row.name?.trim() || "—",
        formatUnitLabel(row.stock_unit),
        formatPrintQty(row.opening_qty),
        formatPrintQty(row.receipt_in_qty ?? 0),
        formatPrintQty(row.production_in_qty ?? 0),
        formatPrintQty(row.production_out_qty ?? 0),
        formatPrintQty(row.sale_out_qty ?? 0),
        formatPrintQty(row.adjustment_net_qty ?? 0),
        ...(hasReconciliationDelta
          ? [formatPrintQty(row.reconciliation_delta_qty ?? 0)]
          : []),
        formatPrintQty(row.closing_qty),
        formatNullableVND(row.closing_value_vnd),
      ]),
      footerRow: [
        "Tổng cộng",
        "",
        "",
        "",
        "",
        "",
        "",
        "",
        ...(hasReconciliationDelta ? [""] : []),
        "",
        formatVND(footerClosingValue),
      ],
    });
    if (hasReconciliationDelta) {
      blocks.push({
        type: "note",
        title: "Lưu ý chênh lệch đối chiếu",
        lines: [
          "Cột Lệch đối chiếu = Tồn cuối − (Tồn đầu + Nhập + SX vào − Xuất SX − Xuất bán + Điều chỉnh), phát sinh khi chốt tồn kiểm kê (SET), bán trước lần nhập kho đầu tiên, hoặc chứng từ trước mốc chốt tồn bị thay đổi.",
        ],
      });
    }
  } else {
    blocks.push({
      type: "note",
      lines: ["Không có dữ liệu nguyên liệu trong kỳ báo cáo."],
    });
  }

  blocks.push({
    type: "note",
    title: "Lưu ý định giá tồn kho",
    lines: [
      "Giá trị tồn đầu kỳ và tồn cuối kỳ được ước tính theo đơn giá hiện tại của từng nguyên liệu.",
      "Nguyên liệu có tồn âm hoặc chưa có đơn giá không được cộng vào tổng giá trị tồn kho.",
    ],
  });

  const disabledNote = buildDisabledIntervalsNote(report.disabled_intervals);
  if (disabledNote) {
    blocks.push(disabledNote);
  }

  blocks.push({ type: "footer", text: formatPrintFooter(printedAt, input.printedBy) });

  return {
    id: `inventory-stock-movement-${report.from ?? "custom"}-${report.to ?? "custom"}`,
    title: `Báo cáo nhập – xuất – tồn kho (${input.periodLabel})`,
    defaultPaper: "a4",
    blocks,
  };
}

/**
 * Build a transport-agnostic {@link PrintDocument} AST for the inventory gross profit & COGS report.
 * Defaults to A4 portrait layout.
 */
export function buildGrossProfitPrintDocument(input: GrossProfitPrintInput): PrintDocument {
  const printedAt = input.printedAt ?? new Date();
  const { report } = input;
  const totals = report.totals;
  const items = report.items ?? [];
  const days = report.days ?? [];
  const grossProfit = totals?.gross_profit_vnd ?? 0;
  const costNone = totals?.units_cost_none ?? 0;
  const costPartial = totals?.units_cost_partial ?? 0;
  const uncostedTotal = costNone + costPartial;

  const blocks: PrintBlock[] = [
    ...buildBaseHeaderBlocks(input, "BÁO CÁO LÃI GỘP & GIÁ VỐN", printedAt),
    { type: "section", title: "Tổng quan lãi gộp" },
    {
      type: "kv",
      rows: [
        { label: "Doanh thu", value: formatVND(totals?.revenue_vnd ?? 0) },
        { label: "Giá vốn", value: formatVND(totals?.cost_vnd ?? 0) },
        {
          label: "Lãi gộp",
          value: formatVND(grossProfit),
          emphasis: grossProfit < 0 ? "danger" : "strong",
        },
        { label: "Tỷ suất lãi gộp", value: formatPrintPercent(totals?.gross_margin_pct) },
        { label: "Hao hụt pha chế", value: formatVND(totals?.waste_cost_vnd ?? 0) },
        { label: "Số phần bán", value: `${totals?.units ?? 0}` },
        {
          label: "Chưa tính đủ giá vốn",
          value:
            uncostedTotal > 0
              ? `${uncostedTotal} phần (${costNone} chưa có công thức, ${costPartial} thiếu giá NL)`
              : "0 phần",
          emphasis: uncostedTotal > 0 ? "danger" : "normal",
        },
      ],
    },
    { type: "section", title: "Chi tiết theo món & size" },
  ];

  if (items.length > 0) {
    const itemRows: string[][] = [];
    for (const item of items) {
      itemRows.push([item.item_name?.trim() || "—", ...grossProfitFigureCells(item.figures)]);
      for (const size of item.sizes ?? []) {
        const sizeName = size.size_name?.trim();
        if (!sizeName) continue;
        itemRows.push([`  ${sizeName}`, ...grossProfitFigureCells(size.figures)]);
      }
    }
    const itemTotals = sumGrossProfitFigures(items.map((item) => item.figures));

    blocks.push({
      type: "table",
      columns: [
        { label: "Món / Size", align: "left" },
        { label: "SL", align: "right" },
        { label: "Doanh thu", align: "right" },
        { label: "Giá vốn", align: "right" },
        { label: "Lãi gộp", align: "right" },
        { label: "Tỷ suất", align: "right" },
        { label: "Hao hụt", align: "right" },
      ],
      rows: itemRows,
      footerRow: ["Tổng cộng", ...grossProfitFigureCells(itemTotals)],
    });
  } else {
    blocks.push({
      type: "note",
      lines: ["Không có món nào được bán trong kỳ báo cáo."],
    });
  }

  blocks.push({ type: "section", title: "Tổng hợp theo ngày" });
  if (days.length > 0) {
    const dailyTotals = sumGrossProfitFigures(days.map((day) => day.figures));
    blocks.push({
      type: "table",
      columns: [
        { label: "Ngày", align: "left" },
        { label: "SL", align: "right" },
        { label: "Doanh thu", align: "right" },
        { label: "Giá vốn", align: "right" },
        { label: "Lãi gộp", align: "right" },
        { label: "Tỷ suất", align: "right" },
        { label: "Hao hụt", align: "right" },
      ],
      rows: days.map((day) => [formatDayKey(day.date), ...grossProfitFigureCells(day.figures)]),
      footerRow: ["Tổng cộng", ...grossProfitFigureCells(dailyTotals)],
    });
  } else {
    blocks.push({
      type: "note",
      lines: ["Chưa có dữ liệu doanh thu theo ngày trong kỳ."],
    });
  }

  const noteLines: string[] = [
    "Lãi gộp là số liệu quản trị, chưa trừ hoàn tiền. Tiền thực thu xem ở đối soát ca và thanh toán.",
  ];
  if (uncostedTotal > 0) {
    const missingParts: string[] = [];
    if (costNone > 0) missingParts.push(`${costNone} phần chưa có công thức`);
    if (costPartial > 0) missingParts.push(`${costPartial} phần thiếu giá nguyên liệu`);
    noteLines.push(
      `Trong ${totals?.units ?? 0} phần đã bán: ${missingParts.join(", ")}. Giá vốn đang thấp hơn và lãi gộp đang cao hơn thực tế.`,
    );
  }
  blocks.push({ type: "note", title: "Lưu ý số liệu", lines: noteLines });

  const disabledNote = buildDisabledIntervalsNote(report.disabled_intervals);
  if (disabledNote) {
    blocks.push(disabledNote);
  }

  blocks.push({ type: "footer", text: formatPrintFooter(printedAt, input.printedBy) });

  return {
    id: `inventory-gross-profit-${report.from ?? "custom"}-${report.to ?? "custom"}`,
    title: `Báo cáo lãi gộp & giá vốn (${input.periodLabel})`,
    defaultPaper: "a4",
    blocks,
  };
}

/**
 * Build a transport-agnostic {@link PrintDocument} AST for the inventory purchasing spend report.
 * Defaults to A4 portrait layout.
 */
export function buildPurchasingPrintDocument(input: PurchasingPrintInput): PrintDocument {
  const printedAt = input.printedAt ?? new Date();
  const { report } = input;
  const summary = report.summary;
  const ingredients = report.ingredients ?? [];
  const daily = report.daily ?? [];
  const voidedCount = summary?.voided_receipt_count ?? 0;
  const voidedAmount = summary?.voided_amount_vnd ?? 0;

  const blocks: PrintBlock[] = [
    ...buildBaseHeaderBlocks(input, "BÁO CÁO CHI PHÍ NHẬP HÀNG", printedAt),
    { type: "section", title: "Tổng quan nhập hàng" },
    {
      type: "kv",
      rows: [
        {
          label: "Tổng chi nhập hàng",
          value: formatVND(summary?.total_spend_vnd ?? 0),
          emphasis: "strong",
        },
        { label: "Số phiếu nhập", value: `${summary?.receipt_count ?? 0}` },
        { label: "Số dòng nhập", value: `${summary?.line_count ?? 0}` },
        { label: "Nguyên liệu đã nhập", value: `${summary?.unique_ingredients ?? 0}` },
        { label: "Giá trị TB / phiếu", value: formatNullableVND(summary?.avg_receipt_vnd) },
        {
          label: "Phiếu nhập đã hủy",
          value: voidedCount > 0 ? `${voidedCount} phiếu (${formatVND(voidedAmount)})` : "0 phiếu",
          emphasis: voidedCount > 0 ? "danger" : "normal",
        },
      ],
    },
  ];

  if (voidedCount > 0) {
    blocks.push({
      type: "note",
      title: "Lưu ý phiếu nhập đã hủy",
      lines: [
        `Có ${voidedCount} phiếu nhập đã hủy trong kỳ với tổng giá trị ${formatVND(voidedAmount)} (không tính vào tổng chi nhập hàng).`,
      ],
    });
  }

  blocks.push({ type: "section", title: "Chi phí nhập theo nguyên liệu" });
  if (ingredients.length > 0) {
    const totalIngredientSpend = ingredients.reduce(
      (sum, row) => sum + (row.total_spend_vnd ?? 0),
      0,
    );

    blocks.push({
      type: "table",
      columns: [
        { label: "Nguyên liệu", align: "left" },
        { label: "ĐVT", align: "left" },
        { label: "Phiếu", align: "right" },
        { label: "SL nhập", align: "right" },
        { label: "Tổng chi", align: "right" },
        { label: "Tỷ trọng", align: "right" },
        { label: "Giá BQ", align: "right" },
        { label: "Giá gần nhất", align: "right" },
        { label: "Biến động", align: "right" },
      ],
      rows: ingredients.map((row) => [
        row.ingredient_name?.trim() || "—",
        formatUnitLabel(row.stock_unit),
        `${row.receipt_count ?? 0}`,
        formatPrintQty(row.total_stock_qty ?? 0),
        formatVND(row.total_spend_vnd ?? 0),
        formatPrintPercent(row.spend_share_pct),
        formatUnitCostVND(row.avg_unit_cost_vnd),
        formatUnitCostVND(row.latest_unit_cost_vnd),
        formatSignedPrintPercent(row.price_change_pct),
      ]),
      footerRow: [
        "Tổng cộng",
        "",
        "",
        "",
        formatVND(totalIngredientSpend),
        formatPrintPercent(totalIngredientSpend > 0 ? 100 : undefined),
        "",
        "",
        "",
      ],
    });
  } else {
    blocks.push({
      type: "note",
      lines: ["Chưa có dữ liệu nhập hàng theo nguyên liệu trong kỳ."],
    });
  }

  blocks.push({ type: "section", title: "Chi phí nhập theo ngày" });
  if (daily.length > 0) {
    const totalDailyReceipts = daily.reduce((sum, d) => sum + (d.receipt_count ?? 0), 0);
    const totalDailySpend = daily.reduce((sum, d) => sum + (d.spend_vnd ?? 0), 0);

    blocks.push({
      type: "table",
      columns: [
        { label: "Ngày", align: "left" },
        { label: "Số phiếu", align: "right" },
        { label: "Tổng chi", align: "right" },
      ],
      rows: daily.map((day) => [
        formatDayKey(day.date),
        `${day.receipt_count ?? 0}`,
        formatVND(day.spend_vnd ?? 0),
      ]),
      footerRow: ["Tổng cộng", `${totalDailyReceipts}`, formatVND(totalDailySpend)],
    });
  } else {
    blocks.push({
      type: "note",
      lines: ["Chưa có phiếu nhập hàng nào trong kỳ báo cáo."],
    });
  }

  const disabledNote = buildDisabledIntervalsNote(report.disabled_intervals);
  if (disabledNote) {
    blocks.push(disabledNote);
  }

  blocks.push({ type: "footer", text: formatPrintFooter(printedAt, input.printedBy) });

  return {
    id: `inventory-purchasing-${report.from ?? "custom"}-${report.to ?? "custom"}`,
    title: `Báo cáo chi phí nhập hàng (${input.periodLabel})`,
    defaultPaper: "a4",
    blocks,
  };
}

/**
 * Build a transport-agnostic {@link PrintDocument} AST for the inventory shrinkage & audit report.
 * Defaults to A4 portrait layout.
 */
export function buildShrinkagePrintDocument(input: ShrinkagePrintInput): PrintDocument {
  const printedAt = input.printedAt ?? new Date();
  const { report } = input;
  const summary = report.summary;
  const byReason = report.by_reason ?? [];
  const byIngredient = report.by_ingredient ?? [];
  const totalLoss = summary?.total_loss_value_vnd ?? 0;
  const uncostedEntries = summary?.uncosted_entries_count ?? 0;

  const blocks: PrintBlock[] = [
    ...buildBaseHeaderBlocks(input, "BÁO CÁO HAO HỤT & KIỂM KÊ", printedAt),
    { type: "section", title: "Tổng quan hao hụt & kiểm kê" },
    {
      type: "kv",
      rows: [
        {
          label: "Tổng giá trị hao hụt",
          value: formatVND(totalLoss),
          emphasis: totalLoss > 0 ? "danger" : "strong",
        },
        {
          label: "Hao hụt pha chế",
          value: `${formatVND(summary?.brew_waste_cost_vnd ?? 0)} (${summary?.wasted_unit_count ?? 0} phần)`,
        },
        { label: "Hư hỏng", value: formatVND(summary?.damaged_loss_value_vnd ?? 0) },
        { label: "Hết hạn", value: formatVND(summary?.expired_loss_value_vnd ?? 0) },
        {
          label: "Chênh lệch kiểm kê / khác",
          value: formatVND(summary?.other_loss_value_vnd ?? 0),
        },
        {
          label: "Điều chỉnh tăng (thừa)",
          value: formatVND(summary?.adjustment_gain_value_vnd ?? 0),
        },
        {
          label: "Số dòng chưa có đơn giá",
          value: `${uncostedEntries}`,
          emphasis: uncostedEntries > 0 ? "danger" : "normal",
        },
      ],
    },
    { type: "section", title: "Phân tích theo lý do" },
  ];

  if (byReason.length > 0) {
    let sumEntries = 0;
    let sumNegative = 0;
    let sumPositive = 0;
    let sumLoss = 0;
    let sumGain = 0;
    let sumNet = 0;

    const reasonRows = byReason.map((row) => {
      const entries = row.entry_count ?? 0;
      const negative = row.negative_count ?? 0;
      const positive = row.positive_count ?? 0;
      const loss = row.loss_value_vnd ?? 0;
      const gain = row.gain_value_vnd ?? 0;
      const net = row.net_value_vnd ?? 0;
      sumEntries += entries;
      sumNegative += negative;
      sumPositive += positive;
      sumLoss += loss;
      sumGain += gain;
      sumNet += net;

      return [
        formatShrinkageReasonLabel(row.reason),
        `${entries}`,
        `${negative}`,
        `${positive}`,
        formatVND(loss),
        formatVND(gain),
        formatNullableSignedVND(net),
      ];
    });

    blocks.push({
      type: "table",
      columns: [
        { label: "Lý do", align: "left" },
        { label: "Số lượt", align: "right" },
        { label: "Lượt giảm", align: "right" },
        { label: "Lượt tăng", align: "right" },
        { label: "Giá trị hao hụt", align: "right" },
        { label: "Giá trị tăng", align: "right" },
        { label: "Giá trị ròng", align: "right" },
      ],
      rows: reasonRows,
      footerRow: [
        "Tổng cộng",
        `${sumEntries}`,
        `${sumNegative}`,
        `${sumPositive}`,
        formatVND(sumLoss),
        formatVND(sumGain),
        formatNullableSignedVND(sumNet),
      ],
    });
  } else {
    blocks.push({
      type: "note",
      lines: ["Chưa có dữ liệu hao hụt theo lý do trong kỳ."],
    });
  }

  blocks.push({ type: "section", title: "Nguyên liệu hao hụt nhiều nhất" });
  const topIngredients = byIngredient.slice(0, MAX_SHRINKAGE_INGREDIENTS);
  if (topIngredients.length > 0) {
    const truncated = byIngredient.length > MAX_SHRINKAGE_INGREDIENTS;
    const displayedLossTotal = topIngredients.reduce(
      (sum, row) => sum + (row.total_loss_value_vnd ?? 0),
      0,
    );

    blocks.push({
      type: "table",
      columns: [
        { label: "Nguyên liệu", align: "left" },
        { label: "ĐVT", align: "left" },
        { label: "Pha hỏng", align: "right" },
        { label: "Hư hỏng", align: "right" },
        { label: "Hết hạn", align: "right" },
        { label: "Khác", align: "right" },
        { label: "Tăng ĐC", align: "right" },
        { label: "Tổng hao hụt", align: "right" },
      ],
      rows: topIngredients.map((row) => [
        row.ingredient_name?.trim() || "—",
        formatUnitLabel(row.stock_unit),
        formatPrintQty(row.brew_waste_qty ?? 0),
        formatPrintQty(row.damaged_qty ?? 0),
        formatPrintQty(row.expired_qty ?? 0),
        formatPrintQty(row.other_loss_qty ?? 0),
        formatPrintQty(row.gain_qty ?? 0),
        formatVND(row.total_loss_value_vnd ?? 0),
      ]),
      footerRow: [
        truncated ? `Tổng (top ${MAX_SHRINKAGE_INGREDIENTS})` : "Tổng cộng",
        "",
        "",
        "",
        "",
        "",
        "",
        formatVND(displayedLossTotal),
      ],
    });
    if (truncated) {
      blocks.push({
        type: "note",
        lines: [
          `Hiển thị ${topIngredients.length}/${byIngredient.length} nguyên liệu có giá trị hao hụt cao nhất.`,
        ],
      });
    }
  } else {
    blocks.push({
      type: "note",
      lines: ["Không có nguyên liệu nào phát sinh hao hụt trong kỳ báo cáo."],
    });
  }

  blocks.push({
    type: "note",
    title: "Lưu ý định giá hao hụt",
    lines: [
      "Hao hụt pha chế được tính theo giá vốn thực tế ghi nhận tại thời điểm bán/hủy.",
      "Hao hụt và điều chỉnh tăng do kiểm kê, hư hỏng, hết hạn được ước tính theo đơn giá hiện tại của từng nguyên liệu.",
    ],
  });

  const disabledNote = buildDisabledIntervalsNote(report.disabled_intervals);
  if (disabledNote) {
    blocks.push(disabledNote);
  }

  blocks.push({ type: "footer", text: formatPrintFooter(printedAt, input.printedBy) });

  return {
    id: `inventory-shrinkage-${report.from ?? "custom"}-${report.to ?? "custom"}`,
    title: `Báo cáo hao hụt & kiểm kê (${input.periodLabel})`,
    defaultPaper: "a4",
    blocks,
  };
}
