import type { UseQueryResult } from "@tanstack/react-query";
import { useGetPreparationQueue } from "@/api/generated/endpoints/preparation/preparation";
import type { PreparationQueueResponse } from "@/api/generated/models";
import { isFeatureDisabledError } from "@/lib/recovery";
import { unwrap, type ApiError } from "@/lib/unwrap";
import { useSignalPollInterval } from "@/stores/use-realtime-store";

/** The board's fallback poll while change signals are not arriving. */
export const PREPARATION_QUEUE_POLL_MS = 5_000;

/**
 * Reads the active Preparation Queue: units, alerts, and recent
 * Waste/Remake history in one consistent projection.
 */
export function usePreparationQueue(): UseQueryResult<PreparationQueueResponse, ApiError> {
  const refetchInterval = useSignalPollInterval(PREPARATION_QUEUE_POLL_MS);
  return useGetPreparationQueue<PreparationQueueResponse, ApiError>(undefined, {
    query: {
      select: unwrap,
      refetchInterval,
      retry: (failureCount, error) => !isFeatureDisabledError(error) && failureCount < 1,
    },
  });
}
