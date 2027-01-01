import { ApiError } from "./unwrap";

/** Stable codes emitted by internal/response/response.go and internal/sales/errors.go. */
export const ERROR_MESSAGES: Record<string, string> = {
  UNAUTHORIZED: "Phiên đăng nhập không hợp lệ hoặc đã hết hạn.",
  FORBIDDEN: "Bạn không có quyền thực hiện thao tác này.",
  BAD_REQUEST: "Dữ liệu gửi lên không hợp lệ.",
  NOT_FOUND: "Không tìm thấy dữ liệu.",
  CONFLICT: "Thao tác xung đột với trạng thái hiện tại.",
  TOO_MANY_REQUESTS: "Bạn thử quá nhiều lần. Chờ một lát rồi thử lại.",
  INTERNAL_ERROR: "Máy chủ gặp sự cố. Báo quản lý nếu tình trạng tiếp diễn.",
  EMPTY_RESPONSE: "Máy chủ trả về dữ liệu rỗng.",
  SALES_SHIFT_ALREADY_OPEN: "Đã có ca đang mở. Đóng ca hiện tại trước khi mở ca mới.",
  SALES_SHIFT_ALREADY_CLOSING: "Ca đang trong quá trình kết ca.",
  SALES_SHIFT_ALREADY_CLOSED: "Ca này đã kết thúc.",
  SALES_SHIFT_NOT_FOUND: "Không tìm thấy ca làm việc.",
  SHIFT_ACTIVE_SERVICE_SESSION:
    "Ca còn phiên phục vụ đang mở. Hoàn tất hoặc đóng các phiên đó trước khi kết ca.",
  SHIFT_AWAITING_SUBMISSION:
    "Ca còn phiên phục vụ chưa gửi bếp. Gửi hoặc huỷ đơn nháp trước khi kết ca.",
  SHIFT_UNSETTLED_CHECK:
    "Ca còn hóa đơn chưa tất toán. Thu đủ tiền hoặc huỷ hóa đơn trước khi kết ca.",
  SHIFT_PENDING_REFUND: "Ca còn yêu cầu hoàn tiền chưa xử lý.",
  SHIFT_UNRESOLVED_CORRECTION: "Ca còn thao tác hoàn tác chưa được Quản lý duyệt.",
  SHIFT_RECONCILIATION_NOT_STARTED:
    'Ca chưa bắt đầu đối soát. Bấm "Kiểm tiền & Kết ca" để bắt đầu.',
  SHIFT_RECONCILIATION_ATTEMPT_NOT_FOUND:
    "Không tìm thấy lần kiểm đếm đã gửi. Vui lòng tải lại và thử lại.",
  SHIFT_RECONCILIATION_STALE:
    "Số liệu đối soát vừa thay đổi. Vui lòng tải lại và kiểm tra lại trước khi kết ca.",
  SHIFT_RECONCILIATION_SOURCE_CHANGED:
    "Số liệu ca thay đổi trong lúc đối soát. Vui lòng tải lại để xem số mới nhất.",
  SHIFT_CASH_RECOUNT_REQUIRED: "Ca có chênh lệch tiền mặt cần ít nhất 2 lần kiểm đếm trước khi đóng ca.",
  SHIFT_QR_RECHECK_REQUIRED: "Ca có chênh lệch VietQR cần ít nhất 2 lần cập nhật đối soát trước khi đóng ca.",
  SHIFT_DISCREPANCY_REASON_REQUIRED: "Vui lòng chọn lý do cho tất cả các khoản chênh lệch.",
  SHIFT_DISCREPANCY_REASON_UNEXPECTED: "Lý do chênh lệch không khớp với số liệu đối soát.",
  MANAGER_APPROVAL_UNAVAILABLE: "Không thể xác thực Quản lý. Vui lòng kiểm tra mã đăng nhập và PIN.",
  OPEN_SALES_SHIFT_REQUIRED: "Ca bán hàng chưa được mở. Vui lòng mở ca trước khi tạo đơn.",
  SERVICE_SESSION_NOT_FOUND: "Phiên phục vụ không tồn tại hoặc đã bị xóa.",
  SERVICE_SESSION_ALREADY_CLOSED: "Phiên phục vụ này đã kết thúc.",
  EDITABLE_DRAFT_NOT_FOUND: "Không tìm thấy đơn nháp hợp lệ để chỉnh sửa.",
  NOTHING_TO_WITHDRAW: "Không có đợt món nào đang chờ gửi bếp để bỏ.",
  SESSION_MERGE_SAME_SESSION: "Không thể gộp một bàn vào chính nó.",
  SESSION_MERGE_DINE_IN_ONLY: "Chỉ gộp được các bàn khách ngồi tại chỗ.",
  SESSION_MERGE_DRAFT_PENDING: "Gửi bếp hoặc xóa món đang soạn ở bàn này trước",
  SESSION_MERGE_ROUND_UNSUBMITTED: "Bàn này còn đợt món chưa gửi bếp. Gửi bếp hoặc bỏ đợt đó trước.",
  SESSION_MERGE_RECOVERY_PENDING: "Một trong hai bàn đang chờ hoàn tiền hoặc chờ gửi bếp. Xử lý xong rồi gộp.",
  SESSION_MERGE_OPEN_CHECK_PAID: "Hóa đơn đang mở đã thu một phần tiền, không gộp được. Thu đủ tiền bàn đó trước rồi gộp.",
  DRAFT_ITEM_NOT_FOUND: "Món trong đơn không tồn tại hoặc đã bị xóa.",
  MENU_ITEM_NOT_FOUND: "Món không có trong thực đơn.",
  MENU_ITEM_UNAVAILABLE: "Món này hiện đang tạm ngưng phục vụ.",
  MENU_ITEM_RETIRED: "Món này đã ngừng kinh doanh.",
  SIZE_NOT_FOUND: "Kích cỡ món không hợp lệ.",
  SIZE_UNAVAILABLE: "Kích cỡ đã chọn hiện đang tạm hết.",
  SIZE_RETIRED: "Kích cỡ này đã ngừng phục vụ.",
  MODIFIER_OPTION_NOT_FOUND: "Tùy chọn topping không tồn tại.",
  MODIFIER_OPTION_UNAVAILABLE: "Tùy chọn topping đã chọn hiện đang tạm hết.",
  MODIFIER_OPTION_RETIRED: "Tùy chọn topping này đã ngừng phục vụ.",
  MODIFIER_GROUP_RETIRED: "Nhóm tùy chọn bắt buộc của món này đã ngừng bán.",
  MODIFIER_GROUP_UNAVAILABLE: "Nhóm tùy chọn bắt buộc của món này hiện tạm hết.",
  INVALID_PREPARATION_NOTE: "Ghi chú pha chế không hợp lệ (tối đa 200 ký tự).",
  INVALID_ORDER_NOTE: "Ghi chú đơn hàng không hợp lệ (tối đa 200 ký tự).",
  INVALID_QUANTITY: "Số lượng món phải từ 1 đến 9999.",
  DISCOUNT_ZERO_UNCONFIRMED: "Giảm giá đưa hóa đơn về 0₫. Vui lòng xác nhận để tất toán.",
  DRAFT_DISCOUNT_CONFLICT:
    "Đơn nháp đang có giảm giá xung đột với hóa đơn hiện tại. Hãy bấm “bỏ” ở dòng chiết khấu đơn của món chưa gửi rồi chốt lại.",
  CHECK_DISCOUNTS_LOCKED: "Hóa đơn đã thanh toán hoặc đã khóa, không thể thay đổi giảm giá.",
  INVALID_MANUAL_DISCOUNT:
    "Giá trị giảm giá không hợp lệ. Phần trăm từ 1–100 hoặc số tiền nguyên dương.",
  DISCOUNT_REASON_REQUIRED: "Vui lòng nhập lý do giảm giá (1–200 ký tự).",
  DRAFT_DISCOUNT_TARGETS_CHECK:
    "Đơn nháp đang gắn với hóa đơn mở. Vui lòng giảm giá trực tiếp trên hóa đơn đó.",
  DISCOUNT_WOULD_CLOSE_PENDING_BILL:
    "Không thể giảm hóa đơn về 0₫ khi vẫn còn đơn nháp gắn với hóa đơn này.",
  EMPTY_DRAFT: "Đơn chưa có món nào để thanh toán.",
  COMMIT_MENU_ITEM_UNAVAILABLE:
    "Một món trong đơn vừa được tạm ngưng phục vụ. Vui lòng kiểm tra lại đơn.",
  COMMIT_MENU_ITEM_RETIRED:
    "Một món trong đơn đã ngừng kinh doanh. Vui lòng xóa món đó khỏi đơn.",
  COMMIT_SIZE_REQUIRED: "Một món trong đơn chưa chọn kích cỡ.",
  COMMIT_SIZE_INVALID: "Kích cỡ của một món trong đơn không còn hợp lệ.",
  COMMIT_SIZE_UNAVAILABLE: "Kích cỡ của một món trong đơn vừa tạm hết.",
  COMMIT_SIZE_RETIRED: "Kích cỡ của một món trong đơn đã ngừng phục vụ.",
  COMMIT_MODIFIER_OPTION_INVALID: "Tùy chọn topping của một món không còn hợp lệ.",
  COMMIT_MODIFIER_OPTION_UNAVAILABLE: "Tùy chọn topping của một món vừa tạm hết.",
  COMMIT_MODIFIER_OPTION_RETIRED: "Tùy chọn topping của một món đã ngừng phục vụ.",
  COMMIT_MODIFIER_GROUP_INVALID:
    "Lựa chọn topping của một món không thỏa quy định của nhóm.",
  COMMIT_MODIFIER_GROUP_RETIRED:
    "Một món trong đơn có nhóm tùy chọn bắt buộc đã ngừng bán. Vui lòng xóa món đó khỏi đơn.",
  NEW_ORDER_DRAFT_NOT_AVAILABLE:
    "Đơn trước chưa được gửi bếp nên chưa thể mở đơn mới.",
  CHECK_NOT_FOUND: "Không tìm thấy hóa đơn.",
  CHECK_NOT_OPEN: "Hóa đơn này không còn ở trạng thái chờ thu tiền.",
  CHECK_HAS_PAYMENT: "Hóa đơn này đã được thanh toán.",
  PAYMENT_EXCEEDS_CHECK_BALANCE: "Số tiền thu vượt quá số còn phải thu của hóa đơn.",
  INSUFFICIENT_CASH_TENDERED: "Tiền khách đưa ít hơn số tiền cần thu.",
  REQUEST_CONFLICT: "Yêu cầu này đã được gửi với số tiền khác. Vui lòng đóng và thử lại.",
  NOTHING_TO_SUBMIT: "Đơn này đã được gửi bếp.",
  CHECK_NOT_SETTLED_FOR_SUBMISSION: "Đơn chưa thu đủ tiền, chưa thể gửi bếp.",
  UNFULFILLED_PREPARATION_FOR_CLOSURE: "Bếp chưa hoàn tất tất cả món.",
  UNSUBMITTED_WORK_FOR_CLOSURE: "Còn món chưa gửi bếp.",
  CHECK_NOT_SETTLED_FOR_CLOSURE: "Đơn chưa thu đủ tiền.",
  ORDER_REQUIRED_FOR_CLOSURE: "Đơn chưa có món nào được gửi bếp.",
  PENDING_REFUND_FOR_CLOSURE: "Đơn còn khoản hoàn tiền chưa xử lý. Vui lòng báo quản lý.",
  COMPLETED_SALE_NOT_FOUND: "Không tìm thấy hóa đơn hoàn tất.",
  PREPARATION_UNIT_NOT_FOUND: "Không tìm thấy món cần pha chế.",
  INVALID_TRANSITION: "Món đã chuyển sang trạng thái khác. Vui lòng tải lại màn hình.",
  INVALID_STORED_RESULT: "Yêu cầu trước đó gặp lỗi. Vui lòng thử lại.",
  PREPARATION_ALERT_NOT_FOUND: "Không tìm thấy cảnh báo này.",
  PREPARATION_WASTE_NOT_FOUND: "Không tìm thấy bản ghi huỷ món này.",
  INVALID_PREPARATION_REASON: "Lý do không hợp lệ.",
  PREPARATION_ALERT_ALREADY_ACKNOWLEDGED: "Cảnh báo này đã được xác nhận.",
  PREPARATION_WASTE_ALREADY_REMADE: "Món này đã được pha lại trước đó.",
  KDS_MODE_ACTIVE: "Bếp KDS đang bật, vui lòng thao tác trên màn hình Bếp KDS.",
  NOT_AUTHORIZED: "Mã PIN Quản lý không đúng hoặc không có quyền thực hiện thao tác này.",
  INVALID_INPUT: "Dữ liệu gửi lên không hợp lệ.",
  TABLE_NOT_FOUND: "Không tìm thấy bàn.",
  TABLE_NAME_CONFLICT: "Tên bàn này đã tồn tại.",
  DINE_IN_TABLE_SELECTION_DUPLICATE: "Một bàn được chọn hai lần.",
  DINE_IN_TABLE_NOT_FOUND: "Một bàn đã chọn không còn tồn tại.",
  DINE_IN_TABLE_UNAVAILABLE: "Một bàn đã chọn đang tạm ngưng phục vụ.",
  TAKEAWAY_TABLE_ASSIGNMENT_NOT_AVAILABLE: "Đơn mang về không gắn được bàn.",
  SERVICE_MODE_LOCKED: "Đơn đã chốt hoặc đã gửi bếp, không đổi hình thức được.",
  ENTITY_RETIRED: "Mục này đã ngừng kinh doanh.",
  CATALOG_NOT_FOUND: "Không tìm thấy mục trong thực đơn.",
  CATALOG_CODE_CONFLICT: "Mã món này đã được dùng cho một món khác.",
  INVALID_IMAGE: "Ảnh không hợp lệ. Chỉ nhận JPEG, PNG hoặc WebP.",
  IMAGE_TOO_LARGE: "Ảnh quá lớn. Dung lượng tối đa là 1 MB.",
  FEATURE_DISABLED: "Tính năng này đang tắt cho toàn cửa hàng.",
  FEATURE_NOT_FOUND: "Không tìm thấy tính năng cửa hàng.",
  STORE_NAME_INVALID: "Tên quán phải từ 1 đến 80 ký tự.",
  STORE_ADDRESS_INVALID: "Địa chỉ tối đa 200 ký tự.",
  STORE_HOTLINE_INVALID: "Hotline chỉ gồm số, khoảng trắng, dấu chấm, + hoặc -, tối đa 20 ký tự.",
  STORE_WIFI_INFO_INVALID: "Thông tin Wi-Fi chỉ gồm 1 dòng, tối đa 120 ký tự.",
  STORE_RECEIPT_FOOTER_INVALID: "Lời chào cuối phiếu tối đa 3 dòng và 200 ký tự.",
  TRANSFER_PREFIX_INVALID: "Tiền tố gồm 2 đến 5 chữ cái A–Z, không dấu.",
  VIETQR_BANK_UNKNOWN: "Ngân hàng không có trong danh sách VietQR.",
  VIETQR_ACCOUNT_NUMBER_INVALID: "Số tài khoản gồm 6 đến 19 chữ số hoặc chữ cái.",
  VIETQR_ACCOUNT_NAME_INVALID: "Tên chủ tài khoản gồm 2 đến 50 chữ cái và khoảng trắng.",
};

const NETWORK_MESSAGE = "Không kết nối được máy chủ. Kiểm tra mạng nội bộ rồi thử lại.";
const SERVER_ERROR_MESSAGE = "Máy chủ gặp lỗi. Thử lại sau giây lát.";

/** Gateway statuses a dead or restarting API produces behind the dev/prod proxy. */
const GATEWAY_STATUSES = new Set([502, 503, 504]);

export function messageForError(error: unknown): string {
  if (error instanceof ApiError) {
    const mapped = ERROR_MESSAGES[error.code];
    if (mapped) return mapped;
    // An unmapped code carrying a transport failure has only axios's English
    // text; staff see Vietnamese instead.
    if (error.code === "NETWORK_ERROR" || GATEWAY_STATUSES.has(error.status)) return NETWORK_MESSAGE;
    if (error.status >= 500) return SERVER_ERROR_MESSAGE;
    return error.message;
  }
  return NETWORK_MESSAGE;
}
