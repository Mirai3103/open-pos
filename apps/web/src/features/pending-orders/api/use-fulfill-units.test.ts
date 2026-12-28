import { describe, expect, it } from "bun:test";
import { getGetFeaturesQueryKey } from "@/api/generated/endpoints/features/features";
import {
  getGetSalesServiceSessionsIdQueryKey,
  getGetSalesServiceSessionsQueryKey,
} from "@/api/generated/endpoints/sales/sales";
import type { PreparationFulfillUnitsCommand } from "@/api/generated/models";
import { ApiError } from "@/lib/unwrap";
import { ERROR_MESSAGES } from "@/lib/error-messages";
import { executeFulfillUnits, FULFILL_BATCH_SIZE, useFulfillUnits } from "./use-fulfill-units";

function createFakeQueryClient() {
  const invalidatedKeys: unknown[] = [];
  return {
    invalidatedKeys,
    invalidateQueries: async (filters: { queryKey: unknown }) => {
      invalidatedKeys.push(filters.queryKey);
    },
  };
}

describe("useFulfillUnits", () => {
  it("is exported and uses batch size 50", () => {
    expect(typeof useFulfillUnits).toBe("function");
    expect(FULFILL_BATCH_SIZE).toBe(50);
  });
});

describe("executeFulfillUnits", () => {
  it("chunks 65 unit IDs into sequential 50 + 15 batches with distinct request_ids", async () => {
    const calls: PreparationFulfillUnitsCommand[] = [];
    const queryClient = createFakeQueryClient();
    let chirps = 0;
    let buzzes = 0;

    const unitIds = Array.from({ length: 65 }, (_, i) => `unit-${i + 1}`);
    const result = await executeFulfillUnits(unitIds, "sess-1", {
      queryClient,
      sendFulfill: async (payload) => {
        calls.push(payload);
        return {
          success: true,
          data: {
            outcomes: payload.preparation_unit_ids.map((id) => ({
              preparation_unit_id: id,
              status: "FULFILLED",
            })),
          },
        };
      },
      onSuccess: () => {
        chirps += 1;
      },
      onError: () => {
        buzzes += 1;
      },
    });

    expect(calls).toHaveLength(2);
    expect(calls[0].preparation_unit_ids).toHaveLength(50);
    expect(calls[1].preparation_unit_ids).toHaveLength(15);
    expect(calls[1].preparation_unit_ids[0]).toBe("unit-51");
    expect(calls[0].request_id).not.toBe(calls[1].request_id);

    expect(result.ok).toBe(true);
    if (result.ok) {
      expect(result.fulfilledCount).toBe(65);
      expect(result.failedCount).toBe(0);
      expect(result.alreadyHandled).toBe(false);
    }

    expect(chirps).toBe(1);
    expect(buzzes).toBe(0);
    expect(queryClient.invalidatedKeys).toEqual([
      getGetSalesServiceSessionsQueryKey(),
      getGetSalesServiceSessionsIdQueryKey("sess-1"),
    ]);
  });

  it("invalidates features query and returns kdsModeActive: true on 409 KDS_MODE_ACTIVE", async () => {
    const queryClient = createFakeQueryClient();
    let chirps = 0;
    let buzzes = 0;

    const result = await executeFulfillUnits(["unit-1"], "sess-2", {
      queryClient,
      sendFulfill: async () => {
        throw new ApiError(409, "KDS_MODE_ACTIVE", "kds is enabled");
      },
      onSuccess: () => {
        chirps += 1;
      },
      onError: () => {
        buzzes += 1;
      },
    });

    expect(result.ok).toBe(false);
    if (!result.ok) {
      expect(result.kdsModeActive).toBe(true);
      expect(result.message).toBe(ERROR_MESSAGES.KDS_MODE_ACTIVE);
    }

    expect(chirps).toBe(0);
    expect(buzzes).toBe(1);
    expect(queryClient.invalidatedKeys).toContainEqual(getGetFeaturesQueryKey());
    expect(queryClient.invalidatedKeys).toContainEqual(getGetSalesServiceSessionsQueryKey());
    expect(queryClient.invalidatedKeys).toContainEqual(
      getGetSalesServiceSessionsIdQueryKey("sess-2"),
    );
  });

  it("returns alreadyHandled: true and invalidates sessions when all outcomes are FAILED/INVALID_TRANSITION", async () => {
    const queryClient = createFakeQueryClient();
    let chirps = 0;
    let buzzes = 0;

    const result = await executeFulfillUnits(["unit-1", "unit-2"], undefined, {
      queryClient,
      sendFulfill: async (payload) => ({
        success: true,
        data: {
          outcomes: payload.preparation_unit_ids.map((id) => ({
            preparation_unit_id: id,
            status: "FAILED",
            code: "INVALID_TRANSITION",
          })),
        },
      }),
      onSuccess: () => {
        chirps += 1;
      },
      onError: () => {
        buzzes += 1;
      },
    });

    expect(result).toEqual({
      ok: true,
      fulfilledCount: 0,
      alreadyHandled: true,
      failedCount: 2,
      outcomes: [
        { preparation_unit_id: "unit-1", status: "FAILED", code: "INVALID_TRANSITION" },
        { preparation_unit_id: "unit-2", status: "FAILED", code: "INVALID_TRANSITION" },
      ],
    });
    expect(chirps).toBe(0);
    expect(buzzes).toBe(0);
    expect(queryClient.invalidatedKeys).toEqual([getGetSalesServiceSessionsQueryKey()]);
  });
});
