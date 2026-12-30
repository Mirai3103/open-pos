# Web Change Sync Consolidation — Design Specification

- **Date:** 2026-12-30
- **Status:** Accepted (worker-delegated; issue #100)
- **Scope:** `apps/web/src/features/realtime/**`, `apps/web/src/stores/use-realtime-store.ts`, the polling hooks in `features/{guest-orders,kds,manage,pos,reports,shift,tables}/api/**`, and the single import-path update in `features/pos/api/use-pos-session.test.ts`.
- **Related:** #100, ADR-079, ADR-080, #95 (`0ad4805f`, transport recovery)
- **Constraints already settled:** ADR-079 / ADR-080 stay intact; transport recovery (#95) owns 401/403/`FEATURE_DISABLED`/offline handling; no server, Android, guest, OpenAPI, or generated-file changes; no new dependencies.

## 1. Intent & Why

The realtime change-signal subsystem spread one lifecycle across four shallow
files, left the order-dependent hook loop untested, duplicated query-key
knowledge as hand-written URL regexes, and forced every polling query to wire
the same healthy/fast interval rule by hand.

Re-verified at HEAD `6c028783` (issue evidence is from older `5d40cd0c`):

| Friction | Evidence at HEAD |
|---|---|
| Shallow extracted rules | `features/realtime/lib/change-signal-rules.ts` (18 L, 1 caller) says *"kept apart from React so they can be tested"*; deletion test fails |
| Untested effect lifecycle | `features/realtime/hooks/use-change-signals.ts` (92 L, 0 direct tests) wires 3 `useEffect`s over shared `cursor`/`invalidator` refs with an ordering hazard comment (`L61–63`) |
| Disconnected URL regexes | `features/realtime/lib/change-topics.ts` (160 L) hardcodes 10 raw URL regexes separately from Orval's `getGet*QueryKey()` factories |
| Polling boilerplate | `stores/use-realtime-store.ts` (24 L) forces 9 polling hook call sites across 7 features to import both `useRealtimeStore` and `signalInterval` |

The goal is one deep, framework-free **Change Sync** module that owns the whole
lifecycle behind a two-method controller interface (`updateContext` / `dispose`)
with an injected `fetchChanges` adapter, plus one shared polling hook
(`useSignalPollInterval`) for the feature hooks.

## 2. Goals, Non-Goals, and Anti-Goals

### Goals

1. One framework-free module `features/realtime/lib/change-sync.ts` owns:
   - topic catalog, Orval-derived query matchers, and the mutation-held topic invalidator;
   - the long-poll loop, abort handling, health reporting, and backoff;
   - scope resets, cursor retention across tab hide/show, lock/sign-out health transitions, and disposal — all behind `updateContext(context)` / `dispose()`.
2. `features/realtime/hooks/use-change-signals.ts` becomes a thin React adapter that only reads React/stores, subscribes to visibility, creates the controller, feeds context updates, and disposes it.
3. Delete `change-signal-rules.ts`, `change-loop.ts`, `change-topics.ts` and their split tests; consolidate coverage in `change-sync.test.ts`.
4. Derive topic matchers from Orval query-key factories (`getGet*QueryKey()`); no hard-coded route strings or regexes remain in the module.
5. Expose `useSignalPollInterval(fastMs)` from `stores/use-realtime-store.ts`; migrate every feature polling hook to it and remove the per-feature polling wrapper helpers.
6. Controller interface tests cover scope switch, visibility pause/resume, lock/sign-out, abort, backoff, and topic invalidation end to end (including mutation holding).
7. Preserve every ADR-079 / ADR-080 behavior: 30 s healthy fallback, fast polls when unhealthy, topic-to-query mapping (including #99's shift detail and features), completed-sale and catalog-admin exclusions, mutation holds, reset invalidation, 200 ms success pause, backoff 1/2/5/10 s, 404 60 s, and stop rules.

### Non-Goals

- No server/API changes, no generated client edits.
- No change to polling cadences, query keys, or topic semantics.
- No new dependency or DOM/React test harness.
- No change to transport recovery or its 401/403 probing.
- No store redesign beyond exposing the shared poll-interval hook.

### Anti-Goals

- Losing held topics when the tab hides or the session locks (same scope must keep the invalidator).
- Clearing the cursor on hide/show or unlock (only a scope change clears it).
- Marking signals unhealthy on a deliberate abort or a hidden tab.
- Re-introducing a `403` session probe / `resolveForbidden` inside the change loop.
- Leaving re-exports/shims for deleted modules or shallow test-only helpers.

## 3. Approaches Considered

| Approach | Trade-off |
|---|---|
| **A. Controller object with injected ports (chosen)** | `createChangeSync(deps)` returns `{ updateContext, dispose }`; one state machine owns scope/cursor/invalidator/loop/health, and the React hook passes context snapshots. Fully testable without React/DOM; policy lives in one place. |
| B. Keep effect-per-concern hook, extract one `lib` helper | Still leaves effect order, shared refs, and visibility/session transitions in the hook with no direct tests; the ordering hazard survives. |
| C. Class with events/subscriptions | Adds public surface beyond the two-method interface and makes lifecycle ordering observable in more ways than needed. |

## 4. Constraints & Architectural Alignment

- **ADR-079 / ADR-080:** long-poll `GET /changes` with cursor, 200 ms pause, 30 s fallback polling while healthy, fast polls when unhealthy; topics and mapping stay exactly as documented, including catalog (`sellable`, `availability`, Service Session list/detail; management reads excluded) and #99's `shift`/`sales` matching of `/reports/shifts/{id}/detail` plus `features`.
- **#95 transport recovery:** `api-client.ts` awaits the session probe before rejecting a `403`. The loop only reads the resulting session usability; it never probes or resolves forbidden itself. `resolveForbidden` stays removed.
- **Framework-free module:** `change-sync.ts` imports only `ApiError`, types (`SessionState`, `Query`, `QueryClient`), and Orval query-key factories. No React, DOM, hooks, zustand, or generated HTTP clients.
- **No new dependencies.** Tests use `bun:test`, real `QueryClient`, and React SSR for the store hook only.

## 5. Interface & Decisions

### 5.1 Module and public interface **[call]**

Path: `apps/web/src/features/realtime/lib/change-sync.ts` (test beside it).

```ts
export type ChangeTopic =
  | "sales"
  | "preparation"
  | "guest_orders"
  | "tables"
  | "shift"
  | "catalog"
  | "features";

export const ALL_TOPICS: readonly ChangeTopic[];

export interface ChangeSignal {
  cursor: string;
  topics: string[];
  reset: boolean;
}

export interface ChangeContext {
  session: SessionState;
  token: string | null;
  serverUrl: string | null;
  visible: boolean;
}

export interface ChangeSyncDeps {
  queryClient: QueryClient;
  /** Injected adapter (port) for GET /changes. */
  fetchChanges(cursor: string | undefined, signal: AbortSignal): Promise<ChangeSignal>;
  setHealthy(healthy: boolean): void;
  /** Reads the post-probe session; the transport already handled a 403. */
  isSessionUsable(): boolean;
  /** Test seam for waiting between requests; defaults to an abortable timer. */
  sleep?(ms: number, signal: AbortSignal): Promise<void>;
}

export interface ChangeSync {
  updateContext(context: ChangeContext): void;
  dispose(): void;
}

export function createChangeSync(deps: ChangeSyncDeps): ChangeSync;
```

Supporting exports kept for direct behavior tests and existing simulations:

```ts
export interface ChangeInvalidator {
  invalidate(topics: readonly string[]): void;
  dispose(): void;
}

export function createChangeInvalidator(client: QueryClient): ChangeInvalidator;
export function topicMatchesQuery(topic: string, queryKey: readonly unknown[]): boolean;
```

### 5.2 `updateContext` lifecycle rules

Scope identity is `JSON.stringify([token, serverUrl])`, unchanged from
`changeScope`.

| Condition | Action |
|---|---|
| First context | Create invalidator for the scope; cursor starts `undefined`. Mark unhealthy only if `session !== "authenticated"`. Start the loop only when `session === "authenticated" && visible`. |
| Token or `serverUrl` changes (scope change, after first) | Abort running loop; dispose old invalidator (drops held topics); clear cursor; create new invalidator; mark unhealthy; then start the loop if authenticated and visible. |
| Visibility `true → false` | Abort running loop only. Keep cursor, invalidator, and health (a hidden tab catches up from the same cursor on return). |
| Visibility `false → true` while authenticated | Start a loop from the retained cursor. |
| Session leaves `authenticated` (lock or sign-out) | Abort running loop; mark unhealthy. Lock keeps token+scope, so cursor/invalidator survive for unlock; sign-out clears token, so the scope change above clears cursor/invalidator. |
| Session becomes `authenticated` (unlock or sign-in) with visible true | Start loop; unlock resumes the retained cursor, sign-in starts at `undefined` because scope changed. |
| `dispose()` | Abort loop, dispose invalidator, drop cursor/scope, mark unhealthy; later `updateContext` calls are no-ops. |
| Any update while disposed | Ignore. |

Health resets are deduplicated per update: one `setHealthy(false)` when a
scope ends and/or the session leaves `authenticated`. A deliberate abort never
marks unhealthy. **[call]** Dedupe is not observable in the store and avoids
duplicate calls.

### 5.3 Loop and backoff rules (unchanged from #79/#95)

- While not aborted: `fetchChanges(cursor, signal)`.
- Success: if aborted, return quietly; reset failures; set cursor to
  `change.cursor || undefined`; `setHealthy(true)`; `reset` invalidates
  `ALL_TOPICS`, otherwise non-empty `topics` are invalidated; pause 200 ms.
- Failure: if aborted, return quietly. `setHealthy(false)`. `401` stops.
  `403` stops only when `isSessionUsable()` is false (transport already probed),
  otherwise backs off. `404` waits 60 s. Other errors wait
  1 s, 2 s, 5 s, 10 s, 10 s… and keep the cursor.
- `sleep` default is an abort-aware timer. An aborted sleep/loop exits without
  changing health.

### 5.4 Orval-derived topic matchers **[call]**

No raw URL regex remains. Each canonical path comes from its Orval factory:

| Matcher | Source |
|---|---|
| Session list | `getGetSalesServiceSessionsQueryKey()` |
| Session detail | `getGetSalesServiceSessionsIdQueryKey(":id")` |
| Table map | `getGetTablesOverviewQueryKey()` |
| Guest inbox | `getGetGuestOrdersInboxQueryKey()` |
| KDS queue | `getGetPreparationQueueQueryKey()` |
| Current shift | `getGetShiftsCurrentQueryKey()` |
| Shift detail | `getGetReportsShiftsShiftIdDetailQueryKey(":id")` |
| Store features | `getGetFeaturesQueryKey()` |
| Sellable menu | `getGetCatalogMenuSellableQueryKey()` |
| Availability | `getGetCatalogMenuAvailabilityQueryKey()` |

Static matchers compare the first query-key path element exactly. Dynamic
matchers split the factory template at `:id` and require one non-empty path
segment without `/` between prefix and suffix; this preserves
`/sales/service-sessions/{id}` matching without matching
`/completed-sale`, and `/reports/shifts/{id}/detail` without matching
`/handover`. Only `queryKey[0]` is inspected, so Orval keys with a params
element still match. The topic table stays exactly:

| Topic | Query matchers |
|---|---|
| `sales` | sessions, table map, guest inbox, shift detail |
| `preparation` | KDS queue, sessions, table map |
| `guest_orders` | guest inbox, table map |
| `tables` | table map, sessions, KDS queue, guest inbox |
| `shift` | current shift, shift detail |
| `catalog` | sellable menu, availability, sessions |
| `features` | features |

### 5.5 Mutation-held invalidator (behavior preserved)

`createChangeInvalidator(client)` keeps its existing behavior verbatim: hold
signalled topics while `client.isMutating() > 0`, merge/coalesce, invalidate
matching cached queries, join in-flight first loads and re-read once on
success, cancel and re-run Session-detail refetches that started before a
command, leave other refetches (KDS) running, and drop held work on `dispose`.
Its Session-detail check uses the same Orval-derived detail matcher. It is
created and disposed by the controller per scope — never by the React hook.

### 5.6 React adapter

`features/realtime/hooks/use-change-signals.ts` keeps only:

- `fetchChanges` adapter calling `getChanges` + `unwrap` and mapping the envelope to `ChangeSignal`;
- visibility subscription (`useSyncExternalStore` on `visibilitychange`);
- selectors for `session.state`, `session.token`, `desktop.serverUrl`;
- a mount effect (per `queryClient`) creating the controller with
  `setHealthy` → `useRealtimeStore.getState().setHealthy` and
  `isSessionUsable` → `useSessionStore.getState().state === "authenticated"`,
  and disposing it on cleanup;
- a context effect calling `updateContext({ session, token, serverUrl, visible })`
  when those values change.

It contains no cursor, invalidator, backoff, or topic logic and has no
ordering dependency between effects beyond controller creation preceding
context updates; StrictMode's setup/cleanup/setup cycle recreates the
controller cleanly.

### 5.7 `useSignalPollInterval` **[call]**

Added to `stores/use-realtime-store.ts`:

```ts
export function useSignalPollInterval(fastMs: number | false): number {
  return useRealtimeStore((s) => signalInterval(s.healthy, fastMs));
}
```

- The selector returns the interval value, so `fastMs: false` (always 30 s)
  does not cause extra renders on health changes.
- `signalInterval` stays exported and tested as the pure rule.
- Per-feature wrapper helpers (`availabilityPollInterval`,
  `sellableMenuPollInterval`, `sessionPollInterval`) are deleted; the decision
  lives in the hooks:
  - `useGuestInbox`: `useSignalPollInterval(GUEST_INBOX_POLL_MS)`, still `false` when disabled.
  - `usePreparationQueue`: `useSignalPollInterval(PREPARATION_QUEUE_POLL_MS)`.
  - `useAvailabilityMenu`: `useSignalPollInterval(AVAILABILITY_POLL_MS)`.
  - `useSellableMenu`: `useSignalPollInterval(SELLABLE_MENU_POLL_MS)`.
  - `useServiceSession`: `fastPoll = useSignalPollInterval(IN_PREPARATION_POLL_MS)`; `refetchInterval: (query) => shouldPollSession(query.state.data?.data) ? fastPoll : SIGNAL_FALLBACK_POLL_MS` (idle order stays 30 s in both health states).
  - `useActiveSessions`: `useSignalPollInterval(isDrawerOpen ? ACTIVE_SESSIONS_POLL_MS.open : ACTIVE_SESSIONS_POLL_MS.closed)`.
  - `useShiftDetail` (reports): `livePoll = useSignalPollInterval(false)`; `refetchInterval: live ? livePoll : false`.
  - `useCurrentShift`: `useSignalPollInterval(false)`.
  - `useTablesOverview`: `useSignalPollInterval(TABLES_OVERVIEW_POLL_MS)`.

The issue's "8 feature polling hooks across 7 features" is satisfied by
migrating every `signalInterval` call site at HEAD — 9 hooks across the same
7 features. **[call]**

## 6. Implementation

### 6.1 Files

| Action | Path |
|---|---|
| Create | `apps/web/src/features/realtime/lib/change-sync.ts` |
| Create | `apps/web/src/features/realtime/lib/change-sync.test.ts` |
| Delete | `apps/web/src/features/realtime/lib/change-signal-rules.ts` + `.test.ts` |
| Delete | `apps/web/src/features/realtime/lib/change-loop.ts` + `.test.ts` |
| Delete | `apps/web/src/features/realtime/lib/change-topics.ts` + `.test.ts` |
| Modify | `apps/web/src/features/realtime/hooks/use-change-signals.ts` (thin adapter) |
| Modify | `apps/web/src/stores/use-realtime-store.ts` + `.test.ts` (`useSignalPollInterval`) |
| Modify | `features/{guest-orders,kds,manage,pos,reports,shift,tables}/api/use-*.ts` polling hooks per §5.7 |
| Modify | `features/manage/api/use-availability.test.ts`, `features/pos/api/use-pos.test.ts` (drop deleted wrapper tests) |
| Modify | `features/pos/api/use-pos-session.test.ts` (import `createChangeInvalidator` from `change-sync`) |

### 6.2 Issue Decisions Resolved

| Decision needed | Resolution |
|---|---|
| Do ADR-079 / ADR-080 stay intact? | Yes; topic mapping, fallback intervals, venue exclusions, and reset behavior are preserved and covered by migrated + controller tests. |
| Does `resolveForbidden` move out once transport 403 recovery lands? | Already moved by #95: `use-change-signals.ts` no longer calls query-client's `resolveForbidden`; it reads `useSessionStore.getState().state` after the awaited transport probe. **[call]** In the new controller this is the injected sync port `isSessionUsable()`; no probe or `resolveForbidden` is re-introduced in Change Sync. |
| Module interface | **[call]** `createChangeSync(deps)` with `ChangeSyncDeps` ports and a controller of `{ updateContext(context), dispose() }`; supporting `createChangeInvalidator`/`topicMatchesQuery` exports remain for direct behavior tests. |
| Where does `useSignalPollInterval` live? | **[call]** In `stores/use-realtime-store.ts`, where the healthy flag and pure `signalInterval` already live; polling hooks import only the hook (and `SIGNAL_FALLBACK_POLL_MS` where the dynamic `useServiceSession` needs the no-fast interval). |
| Topic matcher derivation | **[call]** Route strings come from Orval query-key factories; static keys compare exactly, dynamic keys use a `:id` placeholder template split into prefix/suffix with one segment. |
| Health-reset dedupe / initial context | **[call]** Initial `authenticated` context does not call `setHealthy` (same as old mount effects); initial non-authenticated marks unhealthy once; scope-end and leave-authenticated resets in one update issue one `setHealthy(false)`. |

## 7. Test Strategy

`bun:test`, no new dependency or DOM harness.

### 7.1 `change-sync.test.ts`

- **Topic matchers (migrated from `change-topics.test.ts`):** every Orval key
  case table, unknown topic, features/shift-detail/handover literal cases, and
  a dynamic-segment rejection case (`/sales/service-sessions/a/b`).
- **Invalidator (migrated, unchanged assertions):** immediate invalidation;
  hold/merge while a command runs across success and failure; dispose drops
  held topics; first-load cases (once, failed load keeps error, repeated
  signals, held by command, covers held signal, disposed); command-start
  during signal refetch cases (never older data, immediate command, re-run
  once, KDS refetch finishes while Session detail is cancelled and re-run,
  untouched refetches).
- **Controller interface tests:**
  - mount authenticated/visible starts the loop; mount locked/signed-out marks
    unhealthy and does not fetch;
  - passes cursor and waits 200 ms; reset invalidates every topic; empty signal
    skips invalidation;
  - backoff schedule `[1000, 2000, 5000, 10000, 10000]` keeps cursor and sets
    unhealthy; success resets backoff and health; 404 waits 60 s; 401 stops;
    403 stops when session unusable and backs off when still usable;
  - abort (hide or dispose) keeps the in-flight request aborted and does not
    call `setHealthy(false)` or sleep;
  - visibility hide aborts and keeps health/cursor; show resumes from same
    cursor;
  - token switch and server switch abort, reset cursor to `undefined`, mark
    unhealthy, and resume in the new scope;
  - lock aborts and marks unhealthy while retaining cursor for unlock; sign-out
    clears cursor and health;
  - dispose drops held topics, aborts, marks unhealthy, ignores later updates;
  - topic invalidation end to end: fetched topics invalidate mapped queries in
    a real `QueryClient`; mutation-held topics flush on command completion even
    after the tab hides.

### 7.2 Store hook (`use-realtime-store.test.ts`)

- Existing `useRealtimeStore` + `signalInterval` tests stay.
- `useSignalPollInterval` rendered via `renderToString` (mutating the zustand
  initial snapshot as the existing `workspace-picker` test does) returns
  `5000` when unhealthy and `30000` when healthy for fast poll, and `30000`
  for both health states with `false`.

### 7.3 Affected existing tests

- Delete `change-loop.test.ts`, `change-signal-rules.test.ts`,
  `change-topics.test.ts` (coverage folded into `change-sync.test.ts`).
- `use-availability.test.ts`: drop `availabilityPollInterval`; assert the
  exported `AVAILABILITY_POLL_MS === 15_000` and hook exports remain.
- `use-pos.test.ts`: drop `sellableMenuPollInterval` / `sessionPollInterval`;
  keep hook export checks and constants (`SELLABLE_MENU_POLL_MS`,
  `IN_PREPARATION_POLL_MS`).
- `use-reports.test.ts`: live `refetchInterval` stays `SIGNAL_FALLBACK_POLL_MS`.
- `use-pos-session.test.ts`: import `createChangeInvalidator` from
  `@/features/realtime/lib/change-sync`.

## 8. Verification

1. `bun run --cwd apps/web lint` — oxlint clean.
2. `bun run --cwd apps/web test` — full web suite green.
3. `bun run --cwd apps/web build` — `tsc -b && vite build` clean.
4. `git grep` checks:
   - no `change-signal-rules`, `change-loop`, `change-topics` imports remain;
   - no `signalInterval` / `useRealtimeStore` imports remain in feature API
     hooks (only `useSignalPollInterval`, and `SIGNAL_FALLBACK_POLL_MS` for
     `useServiceSession`);
   - no `resolveForbidden` remains;
   - no raw URL regex in `change-sync.ts`.
5. Verify every issue #100 "Done when" item against code + tests.
6. `git status` clean, commit spec/plan/implementation, push branch, open PR
   with `Closes #100`, wait for green CI, squash-merge, verify issue closed.

Residual risk: the React adapter's effect wiring has no DOM harness test; it is
kept minimal and type-checked/built, while all policy lives in the directly
tested controller.
