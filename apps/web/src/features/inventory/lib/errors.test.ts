import { describe, expect, it } from "bun:test";
import { ApiError } from "@/lib/unwrap";
import { inventoryErrorMessage } from "./errors";

describe("inventoryErrorMessage", () => {
  it("maps inventory codes to Vietnamese", () => {
    expect(inventoryErrorMessage(new ApiError(409, "INGREDIENT_UNIT_IN_USE", "in use"))).toBe(
      "Đơn vị đang được dùng trong công thức hoặc giá nhập, không xoá được.",
    );
    expect(inventoryErrorMessage(new ApiError(400, "ITEM_HAS_SIZES", "sizes"))).toBe("Món có size: hãy nhập công thức cho từng size.");
  });

  it("overrides the sales wording of a shared code", () => {
    expect(inventoryErrorMessage(new ApiError(400, "INVALID_QUANTITY", "bad"))).toBe("Số lượng không hợp lệ.");
  });

  it("maps the stock ledger codes", () => {
    expect(inventoryErrorMessage(new ApiError(409, "ALREADY_VOIDED", "voided"))).toBe("Bản ghi này đã được hủy trước đó.");
    expect(inventoryErrorMessage(new ApiError(400, "INVALID_OCCURRED_AT", "late"))).toBe(
      "Ngày mua phải trong 7 ngày gần đây và không ở tương lai.",
    );
    expect(inventoryErrorMessage(new ApiError(409, "NO_BATCH_RECIPE", "none"))).toBe("Bán thành phẩm này chưa có công thức mẻ.");
  });

  it("falls back to the Core messages", () => {
    expect(inventoryErrorMessage(new ApiError(403, "FEATURE_DISABLED", "off"))).toBe("Tính năng này đang tắt cho toàn cửa hàng.");
    expect(inventoryErrorMessage(new Error("network"))).toBe("Không kết nối được máy chủ. Kiểm tra mạng nội bộ rồi thử lại.");
  });
});
