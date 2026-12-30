# Web Change Sync Consolidation Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Consolidate the realtime change-signal rules, loop, topics, and lifecycle into one framework-free Change Sync controller behind `updateContext` / `dispose`, shrink the React hook to an adapter, derive topic matchers from Orval query keys, and share `useSignalPollInterval(fastMs)` across the feature polling hooks.

**Architecture:** `features/realtime/lib/change-sync.ts` owns topic matching, the mutation-held invalidator, the long-poll loop/backoff, and the scope/cursor/visibility/session state machine. `createChangeSync(deps)` takes ports (`queryClient`, injected `fetchChanges`, `setHealthy`, `isSessionUsable`, optional `sleep`) and returns `{ updateContext, dispose }`. `use-change-signals.ts` only wires stores, visibility, `getChanges`, and effects. `stores/use-realtime-store.ts` adds `useSignalPollInterval(fastMs)`; the feature hooks use it and drop their wrapper helpers.

**Tech Stack:** TypeScript, TanStack Query v5 (`QueryClient`), zustand, React 19, `bun:test`, `react-dom/server`, oxlint, Vite. No new dependencies.

**Spec:** [2026-12-30-web-change-sync-design.md](../specs/2026-12-30-web-change-sync-design.md)

## Global Constraints

- ADR-079 / ADR-080 stay intact: long-poll change signals, 30 s healthy fallback, fast polls when unhealthy, exact topic→query mapping (including shift detail/features), completed-sale and catalog-admin exclusions.
- #95 transport recovery owns 401/403 probing; do not re-introduce `resolveForbidden` or a session probe in Change Sync.
- `change-sync.ts` imports no React, DOM, hooks, zustand, or generated HTTP clients; only `ApiError`, types, and generated query-key factories.
- No server, Android, guest, OpenAPI, or generated-file changes; no new dependency.
- Delete obsolete files/symbols completely: no shims, re-exports, or test-only wrappers left behind.
- Behavior parity: pause 200 ms; backoff 1/2/5/10 s; 404 → 60 s; 401 stop; 403 stop only when session unusable; 200 ms sleep abortable; mutate-held topic behavior unchanged.
- Scope boundary: `features/realtime/**`, `stores/use-realtime-store.ts`, polling hooks in `features/{guest-orders,kds,manage,pos,reports,shift,tables}/api/**`, plus the import-path update in `features/pos/api/use-pos-session.test.ts`.

## Review Focus

1. **Scope switch while a fetch or held topic is live:** changing `token` or `serverUrl` must abort the in-flight fetch, dispose the old invalidator (dropped held topics cannot flush later), clear the cursor, mark unhealthy, and start the new loop from `undefined`.
2. **Visibility pause/resume:** hiding the tab aborts the loop without `setHealthy(false)` and without losing cursor/invalidator/held topics; showing it resumes from the same cursor.
3. **Lock vs sign-out:** lock keeps token/scope so unlock resumes the retained cursor; sign-out clears token so the scope resets cursor/invalidator; 401 stops; 403 stops only when `isSessionUsable()` is false; a deliberate abort never marks unhealthy.
4. **Topic matcher drift from Orval keys:** completed-sale (`/completed-sale`), handover (`/handover`), catalog admin (`/catalog/menu/manage`, `/catalog/modifier-groups`), extra path segments, and unknown topics must not match; shift detail must match both `sales` and `shift`; queue keys with params still match.
5. **Polling interval parity:** healthy slows a fast poll to 30 s; unhealthy restores the fast poll; `fastMs: false` is always 30 s; `useServiceSession` stays 30 s for an idle order and switches 5 s ↔ 30 s only while in preparation.

## File Map

| File | Action | Responsibility |
|---|---|---|
| `apps/web/src/features/realtime/lib/change-sync.ts` | Create | Change Sync module: topics, invalidator, loop/backoff, controller |
| `apps/web/src/features/realtime/lib/change-sync.test.ts` | Create | Migrated topic/invalidator tests + controller interface tests |
| `apps/web/src/features/realtime/lib/{change-signal-rules,change-loop,change-topics}.ts` + tests | Delete | Folded into `change-sync` |
| `apps/web/src/features/realtime/hooks/use-change-signals.ts` | Modify | Thin React adapter over `createChangeSync` |
| `apps/web/src/stores/use-realtime-store.ts` | Modify | Add `useSignalPollInterval(fastMs)`; keep store + `signalInterval` |
| `apps/web/src/stores/use-realtime-store.test.ts` | Modify | Add SSR hook interval tests |
| `apps/web/src/features/{guest-orders,kds,manage,pos,reports,shift,tables}/api/use-*.ts` | Modify | Use `useSignalPollInterval`; delete per-feature wrapper helpers |
| `apps/web/src/features/manage/api/use-availability.test.ts`, `apps/web/src/features/pos/api/use-pos.test.ts` | Modify | Drop deleted wrappers; keep constants/exports assertions |
| `apps/web/src/features/pos/api/use-pos-session.test.ts` | Modify | Import `createChangeInvalidator` from `change-sync` |

---

### Task 1: Change Sync module, thin React adapter, delete shallow modules

**Review:** per-task — concurrency

**Files:**
- Create: `apps/web/src/features/realtime/lib/change-sync.ts`, `apps/web/src/features/realtime/lib/change-sync.test.ts`
- Modify: `apps/web/src/features/realtime/hooks/use-change-signals.ts`, `apps/web/src/features/pos/api/use-pos-session.test.ts`
- Delete: `apps/web/src/features/realtime/lib/change-signal-rules.ts`, `change-signal-rules.test.ts`, `change-loop.ts`, `change-loop.test.ts`, `change-topics.ts`, `change-topics.test.ts`

**Interfaces:**
- Produces (from `change-sync.ts`):
  - `ChangeTopic`, `ALL_TOPICS`, `ChangeSignal`, `ChangeContext`, `ChangeSyncDeps`, `ChangeSync`, `ChangeInvalidator`
  - `createChangeSync(deps: ChangeSyncDeps): ChangeSync` where `ChangeSync = { updateContext(context: ChangeContext): void; dispose(): void }`
  - `ChangeSyncDeps = { queryClient: QueryClient; fetchChanges(cursor: string | undefined, signal: AbortSignal): Promise<ChangeSignal>; setHealthy(healthy: boolean): void; isSessionUsable(): boolean; sleep?(ms: number, signal: AbortSignal): Promise<void> }`
  - `ChangeContext = { session: SessionState; token: string | null; serverUrl: string | null; visible: boolean }`
  - `createChangeInvalidator(client: QueryClient): ChangeInvalidator`, `topicMatchesQuery(topic: string, queryKey: readonly unknown[]): boolean`
- Consumes: generated `getGet*QueryKey()` factories; `ApiError` from `@/lib/unwrap`; `SessionState` type from `@/stores/use-session-store`.

- [ ] **Step 1: Write `change-sync.test.ts` first (RED)**

Start from the current `change-topics.test.ts` table and invalidator suites, importing `ALL_TOPICS`, `createChangeInvalidator`, `topicMatchesQuery` from `./change-sync`; add a dynamic-segment rejection case:
```ts
expect(topicMatchesQuery("sales", ["/sales/service-sessions/a/b"])).toBe(false);
```

Add controller tests using real `QueryClient`, injected `fetchChanges`, `setHealthy` log, injected `sleep` (immediate-resolving for loop scripts), and `isSessionUsable`:
- scripted helper runs steps (`ChangeSignal` value or HTTP status number; parks on abort when exhausted), snapshots logs, disposes;
- loop parity: cursor + `[200, 200]` sleeps/topics/health; reset invalidates all; empty signal invalidates none; backoff `[200, 1000, 2000, 5000, 10000, 10000, 200, 1000]` with kept cursor and health `[true, false×5, true, false]`; 404 `[60000]` + unhealthy; 401 stops with no sleep/further fetch; 403 unusable stops; 403 usable sleeps `[1000, 200]` and recovers `[false, true]`; abort during fetch exits quietly (no health/sleep) and aborts the signal;
- lifecycle: mounting locked/signed-out calls `setHealthy(false)` once and never fetches; visibility hide aborts in-flight fetch, keeps health `[true]` and cursor, show resumes with `"b.1"`; token switch and `serverUrl` switch abort, reset to `undefined` cursor, mark unhealthy `[true, false, true]`; lock calls `[true, false]` and unlock resumes `"b.1"`; sign-out clears cursor so a later sign-in starts at `undefined`; dispose aborts, marks unhealthy, ignores later `updateContext`, and drops held topics;
- topic invalidation end to end: fetched `shift` invalidates only the shift key; a mutation-held `shift` topic is not invalidated while the mutation runs, stays held across a hide (`visible: false`), and invalidates when the mutation succeeds/fails; scope switch while held drops it.

- [ ] **Step 2: Run the new test file and confirm RED**

Run: `bun test apps/web/src/features/realtime/lib/change-sync.test.ts`
Expected: FAIL — cannot resolve `./change-sync`.

- [ ] **Step 3: Implement `change-sync.ts`, the adapter, and delete old modules**

In `change-sync.ts`:
- Derive path matchers from Orval key factories: static keys from `getGet*QueryKey()[0]` exact compare; session detail from `getGetSalesServiceSessionsIdQueryKey(":id")[0]` and shift detail from `getGetReportsShiftsShiftIdDetailQueryKey(":id")[0]`, split on `":id"`, one non-empty segment without `/`; use the same detail matcher in `flush()`'s Session-detail check.
- Move the invalidator verbatim (sets, mutation subscription, `yieldToCommand`, `flush`, `dispose`).
- Implement `createChangeSync` state: `scope` (`JSON.stringify([token, serverUrl])`), `cursor`, `invalidator`, `session`, `visible`, `running` AbortController, `disposed`. Follow spec §5.2: scope change aborts + disposes + clears cursor + creates invalidator + unhealthy; session leave-unauthenticated aborts + unhealthy; hidden aborts only; dispose aborts/disposes/unhealthy/no-op updates; dedupe one `setHealthy(false)` per update.
- Loop: 200 ms pause, failures reset on success, cursor `change.cursor || undefined`, `setHealthy(true)`, reset → `ALL_TOPICS`, status handling (401 return; 403 return iff `!isSessionUsable()`; 404 60 s; else backoff 1/2/5/10 s), abort checks before mutations and in catch, default abort-aware timer sleep.

Rewrite `use-change-signals.ts` as the adapter: `fetchChanges` calling `getChanges` + `unwrap`, visibility via `useSyncExternalStore`, mount effect `[queryClient]` creating `createChangeSync` with `queryClient`, `fetchChanges`, `setHealthy`, `isSessionUsable` (`useSessionStore.getState().state === "authenticated"`) and disposing on cleanup; context effect calling `updateContext({ session, token, serverUrl, visible })`.

Update `use-pos-session.test.ts` import to `@/features/realtime/lib/change-sync`. Delete the three old modules and their tests.

- [ ] **Step 4: Run the targeted tests and confirm GREEN**

Run: `bun test apps/web/src/features/realtime apps/web/src/features/pos/api/use-pos-session.test.ts`
Expected: PASS (all change-sync tests + existing pos-session tests).

- [ ] **Step 5: Commit**

```bash
git add apps/web/src/features/realtime apps/web/src/features/pos/api/use-pos-session.test.ts
git commit -m "refactor(web): consolidate change signals into one module"
```

---

### Task 2: `useSignalPollInterval(fastMs)` and polling hook migration

**Files:**
- Modify: `apps/web/src/stores/use-realtime-store.ts`, `apps/web/src/stores/use-realtime-store.test.ts`
- Modify: `apps/web/src/features/guest-orders/api/use-guest-inbox.ts`
- Modify: `apps/web/src/features/kds/api/use-preparation-queue.ts`
- Modify: `apps/web/src/features/manage/api/use-availability.ts`, `use-availability.test.ts`
- Modify: `apps/web/src/features/pos/api/use-pos.ts`, `use-pos.test.ts`
- Modify: `apps/web/src/features/reports/api/use-reports.ts`
- Modify: `apps/web/src/features/shift/api/use-shift.ts`
- Modify: `apps/web/src/features/tables/api/use-tables.ts`

**Interfaces:**
- Produces: `useSignalPollInterval(fastMs: number | false): number` from `@/stores/use-realtime-store`; delegates to `useRealtimeStore((s) => signalInterval(s.healthy, fastMs))`.
- Keeps: `useRealtimeStore`, `signalInterval`, `SIGNAL_FALLBACK_POLL_MS`.
- Deletes: `availabilityPollInterval`, `sellableMenuPollInterval`, `sessionPollInterval`.

- [ ] **Step 1: Write failing store-hook test and update wrapper tests (RED)**

In `use-realtime-store.test.ts`, add a probe rendered with `renderToString` (reusing the zustand `getInitialState()` snapshot mutation from `workspace-picker.test.tsx`), setting and restoring both `getInitialState()` and `setState`:
```ts
function interval(fastMs: number | false): number {
  function Probe() {
    return createElement("span", null, String(useSignalPollInterval(fastMs)));
  }
  return Number(renderToString(createElement(Probe)));
}
// healthy false: 5_000 -> 5_000, false -> 30_000
// healthy true:  5_000 -> 30_000, false -> 30_000
```
Update `use-pos.test.ts` to import `SELLABLE_MENU_POLL_MS`, `IN_PREPARATION_POLL_MS` and assert `30_000` / `5_000` instead of calling deleted wrappers; update `use-availability.test.ts` to import `AVAILABILITY_POLL_MS` and assert `15_000` with the existing export checks.

Run: `bun test apps/web/src/stores/use-realtime-store.test.ts apps/web/src/features/manage/api/use-availability.test.ts apps/web/src/features/pos/api/use-pos.test.ts`
Expected: FAIL — `useSignalPollInterval` not exported / wrapper imports fail.

- [ ] **Step 2: Implement the hook and migrate all polling call sites**

Add `useSignalPollInterval` to `use-realtime-store.ts`. In each hook replace the `useRealtimeStore`+`signalInterval` wiring per spec §5.7:
- guest inbox: `const poll = useSignalPollInterval(GUEST_INBOX_POLL_MS)`; `refetchInterval: enabled ? poll : false`.
- preparation queue: `refetchInterval: useSignalPollInterval(PREPARATION_QUEUE_POLL_MS)`.
- availability menu: `refetchInterval: useSignalPollInterval(AVAILABILITY_POLL_MS)`; delete `availabilityPollInterval`.
- sellable menu: `refetchInterval: useSignalPollInterval(SELLABLE_MENU_POLL_MS)`; delete `sellableMenuPollInterval`.
- service session: `const fastPoll = useSignalPollInterval(IN_PREPARATION_POLL_MS)`; `refetchInterval: (query) => shouldPollSession(query.state.data?.data) ? fastPoll : SIGNAL_FALLBACK_POLL_MS`; delete `sessionPollInterval`, keep `shouldPollSession` import.
- active sessions: `refetchInterval: useSignalPollInterval(isDrawerOpen ? ACTIVE_SESSIONS_POLL_MS.open : ACTIVE_SESSIONS_POLL_MS.closed)`.
- reports `useShiftDetail`: `const livePoll = useSignalPollInterval(false)`; `refetchInterval: live ? livePoll : false`; remove `useRealtimeStore`/`signalInterval` imports.
- current shift: `refetchInterval: useSignalPollInterval(false)`.
- tables overview: `refetchInterval: useSignalPollInterval(TABLES_OVERVIEW_POLL_MS)`.
Drop now-unused `useRealtimeStore`/`signalInterval` imports from all feature hooks.

- [ ] **Step 3: Run targeted tests and confirm GREEN**

Run: `bun test apps/web/src/stores/use-realtime-store.test.ts apps/web/src/features/guest-orders/api/use-guest-inbox.test.ts apps/web/src/features/kds/api/use-preparation-queue.test.ts apps/web/src/features/manage/api/use-availability.test.ts apps/web/src/features/pos/api/use-pos.test.ts apps/web/src/features/reports/api/use-reports.test.ts apps/web/src/features/shift/api/use-shift.test.ts apps/web/src/features/tables/api/use-tables.test.ts`
Expected: PASS.

- [ ] **Step 4: Commit**

```bash
git add apps/web/src/stores/use-realtime-store.ts apps/web/src/stores/use-realtime-store.test.ts apps/web/src/features/guest-orders/api/use-guest-inbox.ts apps/web/src/features/kds/api/use-preparation-queue.ts apps/web/src/features/manage/api/use-availability.ts apps/web/src/features/manage/api/use-availability.test.ts apps/web/src/features/pos/api/use-pos.ts apps/web/src/features/pos/api/use-pos.test.ts apps/web/src/features/reports/api/use-reports.ts apps/web/src/features/shift/api/use-shift.ts apps/web/src/features/tables/api/use-tables.ts
git commit -m "refactor(web): share signal poll interval across feature hooks"
```

---

### Task 3: Final verification and delivery

**Files:** none (verification only, plus docs already committed).

- [ ] **Step 1: Run full web checks**

```bash
bun run --cwd apps/web lint
bun run --cwd apps/web test
bun run --cwd apps/web build
```

- [ ] **Step 2: Run grep checks and verify every issue #100 "Done when" item**

```bash
git grep -n "change-signal-rules\|change-loop\|change-topics" -- apps/web/src
git grep -n "useRealtimeStore\|signalInterval" -- "apps/web/src/features/**/api/*.ts" ":!*.test.ts"
git grep -n "resolveForbidden" -- apps/web/src
```

Expect: no old module imports; no `useRealtimeStore`/`signalInterval` in feature API hooks (only `useSignalPollInterval` and `SIGNAL_FALLBACK_POLL_MS`); no `resolveForbidden`. Verify all four done-when boxes against code/tests.

- [ ] **Step 3: Commit docs/plan if not yet committed, push, open PR, wait for green CI, merge, verify issue closed**

```bash
git add docs/superpowers/specs/2026-12-30-web-change-sync-design.md docs/superpowers/plans/2026-12-30-web-change-sync.md
git commit -m "docs(web): design and plan change sync module"
git push -u origin HEAD
gh pr create --repo Mirai3103/open-pos --base master --title "refactor(web/realtime): collapse change-signal rules, loop, and lifecycle into one module (#100)" --body-file <body>
gh pr checks <pr> --repo Mirai3103/open-pos --watch
gh pr merge <pr> --repo Mirai3103/open-pos --squash
gh issue view 100 --repo Mirai3103/open-pos --json state,closedAt
```
Expected: CI green, PR squash-merged without `--admin`, issue #100 closed. Report exact PR URL/merge SHA in `worker_done`.
