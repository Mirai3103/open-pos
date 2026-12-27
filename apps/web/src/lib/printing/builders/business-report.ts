import type {
  ReportsOverviewReportResponse,
  ReportsProductsReportResponse,
  ReportsPromotionsReportResponse,
} from "@/api/generated/models";
import { formatDateTime, formatVND } from "@/lib/utils";
import type { PrintBlock, PrintDocument } from "../types";
import {
  buildStoreLines,
  formatNullableVND,
  formatPaymentMethodLabel,
  formatPrintFooter,
  formatPrintPercent,
  formatServiceModeLabel,
} from "./labels";

/** Input payload for building a printable A4 business report document. */
export interface BusinessReportPrintInput {
  storeName: string;
  storeAddress?: string;
  storeHotline?: string;
  periodLabel: string;
  printedBy: string;
  printedAt?: Date;
  overview: ReportsOverviewReportResponse;
  products?: ReportsProductsReportResponse;
  productsUnavailable?: boolean;
}

const MAX_TOP_ITEMS = 15;

function formatDayKey(dateKey?: string): string {
  if (!dateKey) return "—";
  const parts = dateKey.split("-");
  if (parts.length !== 3) return dateKey;
  return `${parts[2]}/${parts[1]}/${parts[0]}`;
}

/**
 * Build a transport-agnostic {@link PrintDocument} AST for the business overview report.
 * Defaults to A4 portrait layout.
 */
export function buildBusinessReportDocument(input: BusinessReportPrintInput): PrintDocument {
  const printedAt = input.printedAt ?? new Date();
  const { overview, products } = input;
  const totals = overview.totals;
  const paymentMethods = overview.payment_methods ?? [];
  const serviceModes = overview.service_modes ?? [];
  const days = overview.days ?? [];

  const blocks: PrintBlock[] = [
    {
      type: "header",
      storeName: input.storeName.trim() || "Cửa hàng",
      title: "BÁO CÁO KINH DOANH",
      lines: buildStoreLines(input.storeAddress, input.storeHotline),
    },
    {
      type: "meta",
      items: [
        { label: "Kỳ báo cáo", value: input.periodLabel },
        { label: "Ngày in", value: formatDateTime(printedAt) },
        { label: "Người in", value: input.printedBy.trim() || "Nhân viên" },
      ],
    },
    { type: "divider", style: "solid" },
    { type: "section", title: "Tổng quan kinh doanh" },
    {
      type: "kv",
      rows: [
        { label: "Đơn hoàn thành", value: `${totals?.completed_sales_count ?? 0}` },
        { label: "Số ly/món bán", value: `${totals?.units_sold ?? 0}` },
        { label: "Doanh thu gộp", value: formatVND(totals?.gross_sales_vnd ?? 0) },
        { label: "Giảm giá", value: formatVND(totals?.discount_vnd ?? 0) },
        { label: "Miễn tính tiền (Comp)", value: formatVND(totals?.comp_vnd ?? 0) },
        {
          label: "Doanh thu thuần",
          value: formatVND(totals?.net_revenue_vnd ?? 0),
          emphasis: "strong",
        },
        {
          label: "Giá trị đơn TB (AOV)",
          value: formatNullableVND(totals?.average_order_value_vnd),
        },
        { label: "Giá trị món hủy", value: formatVND(totals?.cancelled_vnd ?? 0) },
        { label: "Hoàn tiền", value: formatVND(totals?.refunded_vnd ?? 0) },
        {
          label: "Thực thu ròng",
          value: formatVND(totals?.total_net_collected_vnd ?? 0),
          emphasis: "strong",
        },
      ],
    },
    { type: "section", title: "Phương thức thanh toán" },
  ];

  if (paymentMethods.length > 0) {
    blocks.push({
      type: "table",
      columns: [
        { label: "Phương thức", align: "left" },
        { label: "Đã thu", align: "right" },
        { label: "Hoàn tiền", align: "right" },
        { label: "Thực thu ròng", align: "right" },
        { label: "Tỷ trọng", align: "right" },
      ],
      rows: paymentMethods.map((pm) => [
        formatPaymentMethodLabel(pm.method),
        formatVND(pm.received_vnd ?? 0),
        formatVND(pm.refunded_vnd ?? 0),
        formatVND(pm.net_collected_vnd ?? 0),
        formatPrintPercent(pm.share_pct),
      ]),
    });
  } else {
    blocks.push({ type: "note", lines: ["Chưa có dữ liệu thanh toán trong kỳ."] });
  }

  blocks.push({ type: "section", title: "Hình thức phục vụ" });
  if (serviceModes.length > 0) {
    blocks.push({
      type: "table",
      columns: [
        { label: "Hình thức", align: "left" },
        { label: "Số đơn", align: "right" },
        { label: "Số món", align: "right" },
        { label: "Doanh thu thuần", align: "right" },
        { label: "TB / đơn", align: "right" },
        { label: "Tỷ trọng", align: "right" },
      ],
      rows: serviceModes.map((sm) => [
        formatServiceModeLabel(sm.service_mode),
        `${sm.sales_count ?? 0}`,
        `${sm.units_sold ?? 0}`,
        formatVND(sm.net_revenue_vnd ?? 0),
        formatNullableVND(sm.average_order_value_vnd),
        formatPrintPercent(sm.share_pct),
      ]),
    });
  } else {
    blocks.push({ type: "note", lines: ["Chưa có dữ liệu hình thức phục vụ trong kỳ."] });
  }

  blocks.push({ type: "section", title: "Chi tiết theo ngày" });
  if (days.length > 0) {
    let totalSales = 0;
    let totalUnits = 0;
    let totalCash = 0;
    let totalQR = 0;
    let totalDiscount = 0;
    let totalComp = 0;
    let totalRefunded = 0;
    let totalNet = 0;

    const dayRows = days.map((day) => {
      const salesCount = day.sales_count ?? 0;
      const unitsSold = day.units_sold ?? 0;
      const cashNet = day.cash_net_vnd ?? 0;
      const qrNet = day.manual_qr_net_vnd ?? 0;
      const discount = day.discount_vnd ?? 0;
      const comp = day.comp_vnd ?? 0;
      const refunded = day.refunded_vnd ?? 0;
      const netRev = day.net_revenue_vnd ?? 0;

      totalSales += salesCount;
      totalUnits += unitsSold;
      totalCash += cashNet;
      totalQR += qrNet;
      totalDiscount += discount;
      totalComp += comp;
      totalRefunded += refunded;
      totalNet += netRev;

      return [
        formatDayKey(day.date),
        `${salesCount}`,
        `${unitsSold}`,
        formatVND(cashNet),
        formatVND(qrNet),
        formatVND(discount),
        formatVND(comp),
        formatVND(refunded),
        formatVND(netRev),
      ];
    });

    blocks.push({
      type: "table",
      columns: [
        { label: "Ngày", align: "left" },
        { label: "Số đơn", align: "right" },
        { label: "Số món", align: "right" },
        { label: "Tiền mặt ròng", align: "right" },
        { label: "VietQR ròng", align: "right" },
        { label: "Giảm giá", align: "right" },
        { label: "Comp", align: "right" },
        { label: "Hoàn tiền", align: "right" },
        { label: "Doanh thu thuần", align: "right" },
      ],
      rows: dayRows,
      footerRow: [
        "Tổng cộng",
        `${totalSales}`,
        `${totalUnits}`,
        formatVND(totalCash),
        formatVND(totalQR),
        formatVND(totalDiscount),
        formatVND(totalComp),
        formatVND(totalRefunded),
        formatVND(totalNet),
      ],
    });
  } else {
    blocks.push({ type: "note", lines: ["Chưa có dữ liệu theo ngày trong kỳ."] });
  }

  const topItems = (products?.items ?? [])
    .filter((item) => (item.units_sold ?? 0) > 0)
    .toSorted(
      (a, b) =>
        (b.net_revenue_vnd ?? 0) - (a.net_revenue_vnd ?? 0) ||
        (b.units_sold ?? 0) - (a.units_sold ?? 0),
    )
    .slice(0, MAX_TOP_ITEMS);

  if (input.productsUnavailable) {
    blocks.push(
      { type: "section", title: "Top món bán chạy" },
      {
        type: "note",
        lines: ["Không thể tải dữ liệu món bán chạy tại thời điểm in báo cáo."],
      },
    );
  } else if (topItems.length > 0) {
    blocks.push(
      { type: "section", title: "Top món bán chạy" },
      {
        type: "table",
        columns: [
          { label: "#", align: "right" },
          { label: "Món", align: "left" },
          { label: "Nhóm", align: "left" },
          { label: "Số lượng", align: "right" },
          { label: "Doanh thu thuần", align: "right" },
          { label: "Tỷ trọng", align: "right" },
        ],
        rows: topItems.map((item, idx) => [
          `${idx + 1}`,
          item.item_name?.trim() || "—",
          item.category_name?.trim() || "—",
          `${item.units_sold ?? 0}`,
          formatVND(item.net_revenue_vnd ?? 0),
          formatPrintPercent(item.share_pct),
        ]),
      },
    );
  }

  blocks.push({ type: "footer", text: formatPrintFooter(printedAt, input.printedBy) });

  return {
    id: `business-report-${overview.from ?? "custom"}-${overview.to ?? "custom"}`,
    title: `Báo cáo kinh doanh (${input.periodLabel})`,
    defaultPaper: "a4",
    blocks,
  };
}

/** Input payload for building a printable A4 promotion campaign report document. */
export interface PromotionsReportPrintInput {
  storeName: string;
  storeAddress?: string;
  storeHotline?: string;
  periodLabel: string;
  printedBy: string;
  printedAt?: Date;
  report: ReportsPromotionsReportResponse;
}

/**
 * Build a transport-agnostic {@link PrintDocument} AST for the promotion campaign report.
 * Defaults to A4 portrait layout.
 */
export function buildPromotionsReportDocument(input: PromotionsReportPrintInput): PrintDocument {
  const printedAt = input.printedAt ?? new Date();
  const { report } = input;
  const campaigns = report.campaigns ?? [];
  const totalDiscount = report.total_discount_vnd ?? 0;
  const billCount = report.bill_count ?? 0;

  const blocks: PrintBlock[] = [
    {
      type: "header",
      storeName: input.storeName.trim() || "Cửa hàng",
      title: "BÁO CÁO KHUYẾN MÃI",
      lines: buildStoreLines(input.storeAddress, input.storeHotline),
    },
    {
      type: "meta",
      items: [
        { label: "Kỳ báo cáo", value: input.periodLabel },
        { label: "Ngày in", value: formatDateTime(printedAt) },
        { label: "Người in", value: input.printedBy.trim() || "Nhân viên" },
      ],
    },
    { type: "divider", style: "solid" },
    { type: "section", title: "Tổng quan khuyến mãi" },
    {
      type: "kv",
      rows: [
        { label: "Tổng giảm giá", value: formatVND(totalDiscount), emphasis: "strong" },
        { label: "Số bill được giảm", value: `${billCount}` },
        { label: "Chương trình phát sinh", value: `${campaigns.length}` },
      ],
    },
    { type: "section", title: "Chi tiết theo chương trình" },
  ];

  if (campaigns.length > 0) {
    const rows: string[][] = [];
    for (const campaign of campaigns) {
      rows.push([
        campaign.campaign_name?.trim() || "—",
        `${campaign.bill_count ?? 0}`,
        formatVND(campaign.discount_vnd ?? 0),
      ]);
      for (const promo of campaign.promotions ?? []) {
        rows.push([
          `  ↳ ${promo.promotion_name?.trim() || "—"}`,
          `${promo.bill_count ?? 0}`,
          formatVND(promo.discount_vnd ?? 0),
        ]);
      }
    }
    blocks.push({
      type: "table",
      columns: [
        { label: "Chương trình / Khuyến mãi", align: "left" },
        { label: "Số bill", align: "right" },
        { label: "Tiền giảm", align: "right" },
      ],
      rows,
      footerRow: ["Tổng cộng", `${billCount}`, formatVND(totalDiscount)],
    });
  } else {
    blocks.push({ type: "note", lines: ["Không có bill nào được giảm giá trong kỳ này"] });
  }

  blocks.push({ type: "footer", text: formatPrintFooter(printedAt, input.printedBy) });

  return {
    id: `promotions-report-${report.from ?? "custom"}-${report.to ?? "custom"}`,
    title: `Báo cáo khuyến mãi (${input.periodLabel})`,
    defaultPaper: "a4",
    blocks,
  };
}
