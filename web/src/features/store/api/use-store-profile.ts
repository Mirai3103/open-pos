import { useCallback, useEffect } from "react";
import { useQueryClient } from "@tanstack/react-query";
import {
  getGetStoreProfileQueryKey,
  getGetStorePublicProfileQueryKey,
  putStoreProfile,
  useGetStoreBanks,
  useGetStoreProfile,
  useGetStorePublicProfile,
} from "@/api/generated/endpoints/store/store";
import type {
  GetStoreBanks200,
  GetStoreProfile200,
  GetStorePublicProfile200,
  StoreBank,
  StoreProfileResponse,
  StoreUpdateProfileCommand,
} from "@/api/generated/models";
import { ApiError, unwrap } from "@/lib/unwrap";
import { readCachedStoreName, writeCachedStoreName } from "../lib/store-name";

const selectName = (res: GetStorePublicProfile200) => unwrap(res).store_name ?? "";
const selectProfile = (res: GetStoreProfile200) => unwrap(res);
const selectBanks = (res: GetStoreBanks200) => unwrap(res);

/** The store name for any screen, signed in or not. */
export function useStoreName(): string {
  const query = useGetStorePublicProfile<string, ApiError>({
    query: { select: selectName, staleTime: 5 * 60_000 },
  });
  const name = query.data;
  useEffect(() => {
    if (name) writeCachedStoreName(name);
  }, [name]);
  return name || readCachedStoreName();
}

export function useStoreProfile() {
  const query = useGetStoreProfile<StoreProfileResponse, ApiError>({ query: { select: selectProfile } });
  return {
    profile: query.data ?? null,
    isPending: query.isPending,
    error: query.data ? null : (query.error ?? null),
  };
}

export function useStoreBanks() {
  const query = useGetStoreBanks<StoreBank[], ApiError>({
    query: { select: selectBanks, staleTime: Number.POSITIVE_INFINITY },
  });
  return { banks: query.data ?? [], isPending: query.isPending };
}

/** Saves the whole profile and refreshes every reader of it. */
export function useSaveStoreProfile() {
  const queryClient = useQueryClient();
  return useCallback(
    async (command: StoreUpdateProfileCommand): Promise<StoreProfileResponse> => {
      const res = await putStoreProfile(command);
      const saved = unwrap(res);
      queryClient.setQueryData(getGetStoreProfileQueryKey(), res);
      queryClient.setQueryData(getGetStorePublicProfileQueryKey(), {
        success: true,
        data: { store_name: saved.store_name },
      });
      if (saved.store_name) writeCachedStoreName(saved.store_name);
      return saved;
    },
    [queryClient],
  );
}
