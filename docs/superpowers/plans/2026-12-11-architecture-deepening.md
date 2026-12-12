# Architecture Deepening Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Turn six copied rules into deep modules: the Manager PIN gate, the HTTP command binding and pipeline errors, the web command runner and retry-stable request ids, the POS money-path id rules, the Stock Ledger movement sources, and shared test fixtures.

**Architecture:** Backend changes land in `internal/platform/command`, `internal/platform/httpx` and the slices that adopt them; web changes in `web/src/lib/command.ts` and the features that adopt it; the Stock Ledger gets one Postgres view behind its four queries. Every task is a behaviour-preserving refactor except the two changes the spec accepts (catalog gate strictness, `INVALID_STORED_RESULT` in four slices) and the shift retry fix.

**Tech Stack:** Go 1.27, Echo v4, sqlc, PostgreSQL, testify; React 19, TanStack Query, orval client, `bun test`.

**Spec:** `docs/superpowers/specs/2026-12-11-architecture-deepening-design.md` (read it first; it carries the reasons and the accepted changes).

## Global Constraints

- Branch `refactor/architecture-deepening`; one commit per task; one pull request at the end. No `Co-Authored-By` trailer.
- No change to any route, request or response body, status, error code or message, except: catalog gate strictness (Task 2), `INVALID_STORED_RESULT` replacing `INTERNAL_ERROR` for a corrupted stored result in staff, store, features and inventory (Task 3), and the shift retry fix (Task 7).
- No PIN in any fingerprint, audit row, log line or error message.
- Each slice keeps its own `command.Policy`, denial event type, and (catalog) idempotency table (ADR-070). No cross-slice Go imports (ADR-012). No server state in Zustand (ADR-053).
- Sales and preparation keep their `NOT_AUTHORIZED` collapse; staff keeps its Vietnamese server messages and its `BAD_REQUEST` for invalid input.
- Swagger (`make swagger`) and the orval client (`bun run codegen`) must produce no diff.
- Go checks: `make check` and `make test-integration-fast` (needs `make docker-up`). Web checks, from `web/`: `bun test`, `bunx tsc -b`, `bun run lint`.

## Review Focus

1. A slice error row and a shared pipeline row both match one error: the slice row must win (sales `ErrForbidden` → 403 `NOT_AUTHORIZED`, message `not authorized`). Test in Task 5.
2. A staff request with an invalid body still answers 400 `BAD_REQUEST`, not `INVALID_INPUT`. Test in Task 4.
3. A cashier edits the amount after a failed shift command and resubmits: the new payload must get a new `request_id` (else `REQUEST_CONFLICT`), and an unchanged retry must reuse it. Test in Task 6 and Task 7.
4. `FEATURE_DISABLED` from any feature run through `runCommand`: no invalidate of the feature's reads, one features refetch after `FEATURE_DISABLED_NOTICE_MS`. Test in Task 6.
5. Last-movement time ignores a voided Receipt, a voided Production and a non-`ACTIVE` Consumption Record, and still counts a SET adjustment. Test in Task 10.

---

### Task 1: Manager PIN gate in `command`

**Files:**
- Create: `internal/platform/command/gate.go`
- Modify: `internal/platform/command/policy.go` (`IsSecurityDenial`)
- Test: `internal/platform/command/pipeline_integration_test.go`, `internal/platform/command/command_test.go`

**Interfaces:**
- Produces: `var ErrInvalidManagerPIN = errors.New("invalid manager pin")`; `func ManagerPINGate(pin, requiredCapability string) Gate`. Failures wrap `ErrForbidden` (`"staff identity not found"`, `"identity disabled"`, `"manager role required"`, `"missing capability %q"`) or `ErrInvalidManagerPIN` (`"pin rejected"`). `Policy.IsSecurityDenial(err)` is true for `ErrInvalidManagerPIN` without listing it in `SecurityDenials`.

- [ ] **Step 1: Write the failing tests.** In `command_test.go`, `TestPolicyIsSecurityDenialIncludesManagerPIN`: `command.Policy{}.IsSecurityDenial(fmt.Errorf("%w: pin rejected", command.ErrInvalidManagerPIN))` is true. In `pipeline_integration_test.go`, `TestManagerPINGate` with subtests, each running `ExecuteMutation` with `Gate: command.ManagerPINGate(pin, capAdminister)`:
  - `"right PIN runs the body"`: manager, `testManagerPIN` → body runs, no denial row.
  - `"wrong PIN is a recorded denial without the PIN"`: PIN `"0000"` → `require.ErrorIs(err, command.ErrInvalidManagerPIN)`; one audit row whose reason is `"invalid manager pin: pin rejected"`; no row's details contains `"0000"` or `testManagerPIN`.
  - `"non-manager with the capability is denied"`: identity with a role that is not `MANAGER` and `Required: nil` → `ErrorIs(err, command.ErrForbidden)`, reason contains `"manager role required"`.
  - `"disabled identity is denied"`: disable the manager, run with the right PIN → `ErrorIs(err, command.ErrForbidden)` (the pipeline's reload denies before the gate; the gate's own enabled check is defence in depth and is covered by moving the staff body verbatim).
  - `"rotated PIN denies an exact replay"`: succeed once, rehash the PIN to `"9999"`, replay the same request id with the old PIN → `ErrInvalidManagerPIN`.
  - `"identity and role rows stay locked"`: inside the body, a second connection's `SELECT ... FROM staff_identities WHERE id = $1 FOR UPDATE NOWAIT` fails with `55P03`.
- [ ] **Step 2: Run** `go test -count=1 -tags=integration ./internal/platform/command/ -run 'ManagerPIN'` — Expected: FAIL, `undefined: command.ManagerPINGate`.
- [ ] **Step 3: Implement** `ErrInvalidManagerPIN` and `ManagerPINGate` in `gate.go`, moving the body of `staff.verifyCurrentManagerPIN` (`internal/staff/gate.go:40-71`) verbatim, with `command.ErrForbidden` and the new sentinel; add `ErrInvalidManagerPIN` to `IsSecurityDenial`'s built-in list.
- [ ] **Step 4: Run** the Step 2 command and `go test ./internal/platform/command/` — Expected: PASS.
- [ ] **Step 5: Commit** `refactor(command): Manager PIN gate in the shared pipeline`.

### Task 2: Staff, preparation and catalog use the shared gate

**Files:**
- Modify: `internal/staff/gate.go`, `internal/staff/staff.go:41`, `internal/preparation/executor.go:150-198`, `internal/preparation/errors.go:36`, `internal/catalog/executor.go:108-131`, `internal/catalog/errors.go:24,77`, the three `policy` values (drop the now-redundant `SecurityDenials` entry)
- Test: `internal/catalog/commands_integration_test.go` (or the catalog file that already tests repricing with a Manager PIN)

**Interfaces:**
- Consumes: `command.ManagerPINGate`, `command.ErrInvalidManagerPIN` (Task 1).
- Produces: `staff.ErrInvalidManagerPIN`, `preparation.ErrInvalidManagerPIN`, `catalog.ErrInvalidManagerPin` become aliases of `command.ErrInvalidManagerPIN`.

- [ ] **Step 1: Write the failing test** `TestRepriceManagerPINGateIsCurrentManager` (catalog, integration): a Manager reprices with the right PIN → 200; the same Manager after the `MANAGER` role is removed and `catalog.change_price` is unavailable → `ErrorIs(err, catalog.ErrForbidden)`; while a reprice body is running, the actor's `staff_identities` row cannot be taken `FOR UPDATE NOWAIT` from another connection (`55P03`). And through the HTTP route, a wrong PIN answers 403 code `INVALID_MANAGER_PIN` message `"invalid manager pin: manager PIN verification failed"` (today's exact text).
- [ ] **Step 2: Run** `go test -count=1 -tags=integration ./internal/catalog/ -run ManagerPINGate` — Expected: FAIL on the row-lock assertion (catalog uses `GetStaffByID` today).
- [ ] **Step 3: Implement.** staff: `managerPINGate` = advisory lock `EnabledManagerInvariantLockID` then `command.ManagerPINGate(pin, CapAdminister)`; delete `verifyCurrentManagerPIN`. preparation: its gate calls `command.ManagerPINGate`; delete `verifyCurrentManagerPIN`. catalog: gate = `command.ManagerPINGate(pin, CapChangePrice)`; delete `verifyManagerPIN`; give the `ErrInvalidManagerPin` row `Message: "invalid manager pin: manager PIN verification failed"`. Make the three sentinels aliases.
- [ ] **Step 4: Run** `make test-integration-fast` for `./internal/staff/... ./internal/preparation/... ./internal/catalog/...` and `make check` — Expected: PASS; no existing assertion changed except audit-reason strings that quoted the old preparation text, which now read `"invalid manager pin: pin rejected"`.
- [ ] **Step 5: Commit** `refactor: staff, preparation and catalog share the Manager PIN gate`.

### Task 3: HTTP command binding and pipeline errors in `httpx`; catalog adopts them

**Files:**
- Modify: `internal/platform/httpx/httpx.go`, `internal/catalog/http.go`, `internal/catalog/http_*.go`, `internal/catalog/errors.go` (pipeline rows)
- Test: `internal/platform/httpx/httpx_test.go`

**Interfaces:**
- Produces:
  - `type CommandBody interface{ IdempotencyKey() uuid.UUID }`
  - `func BindCommand[B CommandBody](c echo.Context, params ...string) (command.Actor, []uuid.UUID, B, error)` — order: actor, each path UUID, body bind, request id.
  - `func SendCommand[C, R any](c echo.Context, mapErr func(error) error, actor command.Actor, handle func(context.Context, command.Actor, C) (int, R, error), cmd C) error`
  - `func SendRead[R any](c echo.Context, mapErr func(error) error, handle func(context.Context, command.Actor) (R, error)) error`
  - `var PipelineErrors = response.ErrorMapper{ ErrRequestConflict→409 "REQUEST_CONFLICT"; ErrForbidden→403 "FORBIDDEN"; ErrUnauthorized→401 "UNAUTHORIZED"; ErrInvalidStoredResult→500 "INVALID_STORED_RESULT" Message "an unexpected error occurred" }` (no `Message` on the first three).
  - `SendError(c, err, mapErr)` maps through `mapErr`, then `PipelineErrors.Map`, then `response.Error`.

- [ ] **Step 1: Write the failing tests.** `TestSendErrorPipelineRows`: table over the four sentinels with a nil slice mapper → the status and code above. `TestSendErrorSliceRowWins`: a mapper with `{Target: command.ErrForbidden, Code: "NOT_AUTHORIZED", Message: "not authorized"}` → 403 `NOT_AUTHORIZED` `not authorized`. `TestSendErrorInvalidFallsBack`: nil mapper, `response.ErrInvalid` → 400 `BAD_REQUEST`. `TestBindCommandOrder`: a request with no claims, a bad path UUID and an empty body reports `UNAUTHORIZED`; with claims, reports the path param; with a good path, reports the body; with a good body and nil request id, reports `request_id is required`.
- [ ] **Step 2: Run** `go test ./internal/platform/httpx/` — Expected: FAIL, undefined `BindCommand`, `PipelineErrors`.
- [ ] **Step 3: Implement** in `httpx.go` by moving catalog's `bindCommand`, `sendCommand`, `sendRead` (`internal/catalog/http.go:44-91`). Catalog: rename its DTO methods to exported `IdempotencyKey()`, call the `httpx` versions with `MapHTTPError`, delete its local helpers and the four pipeline rows that are identical to `PipelineErrors`.
- [ ] **Step 4: Run** `go test ./internal/platform/httpx/ ./internal/catalog/` and `go test -count=1 -tags=integration ./internal/catalog/` — Expected: PASS with no catalog test edited.
- [ ] **Step 5: Run** `make swagger` and `git diff --stat api/openapi` — Expected: empty.
- [ ] **Step 6: Commit** `refactor(httpx): shared command binding and pipeline error rows`.

### Task 4: Inventory, tables, store, features and staff adopt the binding

**Files:**
- Modify: `internal/inventory/http.go`, `internal/inventory/http_stock.go`, `internal/inventory/errors.go:107-111`, `internal/inventory/dto.go`; `internal/tables/http.go`, `internal/tables/errors.go:60-65`; `internal/store/http.go`; `internal/platform/features/http.go`; `internal/staff/http.go` (and the DTO files holding each command)
- Test: `internal/staff/*_integration_test.go` (route test file), `internal/inventory/http_integration_test.go`

**Interfaces:**
- Consumes: Task 3's `httpx` API.

- [ ] **Step 1: Write the failing tests.** Staff route test `TestStaffInvalidBodyIsBadRequest`: `POST /staff` with body `{"request_id": 1}` → 400 code `BAD_REQUEST`. Inventory route test `TestInventoryCorruptStoredResult`: claim a request id, overwrite its stored `response_body` with `"{"`, replay → 500 code `INVALID_STORED_RESULT`. (The staff test passes today and guards the change; the inventory test fails today with `INTERNAL_ERROR`.)
- [ ] **Step 2: Run** them — Expected: staff PASS, inventory FAIL.
- [ ] **Step 3: Implement.** Every handler of the shape "actor, path UUIDs, JSON body with `request_id`, call, send" uses `BindCommand` + `SendCommand`; reads with only an actor use `SendRead`; other shapes (query-parameter reads, multipart) keep their code. Add `IdempotencyKey()` to each command DTO used. `BindCommand` does not run `c.Validate`; staff's handlers call `c.Validate(&body)` right after it and wrap a failure in `response.ErrInvalid`, exactly as `bindAndValidate` does today (then delete `bindAndValidate`). Delete each slice's pipeline rows only where identical to `PipelineErrors` (inventory, tables, store, features: all four or three of them; staff keeps its own Vietnamese rows; inventory and store keep their `response.ErrInvalid` → `INVALID_INPUT` row).
- [ ] **Step 4: Run** `go test ./internal/... && make test-integration-fast` — Expected: PASS, no pre-existing test edited.
- [ ] **Step 5: Commit** `refactor: inventory, tables, store, features and staff handlers on httpx binding`.

### Task 5: Shift, preparation and sales adopt the binding

**Files:**
- Modify: `internal/shift/http.go`, `internal/shift/errors.go:181-186`; `internal/preparation/http.go`, `internal/preparation/errors.go:86-124` (merge `handlerErrors` into `httpErrors`); `internal/sales/http.go`, `internal/sales/errors.go:238-246`; their DTO files
- Test: `internal/sales` route tests

- [ ] **Step 1: Write the test** `TestSalesForbiddenKeepsNotAuthorized` (sales route test): a Barista calls a `sales.operate` command → 403 `NOT_AUTHORIZED` message `not authorized`; an unauthenticated call → 401 `NOT_AUTHORIZED`. Run it — Expected: PASS today (guard).
- [ ] **Step 2: Implement** as in Task 4. Sales and preparation keep their `NOT_AUTHORIZED` rows (slice rows win). Preparation's `response.ErrUnauthorized` row joins its single mapper ahead of the pipeline rows. Shift deletes its four identical rows; sales and preparation delete only `REQUEST_CONFLICT` and `INVALID_STORED_RESULT` where identical.
- [ ] **Step 3: Run** `go test ./internal/... && make test-integration-fast && make swagger && git diff --stat api/openapi` — Expected: PASS, empty diff.
- [ ] **Step 4: Commit** `refactor: shift, preparation and sales handlers on httpx binding`.

### Task 6: `runCommand` and retry-stable request ids in `web/src/lib/command.ts`; inventory adopts them

**Files:**
- Modify: `web/src/lib/command.ts`, `web/src/features/inventory/api/use-inventory.ts:230-260`, inventory dialogs that call `requestIdFor` (`receipt-dialog.tsx`, `void-dialog.tsx`, `batch-production-dialog.tsx`, `adjustment-dialog.tsx`)
- Delete: `web/src/features/inventory/lib/request-id.ts` (move `attemptClock` to `inventory/lib/` beside its user if still needed) and its test after moving the cases
- Test: `web/src/lib/command.test.ts`

**Interfaces:**
- Produces:
  - `type CommandResult<T> = { ok: true; value: T } | { ok: false; code: string; message: string; error: unknown }`
  - `interface RunCommandOptions { invalidate?: () => Promise<unknown>; invalidateOn?: "always" | "success"; messages?: Record<string, string>; onFeatureDisabled?: () => void; schedule?: (fn: () => void, ms: number) => void }`
  - `function runCommand<T>(send: () => Promise<T>, options?: RunCommandOptions): Promise<CommandResult<T>>`
  - `function createRetryableRequestId(mint?: () => string): { idFor(payload: unknown): string; reset(): void }`
  - `function useRetryableRequestId(): ReturnType<typeof createRetryableRequestId>`
  - `code` is the `ApiError` code or `"UNKNOWN"`; `message` = `messages[code] ?? ERROR_MESSAGES[code] ?? error message ?? "Đã xảy ra lỗi"`.

- [ ] **Step 1: Write the failing tests** in `command.test.ts`:
  - `runCommand` success: `{ ok: true, value }`, success chirp played (mock `@/lib/sound`), `invalidate` called once.
  - mapped error: `send` rejects `new ApiError(409, "REQUEST_CONFLICT", "x")` → `{ ok: false, code: "REQUEST_CONFLICT", message: ERROR_MESSAGES.REQUEST_CONFLICT }`, `error` is the identical rejection (`toBe`).
  - override: `messages: { INVALID_QUANTITY: "m" }` → `message: "m"`.
  - `invalidateOn: "success"` and a rejection → `invalidate` not called.
  - feature disabled: `ApiError(403, "FEATURE_DISABLED", …)` → `invalidate` not called; `schedule` called once with `FEATURE_DISABLED_NOTICE_MS`; running the scheduled fn calls `onFeatureDisabled`.
  - `createRetryableRequestId`: same payload twice → same id; changed payload → new id; after `reset()` the same payload → new id (use a counter `mint`).
- [ ] **Step 2: Run** `cd web && bun test src/lib/command.test.ts` — Expected: FAIL, missing exports.
- [ ] **Step 3: Implement** in `command.ts`. Inventory: `runInventoryCommand` becomes `runCommand(send, { invalidate: () => client.invalidateQueries({ predicate: isInventoryQuery }), messages: INVENTORY_MESSAGES, onFeatureDisabled: () => void client.invalidateQueries({ queryKey: getGetFeaturesQueryKey() }) })` where `INVENTORY_MESSAGES` is the override table now in `inventory/lib/errors.ts`; `InventoryResult<T>` becomes an alias of `CommandResult<T>` (callers read `ok`, `value`, `message` only). Dialogs replace `requestIdFor` state with `useRetryableRequestId().idFor(payload)`.
- [ ] **Step 4: Run** `bun test && bunx tsc -b && bun run lint` — Expected: PASS; inventory tests unchanged except the moved `request-id` cases.
- [ ] **Step 5: Commit** `refactor(web): runCommand and retry-stable request ids in lib/command`.

### Task 7: Shift, tables, store, staff, kds and POS dialogs adopt `lib/command`

**Files:**
- Modify: `web/src/features/shift/components/{cash-count-dialog,cash-movement-dialog,close-shift-dialog,open-shift-dashboard,open-shift-dialog,qr-observation-dialog}.tsx`; `web/src/features/shift/lib/` (new pure payload builders, one per dialog, e.g. `cashCountCommand(counts): { counted_cash_vnd: number }`); `web/src/features/tables/components/{open-table-dialog,table-name-dialog,tables-view}.tsx`; `web/src/features/pos/components/change-tables-dialog.tsx`; `web/src/features/store/components/store-profile-view.tsx`; `web/src/features/staff/api/use-staff.ts:37-63`; `web/src/features/kds/api/use-preparation-actions.ts:70-80`
- Test: `web/src/features/shift/components/shift-components.test.ts` (or a new `shift/lib/*.test.ts`)

**Interfaces:**
- Consumes: Task 6's `runCommand`, `useRetryableRequestId`.

- [ ] **Step 1: Write the failing test** `shift retry reuses the request id`: with `createRetryableRequestId(counterMint)`, `idFor(cashCountCommand(counts))` twice for the same `counts` → same id; after changing one denomination → new id. Repeat for the cash-movement payload builder.
- [ ] **Step 2: Run** it — Expected: FAIL, payload builders missing.
- [ ] **Step 3: Implement.** Each shift dialog sends `{ request_id: ids.idFor(payload), ...payload }` and calls `ids.reset()` after success; tables, POS change-tables and store replace their `useRef(newRequestId())` and manual resets with `useRetryableRequestId` (keep each dialog's existing "fresh id after a specific error" rule by calling `reset()` in the same place). Staff's `run` keeps its PIN prompt and `{ status: "cancelled" }`, and sends through `runCommand`, mapping `ok:false` to `{ status: "failed", error }` with `error` converted by its existing `toApiError`. KDS's `run` uses `runCommand(mutate, { invalidate: invalidateQueue, invalidateOn: "success" })` and rethrows `result.error` on failure.
- [ ] **Step 4: Run** `bun test && bunx tsc -b && bun run lint` — Expected: PASS; `use-preparation-actions.test.ts` unchanged (it asserts no invalidation on failure and `toBe(rejection)`).
- [ ] **Step 5: Commit** `fix(web): shift dialogs keep their request id across retries; dialogs share lib/command`.

### Task 8: POS money-path id rules as pure per-hook modules

**Files:**
- Create: `web/src/features/pos/lib/checkout-ids.ts`, `web/src/features/pos/lib/dine-in-ids.ts`, and their `.test.ts`
- Modify: `web/src/features/pos/api/use-checkout.ts:225-430`, `web/src/features/pos/api/use-dine-in.ts:115-290`

**Interfaces:**
- Consumes: `PayRequestState`, `nextPayRequestId` from `pos/lib/pay-request-id.ts`.
- Produces (all pure; `mint: () => string` is passed in; each returns the new state, and the `*Id` ones also the id to send):
  - `checkout-ids.ts`: `CheckoutIds = { commit: string | null; submit: string | null; pay: PayRequestState }`, `EMPTY_CHECKOUT_IDS`, `openPayment(ids, mint)`, `payId(ids, method, mint) → { ids, id }`, `submitId(ids, mint) → { ids, id }`, `submitDone(ids)`, `finishPayment(ids)`, `nextCustomer()`, `sessionChanged(ids)`.
  - `dine-in-ids.ts`: `DineInIds = { commit: string | null; submit: string | null; pay: PayRequestState & { checkId: string | null } }`, `EMPTY_DINE_IN_IDS`, `commitId(ids, mint) → { ids, id }`, `commitDone(ids)`, `submitId(ids, mint) → { ids, id }`, `submitDone(ids)`, `sendFailed(ids, kind: "draft" | "done" | "retry")`, `payForCheck(ids, checkId: string | null, mint)`, `payId(ids, method, mint) → { ids, id }`, `sessionChanged()`.

- [ ] **Step 1: Write the failing tests**, one case per rule, with a counter `mint`:
  - checkout: `openPayment` mints a commit id once and keeps it on a second call; `payId("CASH")` twice → same id, then `payId("MANUAL_QR")` → new id; `submitId` keeps its id until `submitDone`; `finishPayment` clears `commit` and `pay`, keeps `submit`; `nextCustomer()` equals `EMPTY_CHECKOUT_IDS`; `sessionChanged` clears only `submit`.
  - dine-in: `commitId` then `commitDone` → `commit` null; `sendFailed(..., "draft")` clears `commit`, `"retry"` keeps it; `submitId` keeps until `submitDone`; `payForCheck(ids, "c1")` on empty mints and records `checkId: "c1"`; again with `"c1"` keeps the id; with `"c2"` mints a new id and sets `method: null`; `payId` follows `nextPayRequestId`; `sessionChanged()` equals `EMPTY_DINE_IN_IDS`.
- [ ] **Step 2: Run** `bun test src/features/pos/lib/` — Expected: FAIL, modules missing.
- [ ] **Step 3: Implement** both modules; then each hook replaces its id refs with one `useRef(EMPTY_…)` and calls these functions at the exact places it mutates ids today (dine-in's `refuseIfStale` uses `payForCheck` when the Check differs). Delete both local `payRequestIdFor` closures.
- [ ] **Step 4: Run** `bun test && bunx tsc -b && bun run lint` — Expected: PASS; `use-checkout.test.ts` and `use-dine-in.test.ts` unchanged.
- [ ] **Step 5: Commit** `refactor(pos): money-path request id rules as pure per-hook modules`.

### Task 9: `inventory_stock_movements` view behind the four ledger queries

**Files:**
- Create: `internal/platform/database/migrations/000023_create_inventory_stock_movements_view.sql`
- Modify: `sql/queries/inventory.sql:292-467`; regenerated `internal/platform/database/sqlc/*`
- Test: `internal/inventory/stockreads_integration_test.go`, `internal/inventory/stock_integration_test.go` (existing, must pass unchanged)

**Interfaces:**
- Produces: view `inventory_stock_movements(ingredient_id uuid, at timestamptz, kind text, ref_id uuid, quantity numeric, voided boolean, manual boolean, detail text, actor_id uuid NULL)`. Kinds and their sources, filters and `detail` exactly as today's queries: `RECEIPT` (receipt lines; `voided = r.voided_at IS NOT NULL`; detail `coalesce(void_reason, note, '')`), `PRODUCTION_OUT` (production lines, `-stock_quantity`; detail `coalesce(void_reason, produced ingredient name, '')`), `PRODUCTION_IN` (`yield_stock_quantity`; detail `coalesce(void_reason, batches::text, '')`), `ADJUSTMENT_DELTA` (`stock_delta`, `voided = false`), `ADJUSTMENT_SET` (`target_stock_quantity`, `voided = false`), `SALE` (consumption lines, `-quantity`, `voided = c.status <> 'ACTIVE'`, `manual = false`, detail `''`, actor null). `manual` is true for every kind but `SALE`.

- [ ] **Step 1: Capture the baseline plan.** With dev data loaded (`make dev-seed` plus a few receipts and sales), run `EXPLAIN (ANALYZE, BUFFERS)` of `InventoryStockAsOf` for all ingredient ids at `now()`; save the output to the PR description notes.
- [ ] **Step 2: Write the migration** (same file conventions as `000022`) creating the view.
- [ ] **Step 3: Rewrite the queries over the view**, keeping every result column, type and `ORDER BY`: `InventoryStockAsOf` (`moves` = view where `NOT voided AND kind <> 'ADJUSTMENT_SET'` with the existing id and time filters; `sets` = view where `kind = 'ADJUSTMENT_SET'`); `InventoryListStockEntries` (view where `kind <> 'SALE'`, join `staff_identities` on `actor_id`); `InventoryListDailyConsumption` (view where `kind = 'SALE' AND NOT voided`); `InventoryLastMovementAt` (view where `NOT voided`).
- [ ] **Step 4: Run** `make sqlc && go build ./...` — Expected: the generated `Row` structs for the four queries keep their field names and types (`git diff internal/platform/database/sqlc` shows only query-text changes).
- [ ] **Step 5: Run** `go test -count=1 -tags=integration ./internal/inventory/` — Expected: PASS, no test edited.
- [ ] **Step 6: Run** the Step 1 `EXPLAIN` again — Expected: the per-table index scans are still used and execution time is within the same order; if a branch turns into a sequential scan, push the `ingredient_id` filter by keeping `sqlc.arg(ingredient_ids)` predicates in the outer query (Postgres pushes them through `UNION ALL`) and re-check.
- [ ] **Step 7: Commit** `refactor(inventory): one view lists the Stock Ledger movement sources`.

### Task 10: Pin the SQL balance to the Go running balance

**Files:**
- Create: `internal/inventory/ledger_pin_integration_test.go`

**Interfaces:**
- Consumes: `LoadStock(ctx, q, ids, until)` (`stockload.go:32`), the stock-card read that calls `buildStockCard` (`stockreads.go:200-366`), the inventory env helpers in `env_integration_test.go`.

- [ ] **Step 1: Write the test** `TestStockBalanceMatchesStockCard`: one ingredient with, over four local (UTC+7) days: day 1 receipt 10 and a voided receipt 5; day 2 a sale of 2, a production out of 1, a voided production; day 3 a SET to 6 at 10:00, a sale of 1 at exactly the SET instant, a sale of 1 after it, a DELTA +2; day 4 a production in of 3 and a sale of 0.5. For each local midnight from day 2 to day 5: `LoadStock(midnight)` equals the closing running balance of the stock card for `[day 1 start, midnight)`, both through `Round3`.
- [ ] **Step 2: Run** `go test -count=1 -tags=integration ./internal/inventory/ -run TestStockBalanceMatchesStockCard` — Expected: PASS. **If it fails at a day boundary, stop this task:** record the failing midnight and both values in the PR description as a stock-card defect, do not change `buildStockCard` or the SQL, and skip to Task 11.
- [ ] **Step 3: Add `TestLastMovementIgnoresVoided`** (Review Focus 5): an ingredient whose newest rows are a voided receipt, a voided production and a cancelled Consumption Record, preceded by a SET → `InventoryLastMovementAt` returns the SET instant. Run — Expected: PASS.
- [ ] **Step 4: Commit** `test(inventory): pin the SQL stock balance to the stock card running balance`.

### Task 11: Shared test fixtures

**Files:**
- Create: `internal/testdb/fixtures/fixtures.go` (build tag `integration`, like the env files)
- Modify: `internal/inventory/env_integration_test.go:28`, `internal/platform/features/features_integration_test.go:23`, `internal/preparation/env_integration_test.go:121,162`, `internal/sales/testmain_integration_test.go:165,214`, `internal/store/store_integration_test.go:20`

**Interfaces:**
- Produces: `func Actor(t testing.TB, q *sqlc.Queries, roles ...string) command.Actor` (creates an enabled Staff Identity with the roles and an active Staff Access Session); `func OpenShift(t testing.TB, q *sqlc.Queries, openedBy uuid.UUID) uuid.UUID`. Raw SQL through `sqlc.Queries` only; imports no slice package.

- [ ] **Step 1: Diff the five `seedActor` and two `seedOpenShift` bodies.** Whatever they all do goes in the fixture; anything only one slice needs stays in a thin local wrapper that calls the fixture. If the menu seeders in sales and preparation are not identical, leave them.
- [ ] **Step 2: Implement** the fixtures and switch the callers (the slice-local `seedActor(t, q, roles)` signatures may stay as wrappers to avoid touching every test).
- [ ] **Step 3: Run** `make test-integration-fast` — Expected: PASS with the same test count as before (`go test -tags=integration -count=1 ./... -json | grep -c '"Action":"pass","Test"'` before and after).
- [ ] **Step 4: Commit** `test: shared actor and open-shift fixtures`.

### Task 12: Final verification and pull request

- [ ] **Step 1: Run** `make check && make test-integration`, then from `web/`: `bun test && bunx tsc -b && bun run lint && bun run build`. Expected: all PASS.
- [ ] **Step 2: Run** `make swagger && (cd web && bun run codegen) && git status --porcelain api web/src/api` — Expected: empty.
- [ ] **Step 3: Update** `docs/backlog/` or `ROADMAP.md` only if a line there names a refactor this branch did; mark the spec `Status: delivered`.
- [ ] **Step 4: Push and open one pull request** against `master`, listing per task the commit, the accepted behaviour changes from Global Constraints, the Task 9 `EXPLAIN` before/after, and the Task 10 outcome.
