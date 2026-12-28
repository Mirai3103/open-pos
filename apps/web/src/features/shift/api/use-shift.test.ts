import { afterAll, beforeEach, describe, expect, it, mock } from "bun:test";
import { getGetReportsShiftsShiftIdDetailQueryKey } from "@/api/generated/endpoints/reports/reports";
import { getGetShiftsCurrentQueryKey } from "@/api/generated/endpoints/shifts/shifts";

const invalidatedKeys: unknown[] = [];
let capturedCashMovementOptions: any = null;

const realReactQuery = { ...(await import("@tanstack/react-query")) };
const realShifts = { ...(await import("@/api/generated/endpoints/shifts/shifts")) };

let isolated = true;
afterAll(() => {
  isolated = false;
});

const stubQueryClient = {
  invalidateQueries: (filters: { queryKey: unknown }) => {
    invalidatedKeys.push(filters.queryKey);
    return Promise.resolve();
  },
};

mock.module("@tanstack/react-query", () => ({
  ...realReactQuery,
  useQueryClient: (...args: Parameters<typeof realReactQuery.useQueryClient>) =>
    isolated ? stubQueryClient : realReactQuery.useQueryClient(...args),
}));

mock.module("@/api/generated/endpoints/shifts/shifts", () => ({
  ...realShifts,
  usePostShiftsShiftIdCashMovements: (options?: any, queryClient?: any) => {
    if (isolated) {
      capturedCashMovementOptions = options;
      return { mutateAsync: async () => ({ success: true, data: {} }) };
    }
    return realShifts.usePostShiftsShiftIdCashMovements(options, queryClient);
  },
}));

const {
  useCurrentShift,
  useOpenShift,
  useRecordCashMovement,
  useStartReconciliation,
  useRecordCashCount,
  useRecordQRObservation,
  useCloseShift,
} = await import("./use-shift");

describe("use-shift api seam", () => {
  beforeEach(() => {
    invalidatedKeys.length = 0;
    capturedCashMovementOptions = null;
  });

  it("exports all required shift hook functions", () => {
    expect(typeof useCurrentShift).toBe("function");
    expect(typeof useOpenShift).toBe("function");
    expect(typeof useRecordCashMovement).toBe("function");
    expect(typeof useStartReconciliation).toBe("function");
    expect(typeof useRecordCashCount).toBe("function");
    expect(typeof useRecordQRObservation).toBe("function");
    expect(typeof useCloseShift).toBe("function");
  });

  it("useRecordCashMovement invalidates current shift and shift detail", () => {
    useRecordCashMovement("shift-99");
    capturedCashMovementOptions?.mutation?.onSuccess?.();

    expect(invalidatedKeys).toEqual([
      getGetShiftsCurrentQueryKey(),
      getGetReportsShiftsShiftIdDetailQueryKey("shift-99"),
    ]);
  });
});
