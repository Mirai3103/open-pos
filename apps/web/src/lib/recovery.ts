import { MutationCache, QueryClient } from "@tanstack/react-query";
import { getGetCatalogMenuSellableQueryKey } from "@/api/generated/endpoints/catalog/catalog";
import { getGetFeaturesQueryKey } from "@/api/generated/endpoints/features/features";
import {
  getGetSalesServiceSessionsIdQueryKey,
  getGetSalesServiceSessionsQueryKey,
} from "@/api/generated/endpoints/sales/sales";
import { shouldReportNetworkDisruption, useConnectionStore } from "@/stores/use-connection-store";
import { useSessionStore } from "@/stores/use-session-store";
import { ApiError, isConflictError } from "./unwrap";

/** How long the refusal stays on screen before the switch refetch shuts the screen. */
export const FEATURE_DISABLED_NOTICE_MS = 1_600;

/**
 * Refusals that mean this terminal's sellable menu is out of date: another
 * terminal marked something unavailable or retired it.
 */
export const MENU_STALE_CODES: ReadonlySet<string> = new Set([
  "MENU_ITEM_UNAVAILABLE",
  "MENU_ITEM_RETIRED",
  "SIZE_UNAVAILABLE",
  "SIZE_RETIRED",
  "MODIFIER_OPTION_UNAVAILABLE",
  "MODIFIER_OPTION_RETIRED",
  "MODIFIER_GROUP_UNAVAILABLE",
  "MODIFIER_GROUP_RETIRED",
  "COMMIT_MENU_ITEM_UNAVAILABLE",
  "COMMIT_MENU_ITEM_RETIRED",
  "COMMIT_SIZE_UNAVAILABLE",
  "COMMIT_SIZE_RETIRED",
  "COMMIT_MODIFIER_OPTION_UNAVAILABLE",
  "COMMIT_MODIFIER_OPTION_RETIRED",
  "COMMIT_MODIFIER_GROUP_RETIRED",
]);

/** 403 FEATURE_DISABLED: this client missed a Store Feature switch-off. */
export function isFeatureDisabledError(error: unknown): boolean {
  return error instanceof ApiError && error.code === "FEATURE_DISABLED";
}

export function isMenuStaleError(error: unknown): boolean {
  return error instanceof ApiError && MENU_STALE_CODES.has(error.code);
}

/**
 * Orval names every mutation after its route; the Session-scoped ones are the
 * routes under /sales/service-sessions/{id}. Opening a Session
 * (postSalesServiceSessionsTakeaway, ...DineIn) has no id yet and never matches.
 */
const SESSION_SCOPED_MUTATION = /^(post|put|patch|delete)SalesServiceSessionsId/;

/**
 * The Session whose cached projection a refused command proves stale, or null.
 *
 * A Session is polled only while the kitchen still owes it units, and window
 * focus does not refetch, so a tab on an idle Session can hold a projection
 * another terminal has already changed (a merge above all, ADR-071). The 409
 * the server answers is the first news this tab gets; refetching the Session
 * then lets the pointer follow a merge instead of tapping into a dead Session.
 *
 * Check-scoped commands (payments, check discounts) and prep cancellation do
 * not carry the Session id in their variables, so their hooks pass
 * `meta: { sessionId }`.
 */
export function staleSessionId(
  error: unknown,
  variables: unknown,
  mutationKey: readonly unknown[] | undefined,
  meta?: Record<string, unknown>,
): string | null {
  if (!isConflictError(error)) return null;
  const metaId = meta?.["sessionId"];
  if (typeof metaId === "string" && metaId !== "") return metaId;
  const name = mutationKey?.[0];
  if (typeof name !== "string" || !SESSION_SCOPED_MUTATION.test(name)) return null;
  if (typeof variables !== "object" || variables === null || !("id" in variables)) return null;
  const { id } = variables;
  return typeof id === "string" && id !== "" ? id : null;
}

export interface RecoveryDeps {
  /** Asks the server whether the Staff Access Session is authenticated, locked or signed out. */
  probeSession: () => Promise<{ state?: string }>;
  /** Test seam for the delayed Store Feature refresh; defaults to setTimeout. */
  schedule?: (fn: () => void, ms: number) => void;
}

export interface MutationErrorInfo {
  mutationKey?: readonly unknown[];
  meta?: Record<string, unknown>;
}

export interface Recovery {
  /** Handles a normalized failed HTTP response before its request rejects. */
  handleTransportError(error: unknown, context?: { url?: string }): Promise<void>;
  /** Invalidates cached projections a refused mutation proves stale. */
  onMutationError(error: unknown, variables: unknown, info: MutationErrorInfo): void;
  attachQueryClient(client: QueryClient): void;
}

function isAuthEndpoint(url: string | undefined): boolean {
  if (!url) return false;
  const path = url.split(/[?#]/)[0] ?? "";
  return /(?:^|\/)auth(?:\/|$)/.test(path);
}

export function createRecovery(deps: RecoveryDeps): Recovery {
  const schedule =
    deps.schedule ??
    ((fn: () => void, ms: number) => {
      setTimeout(fn, ms);
    });
  let client: QueryClient | null = null;
  let featureRefreshPending = false;
  let inFlightProbe: Promise<void> | null = null;

  const scheduleFeatureRefresh = () => {
    if (featureRefreshPending) return;
    featureRefreshPending = true;
    schedule(() => {
      featureRefreshPending = false;
      void client?.invalidateQueries({ queryKey: getGetFeaturesQueryKey() });
    }, FEATURE_DISABLED_NOTICE_MS);
  };

  const probeOnce = (): Promise<void> => {
    if (!inFlightProbe) {
      inFlightProbe = (async () => {
        try {
          const state = await deps.probeSession();
          if (state.state === "locked") {
            useSessionStore.getState().lock();
          } else if (state.state === "signed_out") {
            useSessionStore.getState().clear();
          }
        } catch {
          // Leave the session as it is; the next request will try again.
        }
      })().finally(() => {
        inFlightProbe = null;
      });
    }
    return inFlightProbe;
  };

  return {
    async handleTransportError(error, context) {
      if (!(error instanceof ApiError)) return;
      if (error.status === 401) {
        useSessionStore.getState().clear();
        return;
      }
      if (shouldReportNetworkDisruption(error.status)) {
        void useConnectionStore.getState().probeHealth();
        return;
      }
      if (isFeatureDisabledError(error)) {
        scheduleFeatureRefresh();
        return;
      }
      if (error.status !== 403 || isAuthEndpoint(context?.url)) return;
      await probeOnce();
    },

    onMutationError(error, variables, info) {
      const staleId = staleSessionId(error, variables, info.mutationKey, info.meta);
      if (staleId) {
        void client?.invalidateQueries({ queryKey: getGetSalesServiceSessionsIdQueryKey(staleId) });
        void client?.invalidateQueries({ queryKey: getGetSalesServiceSessionsQueryKey() });
      }
      if (isMenuStaleError(error)) {
        void client?.invalidateQueries({ queryKey: getGetCatalogMenuSellableQueryKey() });
      }
    },

    attachQueryClient(next) {
      client = next;
    },
  };
}

export function createAppQueryClient(recovery: Recovery): QueryClient {
  const client = new QueryClient({
    mutationCache: new MutationCache({
      onError: (error, variables, _context, mutation) => {
        recovery.onMutationError(error, variables, {
          mutationKey: mutation.options.mutationKey,
          meta: mutation.meta,
        });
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
  recovery.attachQueryClient(client);
  return client;
}
