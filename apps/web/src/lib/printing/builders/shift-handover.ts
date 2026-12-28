import type {
  ReportsHandoverDiscrepancy,
  ReportsShiftHandoverResponse,
  ReportsStaffRef,
} from "@/api/generated/models";
import { formatDateTime, formatVND } from "@/lib/utils";
import type { PrintBlock, PrintDocument, PrintEmphasis, PrintKeyValueRow } from "../types";
import {
  buildStoreLines,
  formatNullableSignedVND,
  formatNullableVND,
  formatPaymentMethodLabel,
  formatPrintFooter,
  formatServiceModeLabel,
} from "./labels";

const SHIFT_STATE_LABELS: Record<string, string> = {
  OPEN: "Đang mở",
  CLOSING: "Đang đối soát",
  CLOSED: "Đã đóng",
};

const MOVEMENT_METHOD_LABELS: Record<string, string> = {
  PAY_IN: "Thu thêm",
  PAY_OUT: "Chi ra",
};

const MOVEMENT_REASON_LABELS: Record<string, string> = {
  ADD_CHANGE_FUND: "Bổ sung tiền thối lẻ",
  REMOVE_EXCESS_FLOAT: "Rút bớt tiền mặt dư thừa",
  SAFE_DROP: "Chuyển tiền vào két an toàn",
  OTHER: "Lý do khác",
};

const DISCREPANCY_DIMENSION_LABELS: Record<string, string> = {
  CASH: "Tiền mặt",
  MANUAL_QR_RECEIVED: "VietQR Đã Nhận",
  MANUAL_QR_REFUNDED: "VietQR Hoàn Tiền",
};

const DISCREPANCY_REASON_LABELS: Record<string, string> = {
  CASH_COUNT_DIFFERENCE: "Chênh lệch tiền mặt kiểm đếm",
  QR_OBSERVATION_DIFFERENCE: "Chênh lệch đối soát VietQR",
  UNEXPLAINED: "Chưa rõ nguyên nhân",
  OTHER: "Lý do khác",
};

function formatStaffName(staff?: ReportsStaffRef): string {
  return staff?.display_name?.trim() || staff?.login_code?.trim() || "—";
}

function formatShortShiftId(id?: string): string {
  const trimmed = id?.trim();
  if (!trimmed) return "—";
  return trimmed.slice(0, 8).toUpperCase();
}

function differenceEmphasis(diff?: number | null): PrintEmphasis {
  if (diff == null) return "normal";
  return diff !== 0 ? "danger" : "strong";
}

function formatMovementReason(reason?: string, note?: string | null): string {
  const base = reason ? (MOVEMENT_REASON_LABELS[reason] ?? reason) : "—";
  const trimmedNote = note?.trim();
  if (!trimmedNote) return base;
  return reason === "OTHER" ? trimmedNote : `${base} (${trimmedNote})`;
}

function formatDiscrepancyNote(item: ReportsHandoverDiscrepancy): string {
  const reasonLabel = item.reason ? (DISCREPANCY_REASON_LABELS[item.reason] ?? item.reason) : "—";
  const trimmedNote = item.note?.trim();
  return trimmedNote ? `${reasonLabel} — ${trimmedNote}` : reasonLabel;
}

/**
 * Build a transport-agnostic {@link PrintDocument} AST for a shift handover ticket.
 * Defaults to 80mm thermal paper and supports switching to A4 at print time.
 */
export function buildShiftHandoverDocument(
  data: ReportsShiftHandoverResponse,
  printedBy: string,
  printedAt: Date = new Date(),
): PrintDocument {
  const store = data.store;
  const shift = data.shift;
  const sales = data.sales_summary;
  const rec = data.reconciliation;
  const paymentMethods = data.payment_methods ?? [];
  const serviceModes = data.service_modes ?? [];
  const categories = data.categories ?? [];
  const promotions = data.promotions;
  const movements = data.cash_movements ?? [];
  const discrepancies = data.discrepancies ?? [];

  const shortId = formatShortShiftId(shift?.id);
  const metaItems: { label: string; value: string }[] = [
    { label: "Mã ca", value: shortId },
    {
      label: "Trạng thái",
      value: shift?.state ? (SHIFT_STATE_LABELS[shift.state] ?? shift.state) : "—",
    },
    { label: "Giờ mở", value: shift?.opened_at ? formatDateTime(shift.opened_at) : "—" },
    { label: "Giờ đóng", value: shift?.closed_at ? formatDateTime(shift.closed_at) : "—" },
    { label: "Người mở", value: formatStaffName(shift?.opener) },
    { label: "Người đóng", value: formatStaffName(shift?.closer) },
  ];
  if (shift?.approver) {
    metaItems.push({ label: "Người duyệt", value: formatStaffName(shift.approver) });
  }

  const cashRows: PrintKeyValueRow[] = [
    { label: "Quỹ đầu ca", value: formatVND(rec?.opening_float_vnd ?? 0) },
    { label: "Tiền mặt thu bán hàng", value: formatVND(rec?.cash_payment_vnd ?? 0) },
  ];
  if ((rec?.cash_payment_void_vnd ?? 0) > 0) {
    cashRows.push({
      label: "Hủy bút toán tiền mặt",
      value: formatVND(rec?.cash_payment_void_vnd ?? 0),
    });
  }
  cashRows.push(
    { label: "Thu thêm", value: formatVND(rec?.pay_in_vnd ?? 0) },
    { label: "Chi ra", value: formatVND(rec?.pay_out_vnd ?? 0) },
    { label: "Hoàn tiền mặt", value: formatVND(rec?.cash_refund_vnd ?? 0) },
    {
      label: "Tiền mặt dự kiến",
      value: formatVND(rec?.expected_cash_vnd ?? 0),
      emphasis: "strong",
    },
    { label: "Tiền mặt thực kiểm", value: formatNullableVND(rec?.observed_cash_vnd) },
    {
      label: "Chênh lệch tiền mặt",
      value: formatNullableSignedVND(rec?.cash_difference_vnd),
      emphasis: differenceEmphasis(rec?.cash_difference_vnd),
    },
  );

  const blocks: PrintBlock[] = [
    {
      type: "header",
      storeName: store?.store_name?.trim() || "Cửa hàng",
      title: "PHIẾU KẾT CA",
      lines: buildStoreLines(store?.address, store?.hotline),
    },
    { type: "meta", items: metaItems },
    { type: "divider", style: "dashed" },
    { type: "section", title: "Tổng quan bán hàng trong ca" },
    {
      type: "kv",
      rows: [
        { label: "Số đơn hoàn thành", value: `${sales?.completed_sales_count ?? 0}` },
        { label: "Trung bình hóa đơn", value: formatNullableVND(sales?.average_order_value_vnd) },
        { label: "Số ly/món bán", value: `${sales?.units_sold ?? 0}` },
        { label: "Doanh thu gộp", value: formatVND(sales?.gross_sales_vnd ?? 0) },
        { label: "Giảm giá", value: formatVND(sales?.discount_vnd ?? 0) },
        { label: "Miễn tính tiền", value: formatVND(sales?.comp_vnd ?? 0) },
        {
          label: "Doanh thu thuần",
          value: formatVND(sales?.net_revenue_vnd ?? 0),
          emphasis: "strong",
        },
        ...((sales?.prior_shift_comp_vnd ?? 0) > 0
          ? [
              {
                label: "Miễn phí ca trước (sau bán)",
                value: formatVND(sales?.prior_shift_comp_vnd ?? 0),
                emphasis: "muted" as PrintEmphasis,
              },
            ]
          : []),
        {
          label: "Hủy / Hỏng / Làm lại",
          value: `${sales?.cancelled_units ?? 0} / ${sales?.wasted_units ?? 0} / ${sales?.remake_units ?? 0}`,
        },
        { label: "Hoàn tiền đã chi", value: formatVND(sales?.refunded_vnd ?? 0) },
      ],
    },
  ];

  if (paymentMethods.length > 0) {
    blocks.push(
      { type: "divider", style: "dashed" },
      { type: "section", title: "Phương thức thanh toán" },
      {
        type: "kv",
        rows: paymentMethods.map((pm) => ({
          label: `+${formatPaymentMethodLabel(pm.method)} (${pm.received_count ?? 0})`,
          value: formatVND(pm.net_collected_vnd ?? 0),
        })),
      },
    );
  }

  blocks.push(
    { type: "divider", style: "dashed" },
    { type: "section", title: "Đối soát quỹ tiền mặt" },
    { type: "kv", rows: cashRows },
    { type: "divider", style: "dashed" },
    { type: "section", title: "Đối soát chuyển khoản VietQR" },
    {
      type: "kv",
      rows: [
        {
          label: "QR nhận dự kiến",
          value: formatVND(rec?.expected_manual_qr_received_vnd ?? 0),
        },
        {
          label: "QR nhận thực kiểm",
          value: formatNullableVND(rec?.observed_manual_qr_received_vnd),
        },
        {
          label: "Chênh lệch QR nhận",
          value: formatNullableSignedVND(rec?.manual_qr_received_difference_vnd),
          emphasis: differenceEmphasis(rec?.manual_qr_received_difference_vnd),
        },
        { label: "QR hoàn dự kiến", value: formatVND(rec?.manual_qr_refund_vnd ?? 0) },
        {
          label: "QR hoàn thực kiểm",
          value: formatNullableVND(rec?.observed_manual_qr_refunded_vnd),
        },
        {
          label: "Chênh lệch QR hoàn",
          value: formatNullableSignedVND(rec?.manual_qr_refunded_difference_vnd),
          emphasis: differenceEmphasis(rec?.manual_qr_refunded_difference_vnd),
        },
      ],
    },
  );

  if (categories.length > 0) {
    const categoryRows: string[][] = [];
    for (const cat of categories) {
      categoryRows.push([
        (cat.category_name ?? "").toUpperCase(),
        String(cat.units_sold ?? 0),
        formatVND(cat.net_revenue_vnd ?? 0),
      ]);
      for (const item of cat.items ?? []) {
        categoryRows.push([
          `  ${item.item_name ?? "—"}`,
          String(item.units_sold ?? 0),
          formatVND(item.net_revenue_vnd ?? 0),
        ]);
      }
    }
    blocks.push(
      { type: "divider", style: "dashed" },
      { type: "section", title: "Món và Nhóm món" },
      {
        type: "table",
        columns: [
          { label: "Tên", align: "left" },
          { label: "SL", align: "right" },
          { label: "Doanh thu", align: "right" },
        ],
        rows: categoryRows,
      },
    );
  }

  if (serviceModes.length > 0) {
    blocks.push(
      { type: "divider", style: "dashed" },
      { type: "section", title: "Nguồn đơn hàng" },
      {
        type: "table",
        columns: [
          { label: "Tên", align: "left" },
          { label: "Số HĐ", align: "right" },
          { label: "Doanh thu", align: "right" },
        ],
        rows: serviceModes.map((sm) => [
          formatServiceModeLabel(sm.service_mode),
          String(sm.sales_count ?? 0),
          formatVND(sm.net_revenue_vnd ?? 0),
        ]),
      },
    );
  }

  if (promotions != null) {
    const appliedPromotions = promotions.promotions ?? [];
    const promoRows: string[][] = appliedPromotions.map((p) => [
      p.promotion_name ?? "—",
      String(p.bill_count ?? 0),
      `-${formatVND(p.discount_vnd ?? 0)}`,
    ]);
    if ((promotions.no_promotion_sales_count ?? 0) > 0 || appliedPromotions.length === 0) {
      promoRows.push([
        "Không có CTKM",
        String(promotions.no_promotion_sales_count ?? 0),
        formatVND(promotions.no_promotion_net_revenue_vnd ?? 0),
      ]);
    }
    blocks.push(
      { type: "divider", style: "dashed" },
      { type: "section", title: "Chương trình khuyến mãi" },
      {
        type: "table",
        columns: [
          { label: "Tên", align: "left" },
          { label: "Số HĐ", align: "right" },
          { label: "Giá trị", align: "right" },
        ],
        rows: promoRows,
      },
    );
  }

  if (movements.length > 0) {
    blocks.push(
      { type: "divider", style: "dashed" },
      { type: "section", title: "Thu / Chi trong ca" },
      {
        type: "table",
        columns: [
          { label: "Thời gian", align: "left" },
          { label: "Loại", align: "left" },
          { label: "Lý do", align: "left" },
          { label: "Số tiền", align: "right" },
        ],
        rows: movements.map((m) => [
          m.occurred_at ? formatDateTime(m.occurred_at) : "—",
          m.method ? (MOVEMENT_METHOD_LABELS[m.method] ?? m.method) : "—",
          formatMovementReason(m.reason, m.note),
          formatVND(m.amount_vnd ?? 0),
        ]),
      },
    );
  }

  if (discrepancies.length > 0) {
    blocks.push(
      { type: "divider", style: "dashed" },
      { type: "section", title: "Ghi chú chênh lệch" },
      {
        type: "table",
        columns: [
          { label: "Chiều đối soát", align: "left" },
          { label: "Chênh lệch", align: "right" },
          { label: "Lý do / ghi chú", align: "left" },
        ],
        rows: discrepancies.map((d) => [
          d.dimension ? (DISCREPANCY_DIMENSION_LABELS[d.dimension] ?? d.dimension) : "—",
          formatNullableSignedVND(d.difference_vnd),
          formatDiscrepancyNote(d),
        ]),
      },
    );
  }

  blocks.push(
    { type: "divider", style: "dashed" },
    { type: "signatures", labels: ["Thu ngân bàn giao", "Quản lý xác nhận"] },
    { type: "footer", text: formatPrintFooter(printedAt, printedBy) },
  );

  return {
    id: `shift-handover-${shift?.id ?? "unknown"}`,
    title: `Phiếu kết ca ${shortId}`,
    defaultPaper: "80mm",
    blocks,
  };
}
