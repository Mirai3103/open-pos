import { messageForError } from "@/lib/error-messages";
import { ApiError } from "@/lib/unwrap";

/** Codes from internal/inventory/errors.go. INVALID_QUANTITY also exists in sales, with other wording. */
export const INVENTORY_ERROR_MESSAGES: Record<string, string> = {
  INGREDIENT_NOT_FOUND: "Không tìm thấy nguyên liệu.",
  INGREDIENT_UNIT_NOT_FOUND: "Không tìm thấy đơn vị của nguyên liệu.",
  RECIPE_OWNER_NOT_FOUND: "Món, size hoặc topping này không còn trong thực đơn.",
  INGREDIENT_RETIRED: "Nguyên liệu đã ngừng dùng.",
  INGREDIENT_UNIT_IN_USE: "Đơn vị đang được dùng trong công thức hoặc giá nhập, không xoá được.",
  DUPLICATE_INGREDIENT_NAME: "Đã có nguyên liệu cùng tên.",
  DUPLICATE_UNIT_NAME: "Nguyên liệu đã có đơn vị cùng tên.",
  UNIT_NOT_CONVERTIBLE: "Đơn vị không quy đổi được sang đơn vị kho của nguyên liệu.",
  BATCH_RECIPE_NOT_RAW: "Mẻ chế biến chỉ dùng nguyên liệu thô.",
  BATCH_RECIPE_ON_RAW: "Nguyên liệu thô không có mẻ chế biến.",
  COST_ON_PREPARED: "Bán thành phẩm lấy giá từ mẻ chế biến, không nhập giá.",
  INVALID_NAME: "Tên không hợp lệ.",
  INVALID_KIND: "Loại nguyên liệu không hợp lệ.",
  INVALID_YIELD: "Sản lượng mẻ phải lớn hơn 0.",
  INVALID_QUANTITY: "Số lượng không hợp lệ.",
  INVALID_AMOUNT: "Số tiền phải là số nguyên dương.",
  INVALID_PERIOD: "Khoảng thời gian không hợp lệ (tối đa 366 ngày).",
  TOO_MANY_LINES: "Công thức có quá nhiều dòng (tối đa 50).",
  DUPLICATE_RECIPE_INGREDIENT: "Một nguyên liệu xuất hiện hai lần trong công thức.",
  ITEM_HAS_SIZES: "Món có size: hãy nhập công thức cho từng size.",
  NO_BATCH_RECIPE: "Bán thành phẩm này chưa có công thức mẻ.",
  INVALID_BATCHES: "Số mẻ phải lớn hơn 0 và tối đa 100.",
  DUPLICATE_RECEIPT_INGREDIENT: "Một nguyên liệu xuất hiện hai lần trong phiếu nhập.",
  TOO_MANY_RECEIPT_LINES: "Phiếu nhập có quá nhiều dòng (tối đa 50).",
  INVALID_ADJUSTMENT: "Cách điều chỉnh hoặc lý do không hợp lệ.",
  INVALID_NOTE: "Ghi chú hoặc lý do không hợp lệ (tối đa 200 ký tự).",
  INVALID_OCCURRED_AT: "Ngày mua phải trong 7 ngày gần đây và không ở tương lai.",
  ALREADY_VOIDED: "Bản ghi này đã được hủy trước đó.",
  RECEIPT_NOT_FOUND: "Không tìm thấy phiếu nhập.",
  PRODUCTION_NOT_FOUND: "Không tìm thấy mẻ nấu.",
};

export function inventoryErrorMessage(error: unknown): string {
  const own = error instanceof ApiError ? INVENTORY_ERROR_MESSAGES[error.code] : undefined;
  return own ?? messageForError(error);
}
