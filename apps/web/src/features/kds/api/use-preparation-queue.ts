import { useEffect } from "react";
import { useQueryClient, type UseQueryResult } from "@tanstack/react-query";
import { getGetFeaturesQueryKey } from "@/api/generated/endpoints/features/features";
import { useGetPreparationQueue } from "@/api/generated/endpoints/preparation/preparation";
import type { PreparationQueueResponse } from "@/api/generated/models";
import { isFeatureDisabledError } from "@/lib/feature-disabled";
import { unwrap, type ApiError } from "@/lib/unwrap";
import { signalInterval, useRealtimeStore } from "@/stores/use-realtime-store";

/** The board's fallback poll while change signals are not arriving. */
export const PREPARATION_QUEUE_POLL_MS = 5_000;

/**
 * Reads the active Preparation Queue: units, alerts, and recent
 * Waste/Remake history in one consistent projection.
 */
export function usePreparationQueue(): UseQueryResult<PreparationQueueResponse, ApiError> {
  const queryClient = useQueryClient();
  const healthy = useRealtimeStore((s) => s.healthy);
  const query = useGetPreparationQueue<PreparationQueueResponse, ApiError>(undefined, {
    query: {
      select: unwrap,
      refetchInterval: signalInterval(healthy, PREPARATION_QUEUE_POLL_MS),
      retry: (failureCount, error) => !isFeatureDisabledError(error) && failureCount < 1,
    },
  });
  useEffect(() => {
    if (isFeatureDisabledError(query.error)) {
      void queryClient.invalidateQueries({ queryKey: getGetFeaturesQueryKey() });
    }
  }, [query.error, queryClient]);
  return query;
}
