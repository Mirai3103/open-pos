import { MutationCache, QueryCache, QueryClient } from "@tanstack/react-query";
import { ApiError } from "./unwrap";
import { useSessionStore } from "@/stores/use-session-store";
import { fetchSessionState } from "@/features/auth/api/use-auth";
import { getGetCatalogMenuSellableQueryKey } from "@/api/generated/endpoints/catalog/catalog";
import { getGetSalesServiceSessionsIdQueryKey } from "@/api/generated/endpoints/sales/sales";
import { isMenuStaleError } from "./menu-staleness";
import { staleSessionId } from "./session-staleness";
import { getGetFeaturesQueryKey } from "@/api/generated/endpoints/features/features";
import { FEATURE_DISABLED_NOTICE_MS, isFeatureDisabledError } from "./feature-disabled";

/**
 * A 403 is ambiguous: internal/auth/middleware.go returns it both for a locked
 * session and for a missing role. Only the server can tell them apart, so ask.
 */
export async function resolveForbidden(error: unknown): Promise<void> {
  if (isFeatureDisabledError(error)) return;
  if (!(error instanceof ApiError) || error.status !== 403) return;
  try {
    const state = await fetchSessionState();
    if (state.state === "locked") {
      useSessionStore.getState().lock();
    } else if (state.state === "signed_out") {
      useSessionStore.getState().clear();
    }
  } catch {
    // Leave the session as it is; the next request will try again.
  }
}

/**
 * A client that missed a switch-off hides the extension on its next call
 * (spec §8.1). The refetch waits one notice window so the refusal the screen
 * just painted stays readable before the gate closes it.
 */
function refreshFeaturesOnDisabled(error: unknown): void {
  if (!isFeatureDisabledError(error)) return;
  setTimeout(() => {
    void queryClient.invalidateQueries({ queryKey: getGetFeaturesQueryKey() });
  }, FEATURE_DISABLED_NOTICE_MS);
}

export const queryClient: QueryClient = new QueryClient({
  queryCache: new QueryCache({
    onError: (error) => {
      void resolveForbidden(error);
      refreshFeaturesOnDisabled(error);
    },
  }),
  mutationCache: new MutationCache({
    onError: (error, variables, _context, mutation) => {
      void resolveForbidden(error);
      refreshFeaturesOnDisabled(error);
      // A 409 on a Session command means this tab's picture of that Session is
      // stale (most often another terminal merged it); an idle Session is not
      // polled, so refetch it now and let the POS follow the merge.
      const staleId = staleSessionId(error, variables, mutation.options.mutationKey);
      if (staleId) {
        void queryClient.invalidateQueries({
          queryKey: getGetSalesServiceSessionsIdQueryKey(staleId),
        });
      }
      // A refusal for an unavailable or retired entry means this terminal's
      // menu is stale; refresh it now rather than at the next poll.
      if (isMenuStaleError(error)) {
        void queryClient.invalidateQueries({ queryKey: getGetCatalogMenuSellableQueryKey() });
      }
    },
  }),
  defaultOptions: {
    queries: {
      staleTime: 1000 * 60 * 2,
      retry: 1,
      refetchOnWindowFocus: false,
    },
    mutations: {
      retry: 0,
    },
  },
});
