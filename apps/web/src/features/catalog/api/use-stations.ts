// apps/web/src/features/catalog/api/use-stations.ts
import { useCallback, useMemo } from "react";
import { useQueryClient } from "@tanstack/react-query";
import {
  getGetCatalogMenuAvailabilityQueryKey,
  getGetCatalogMenuManageQueryKey,
  getGetCatalogMenuSellableQueryKey,
  getGetCatalogStationsQueryKey,
  useGetCatalogStations,
  usePatchCatalogStationsStationId,
  usePostCatalogStations,
  usePostCatalogStationsStationIdRetirement,
} from "@/api/generated/endpoints/catalog/catalog";
import type { CatalogStationResponse, CatalogStationsListResponse } from "@/api/generated/models";
import { newRequestId } from "@/lib/command";
import { messageForError } from "@/lib/error-messages";
import { ApiError, unwrap } from "@/lib/unwrap";
import type { Retirement } from "../lib/catalog-model";

export interface PreparationStation {
  id: string;
  name: string;
  displayOrder: number;
}

export interface ActiveStationsQuery {
  stations: PreparationStation[];
  isPending: boolean;
  error: ApiError | null;
  refetch: () => void;
}

export type StationMutationResult = { ok: true; station: PreparationStation } | { ok: false; message: string };

function toStation(raw: CatalogStationResponse): PreparationStation {
  return {
    id: raw.id ?? "",
    name: raw.name ?? "",
    displayOrder: raw.display_order ?? 0,
  };
}

/** Filters active stations and sorts by displayOrder, then Vietnamese name, then id. */
export function toActiveStations(list: CatalogStationsListResponse | undefined): PreparationStation[] {
  return (list?.stations ?? [])
    .filter((s) => !s.retired && Boolean(s.id))
    .map(toStation)
    .sort((a, b) => a.displayOrder - b.displayOrder || a.name.localeCompare(b.name, "vi") || a.id.localeCompare(b.id));
}

/** Sorted list of active preparation stations shared across Catalog Management, POS, and KDS. */
export function useActiveStations(options?: { enabled?: boolean }): ActiveStationsQuery {
  const query = useGetCatalogStations<CatalogStationsListResponse, ApiError>(undefined, {
    query: {
      select: unwrap,
      enabled: options?.enabled ?? true,
    },
  });
  const stations = useMemo(() => toActiveStations(query.data), [query.data]);
  return {
    stations,
    isPending: query.isPending,
    error: !query.data ? query.error : null,
    refetch: () => {
      void query.refetch();
    },
  };
}

function useInvalidateStations(): () => Promise<void> {
  const queryClient = useQueryClient();
  return useCallback(async () => {
    await Promise.all(
      [
        getGetCatalogStationsQueryKey(),
        getGetCatalogMenuManageQueryKey(),
        getGetCatalogMenuSellableQueryKey(),
        getGetCatalogMenuAvailabilityQueryKey(),
      ].map((queryKey) => queryClient.invalidateQueries({ queryKey })),
    );
  }, [queryClient]);
}

export function useCreateStation() {
  const mutation = usePostCatalogStations();
  const invalidate = useInvalidateStations();

  const createStation = useCallback(
    async (input: { name: string; displayOrder: number }): Promise<StationMutationResult> => {
      try {
        const res = await mutation.mutateAsync({
          data: {
            request_id: newRequestId(),
            name: input.name.trim(),
            display_order: input.displayOrder,
          },
        });
        return { ok: true, station: toStation(unwrap(res)) };
      } catch (error) {
        return { ok: false, message: messageForError(error) };
      } finally {
        await invalidate();
      }
    },
    [mutation, invalidate],
  );

  return { createStation, isPending: mutation.isPending };
}

export function useUpdateStation() {
  const mutation = usePatchCatalogStationsStationId();
  const invalidate = useInvalidateStations();

  const updateStation = useCallback(
    async (input: { stationId: string; name: string; displayOrder: number }): Promise<StationMutationResult> => {
      try {
        const res = await mutation.mutateAsync({
          stationId: input.stationId,
          data: {
            request_id: newRequestId(),
            name: input.name.trim(),
            display_order: input.displayOrder,
          },
        });
        return { ok: true, station: toStation(unwrap(res)) };
      } catch (error) {
        return { ok: false, message: messageForError(error) };
      } finally {
        await invalidate();
      }
    },
    [mutation, invalidate],
  );

  return { updateStation, isPending: mutation.isPending };
}

export function useRetireStation() {
  const mutation = usePostCatalogStationsStationIdRetirement();
  const invalidate = useInvalidateStations();

  const retireStation = useCallback(
    async (input: { stationId: string; retirement: Retirement }): Promise<StationMutationResult> => {
      try {
        const res = await mutation.mutateAsync({
          stationId: input.stationId,
          data: {
            request_id: newRequestId(),
            reason: input.retirement.reason,
            note: input.retirement.note.trim(),
          },
        });
        return { ok: true, station: toStation(unwrap(res)) };
      } catch (error) {
        return { ok: false, message: messageForError(error) };
      } finally {
        await invalidate();
      }
    },
    [mutation, invalidate],
  );

  return { retireStation, isPending: mutation.isPending };
}
