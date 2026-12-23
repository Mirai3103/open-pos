# Realtime Change Signals Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Show a change committed on one POS terminal on the others within about 1 s, in browsers and the Windows desktop app.

**Architecture:** An in-memory hub records which topics changed and wakes waiters after a commit. Clients long-poll `GET /api/v1/changes` with an opaque cursor and invalidate the matching React Query caches. Existing polls stay as a fallback, slower while signals are healthy.

**Tech Stack:** Go 1.27, Echo v4, testify; React, TanStack Query v5, zustand, axios, `bun test`; swag and orval codegen.

**Spec:** `docs/superpowers/specs/2026-12-23-realtime-change-signals-design.md`

## Global Constraints

- No new Go or npm dependencies. One server process only.
- A signal failure must never fail or delay a sale: `Publish` does no I/O, never blocks, and is a no-op on a nil hub.
- Publish only after a successful commit; never on replay, denial or rollback. Do not use `hooks.Bus`.
- Topics, exactly: `sales`, `preparation`, `guest_orders`, `tables`, `shift`. Signals carry no business data.
- Out of scope: guest phone app, menu and availability, store features, inventory, history, staff.
- Work on branch `feat/realtime-change-signals`, one commit per task, one PR at the end. Commit messages carry no `Co-Authored-By` or Claude attribution. Do not push or open the PR without asking.
- Leave the unrelated working-tree changes alone (`go.work.sum`, `skills-lock.json`, `.stitch/`, `.superpowers/run/`, `assets/`); stage files by path.
- Do not hand-edit generated files (`apps/server/api/openapi`, `apps/web/src/api/generated`); run codegen.
- Go commands run in `apps/server`, web commands in `apps/web`. Integration tests need the same database environment as `task server:test-integration`.

## Review Focus

1. A commit lands after one response and before the client's next request: the next request returns it at once (Task 1).
2. The server restarts while tabs are open: the old cursor yields `reset` and every mapped query refreshes (Tasks 1, 3).
3. A tablet sleeps or loses Wi-Fi mid-wait: the loop retries with the same cursor and catches up (Task 3).
4. The session is revoked or locked while the loop runs: the loop stops instead of hammering the server (Task 3).
5. Every response returns immediately, for example during a busy rush: at least 200 ms separates requests (Task 3).

## File Map

| File | Responsibility |
|---|---|
| `apps/server/internal/platform/changes/hub.go` | Topics, cursor, publish and wait |
| `apps/server/internal/platform/changes/http.go` | Endpoint and hold calculation |
| `apps/server/internal/platform/command/{command,mutation}.go` | Publish after commit |
| `apps/server/internal/guestorder/{guest_writes,routes}.go` | Publish guest writes |
| `apps/server/cmd/api/main.go` | Wiring, log filter, shutdown |
| `apps/web/src/features/realtime/lib/change-topics.ts` | Topic to query mapping, mutation hold |
| `apps/web/src/features/realtime/lib/change-loop.ts` | Loop, backoff; no React |
| `apps/web/src/features/realtime/hooks/use-change-signals.ts` | Ties the loop to session, tab and desktop server |
| `apps/web/src/stores/use-realtime-store.ts` | Healthy flag and fallback interval |

---

### Task 1: Hub and endpoint

**Files:**
- Create: `apps/server/internal/platform/changes/hub.go`, `apps/server/internal/platform/changes/http.go`
- Modify: `apps/server/cmd/api/main.go`
- Test: `apps/server/internal/platform/changes/hub_test.go`, `apps/server/internal/platform/changes/http_test.go`

**Interfaces:**
- Produces:

```go
type Topic string
const (
	TopicSales       Topic = "sales"
	TopicPreparation Topic = "preparation"
	TopicGuestOrders Topic = "guest_orders"
	TopicTables      Topic = "tables"
	TopicShift       Topic = "shift"
)

type SignalResponse struct {
	Cursor string  `json:"cursor"`
	Topics []Topic `json:"topics"` // sorted, never null
	Reset  bool    `json:"reset"`
}

func NewHub() *Hub
func (h *Hub) Publish(topics ...Topic) // nil-safe; no topics is a no-op
func (h *Hub) Wait(ctx context.Context, cursor string, hold time.Duration) SignalResponse
func (h *Hub) Close() // idempotent
func HoldFor(writeTimeout time.Duration) time.Duration
func RegisterRoutes(v1 *echo.Group, authn *auth.Middleware, hub *Hub, hold time.Duration)
```

- [ ] **Step 1: Create the branch and commit the spec and this plan**

```bash
git switch -c feat/realtime-change-signals
git add -- docs/superpowers/specs/2026-12-23-realtime-change-signals-design.md docs/superpowers/plans/2026-12-23-realtime-change-signals.md
git commit -m "docs: design and plan realtime change signals"
```

- [ ] **Step 2: Write the failing hub tests**

Get a starting cursor with `start := h.Wait(ctx, "", time.Minute)`.

| Test | Assertions |
|---|---|
| `TestWaitResetsOnUnusableCursor` | For `""`, `"junk"`, `"otherboot.0"`, and this boot with seq 999: returns without waiting, `Reset` true, `Topics` equal to `[]Topic{}`, and the returned cursor then waits normally |
| `TestWaitReturnsMissedPublishImmediately` | Publish `sales`, then Wait with the old cursor: `[sales]`, `Reset` false, no waiting |
| `TestWaitMergesBurst` | Publish `sales`, `shift`, `sales`: `[sales, shift]` once; the new cursor then times out empty |
| `TestWaitWakesEveryWaiter` | 50 goroutines waiting; one publish wakes all with `[tables]` |
| `TestWaitReturnsEmptyAfterHold` | 20 ms hold: `Topics` is `[]Topic{}`, cursor unchanged |
| `TestWaitStopsOnContextAndClose` | A one-minute wait returns within 1 s after cancel, and after `Close`; a second `Close` does not panic |
| `TestPublishOnNilHub` | `(*Hub)(nil).Publish(TopicSales)` does not panic |

- [ ] **Step 3: Write the failing HTTP tests**

```go
func TestHoldFor(t *testing.T) {
	assert.Equal(t, 10*time.Second, HoldFor(15*time.Second))
	assert.Equal(t, 10*time.Second, HoldFor(60*time.Second))
	assert.Equal(t, 3*time.Second, HoldFor(8*time.Second))
	assert.Equal(t, time.Second, HoldFor(2*time.Second))
}
```

- `TestChangesHandler`: call the unexported handler directly. Status 200, `Cache-Control: no-store`, envelope `success: true`, and `data` holding `cursor`, `topics: []`, `reset: true`.
- `TestChangesHandlerReleasedByClose`: a request waiting on a one-minute hold finishes within 1 s of `hub.Close()`.
- `TestChangesRequiresAuth`: `RegisterRoutes` with `auth.NewMiddleware(nil)` and no token returns 401.

- [ ] **Step 4: Run and see them fail**

Run: `go test -race ./internal/platform/changes/`
Expected: build failure, `undefined: NewHub`.

- [ ] **Step 5: Implement `hub.go`**

State under one mutex: `bootID` (random hex), `seq uint64`, `last map[Topic]uint64`, `wake chan struct{}`, `closed bool`. `Publish` raises `seq` once per call, then closes and replaces `wake`. `Wait` must compare the cursor and capture `wake` in the same critical section, otherwise a publish can be lost. The cursor is `<bootID>.<seq>`. A closed hub never blocks.

- [ ] **Step 6: Implement `http.go`**

`GET /changes` behind `authn.RequireAuth()`, reading `since` and replying through `response.OK`. `HoldFor` is `min(10s, writeTimeout-5s)` with a 1 s floor. Add swag annotations in the style of `internal/platform/system/local_access.go`: `@Tags changes`, optional string query `since`, success `response.APIResponse{data=SignalResponse}`, failures 401 and 403, `@Router /changes [get]`.

- [ ] **Step 7: Wire `main.go`**

- Create `hub := changes.NewHub()` before the slices and call `changes.RegisterRoutes(v1, authSlices.Middleware, hub, changes.HoldFor(cfg.WriteTimeout))`.
- In `LogValuesFunc`, return early when `c.Path() == "/api/v1/changes"` and `v.Status == 200`.
- Call `hub.Close()` immediately before `e.Shutdown(shutdownCtx)`.

- [ ] **Step 8: Verify and commit**

Run: `go test -race ./internal/platform/changes/ ./cmd/api/ && go vet ./...`
Expected: `ok` for both packages and no vet output.

```bash
git add -- apps/server/internal/platform/changes apps/server/cmd/api/main.go
git commit -m "feat(server): add change signal hub and long-poll endpoint"
```

---

### Task 2: Publish after commits

**Files:**
- Modify: `apps/server/internal/platform/command/command.go`, `apps/server/internal/platform/command/mutation.go`, `apps/server/internal/guestorder/guest_writes.go`, `apps/server/internal/guestorder/routes.go`, `apps/server/cmd/api/main.go`
- Test: `apps/server/internal/platform/command/pipeline_integration_test.go`, `apps/server/internal/guestorder/guest_integration_test.go`

**Interfaces:**
- Consumes: `changes.Hub`, `Publish`, `Wait` and the topic constants from Task 1.
- Produces:

```go
func (r *Runner) SetChanges(hub *changes.Hub, topics ...changes.Topic) // package command; call during wiring
func (s *Slices) SetChanges(hub *changes.Hub)                          // package guestorder; runner and GuestService
```

- [ ] **Step 1: Write the failing pipeline tests**

Use the existing `newRunner` and `newIdentity` helpers with topic `tables`, and a 50 ms hold when asserting that nothing was published.

- `TestMutationPublishesAfterCommit`: start a waiter, then run a mutation whose body inserts a uniquely named table. After waking with `[tables]`, the waiter reads that row through `commandTestDB`, outside the transaction, and finds it.
- `TestMutationDoesNotPublishWithoutCommit`: subtests `replay`, `denied` (identity without the capability) and `body error` each leave a cursor taken beforehand with `Topics` empty.

- [ ] **Step 2: Write the failing guest tests**

`TestGuestWritesPublishChanges`, with the existing seed helpers and `SetChanges` called on the slice:
- A new guest order publishes `[guest_orders]`.
- Repeating it with the same `client_request_id` publishes nothing.
- A bill request publishes `[guest_orders]`.
- A rejected order (feature disabled) publishes nothing.

- [ ] **Step 3: Run and see them fail**

Run: `go test -count=1 -race -tags=integration ./internal/platform/command/ ./internal/guestorder/`
Expected: build failure, `SetChanges undefined`.

- [ ] **Step 4: Implement**

- `ExecuteMutation` publishes the runner's topics between the final successful `tx.Commit()` and the return. The commits in `authority.go` and `read.go` do not publish.
- `SubmitGuestOrder` and `RequestGuestBill` publish `TopicGuestOrders` right after their own commits.
- `guestorder.Slices.SetChanges` gives its runner `TopicGuestOrders, TopicSales, TopicPreparation`.

- [ ] **Step 5: Wire `main.go`**

| Slice | Topics |
|---|---|
| `salesSlices.Runner` | `TopicSales, TopicPreparation` |
| `preparationSlices.Runner` | `TopicPreparation, TopicSales` |
| `shiftSlices.Runner` | `TopicShift` |
| `tablesSlices.Runner` | `TopicTables` |
| `guestOrderSlices` | `SetChanges(hub)` |

- [ ] **Step 6: Verify and commit**

Run: `go test -count=1 -race -tags=integration ./internal/platform/... ./internal/guestorder/ ./cmd/api/ && go vet -tags=integration ./...`
Expected: every package `ok` and no vet output.

```bash
git add -- apps/server/internal/platform/command apps/server/internal/guestorder apps/server/cmd/api/main.go
git commit -m "feat(server): publish change signals after commits"
```

---

### Task 3: Web change loop

**Files:**
- Create: `apps/web/src/features/realtime/lib/change-topics.ts`, `apps/web/src/features/realtime/lib/change-loop.ts`, `apps/web/src/features/realtime/hooks/use-change-signals.ts`, `apps/web/src/stores/use-realtime-store.ts`
- Modify: `apps/web/src/lib/api-client.ts`, `apps/web/src/lib/query-client.ts`, `apps/web/src/routes/_app.tsx`; generated API files through codegen
- Test: `change-topics.test.ts` and `change-loop.test.ts` beside their sources, `apps/web/src/stores/use-realtime-store.test.ts`, `apps/web/src/lib/api-client.test.ts`

**Interfaces:**
- Consumes: `GET /changes` from Task 1, through the generated `getChanges({ since }, options, signal)`.
- Produces:

```ts
// use-realtime-store.ts
export const SIGNAL_FALLBACK_POLL_MS = 30_000;
export const useRealtimeStore; // zustand: { healthy: boolean; setHealthy(healthy: boolean): void }, starts false
export function signalInterval(healthy: boolean, fastMs: number | false): number;

// change-topics.ts
export type ChangeTopic = "sales" | "preparation" | "guest_orders" | "tables" | "shift";
export const ALL_TOPICS: readonly ChangeTopic[];
export function topicMatchesQuery(topic: string, queryKey: readonly unknown[]): boolean;
export function createChangeInvalidator(client: QueryClient): {
  invalidate(topics: readonly string[]): void;
  dispose(): void;
};

// change-loop.ts
export interface ChangeSignal { cursor: string; topics: string[]; reset: boolean }
export interface ChangeLoopDeps {
  fetchChanges(cursor: string | undefined, signal: AbortSignal): Promise<ChangeSignal>;
  onTopics(topics: readonly string[]): void;
  setHealthy(healthy: boolean): void;
  /** Resolves true when the session can no longer be used. */
  resolveForbidden(error: ApiError): Promise<boolean>;
  sleep(ms: number, signal: AbortSignal): Promise<void>;
  cursor: { current: string | undefined };
}
export function runChangeLoop(deps: ChangeLoopDeps, signal: AbortSignal): Promise<void>;
```

- [ ] **Step 1: Generate the client**

Run in the repository root: `task codegen`
Expected: `apps/web/src/api/generated/endpoints/changes/changes.ts` exports `getChanges`. Review `git diff --stat` and drop unrelated regenerated noise.

- [ ] **Step 2: Write the failing store and mapping tests**

```ts
expect(useRealtimeStore.getState().healthy).toBe(false);
expect(signalInterval(true, 5_000)).toBe(30_000);
expect(signalInterval(false, 5_000)).toBe(5_000);
expect(signalInterval(true, false)).toBe(30_000);
expect(signalInterval(false, false)).toBe(30_000);
```

Check `topicMatchesQuery` for every topic against every key, using the generated key helpers:

| Key | Matching topics |
|---|---|
| `/sales/service-sessions` | sales, preparation, tables |
| `/sales/service-sessions/abc` | sales, preparation, tables |
| `/sales/service-sessions/abc/completed-sale` | none |
| `/tables/overview` | sales, preparation, guest_orders, tables |
| `/guest-orders/inbox` | sales, guest_orders, tables |
| `/preparation/queue` | preparation, tables |
| `/shifts/current` | shift |
| `/shifts`, `/catalog/menu/sellable` | none |

An unknown topic matches nothing.

`createChangeInvalidator`, with a real `QueryClient`:
- With no mutation running, `invalidate(["shift"])` marks `/shifts/current` invalidated.
- While a mutation is pending nothing is invalidated. Two calls (`sales`, `shift`) are merged and applied once it settles, whether it succeeds or fails.
- After `dispose()`, settling a mutation invalidates nothing.

- [ ] **Step 3: Write the failing loop tests**

Use scripted `fetchChanges` results and a fake `sleep` that records durations.

| Test | Assertions |
|---|---|
| `passes the cursor on and pauses 200 ms` | Calls receive `undefined`, then `"b.1"`; sleeps are all `200`; `setHealthy(true)` |
| `refreshes everything on reset` | `onTopics` receives `ALL_TOPICS` |
| `skips empty responses` | `onTopics` is not called for `topics: []` without reset |
| `backs off and keeps the cursor` | Five errors with status 0 sleep `1000, 2000, 5000, 10000, 10000` with an unchanged cursor and `setHealthy(false)`; after a success the next failure sleeps `1000` |
| `waits a minute for an older server` | Status 404 sleeps `60000`, unhealthy |
| `stops on 401` | One call, unhealthy, resolves |
| `stops on 403 only when the session is unusable` | `resolveForbidden` true: resolves. False: sleeps `1000` and retries |
| `stops quietly on abort` | Abort mid-fetch resolves without a retry and without `setHealthy(false)` |

- [ ] **Step 4: Write the failing abort test in `api-client.test.ts`**

Through `axiosInstance` with a custom `adapter`, an aborted request rejects without calling `useConnectionStore.getState().probeHealth`. A status 0 network failure still calls it.

- [ ] **Step 5: Run and see them fail**

Run: `bun test src/features/realtime src/stores/use-realtime-store.test.ts src/lib/api-client.test.ts`
Expected: FAIL, modules not found, and the abort test failing on the probe call.

- [ ] **Step 6: Implement the store, mapping, loop and interceptor**

- The invalidator collects topics in a `Set` and flushes when `client.isMutating() === 0`, rechecking through `client.getMutationCache().subscribe`.
- In the response interceptor, return `Promise.reject(error)` first when `axios.isCancel(error)`.
- Export `resolveForbidden` from `query-client.ts`, behaviour unchanged.

- [ ] **Step 7: Implement and mount `useChangeSignals(): void`**

- Call it in `AppLayout`, next to `useActivityPing()`.
- Run the loop only while the session state is `authenticated` and `document.visibilityState === "visible"`. Abort on cleanup, hidden tab, and a changed `useDesktopStore` `serverUrl`.
- Keep the cursor across hide and show. Clear it when the session token or `serverUrl` changes.
- `fetchChanges` is `getChanges` plus `unwrap`, defaulting absent fields to `""`, `[]` and `false`.
- The adapter for `resolveForbidden` awaits the exported function, then returns `useSessionStore.getState().state !== "authenticated"`.
- Set healthy to false on sign-out, lock, server change and unmount, but not when the tab is merely hidden.

- [ ] **Step 8: Verify and commit**

Run: `bun test && bun run lint && bun run build`
Expected: 0 failures, no lint errors, build succeeds.

```bash
git add -- apps/server/api/openapi apps/web/src
git commit -m "feat(web): refresh queries from change signals"
```

---

### Task 4: Fallback intervals, records and acceptance

**Files:**
- Modify: `apps/web/src/features/kds/api/use-preparation-queue.ts`, `apps/web/src/features/pos/api/use-pos.ts`, `apps/web/src/features/tables/api/use-tables.ts`, `apps/web/src/features/guest-orders/api/use-guest-inbox.ts`, `apps/web/src/features/shift/api/use-shift.ts`, `spec/decisions.md`, `docs/backlog/backend-alignment.md`
- Test: `apps/web/src/features/pos/api/use-pos.test.ts`

**Interfaces:**
- Consumes: `useRealtimeStore`, `signalInterval` from Task 3.
- Produces: `sessionPollInterval(healthy: boolean, session: SalesServiceSessionResponse | null | undefined): number`, exported from `use-pos.ts`.

- [ ] **Step 1: Write the failing test**

Build `inPreparation` (one `QUEUED` unit) and `idle` (editable draft, no units) the way the `shouldPollSession` tests in `apps/web/src/features/pos/lib/dine-in.test.ts` do:

```ts
expect(sessionPollInterval(false, inPreparation)).toBe(5_000);
expect(sessionPollInterval(true, inPreparation)).toBe(30_000);
expect(sessionPollInterval(false, idle)).toBe(30_000);
expect(sessionPollInterval(true, idle)).toBe(30_000);
```

Run: `bun test src/features/pos/api/use-pos.test.ts`
Expected: FAIL, `sessionPollInterval` is not exported.

- [ ] **Step 2: Apply the intervals**

Each hook reads `useRealtimeStore((s) => s.healthy)`. Keep the existing `*_POLL_MS` constants and their values.

| Hook | `refetchInterval` |
|---|---|
| `usePreparationQueue` | `signalInterval(healthy, PREPARATION_QUEUE_POLL_MS)` |
| `useServiceSession` | `(query) => sessionPollInterval(healthy, query.state.data?.data)` |
| `useActiveSessions` | `signalInterval(healthy, <existing open or closed value>)` |
| `useTablesOverview` | `signalInterval(healthy, TABLES_OVERVIEW_POLL_MS)` |
| `useGuestInbox` | `enabled ? signalInterval(healthy, GUEST_INBOX_POLL_MS) : false` |
| `useCurrentShift` | `signalInterval(healthy, false)` |

Correct the "there is no push channel" comments in these files to say the poll is the fallback for change signals. Leave the menu and availability hooks and comments alone.

- [ ] **Step 3: Update the records**

- Append `ADR-079: Change signals use long polling, with polling as fallback` to `spec/decisions.md` in the ADR-078 format. Cover the decision, the rejected SSE, WebSocket, `pg_notify` and library options with the reasons in spec section 2, and the single-process consequence.
- Change ADR-035's status to `Superseded by ADR-079`.
- Update the "Realtime push to KDS and POS" row in `docs/backlog/backend-alignment.md` to point to ADR-079.

- [ ] **Step 4: Run the full checks**

Run in the repository root: `task check` and `task server:test-integration`
Expected: both exit 0.

- [ ] **Step 5: Commit**

```bash
git add -- apps/web/src spec/decisions.md docs/backlog/backend-alignment.md
git commit -m "feat(web): slow fallback polling while change signals are healthy"
```

- [ ] **Step 6: Manual acceptance**

Run the server with two browsers, then repeat with the real Windows desktop app as one of the terminals. Record each result; report any check that could not be run as not run.

1. Submit an order on A: it appears on B's KDS within about 1 s.
2. Advance it on the KDS: the open order on A updates within about 1 s.
3. Submit from a guest phone: the inbox badge updates within about 1 s and the chime plays once.
4. Close the Shift on A: B shows it closed without a reload.
5. Restart the server: both terminals recover without a reload and show later changes.
6. In the desktop app, other screens stay responsive while a `/changes` request is waiting.
7. Stop the server with a terminal connected: it exits promptly, not after 10 s.
