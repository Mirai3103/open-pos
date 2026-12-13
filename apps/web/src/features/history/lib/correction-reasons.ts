/**
 * Vietnamese labels for the reason codes the sales slice stores on a Payment
 * Void, a Refund and a Comp (internal/sales/domain.go). A code this build does
 * not know shows as stored rather than disappearing.
 */
const VOID_REASON_LABELS: Record<string, string> = {
  DUPLICATE_PAYMENT: "Thu trùng",
  WRONG_AMOUNT: "Sai số tiền",
  WRONG_METHOD: "Sai phương thức",
  PAYMENT_RECORDED_IN_ERROR: "Ghi nhận nhầm",
  OTHER: "Lý do khác",
};

const REFUND_REASON_LABELS: Record<string, string> = {
  CUSTOMER_REQUEST: "Khách yêu cầu",
  ITEM_UNAVAILABLE: "Hết món",
  CAFE_ERROR: "Lỗi của quán",
  OTHER: "Lý do khác",
};

const COMP_REASON_LABELS: Record<string, string> = {
  CAFE_ERROR: "Lỗi của quán",
  QUALITY_FAILURE: "Không đạt chất lượng",
  SERVICE_RECOVERY: "Bù đắp phục vụ",
  OTHER: "Lý do khác",
};

function label(labels: Record<string, string>, code: string | undefined): string {
  if (!code) return "";
  return labels[code] ?? code;
}

export const voidReasonLabel = (code: string | undefined): string => label(VOID_REASON_LABELS, code);
export const refundReasonLabel = (code: string | undefined): string => label(REFUND_REASON_LABELS, code);
export const compReasonLabel = (code: string | undefined): string => label(COMP_REASON_LABELS, code);
