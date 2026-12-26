import { afterEach, describe, expect, it } from "bun:test";
import { AxiosError } from "axios";
import { getGetFeaturesQueryKey } from "@/api/generated/endpoints/features/features";
import { resolveReportRange } from "@/features/reports/lib/period";
import { axiosInstance } from "@/lib/api-client";
import { queryClient } from "@/lib/query-client";
import { ApiError } from "@/lib/unwrap";
import { Route as RecipesRoute } from "@/routes/_app/manage/recipes";
import { useSessionStore } from "@/stores/use-session-store";
import {
  downloadInventoryReportsXLSX,
  inventoryReportErrorMessage,
  inventoryReportExportFilename,
} from "./use-inventory-reports";

describe("inventoryReportExportFilename", () => {
  const resolved = resolveReportRange(
    { preset: "custom", from: "2026-12-01", to: "2026-12-26" },
    new Date(2026, 11, 26, 12, 0),
  );
  if (!resolved.ok) throw new Error("expected valid range");

  it("builds workbook filename for all sections", () => {
    expect(inventoryReportExportFilename(resolved.range, "all")).toBe(
      "bao-cao-kho-2026-12-01_2026-12-26.xlsx",
    );
  });

  it("builds section-scoped filenames for each inventory report section", () => {
    expect(inventoryReportExportFilename(resolved.range, "stock_movement")).toBe(
      "bao-cao-kho-stock_movement-2026-12-01_2026-12-26.xlsx",
    );
    expect(inventoryReportExportFilename(resolved.range, "gross_profit")).toBe(
      "bao-cao-kho-gross_profit-2026-12-01_2026-12-26.xlsx",
    );
    expect(inventoryReportExportFilename(resolved.range, "purchasing")).toBe(
      "bao-cao-kho-purchasing-2026-12-01_2026-12-26.xlsx",
    );
    expect(inventoryReportExportFilename(resolved.range, "shrinkage")).toBe(
      "bao-cao-kho-shrinkage-2026-12-01_2026-12-26.xlsx",
    );
  });
});

describe("inventoryReportErrorMessage", () => {
  it("translates inventory report domain error codes to Vietnamese", () => {
    expect(
      inventoryReportErrorMessage(
        new ApiError(400, "INVALID_PERIOD", "period must not exceed 366 days"),
      ),
    ).toBe("Khoảng thời gian báo cáo không hợp lệ (tối đa 366 ngày).");

    expect(
      inventoryReportErrorMessage(new ApiError(400, "INVALID_SECTION", "invalid section")),
    ).toBe("Phần báo cáo xuất Excel không hợp lệ.");

    expect(
      inventoryReportErrorMessage(new ApiError(403, "FEATURE_DISABLED", "inventory disabled")),
    ).toBe("Tính năng Quản lý kho đang tắt. Vui lòng bật lại trong cài đặt cửa hàng.");
  });

  it("translates UNKNOWN blob errors for 401, 403, 400, and 404", () => {
    expect(
      inventoryReportErrorMessage(new ApiError(401, "UNKNOWN", "Request failed with status code 401")),
    ).toBe("Phiên đăng nhập đã hết hạn. Vui lòng đăng nhập lại.");

    expect(
      inventoryReportErrorMessage(new ApiError(403, "UNKNOWN", "Request failed with status code 403")),
    ).toBe("Bạn không có quyền xem hoặc xuất báo cáo kho.");

    expect(
      inventoryReportErrorMessage(new ApiError(400, "UNKNOWN", "Request failed with status code 400")),
    ).toBe("Tham số báo cáo kho không hợp lệ.");

    expect(
      inventoryReportErrorMessage(new ApiError(404, "UNKNOWN", "Request failed with status code 404")),
    ).toBe("Không tìm thấy dữ liệu báo cáo kho.");
  });

  it("falls back to messageForError for generic or network errors", () => {
    expect(inventoryReportErrorMessage(new Error("boom"))).toBe(
      "Không kết nối được máy chủ. Kiểm tra mạng nội bộ rồi thử lại.",
    );
    expect(inventoryReportErrorMessage(new ApiError(500, "INTERNAL_ERROR", "server error"))).toBe(
      "Máy chủ gặp sự cố. Báo quản lý nếu tình trạng tiếp diễn.",
    );
  });
});

describe("downloadInventoryReportsXLSX blob error handling", () => {
  const originalAdapter = axiosInstance.defaults.adapter;
  const resolved = resolveReportRange(
    { preset: "custom", from: "2026-12-01", to: "2026-12-26" },
    new Date(2026, 11, 26, 12, 0),
  );
  if (!resolved.ok) throw new Error("expected valid range");

  afterEach(() => {
    axiosInstance.defaults.adapter = originalAdapter;
  });

  it("parses FEATURE_DISABLED from a 403 JSON error blob instead of reporting missing permission", async () => {
    axiosInstance.defaults.adapter = async (config) => {
      const blob = new Blob(
        [JSON.stringify({ success: false, error: { code: "FEATURE_DISABLED", message: "off" } })],
        { type: "application/json" },
      );
      throw new AxiosError("Forbidden", "ERR_BAD_REQUEST", config, null, {
        status: 403,
        statusText: "Forbidden",
        headers: {},
        config,
        data: blob,
      });
    };

    await expect(downloadInventoryReportsXLSX(resolved.range, "all")).rejects.toThrow(
      "Tính năng Quản lý kho đang tắt. Vui lòng bật lại trong cài đặt cửa hàng.",
    );
  });

  it("maps a 403 FORBIDDEN error blob to the permission denial message", async () => {
    axiosInstance.defaults.adapter = async (config) => {
      const blob = new Blob(
        [JSON.stringify({ success: false, error: { code: "FORBIDDEN", message: "denied" } })],
        { type: "application/json" },
      );
      throw new AxiosError("Forbidden", "ERR_BAD_REQUEST", config, null, {
        status: 403,
        statusText: "Forbidden",
        headers: {},
        config,
        data: blob,
      });
    };

    await expect(downloadInventoryReportsXLSX(resolved.range, "purchasing")).rejects.toThrow(
      "Bạn không có quyền thực hiện thao tác này.",
    );
  });
});

describe("/manage/recipes route guard and ?view=report redirect", () => {
  afterEach(() => {
    queryClient.clear();
    useSessionStore.setState({
      state: "signed_out",
      token: null,
      staffId: null,
      displayName: null,
      loginCode: null,
      roles: [],
      capabilities: [],
      workspace: null,
    });
  });

  it("redirects /manage/recipes?view=report to /manage/reports/gross-profit when inventory is enabled", async () => {
    useSessionStore.setState({
      state: "authenticated",
      token: "tok",
      staffId: "mgr-1",
      displayName: "Quản lý",
      loginCode: "0001",
      roles: ["MANAGER"],
      capabilities: ["inventory.view_costs"],
      workspace: "manager",
    });
    queryClient.setQueryData(getGetFeaturesQueryKey(), {
      success: true,
      data: { inventory: true },
    });

    const beforeLoad = RecipesRoute.options.beforeLoad;
    expect(beforeLoad).toBeDefined();

    let thrown: unknown;
    try {
      await beforeLoad!({ search: { view: "report" } } as never);
    } catch (err) {
      thrown = err;
    }
    expect(thrown).toMatchObject({ options: { to: "/manage/reports/gross-profit" } });
  });

  it("redirects /manage/recipes to /manage when inventory feature is disabled", async () => {
    useSessionStore.setState({
      state: "authenticated",
      token: "tok",
      staffId: "mgr-1",
      displayName: "Quản lý",
      loginCode: "0001",
      roles: ["MANAGER"],
      capabilities: ["inventory.view_costs"],
      workspace: "manager",
    });
    queryClient.setQueryData(getGetFeaturesQueryKey(), {
      success: true,
      data: { inventory: false },
    });

    const beforeLoad = RecipesRoute.options.beforeLoad;
    let thrown: unknown;
    try {
      await beforeLoad!({ search: {} } as never);
    } catch (err) {
      thrown = err;
    }
    expect(thrown).toMatchObject({ options: { to: "/manage" } });
  });
});
