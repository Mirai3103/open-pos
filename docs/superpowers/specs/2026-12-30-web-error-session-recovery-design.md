# Design Specification: Web transport error and Staff Access Session recovery seam

- **Date:** 2026-12-30
- **Status:** Approved (owner delegated end-to-end)
- **Scope:** `apps/web` only — `src/lib/api-client.ts`, new `src/lib/recovery.ts` and `src/lib/app-recovery.ts`, `src/lib/query-client.ts`, `src/lib/command.ts`, and the exact feature call sites/tests named in #95
- **Related:** #95, ADR-053, ADR-071, ADR-079

## 1. Intent

Every HTTP call in the web client should share one recovery policy, whichever layer
issued it: a React Query query, a `useMutation`, or an imperative module calling a
generated axios function through `runCommand`.

Today `401` sign-out and the offline health probe live in `api-client.ts`, while
`403 resolveForbidden` and cache staleness live in `query-client.ts` cache hooks
plus four manual imports. Five imperative modules call generated endpoints outside
`useMutation`, so a `403` from a locked Staff Access Session there never locks the
terminal. `FEATURE_DISABLED` refresh is triplicated (`query-client.ts` 1600 ms,
`command.ts` 1600 ms, KDS 0 ms), and three single-caller predicate modules
(`feature-disabled.ts`, `menu-staleness.ts`, `session-staleness.ts`) sit beside a
`query-client.ts` with no direct tests.

## 2. Goals, Non-Goals, Anti-Goals

### Goals

1. Every HTTP response — query, mutation, download/print, or imperative command —
   gets the same recovery: `401` clears the Staff Access Session, `0/502/503`
   probes health, a deduplicated `403` probe resolves locked/signed-out, and
   `FEATURE_DISABLED` schedules one Store Feature refresh after the notice window.
2. One `FEATURE_DISABLED` delayed invalidator (1600 ms). The racing 0 ms KDS
   invalidators and `runCommand`'s duplicate timer are removed.
3. Fold `feature-disabled.ts`, `menu-staleness.ts`, and `session-staleness.ts`
   into one deep recovery module; delete the four manual `resolveForbidden` call
   sites (`use-change-signals.ts`, `use-reports.ts`, `use-inventory-reports.ts`,
   `print-handover-button.tsx`).
4. Centralize `409` Service Session invalidation so the five manual
   `isConflictError` refetches (`use-session-actions.ts`, `use-checkout.ts`,
   `use-dine-in.ts`, `use-close-session.ts`, `pos-view.tsx`) are deleted.
5. Recovery is testable through its real interface: real `QueryClient`, real
   `useSessionStore`, injected session probe, and a fake timer.

### Non-Goals

- No server, Android, guest app, dependency, or business-rule changes.
- No new local projection or store copy of server state (ADR-053 stays intact).
- No refactor of unrelated feature-local `409` handling (guest inbox, table
  pickers, merged-session retry, quick-close pending orders).
- No change to KDS/Inventory error copy or the 1600 ms notice window they rely on.

### Anti-Goals

- A locked-session `403` from an imperative command must never leave the terminal
  unlocked.
- Recovery must never mask the original request error; callers still receive the
  normalized `ApiError`.
- A `403` on `/auth/session`, `/auth/unlock`, `/auth/sign-in`, or another auth
  endpoint must never trigger a session probe (recursion / fighting unlock).
- Recovery must never store or rewrite domain data; it only changes session state
  and invalidates/refetches existing React Query keys.

## 3. Constraints & Decisions

- **ADR-053:** Authoritative server state stays in React Query. Recovery only
  invalidates existing keys; it keeps no projection.
- **ADR-071 / ADR-079:** Session merge state and change signals keep their current
  contract. The change loop still stops on an unusable session; it now reads the
  post-probe store state instead of importing `resolveForbidden`.
- **No new dependencies.** No generated client edits.
- **Decisions needed from #95 resolved as calls:**
  - **[call] 401/403/FEATURE_DISABLED and health recovery live in the transport
    path (`api-client.ts` response interceptor → recovery handler), not in
    QueryCache/MutationCache.** Imperative modules bypass React Query caches, and
    the transport is the only seam every HTTP call passes through. Cache hooks
    therefore only own staleness invalidation.
  - **[call] All `/auth/*` paths are excluded from the `403` probe.** `/auth/session`
    is the probe itself (recursion); `/auth/sign-in` and `/auth/unlock` are credential
    paths whose `403` must not be interpreted as a locked session; the remaining
    `/auth/*` routes manage session state themselves. The `401` clear still applies
    to auth paths as before.
  - **[call] The `403` probe is awaited before the request rejects, with one
    in-flight promise shared by concurrent `403`s.** This keeps the terminal lock
    deterministic before the refusal reaches the UI and lets the change-signal loop
    decide usability from the store after `getChanges` rejects. Probe failure is
    swallowed and leaves the session unchanged.
  - **[call] `409` Service Session invalidation stays in `MutationCache`, created by
    `createAppQueryClient(recovery)`.** It replaces the five manual `isConflictError`
    refetches. Session-scoped mutation keys keep deriving the id from `variables.id`;
    check-scoped payments/discounts and `cancelUnits` pass `meta: { sessionId }` since
    their variables carry only `checkId` or `data`. A Session `409` invalidates the
    named Session detail and the Session list (preserving `use-close-session`'s
    wider refetch).
  - **[call] `FEATURE_DISABLED` delayed invalidation is scheduled once at the
    transport seam (one pending timer at a time, 1600 ms).** `query-client`'s
    cache-level refresh, `runCommand`'s `onFeatureDisabled`/`schedule` callback, and
    the KDS 0 ms both consume/remove in favor of this single timer. `runCommand`
    still skips its own `invalidate` on `FEATURE_DISABLED` so the refusal message is
    not held back by refused reads.
  - **[call] `isFeatureDisabledError`, `isMenuStaleError`, `MENU_STALE_CODES`, and
    `staleSessionId` are exported from `lib/recovery.ts`.** `store-features.ts` no
    longer re-exports them; importers use `@/lib/recovery` directly.

## 4. Approaches

| Approach | Trade-off |
|---|---|
| **A. Transport + QueryClient recovery seam (chosen)** | One place covers queries, mutations, imperative commands, and downloads. Requires a small transport hook in `api-client.ts`, a `createAppQueryClient` factory, and `meta.sessionId` on mutations whose variables omit it. |
| B. Keep cache hooks and wire each imperative module to `runCommand`/recovery manually | Fixes today's five modules only; every future direct generated call can bypass `403` recovery again. |
| C. Put probes/store imports directly inside `api-client.ts` | Simplest file count but creates import cycles with auth/generated clients and makes probe/timer behavior untestable without global fakes. |

## 5. Interface

`apps/web/src/lib/recovery.ts`:

```ts
export const FEATURE_DISABLED_NOTICE_MS = 1_600;
export const MENU_STALE_CODES: ReadonlySet<string>;

export function isFeatureDisabledError(error: unknown): boolean;
export function isMenuStaleError(error: unknown): boolean;
export function staleSessionId(
  error: unknown,
  variables: unknown,
  mutationKey: readonly unknown[] | undefined,
  meta?: Record<string, unknown>,
): string | null;

export interface RecoveryDeps {
  /** Asks the server for authoritative Staff Access Session state. */
  probeSession: () => Promise<{ state?: string }>;
  /** Test seam for the delayed Store Feature invalidation; defaults to setTimeout. */
  schedule?: (fn: () => void, ms: number) => void;
}

export interface MutationErrorInfo {
  mutationKey?: readonly unknown[];
  meta?: Record<string, unknown>;
}

export interface Recovery {
  handleTransportError(error: unknown, context?: { url?: string }): Promise<void>;
  onMutationError(error: unknown, variables: unknown, info: MutationErrorInfo): void;
  attachQueryClient(client: QueryClient): void;
}

export function createRecovery(deps: RecoveryDeps): Recovery;
export function createAppQueryClient(recovery: Recovery): QueryClient;
```

`apps/web/src/lib/api-client.ts`:

```ts
export interface TransportFailure { error: ApiError; url?: string }
export function setTransportFailureHandler(
  handler: ((failure: TransportFailure) => Promise<void> | void) | undefined,
): () => void;
```

The response interceptor still skips canceled requests, normalizes via
`toApiErrorAsync`, awaits the registered handler (inside `try/catch` so recovery
can never mask the error), and rejects with the normalized `ApiError`.

`apps/web/src/lib/app-recovery.ts` (production adapter/wiring):

```ts
export const appRecovery = createRecovery({
  probeSession: fetchSessionState,
  schedule: (fn, ms) => { setTimeout(fn, ms); },
});
setTransportFailureHandler(({ error, url }) => appRecovery.handleTransportError(error, { url }));
```

`apps/web/src/lib/query-client.ts` keeps the existing singleton export:

```ts
export const queryClient = createAppQueryClient(appRecovery);
```

## 6. Implementation

### 6.1 Transport recovery table

| Condition | Action |
|---|---|
| Axios cancel | Skip handler; keep original rejection |
| `401` | `useSessionStore.clear()` |
| `0`, `502`, `503` | `void useConnectionStore.probeHealth()` (existing in-flight dedupe) |
| `403` code `FEATURE_DISABLED` | Schedule one delayed `GET /features` invalidation (1600 ms); no probe |
| `403` other on `/auth/*` | No probe |
| `403` other elsewhere | Await single in-flight `probeSession()`; `locked`→`lock()`, `signed_out`→`clear()`; other/error leaves state |
| Any other status | No transport action |

`handleTransportError` receives the normalized `ApiError` from `api-client.ts`.

### 6.2 `createAppQueryClient`

`MutationCache.onError` delegates to `recovery.onMutationError(error, variables,
{ mutationKey: mutation.options.mutationKey, meta: mutation.meta })`:

- `staleSessionId(error, variables, mutationKey, meta)` (only on `409`): checks
  `meta.sessionId` first, then a Session-scoped mutation key
  `/^(post|put|patch|delete)SalesServiceSessionsId/` with `variables.id`. If found,
  invalidates `getGetSalesServiceSessionsIdQueryKey(id)` and
  `getGetSalesServiceSessionsQueryKey()`.
- `isMenuStaleError(error)`: invalidates `getGetCatalogMenuSellableQueryKey()`.

Default options stay unchanged (`queries: staleTime 2m, retry 1, refetchOnWindowFocus false;
mutations: retry 0`). `QueryCache.onError` is no longer needed.

### 6.3 Call-site changes

- Delete `feature-disabled.ts`, `menu-staleness.ts`, `session-staleness.ts` and the
  latter two test files; migrate predicate coverage to `recovery.test.ts`.
- `command.ts`: remove `onFeatureDisabled`, `schedule`, `Schedule`, and the
  `FEATURE_DISABLED_NOTICE_MS` import; keep skipping `invalidate` on
  `FEATURE_DISABLED`; import `isFeatureDisabledError` from `./recovery`.
- `use-inventory.ts`: `runInventoryCommand(client, send)` drops the `schedule`
  parameter and `onFeatureDisabled`; remove unused feature-key import/type export.
- KDS `use-preparation-actions.ts`: remove the 0 ms feature invalidation on
  `FEATURE_DISABLED`; keep rethrow/buzz and `runCommand`'s skip.
- KDS `use-preparation-queue.ts`: remove the 0 ms feature-invalidation effect; keep
  the retry predicate using `isFeatureDisabledError` from `@/lib/recovery`.
- `store-features.ts`: remove the predicate re-export.
- Remove `resolveForbidden` import/calls from `use-change-signals.ts` (the loop
  predicate reads `useSessionStore` after the awaited transport probe),
  `use-reports.ts`, `use-inventory-reports.ts`, and `print-handover-button.tsx`.
- Delete manual `409` refetch blocks from `use-session-actions.ts` (unwrap
  `refetchOnConflict`; pass `meta: { sessionId }` to `usePostPreparationUnitsCancel`),
  `use-checkout.ts` (pass `meta: { sessionId }` to cash/manual-QR payment hooks),
  `use-dine-in.ts`, `use-close-session.ts`, `pos-view.tsx`.
- `use-manual-discount.ts`: pass `meta: { sessionId }` to check-discount hooks;
  remove the now-unused exposed `refetchSession`.
- Update the `use-pos-session.ts` comment that names `lib/session-staleness`.

## 7. Test Strategy

New `apps/web/src/lib/recovery.test.ts` exercises the real interface:

- Real `createAppQueryClient(recovery)` (query states inspected through
  `client.getQueryState(key)?.isInvalidated`) and real `useSessionStore`.
- Injected `probeSession` (deferred promises for concurrency/dedupe) and fake
  `schedule` capturing `(fn, ms)` tasks.
- Interface cases: `401` clears; concurrent `403`s probe once and lock; signed-out
  probe clears; authenticated probe (role denial) leaves state; probe failure
  leaves state; auth-path `403` skips probe; `FEATURE_DISABLED` skips probe and
  schedules one 1600 ms features invalidation; `409` stale menu invalidates the
  sellable menu; `409` Session conflict (by mutation key/variables and by
  `meta.sessionId`) invalidates Session detail + list; non-Session `409` does not;
  offline `0/502/503` calls `probeHealth`.
- Predicate tests migrated from `menu-staleness.test.ts` /
  `session-staleness.test.ts` and feature-disabled coverage.

Existing tests updated: `api-client.test.ts` (handler hook/cancel), `command.test.ts`
(FEATURE_DISABLED skips invalidate without scheduling), `use-inventory.test.ts`
(no schedule/onFeatureDisabled), KDS preparation actions/queue tests,
`store-features.test.ts` import. Full checks:
`bun run --cwd apps/web lint`, `bun run --cwd apps/web test`,
`bun run --cwd apps/web build`.

## 8. Verification

- Every "Done when" item in #95 checked against code and tests.
- No references remain to deleted modules/symbols (`resolveForbidden`,
  `onFeatureDisabled`, `isConflictError` refetches in the five named files,
  `feature-disabled.ts`, `menu-staleness.ts`, `session-staleness.ts`).
- `git grep` confirms the four manual `resolveForbidden` sites and both KDS 0 ms
  invalidators are gone.
- Lint, full web test suite, and production build pass.
