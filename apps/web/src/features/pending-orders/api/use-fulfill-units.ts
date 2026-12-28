import * as React from "react";
import { useQueryClient } from "@tanstack/react-query";
import { getGetFeaturesQueryKey } from "@/api/generated/endpoints/features/features";
import { postPreparationUnitsFulfill } from "@/api/generated/endpoints/preparation/preparation";
import {
  getGetSalesServiceSessionsIdQueryKey,
  getGetSalesServiceSessionsQueryKey,
} from "@/api/generated/endpoints/sales/sales";
import type {
  PostPreparationUnitsFulfill200,
  PreparationFulfillUnitOutcome,
  PreparationFulfillUnitsCommand,
} from "@/api/generated/models";
import { withRequestId } from "@/lib/command";
import { messageForError } from "@/lib/error-messages";
import { playErrorBuzz, playSuccessChirp } from "@/lib/sound";
import { ApiError, unwrap } from "@/lib/unwrap";

/** Backend caps one direct fulfill request at 50 unit IDs. */
export const FULFILL_BATCH_SIZE = 50;

export type FulfillUnitsResult =
  | {
      ok: true;
      fulfilledCount: number;
      alreadyHandled: boolean;
      failedCount: number;
      outcomes: PreparationFulfillUnitOutcome[];
    }
  | {
      ok: false;
      kdsModeActive: boolean;
      message: string;
      error: unknown;
    };

export interface FulfillUnitsDeps {
  queryClient: {
    invalidateQueries: (filters: { queryKey: readonly unknown[] }) => Promise<unknown>;
  };
  sendFulfill?: (
    payload: PreparationFulfillUnitsCommand,
  ) => Promise<PostPreparationUnitsFulfill200>;
  onSuccess?: () => void;
  onError?: () => void;
}

export async function executeFulfillUnits(
  unitIds: readonly string[],
  sessionId: string | undefined,
  deps: FulfillUnitsDeps,
): Promise<FulfillUnitsResult> {
  const uniqueIds = Array.from(new Set(unitIds.filter(Boolean)));
  if (uniqueIds.length === 0) {
    return {
      ok: true,
      fulfilledCount: 0,
      alreadyHandled: false,
      failedCount: 0,
      outcomes: [],
    };
  }

  const sendFulfill = deps.sendFulfill ?? postPreparationUnitsFulfill;
  const onSuccess = deps.onSuccess ?? playSuccessChirp;
  const onError = deps.onError ?? playErrorBuzz;

  try {
    const outcomes: PreparationFulfillUnitOutcome[] = [];
    for (let start = 0; start < uniqueIds.length; start += FULFILL_BATCH_SIZE) {
      const batch = uniqueIds.slice(start, start + FULFILL_BATCH_SIZE);
      const res = await sendFulfill(withRequestId({ preparation_unit_ids: batch }));
      outcomes.push(...(unwrap(res).outcomes ?? []));
    }

    const fulfilledCount = outcomes.filter((o) => o.status === "FULFILLED").length;
    const failedCount = outcomes.filter((o) => o.status === "FAILED").length;
    const invalidTransitionCount = outcomes.filter(
      (o) => o.status === "FAILED" && o.code === "INVALID_TRANSITION",
    ).length;
    const alreadyHandled =
      fulfilledCount === 0 && outcomes.length > 0 && invalidTransitionCount === outcomes.length;

    if (fulfilledCount > 0) {
      onSuccess();
    }

    return {
      ok: true,
      fulfilledCount,
      alreadyHandled,
      failedCount,
      outcomes,
    };
  } catch (error) {
    onError();
    const kdsModeActive =
      error instanceof ApiError && error.status === 409 && error.code === "KDS_MODE_ACTIVE";
    if (kdsModeActive) {
      void deps.queryClient.invalidateQueries({ queryKey: getGetFeaturesQueryKey() });
    }
    return {
      ok: false,
      kdsModeActive,
      message: messageForError(error),
      error,
    };
  } finally {
    void deps.queryClient.invalidateQueries({ queryKey: getGetSalesServiceSessionsQueryKey() });
    if (sessionId) {
      void deps.queryClient.invalidateQueries({
        queryKey: getGetSalesServiceSessionsIdQueryKey(sessionId),
      });
    }
  }
}

export function useFulfillUnits(): {
  fulfillUnits: (unitIds: string[], sessionId?: string) => Promise<FulfillUnitsResult>;
  isPending: boolean;
  pendingUnitIds: ReadonlySet<string>;
} {
  const queryClient = useQueryClient();
  const [inFlightCounts, setInFlightCounts] = React.useState<ReadonlyMap<string, number>>(
    () => new Map(),
  );

  const pendingUnitIds = React.useMemo(
    () => new Set(inFlightCounts.keys()),
    [inFlightCounts],
  );
  const isPending = inFlightCounts.size > 0;

  const fulfillUnits = React.useCallback(
    async (unitIds: string[], sessionId?: string): Promise<FulfillUnitsResult> => {
      const uniqueIds = Array.from(new Set(unitIds.filter(Boolean)));
      if (uniqueIds.length === 0) {
        return {
          ok: true,
          fulfilledCount: 0,
          alreadyHandled: false,
          failedCount: 0,
          outcomes: [],
        };
      }

      setInFlightCounts((prev) => {
        const next = new Map(prev);
        for (const id of uniqueIds) {
          next.set(id, (next.get(id) ?? 0) + 1);
        }
        return next;
      });

      try {
        return await executeFulfillUnits(uniqueIds, sessionId, { queryClient });
      } finally {
        setInFlightCounts((prev) => {
          const next = new Map(prev);
          for (const id of uniqueIds) {
            const count = (next.get(id) ?? 0) - 1;
            if (count <= 0) {
              next.delete(id);
            } else {
              next.set(id, count);
            }
          }
          return next;
        });
      }
    },
    [queryClient],
  );

  return { fulfillUnits, isPending, pendingUnitIds };
}
