import { messageForError } from "@/lib/error-messages";
import { ApiError } from "@/lib/unwrap";

/** Vietnamese messages for error codes emitted by internal/promotions/http.go. */
export const PROMOTION_ERROR_MESSAGES: Record<string, string> = {
  CAMPAIGN_NOT_FOUND: "Không tìm thấy chương trình khuyến mãi.",
  PROMOTION_NOT_FOUND: "Không tìm thấy khuyến mãi.",
  CAMPAIGN_ARCHIVED: "Chương trình khuyến mãi đã được lưu trữ.",
  PROMOTION_ARCHIVED: "Khuyến mãi đã được lưu trữ.",
  PROMOTION_NAME_INVALID: "Tên phải từ 1 đến 80 ký tự.",
  PROMOTION_VALUE_INVALID: "Giá trị giảm hoặc mức giảm tối đa không hợp lệ.",
  PROMOTION_TARGET_REQUIRED: "Khuyến mãi theo món cần chọn toàn menu, danh mục hoặc món áp dụng.",
  PROMOTION_TARGET_UNKNOWN: "Một danh mục hoặc món đã chọn không còn tồn tại.",
  PROMOTION_BILL_RANGE_INVALID: "Khoảng tổng bill không hợp lệ (không âm và tối thiểu không lớn hơn tối đa).",
  PROMOTION_DATES_INVALID: "Ngày áp dụng không hợp lệ (ngày kết thúc không được trước ngày bắt đầu).",
  PROMOTION_DATES_OUTSIDE_CAMPAIGN: "Ngày áp dụng của khuyến mãi phải nằm trong thời gian của chương trình.",
  PROMOTION_WINDOW_INVALID: "Khung giờ phải nằm trong một ngày, giờ kết thúc sau giờ bắt đầu và không chồng lấn.",
};

export function promotionErrorMessage(error: unknown): string {
  if (error instanceof ApiError) {
    const mapped = PROMOTION_ERROR_MESSAGES[error.code];
    if (mapped) return mapped;
  }
  return messageForError(error);
}
