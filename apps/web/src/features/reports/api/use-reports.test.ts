import { afterAll, beforeEach, describe, expect, it, mock } from "bun:test";
import { createElement } from "react";
import { renderToString } from "react-dom/server";
import { getGetFeaturesQueryKey } from "@/api/generated/endpoints/features/features";
import { getGetReportsShiftsShiftIdDetailQueryKey } from "@/api/generated/endpoints/reports/reports";
import type { GetReportsShiftsShiftIdDetail200, ReportsShiftDetailResponse } from "@/api/generated/models";
import { SIGNAL_FALLBACK_POLL_MS, useRealtimeStore } from "@/stores/use-realtime-store";
import { ApiError } from "@/lib/unwrap";

const invalidatedKeys: unknown[] = [];
const removedKeys: unknown[] = [];
let lastEffect: (() => void | (() => void)) | null = null;
let lastDetailArgs: { shiftId: string; options: any } | null = null;
let refetchCalls = 0;
let stateSlots: unknown[] = [];
let stateCursor = 0;
let stateDirty = false;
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
  useState: <T,>(initial: T | (() => T)) => {
    if (!isolated) return realReact.useState(initial);
    const index = stateCursor++;
    if (!(index in stateSlots)) {
      stateSlots[index] = typeof initial === "function" ? (initial as () => T)() : initial;
    }
    const setState = (next: T | ((prev: T) => T)) => {
      const prev = stateSlots[index] as T;
      const value = typeof next === "function" ? (next as (prev: T) => T)(prev) : next;
      if (!Object.is(prev, value)) {
        stateSlots[index] = value;
        stateDirty = true;
      }
    };
    return [stateSlots[index] as T, setState] as const;
  },
  useEffect: (effect: () => void | (() => void), deps?: unknown[]) => {
    if (isolated) {
      lastEffect = effect;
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

function resetHookState() {
  stateSlots = [];
  stateCursor = 0;
  stateDirty = false;
  lastEffect = null;
}

function renderUseShiftDetail(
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

  let passes = 0;
  do {
    stateCursor = 0;
    stateDirty = false;
    lastEffect = null;
    renderToString(createElement(Probe, { onResult: capture }));
    passes += 1;
    if (passes > 10) throw new Error("useShiftDetail did not converge during render");
  } while (stateDirty);

  if (lastEffect) {
    const effect = lastEffect;
    lastEffect = null;
    effect();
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
    refetchCalls = 0;
    lastDetailArgs = null;
    resetHookState();
    useRealtimeStore.getState().setHealthy(false);
    mockQueryResult = {
      data: undefined,
      isPending: true,
      isFetching: false,
      error: null,
      refetch: async () => {
        refetchCalls += 1;
        return {};
      },
    };
  });

  it("disables the query when shiftId is null or enabled is false", () => {
    const nullResult = renderUseShiftDetail(null);
    expect(lastDetailArgs?.shiftId).toBe("");
    expect(lastDetailArgs?.options?.query?.enabled).toBe(false);
    expect(nullResult.detail).toBeNull();

    renderUseShiftDetail("shift-1", { enabled: false });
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

    const staticResult = renderUseShiftDetail("shift-1");
    expect(staticResult.detail).toEqual(payload);
    expect(lastDetailArgs?.options?.query?.enabled).toBe(true);
    expect(lastDetailArgs?.options?.query?.staleTime).toBe(30_000);
    expect(lastDetailArgs?.options?.query?.refetchInterval).toBe(false);

    const envelope: GetReportsShiftsShiftIdDetail200 = { success: true, data: payload };
    expect(lastDetailArgs?.options?.query?.select(envelope)).toEqual(payload);

    renderUseShiftDetail("shift-1", { live: true });
    expect(lastDetailArgs?.options?.query?.staleTime).toBe(15_000);
    expect(lastDetailArgs?.options?.query?.refetchInterval).toBe(SIGNAL_FALLBACK_POLL_MS);
  });

  it("does not retry 403 errors, retries once for other errors", () => {
    renderUseShiftDetail("shift-1");
    const retry = lastDetailArgs?.options?.query?.retry as (count: number, err: ApiError | null) => boolean;
    expect(retry(0, new ApiError(403, "FORBIDDEN", "blind"))).toBe(false);
    expect(retry(0, new ApiError(500, "INTERNAL", "oops"))).toBe(true);
    expect(retry(1, new ApiError(500, "INTERNAL", "oops"))).toBe(false);
  });

  it("suppresses stale cached data, latches enabled=false before removeQueries, and retains 403 across subsequent renders", () => {
    const stalePayload: ReportsShiftDetailResponse = {
      shift: { id: "shift-42", status: "OPEN" },
      sales_summary: { net_sales: 950_000 },
    };
    const forbiddenError = new ApiError(403, "FORBIDDEN", "blind shift count enabled");
    mockQueryResult = {
      data: stalePayload,
      isPending: false,
      isFetching: false,
      error: forbiddenError,
      refetch: async () => {
        refetchCalls += 1;
        return {};
      },
    };

    // Mid-shift 403 refetch: stale data is still in query.data, but must be hidden immediately.
    const onForbidden = renderUseShiftDetail("shift-42", { live: true });
    expect(onForbidden.detail).toBeNull();
    expect(onForbidden.isPending).toBe(false);
    expect(onForbidden.error).toBe(forbiddenError);
    // Observer must already be disabled before removeQueries runs (prevents infinite refetch loop).
    expect(lastDetailArgs?.options?.query?.enabled).toBe(false);
    expect(invalidatedKeys).toEqual([getGetFeaturesQueryKey()]);
    expect(removedKeys).toEqual([getGetReportsShiftsShiftIdDetailQueryKey("shift-42")]);

    // After removeQueries clears the cache entry, TanStack Query reports data=undefined, error=null, isPending=true.
    invalidatedKeys.length = 0;
    removedKeys.length = 0;
    mockQueryResult = {
      ...mockQueryResult,
      data: undefined,
      error: null,
      isPending: true,
    };

    const afterRemove = renderUseShiftDetail("shift-42", { live: true });
    expect(lastDetailArgs?.options?.query?.enabled).toBe(false);
    expect(afterRemove.detail).toBeNull();
    expect(afterRemove.isPending).toBe(false);
    expect(afterRemove.error).toBe(forbiddenError);
    expect(invalidatedKeys).toEqual([]);
    expect(removedKeys).toEqual([]);
  });

  it("clears the 403 latch when shiftId changes, enabled toggles false->true, or refetch is called", async () => {
    const forbiddenError = new ApiError(403, "FORBIDDEN", "blind");
    mockQueryResult = {
      data: { shift: { id: "shift-42", status: "OPEN" } },
      isPending: false,
      isFetching: false,
      error: forbiddenError,
      refetch: async () => {
        refetchCalls += 1;
        return {};
      },
    };

    renderUseShiftDetail("shift-42", { enabled: true });
    expect(lastDetailArgs?.options?.query?.enabled).toBe(false);

    // Clear query error (simulating post-removeQueries state).
    mockQueryResult = { ...mockQueryResult, data: undefined, error: null, isPending: true };

    // 1. shiftId change clears latch.
    renderUseShiftDetail("shift-43", { enabled: true });
    expect(lastDetailArgs?.options?.query?.enabled).toBe(true);

    // Re-latch on shift-43.
    mockQueryResult = { ...mockQueryResult, error: forbiddenError, isPending: false };
    renderUseShiftDetail("shift-43", { enabled: true });
    expect(lastDetailArgs?.options?.query?.enabled).toBe(false);
    mockQueryResult = { ...mockQueryResult, error: null, isPending: true };

    // 2. enabled false -> true clears latch.
    renderUseShiftDetail("shift-43", { enabled: false });
    expect(lastDetailArgs?.options?.query?.enabled).toBe(false);
    renderUseShiftDetail("shift-43", { enabled: true });
    expect(lastDetailArgs?.options?.query?.enabled).toBe(true);

    // Re-latch on shift-43, then explicit refetch clears latch.
    mockQueryResult = { ...mockQueryResult, error: forbiddenError, isPending: false };
    const latched = renderUseShiftDetail("shift-43", { enabled: true });
    expect(lastDetailArgs?.options?.query?.enabled).toBe(false);
    mockQueryResult = { ...mockQueryResult, error: null, isPending: true };

    await latched.refetch();
    expect(refetchCalls).toBe(1);
    const afterRefetch = renderUseShiftDetail("shift-43", { enabled: true });
    expect(lastDetailArgs?.options?.query?.enabled).toBe(true);
    expect(afterRefetch.error).toBeNull();
  });

  it("does not invalidate features or remove cache on non-403 errors", () => {
    mockQueryResult = {
      data: undefined,
      isPending: false,
      isFetching: false,
      error: new ApiError(500, "INTERNAL", "boom"),
      refetch: async () => ({}),
    };

    const result = renderUseShiftDetail("shift-42", { live: true });

    expect(lastDetailArgs?.options?.query?.enabled).toBe(true);
    expect(result.error?.status).toBe(500);
    expect(invalidatedKeys).toEqual([]);
    expect(removedKeys).toEqual([]);
  });
});
