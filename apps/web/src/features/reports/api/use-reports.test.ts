import { describe, expect, it } from "bun:test";
import { ApiError } from "@/lib/unwrap";
import { reportErrorMessage } from "./use-reports";

describe("reportErrorMessage", () => {
  it("translates INVALID_PERIOD to Vietnamese instead of leaking raw server text", () => {
    expect(reportErrorMessage(new ApiError(400, "INVALID_PERIOD", "period must not exceed 366 days"))).toBe(
      "Khoảng thời gian báo cáo không hợp lệ (tối đa 366 ngày).",
    );
  });

  it("translates SHIFT_NOT_RECONCILING_OR_CLOSED to Vietnamese", () => {
    expect(
      reportErrorMessage(
        new ApiError(409, "SHIFT_NOT_RECONCILING_OR_CLOSED", "shift must be CLOSING or CLOSED"),
      ),
    ).toBe("Ca làm việc chưa ở trạng thái đối soát hoặc đã đóng.");
  });

  it("translates UNKNOWN blob errors for 401 and 403", () => {
    expect(reportErrorMessage(new ApiError(401, "UNKNOWN", "Request failed with status code 401"))).toBe(
      "Phiên đăng nhập đã hết hạn. Vui lòng đăng nhập lại.",
    );
    expect(reportErrorMessage(new ApiError(403, "UNKNOWN", "Request failed with status code 403"))).toBe(
      "Bạn không có quyền xem hoặc xuất báo cáo.",
    );
  });
});
