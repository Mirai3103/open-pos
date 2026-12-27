import { afterAll, beforeEach, describe, expect, it, mock } from "bun:test";
import { createElement } from "react";
import { renderToString } from "react-dom/server";
import { getGetFeaturesQueryKey } from "@/api/generated/endpoints/features/features";
import { getGetReportsShiftsShiftIdDetailQueryKey } from "@/api/generated/endpoints/reports/reports";
import type { GetReportsShiftsShiftIdDetail200, ReportsShiftDetailResponse } from "@/api/generated/models";
import { SIGNAL_FALLBACK_POLL_MS } from "@/stores/use-realtime-store";
import { ApiError } from "@/lib/unwrap";

const invalidatedKeys: unknown[] = [];
const removedKeys: unknown[] = [];
const pendingEffects: (() => void | (() => void))[] = [];
let lastDetailArgs: { shiftId: string; options: any } | null = null;
let mockQueryResult: {
  data: ReportsShiftDetailResponse | undefined;
  isPending: boolean;
  isFetching: boolean;
  error: ApiError | null;
  refetch: () => Promise<unknown>;
};

const realReact = { ...(await import("react")) };
const realReactQuery = { ...(await import("@tanstack/react-query")) };
const realReports = { ...(await import("@/api/generated/endpoints/reports/reports")) };

let isolated = true;
afterAll(() => {
  isolated = false;
});

const stubQueryClient = {
  invalidateQueries: (filters: { queryKey: unknown }) => {
    invalidatedKeys.push(filters.queryKey);
    return Promise.resolve();
  },
  removeQueries: (filters: { queryKey: unknown }) => {
    removedKeys.push(filters.queryKey);
  },
};

mock.module("react", () => ({
  ...realReact,
  useEffect: (effect: () => void | (() => void), deps?: unknown[]) => {
    if (isolated) {
      pendingEffects.push(effect);
      return;
    }
    realReact.useEffect(effect, deps);
  },
}));

mock.module("@tanstack/react-query", () => ({
  ...realReactQuery,
  useQueryClient: (...args: Parameters<typeof realReactQuery.useQueryClient>) =>
    isolated ? stubQueryClient : realReactQuery.useQueryClient(...args),
}));

mock.module("@/api/generated/endpoints/reports/reports", () => ({
  ...realReports,
  useGetReportsShiftsShiftIdDetail: (shiftId: string, options?: any, queryClient?: any) => {
    if (isolated) {
      lastDetailArgs = { shiftId, options };
      return mockQueryResult;
    }
    return realReports.useGetReportsShiftsShiftIdDetail(shiftId, options, queryClient);
  },
}));

const { reportErrorMessage, useShiftDetail } = await import("./use-reports");

function runUseShiftDetail(
  shiftId: string | null,
  options?: { enabled?: boolean; live?: boolean },
): ReturnType<typeof useShiftDetail> {
  let result!: ReturnType<typeof useShiftDetail>;
  const capture = (next: ReturnType<typeof useShiftDetail>) => {
    result = next;
  };
  function Probe({ onResult }: { onResult: (next: ReturnType<typeof useShiftDetail>) => void }) {
    onResult(useShiftDetail(shiftId, options));
    return null;
  }
  renderToString(createElement(Probe, { onResult: capture }));
  while (pendingEffects.length > 0) {
    pendingEffects.shift()!();
  }
  return result;
}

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

describe("useShiftDetail", () => {
  beforeEach(() => {
    invalidatedKeys.length = 0;
    removedKeys.length = 0;
    pendingEffects.length = 0;
    lastDetailArgs = null;
    mockQueryResult = {
      data: undefined,
      isPending: true,
      isFetching: false,
      error: null,
      refetch: async () => ({}),
    };
  });

  it("disables the query when shiftId is null or enabled is false", () => {
    const nullResult = runUseShiftDetail(null);
    expect(lastDetailArgs?.shiftId).toBe("");
    expect(lastDetailArgs?.options?.query?.enabled).toBe(false);
    expect(nullResult.detail).toBeNull();

    runUseShiftDetail("shift-1", { enabled: false });
    expect(lastDetailArgs?.shiftId).toBe("shift-1");
    expect(lastDetailArgs?.options?.query?.enabled).toBe(false);
  });

  it("returns unwrapped data when enabled and configures live polling options", () => {
    const payload: ReportsShiftDetailResponse = {
      shift: { id: "shift-1", status: "OPEN" },
    };
    mockQueryResult = {
      data: payload,
      isPending: false,
      isFetching: false,
      error: null,
      refetch: async () => ({ data: payload }),
    };

    const staticResult = runUseShiftDetail("shift-1");
    expect(staticResult.detail).toEqual(payload);
    expect(lastDetailArgs?.options?.query?.enabled).toBe(true);
    expect(lastDetailArgs?.options?.query?.staleTime).toBe(30_000);
    expect(lastDetailArgs?.options?.query?.refetchInterval).toBe(false);

    const envelope: GetReportsShiftsShiftIdDetail200 = { success: true, data: payload };
    expect(lastDetailArgs?.options?.query?.select(envelope)).toEqual(payload);

    runUseShiftDetail("shift-1", { live: true });
    expect(lastDetailArgs?.options?.query?.staleTime).toBe(15_000);
    expect(lastDetailArgs?.options?.query?.refetchInterval).toBe(SIGNAL_FALLBACK_POLL_MS);
  });

  it("does not retry 403 errors, retries once for other errors", () => {
    runUseShiftDetail("shift-1");
    const retry = lastDetailArgs?.options?.query?.retry as (count: number, err: ApiError | null) => boolean;
    expect(retry(0, new ApiError(403, "FORBIDDEN", "blind"))).toBe(false);
    expect(retry(0, new ApiError(500, "INTERNAL", "oops"))).toBe(true);
    expect(retry(1, new ApiError(500, "INTERNAL", "oops"))).toBe(false);
  });

  it("invalidates features and removes cached shift detail on 403", () => {
    mockQueryResult = {
      data: undefined,
      isPending: false,
      isFetching: false,
      error: new ApiError(403, "FORBIDDEN", "blind shift count enabled"),
      refetch: async () => ({}),
    };

    runUseShiftDetail("shift-42", { live: true });

    expect(invalidatedKeys).toEqual([getGetFeaturesQueryKey()]);
    expect(removedKeys).toEqual([getGetReportsShiftsShiftIdDetailQueryKey("shift-42")]);
  });

  it("does not invalidate features or remove cache on non-403 errors", () => {
    mockQueryResult = {
      data: undefined,
      isPending: false,
      isFetching: false,
      error: new ApiError(500, "INTERNAL", "boom"),
      refetch: async () => ({}),
    };

    runUseShiftDetail("shift-42", { live: true });

    expect(invalidatedKeys).toEqual([]);
    expect(removedKeys).toEqual([]);
  });
});
