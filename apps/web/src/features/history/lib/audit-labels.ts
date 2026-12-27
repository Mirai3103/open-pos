/**
 * Vietnamese labels for the Audit Event types whose area is Bán hàng, Ca & quỹ,
 * Pha chế or Nhân viên (§7.3). Every stored type stays unrenamed; a type with no
 * entry here falls back to its raw value. The list mirrors the server's area map
 * and `audit-labels.test.ts` fails when one of the four areas is missing a label.
 */
export const AUDIT_EVENT_LABELS: Record<string, string> = {
  AWAITING_SUBMISSION_CANCELLED: "Huỷ chờ gửi bếp",
  CASH_PAYMENT_RECORDED: "Thu tiền mặt",
  CHECKOUT_ABANDONED: "Bỏ dở thanh toán",
  CHECK_CHARGE_ADJUSTED: "Điều chỉnh tiền hóa đơn",
  CHECK_MERGED: "Gộp hóa đơn",
  CHECK_REOPENED_AFTER_PAYMENT_VOID: "Mở lại hóa đơn sau huỷ thanh toán",
  CHECK_SETTLED: "Tất toán hóa đơn",
  CHECK_SPLIT: "Tách hóa đơn",
  DINE_IN_SERVICE_SESSION_STARTED: "Mở bàn",
  MANUAL_QR_PAYMENT_RECORDED: "Thu chuyển khoản VietQR",
  MANUAL_QR_REFUND_COMPLETED: "Hoàn tiền VietQR",
  ORDER_DRAFT_CHECK_TARGET_SET: "Chọn hóa đơn cho đơn nháp",
  ORDER_DRAFT_CLEARED: "Xoá đơn nháp",
  ORDER_DRAFT_COMMITTED: "Gửi đơn nháp",
  ORDER_DRAFT_ITEMS_MERGED: "Gộp món trong đơn nháp",
  ORDER_DRAFT_ITEM_ADDED: "Thêm món vào đơn nháp",
  ORDER_DRAFT_ITEM_MODIFIERS_SET: "Chọn tuỳ chọn món",
  ORDER_DRAFT_ITEM_NOTE_SET: "Ghi chú món",
  ORDER_DRAFT_ITEM_QUANTITY_SET: "Đổi số lượng món",
  ORDER_DRAFT_ITEM_REMOVED: "Bỏ món khỏi đơn nháp",
  ORDER_DRAFT_ITEM_SIZE_SET: "Chọn size món",
  ORDER_DRAFT_STARTED: "Bắt đầu đơn nháp",
  ORDER_SUBMITTED: "Gửi đơn",
  PAYMENT_VOIDED: "Huỷ thanh toán",
  REFUND_COMPLETED: "Hoàn tiền",
  REFUND_RECORDED: "Ghi nhận hoàn tiền",
  ROUND_WITHDRAWN: "Bỏ đợt chưa gửi bếp",
  SALES_COMP_RECORDED: "Ghi nhận miễn phí",
  SERVICE_SESSION_CLOSED: "Kết thúc phiên phục vụ",
  SERVICE_SESSION_MERGED: "Gộp bàn",
  SERVICE_SESSION_STARTED: "Bắt đầu phiên phục vụ",
  TABLE_ASSIGNMENT_CREATED: "Gán bàn",
  TABLE_ASSIGNMENT_RELEASED: "Trả bàn",
  "sales.authorization_denied": "Bị từ chối quyền",
  "guest_order.confirmed": "Xác nhận gọi món QR từ bàn",
  "guest_order.rejected": "Từ chối gọi món QR từ bàn",
  "guest_bill.acknowledged": "Tiếp nhận yêu cầu thanh toán từ bàn",
  "guest_order.authorization_denied": "Bị từ chối quyền",

  CASH_MOVEMENT_RECORDED: "Ghi nhận thu/chi tiền mặt",
  SALES_SHIFT_OPENED: "Mở ca bán hàng",
  SHIFT_CASH_COUNT_RECORDED: "Kiểm tiền mặt",
  SHIFT_CLOSED_EXACT: "Đóng ca khớp quỹ",
  SHIFT_CLOSED_WITH_DISCREPANCY: "Đóng ca lệch quỹ",
  SHIFT_QR_OBSERVATION_RECORDED: "Ghi nhận VietQR",
  SHIFT_RECONCILIATION_STARTED: "Bắt đầu đối soát ca",
  "shift.authorization_denied": "Bị từ chối quyền",

  PREPARATION_ALERT_ACKNOWLEDGED: "Xác nhận cảnh báo pha chế",
  PREPARATION_ALERT_CREATED: "Cảnh báo pha chế",
  PREPARATION_REMAKE_CREATED: "Pha lại",
  PREPARATION_STATE_CORRECTED: "Sửa trạng thái pha chế",
  PREPARATION_UNIT_ADVANCED: "Chuyển trạng thái pha chế",
  PREPARATION_UNIT_CANCELLED: "Huỷ lượt pha",
  PREPARATION_UNIT_WASTED: "Ghi nhận hỏng",
  "preparation.authorization_denied": "Bị từ chối quyền",

  STAFF_CREATED: "Tạo nhân viên",
  STAFF_DISABLED: "Khoá nhân viên",
  STAFF_ENABLED: "Mở khoá nhân viên",
  STAFF_PIN_RESET: "Đặt lại PIN",
  STAFF_ROLES_REPLACED: "Đổi vai trò",
  STAFF_UPDATED: "Cập nhật nhân viên",
  "staff.authorization_denied": "Bị từ chối quyền",
  "audit.authorization_denied": "Bị từ chối xem nhật ký",
  "reports.authorization_denied": "Từ chối xem báo cáo",
};

/** The Vietnamese label for a stored event type; an unmapped type shows as stored. */
export function auditEventLabel(type: string): string {
  return AUDIT_EVENT_LABELS[type] ?? type;
}
