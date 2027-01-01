import { describe, expect, it } from "bun:test";
import { BRAND_NAME } from "./brand";
import { documentTitle, routeLabel } from "./route-title";

describe("documentTitle", () => {
  it("titles every top-level screen with the brand", () => {
    expect(documentTitle("/auth/login")).toBe(`Đăng nhập – ${BRAND_NAME}`);
    expect(documentTitle("/auth/workspace")).toBe(`Chọn trạm làm việc – ${BRAND_NAME}`);
    expect(documentTitle("/")).toBe(`Bán hàng – ${BRAND_NAME}`);
    expect(documentTitle("/kds")).toBe(`Bếp KDS – ${BRAND_NAME}`);
    expect(documentTitle("/tables")).toBe(`Sơ đồ bàn – ${BRAND_NAME}`);
    expect(documentTitle("/orders")).toBe(`Đơn đang chờ – ${BRAND_NAME}`);
    expect(documentTitle("/shift")).toBe(`Ca làm việc – ${BRAND_NAME}`);
    expect(documentTitle("/settings")).toBe(`Cài đặt – ${BRAND_NAME}`);
    expect(documentTitle("/no-access")).toBe(`Không có quyền truy cập – ${BRAND_NAME}`);
  });

  it("distinguishes the history tabs", () => {
    expect(documentTitle("/history")).toBe(`Lịch sử bán hàng – ${BRAND_NAME}`);
    expect(documentTitle("/history/audit")).toBe(`Nhật ký hoạt động – ${BRAND_NAME}`);
  });

  it("labels manage tabs and falls back to Quản lý", () => {
    expect(documentTitle("/manage")).toBe(`Quản lý – ${BRAND_NAME}`);
    expect(documentTitle("/manage/catalog")).toBe(`Thực đơn & Topping – ${BRAND_NAME}`);
    expect(documentTitle("/manage/reports")).toBe(`Tổng quan & Doanh thu – ${BRAND_NAME}`);
    expect(documentTitle("/manage/reports/gross-profit")).toBe(`Lãi gộp & Giá vốn – ${BRAND_NAME}`);
    expect(documentTitle("/manage/unknown")).toBe(`Quản lý – ${BRAND_NAME}`);
  });

  it("normalizes trailing slashes", () => {
    expect(documentTitle("/manage/reports/")).toBe(`Tổng quan & Doanh thu – ${BRAND_NAME}`);
    expect(documentTitle("/history/")).toBe(`Lịch sử bán hàng – ${BRAND_NAME}`);
    expect(documentTitle("/")).toBe(`Bán hàng – ${BRAND_NAME}`);
  });

  it("falls back to the bare brand for unknown routes", () => {
    expect(documentTitle("/nope")).toBe(BRAND_NAME);
    expect(routeLabel("/nope")).toBe("");
  });
});
