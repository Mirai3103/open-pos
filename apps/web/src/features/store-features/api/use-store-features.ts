import { useCallback } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { redirect } from "@tanstack/react-router";
import {
  getGetFeaturesQueryKey,
  getGetFeaturesQueryOptions,
  putFeaturesKey,
  useGetFeatures,
} from "@/api/generated/endpoints/features/features";
import type { GetFeatures200 } from "@/api/generated/models";
import { newRequestId } from "@/lib/command";
import { messageForError } from "@/lib/error-messages";
import { queryClient } from "@/lib/query-client";
import { unwrapNullable, type ApiError } from "@/lib/unwrap";
import { useSessionStore } from "@/stores/use-session-store";
import {
  isBlindShiftCountOn,
  isFeatureOn,
  isKdsEnabled,
  kdsDisabledRedirectTarget,
  type FeatureMap,
} from "../lib/store-features";

const FEATURES_STALE_MS = 30_000;

const selectMap = (res: GetFeatures200): FeatureMap => unwrapNullable(res) ?? {};

/** GET /features: one cache shared by the tab bar, the route gate and Settings. */
export function useStoreFeatures(): { map: FeatureMap | undefined; isPending: boolean; loadFailed: boolean; refetch: () => void } {
  const authenticated = useSessionStore((s) => s.state === "authenticated");
  const query = useGetFeatures<FeatureMap, ApiError>({
    query: { select: selectMap, staleTime: FEATURES_STALE_MS, enabled: authenticated },
  });
  return {
    map: query.data,
    isPending: query.isPending,
    // Only when nothing is cached: a failed background refetch keeps the last map.
    loadFailed: query.data === undefined && query.isError,
    refetch: () => void query.refetch(),
  };
}

export function useFeatureEnabled(key: string): boolean {
  return isFeatureOn(useStoreFeatures().map, key);
}

/** Fail-closed: returns true until /features explicitly resolves blind_shift_count to false. */
export function useBlindShiftCountEnabled(): boolean {
  return isBlindShiftCountOn(useStoreFeatures().map);
}

/** Default-true: returns true until /features explicitly resolves kds to false. */
export function useKdsEnabled(): boolean {
  return isKdsEnabled(useStoreFeatures().map);
}

/**
 * beforeLoad guard for /kds: defaults to enabled on missing key or load error.
 * When explicitly disabled, sends sellers to /orders and barista-only staff
 * to /no-access to avoid redirect loops.
 */
export async function requireKdsFeature(): Promise<void> {
  const session = useSessionStore.getState();
  if (session.state !== "authenticated") return;
  let map: FeatureMap = {};
  try {
    map = await loadStoreFeatures();
  } catch {
    return;
  }
  if (!isKdsEnabled(map)) {
    throw redirect({ to: kdsDisabledRedirectTarget(session.capabilities) });
  }
}

/** For route guards: the cached map, fetched when stale. */
export async function loadStoreFeatures(): Promise<FeatureMap> {
  const res = await queryClient.fetchQuery({ ...getGetFeaturesQueryOptions(), staleTime: FEATURES_STALE_MS });
  return selectMap(res);
}

/**
 * beforeLoad guard: an off (or unreadable) switch sends the operator back to
 * /manage, whose index redirect never lands on a gated tab. A locked session
 * is left alone; the lock overlay covers the route and StoreFeatureGate
 * re-checks once it is unlocked.
 */
export async function requireStoreFeature(key: string): Promise<void> {
  if (useSessionStore.getState().state !== "authenticated") return;
  let map: FeatureMap = {};
  try {
    map = await loadStoreFeatures();
  } catch {
    // An outage reads as off: the screen would fail on its first call anyway.
  }
  if (!isFeatureOn(map, key)) {
    throw redirect({ to: "/manage" });
  }
}

export type SetFeatureResult = { ok: true } | { ok: false; message: string };

/** PUT /features/:key. Audited on the server; no Manager PIN (spec §4.6). */
export function useSetStoreFeature(): (key: string, enabled: boolean) => Promise<SetFeatureResult> {
  const client = useQueryClient();
  return useCallback(
    async (key: string, enabled: boolean): Promise<SetFeatureResult> => {
      try {
        unwrapNullable(await putFeaturesKey(key, { request_id: newRequestId(), enabled }));
        return { ok: true };
      } catch (error) {
        return { ok: false, message: messageForError(error) };
      } finally {
        await client.invalidateQueries({ queryKey: getGetFeaturesQueryKey() });
      }
    },
    [client],
  );
}
