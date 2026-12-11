# Architecture deepening: six refactors from the 2026-12-11 review

**Status:** delivered (2026-12-11)
**Source:** architecture review of 2026-12-11 (hot spots: `internal/inventory`, `internal/sales`,
`internal/catalog`, `internal/platform/command`, `web/src/features/{inventory,pos,shift,tables}`).
The operator chose to do all six.

## Why

Each refactor turns a rule that is copied across slices or features into one deep module
with one interface. Two of the copies have already drifted in ways that matter: the catalog
Manager PIN gate is weaker than the staff and preparation copies, and the shift dialogs mint a
fresh `request_id` on every click, so a retry after a lost response records twice. The rest
cut repeated code and make rules testable in one place.

## Goals

1. One Manager PIN gate, in `internal/platform/command`, used by staff, preparation and catalog.
2. One HTTP command binding in `internal/platform/httpx`, plus one set of pipeline error rules
   that every slice's mapper inherits.
3. One web module in `web/src/lib/command` that runs a command and keeps its `request_id` stable
   across retries.
4. The POS money path's request-id rules (Commit, Submit, Payment) pinned by tests in both the
   takeaway and the dine-in hook, and the one verbatim copy between them shared.
5. The Stock Ledger's movement sources listed once, in a Postgres view, and an integration test
   that pins the SQL stock balance to the Go running balance.
6. Shared raw-SQL test fixtures for the actor, open Sales Shift and menu seeds.

## Non-goals

- No change to any HTTP route, request body, response body, status code or error code. The one
  intended behaviour change is goal 1's stricter catalog gate (see below), and goal 3's fix of
  the shift retry.
- No change to the per-slice `command.Policy` values, denial event types, or catalog's own
  idempotency table (ADR-070).
- No composite backend commands (ADR-062, ADR-065). No cross-slice Go imports (ADR-012).
- No server state in Zustand (ADR-053).
- No generalisation of the catalog plan runner (ADR-062): nothing else needs it yet.
- No rewrite of the takeaway or dine-in flows, and no unification of their request-id rules:
  the rules differ on purpose (see goal 4).

## Anti-goals

- A refactor that changes an error code or message the web or a test depends on.
- A shared helper that forces sales and preparation to give up their `NOT_AUTHORIZED` collapse
  (it hides which authorization condition failed; see `internal/sales/errors.go`).
- A Manager PIN that ends up in a fingerprint, audit row, log line or error message.
- Any loss of the stock read performance the current SQL has.

## Constraints

- ADR-048: authority is reloaded inside the transaction; Manager-only actions re-check the
  `MANAGER` role and a fresh PIN; a wrong PIN is a recorded security denial.
- ADR-070: each slice keeps its own Policy and denial event; staff's gate takes the
  enabled-Manager advisory lock before locking identity rows.
- ADR-018: sales error codes are keyed by condition.
- One branch, one commit per plan task, one pull request at the end (operator's standing preference).
  Order: 1, 2, 3, 4, 5, 6.

## Approaches

| Goal | Considered | Chosen | Why |
| --- | --- | --- | --- |
| 1 | Gate in `command`; or a shared `auth` helper each slice wraps | Gate in `command` | `command` already owns the gate seam (`MutationSpec.Gate`) and already imports `auth`. |
| 2 | Move catalog's helpers to `httpx`; or code-generate handlers | Move to `httpx` | Catalog's helpers already work; generation adds tooling for ~40 handlers. |
| 3 | One `lib/command` module; or fix only the shift dialogs | One module | The bug comes from each feature re-deriving the retry rule; fixing one copy leaves the rest. |
| 4 | A: share the verbatim copy and pin each hook's id rules with tests; B: one pure id module per hook; C: drop the goal | **A, as A1 (operator's pick)**: A's tests need the rules in pure functions, since the web has no hook test harness; adding one (A2) was declined | The builder check found the two hooks' id rules differ on purpose: takeaway keeps the commit id until payment finishes, dine-in clears it on success; dine-in ties the payment id to a Check. A failed commit rolls back its idempotency claim, so takeaway's reuse is safe. Unifying would change the money path and fix nothing; B adds modules with little shared. |
| 5 | A: all ledger math in Go; **B: SQL view + pinning test**; C: pinning test only | **B (operator's pick)** | One list of movement sources, no read-performance cost. A would load every movement since the last SET on the Điều chỉnh write path. |
| 6 | Shared raw-SQL fixtures; or leave as is | Shared fixtures | Speculative: payoff is in test code only. Do it last; drop it if it fights the slices' differing actor types. |

## Design

### 1. Manager PIN gate in `command`

- Add `command.ManagerPINGate(pin, requiredCapability string) Gate` and
  `command.ErrInvalidManagerPIN`. Its body is today's `staff.verifyCurrentManagerPIN`: lock the
  identity row and role rows `FOR UPDATE`, run bcrypt before any decision, then require enabled,
  `MANAGER` role, the capability (when non-empty), and the PIN. Failures wrap
  `command.ErrForbidden` or `command.ErrInvalidManagerPIN`; the PIN is never in an error.
- `ErrInvalidManagerPIN` counts as a security denial by default in `Policy.IsSecurityDenial`,
  so slices no longer have to list it in `SecurityDenials`.
- Each slice keeps its own exported sentinel name as an alias, so its mapper and tests are
  untouched: `var ErrInvalidManagerPIN = command.ErrInvalidManagerPIN` (catalog keeps its
  spelling `ErrInvalidManagerPin`).
- staff: `managerPINGate` becomes "take `EnabledManagerInvariantLockID`, then
  `command.ManagerPINGate(pin, CapAdminister)`". `staff/gate.go`'s copy of the check is deleted.
- preparation: `verifyCurrentManagerPIN` is deleted; its gate calls `command.ManagerPINGate`.
- catalog: `verifyManagerPIN` is deleted; its gate calls `command.ManagerPINGate(pin,
  CapChangePrice)`. **Behaviour change:** catalog now locks the actor's rows, spends bcrypt
  before deciding, and re-checks enabled and `MANAGER`. No user-visible effect today, since only
  Manager holds `catalog.change_price`.
- Messages: one shared sentinel cannot keep both of today's texts ("invalid manager pin" in
  staff, "manager PIN verification failed" in preparation), so the recorded denial reasons in
  `audit_events` change wording; that is accepted (internal text, no test or client reads it).
  Catalog's `INVALID_MANAGER_PIN` row sends `err.Error()` today; it gains a fixed message equal to
  today's text ("invalid manager pin: manager PIN verification failed") so the client sees no
  change. Catalog's `FORBIDDEN` row already forwards pipeline reasons such as a missing
  capability; the gate's "identity disabled" and "manager role required" reasons now reach it the
  same way, which is accepted (same code, same status).
- The gate is tested once in `internal/platform/command/pipeline_integration_test.go`: wrong PIN
  is a recorded denial without the PIN; rotated PIN denies a replay; removed role or capability
  denies a replay; rows stay locked for the transaction. The slice tests that probe the same
  conditions (`preparation/executor_integration_test.go`) stay as regression tests.
- Executors that become pure pass-throughs after this (`shift/executor.go`,
  `tables/executor.go`) are not removed in this goal; that is the builder's call if a pass-through
  is left with no callers' benefit.

### 2. HTTP command binding in `httpx`

- Move catalog's `bindCommand`, `sendCommand` and `sendRead` to `httpx` as exported generics
  that take the slice's error mapper:
  - `httpx.CommandBody` interface: `IdempotencyKey() uuid.UUID`.
  - `httpx.BindCommand[B CommandBody](c, params...) (command.Actor, []uuid.UUID, B, error)`,
    keeping today's fixed order: actor, path ids, body, request id.
  - `httpx.SendCommand(c, mapErr, actor, handle, cmd)` and `httpx.SendRead(c, mapErr, handle)`.
- `httpx.PipelineErrors` is a `response.ErrorMapper` with the rows every slice repeats today:
  `command.ErrRequestConflict` → 409 `REQUEST_CONFLICT`, `command.ErrForbidden` → 403 `FORBIDDEN`,
  `command.ErrUnauthorized` → 401 `UNAUTHORIZED`, `command.ErrInvalidStoredResult` → 500
  `INVALID_STORED_RESULT`. Messages and codes are copied from the current majority rows; where a
  slice's current row differs, the slice keeps its own row.
- `response.ErrInvalid` is **not** a shared row: staff relies on `response.Error`'s fallback
  (`BAD_REQUEST`) while the other slices map it to `INVALID_INPUT`, so each slice keeps whatever
  it does today.
- `httpx.SendError(c, err, mapErr)` applies the slice mapper first and `PipelineErrors` second,
  so a slice row always wins. Sales and preparation keep their `NOT_AUTHORIZED` rows; staff keeps
  its Vietnamese messages; preparation's separate `handlerErrors` merges into its one mapper.
- Each slice deletes the pipeline rows it duplicated *only when* the shared row produces the
  identical status, code and message. Any slice whose current row differs keeps it.
- **Accepted code change (planner's call):** staff, store, features and inventory have no
  `INVALID_STORED_RESULT` row, so a corrupted stored result answers 500 `INTERNAL_ERROR` today and
  will answer 500 `INVALID_STORED_RESULT`. The web already has a message for that code
  ("Yêu cầu trước đó gặp lỗi. Vui lòng thử lại."), so the cashier sees a better message. It is
  the only error-code change in goal 2.
- Every handler whose shape is "actor, path ids, JSON body with request id, call, send" moves to
  `BindCommand`/`SendCommand`; reads to `SendRead`. Handlers with other shapes (multipart image
  upload, query-parameter reads, `auth` sign-in) stay hand-written. Command DTOs gain a one-line
  exported `IdempotencyKey()` method.
- Tests: one table-driven test in `httpx` asserts every pipeline sentinel's mapping and that a
  slice row overrides it; one test pins the bind order. Each slice's existing route tests must
  pass unchanged; they are the guard that no code or message moved.

### 3. `web/src/lib/command`

- `runCommand<T>(send, options) → Promise<CommandResult<T>>` where
  `CommandResult<T> = { ok: true; value: T } | { ok: false; code: string; message: string; error: unknown }`.
  `error` is the original rejection, unconverted, so a wrapper can rethrow the identical object.
  It plays the success or error sound, maps the error to a message (feature override table
  first, then `ERROR_MESSAGES`), runs `options.invalidate` after the attempt (or after success
  only, with `invalidateOn: "success"`, which kds needs: its test asserts no invalidation on
  failure and a rethrow of the identical rejection), and on
  `FEATURE_DISABLED` skips the invalidate and schedules the features refetch after
  `FEATURE_DISABLED_NOTICE_MS` (today's `runInventoryCommand` behaviour, moved here).
- `createRetryableRequestId(mint?)` → `{ idFor(payload): string; reset(): void }`, a pure
  object (today's `requestIdFor` with its state inside): the same payload reuses the last id, a
  changed payload gets a fresh one. `useRetryableRequestId()` only keeps one instance per mounted
  component (`useState(() => createRetryableRequestId())`), because the id must outlive one call.
  The web has no DOM or `renderHook` test harness, and the repo's convention is to test pure
  functions, so the tests target `createRetryableRequestId`.
- Callers migrated: inventory (`runInventoryCommand` and `request-id.ts` move into
  `lib/command`; inventory keeps only its message overrides), shift dialogs (fixes the retry
  bug), tables dialogs (replaces the hand-rolled `useRef` + reset), store profile, staff
  (`run` keeps its Manager PIN prompt and `cancelled` status, built on `runCommand`), kds
  (`run` built on `runCommand`; callers that expect a throw get the error rethrown by the kds
  wrapper). POS `use-pos.ts` hooks adopt `idFor`; the checkout and dine-in id rules are goal 4.
- Catalog's `runPlan` is untouched (it has its own per-step id rules, ADR-062).
- Tests: `runCommand` with a fake `send` (success, mapped error, override, feature-disabled,
  invalidate called or skipped); `createRetryableRequestId` (same payload same id, changed
  payload new id, `reset`); the shift dialogs build their command payload through one pure
  function per dialog so a test can prove a retry of the same input resends the same
  `request_id`.

### 4. POS money-path request ids

The web has no `renderHook` harness and the repo tests pure functions, so the operator chose to
move each hook's id decisions into pure functions (option A1) rather than add
`@testing-library/react` and `happy-dom`. No rule changes.

- `pos/lib/checkout-ids.ts` (takeaway) holds `{ commit, submit, pay: PayRequestState }` and the
  transitions `use-checkout.ts` makes today: opening the payment dialog keeps or mints the commit
  id; the payment id comes from `nextPayRequestId` (same method keeps it, a new method replaces
  it); the submit id is kept until a submit succeeds (or the server says it is already done);
  `finishPayment` clears commit and pay; `nextCustomer` clears all three; a session change clears
  only submit.
- `pos/lib/dine-in-ids.ts` (dine-in) holds `{ commit, submit, pay: PayRequestState & { checkId } }`
  and the transitions `use-dine-in.ts` makes today: a commit id is minted per send and cleared on
  success and on a draft-class failure (`classifySendFailure` → `"draft"`); the submit id is kept
  until success; opening the dialog or a stale-snapshot refusal for a different Check mints a
  fresh payment id and forgets the method, the same Check keeps or mints it; a session change
  clears every id.
- Each hook replaces its id refs (`commitRequestIdRef`, `submitRequestIdRef`, `payRequestIdRef`,
  `payMethodRef`, and dine-in's `payRequestCheckIdRef`) with one ref holding that state. The two
  identical `payRequestIdFor` closures disappear into the modules. Flow logic, refetch timing and
  `paymentSnapshotRef` stay in the hooks.
- Tests: table-driven over each module's transitions, one case per rule above. The existing hook
  tests pass unchanged.

### 5. Stock Ledger: one list of movement sources

- A migration adds the view `inventory_stock_movements` with one row per movement:
  `ingredient_id, at, kind, ref_id, quantity, voided, manual, detail, actor_id`.
  Kinds: `RECEIPT`, `PRODUCTION_IN`, `PRODUCTION_OUT`, `ADJUSTMENT_DELTA`, `ADJUSTMENT_SET`,
  `SALE`. `quantity` is signed, except for `ADJUSTMENT_SET` where it is the target quantity
  (today's `InventoryListStockEntries` contract). `manual` is false only for `SALE`. `voided`
  is true for a voided Receipt or Production and for a non-`ACTIVE` Consumption Record.
  `detail` and `actor_id` carry what `InventoryListStockEntries` shows today; `SALE` rows
  carry an empty detail and a null actor.
- `InventoryStockAsOf`, `InventoryListStockEntries`, `InventoryListDailyConsumption` and
  `InventoryLastMovementAt` read from the view instead of spelling the sources out. Their
  result columns and ordering do not change, so the Go code above them does not change.
- Performance: the view is a `UNION ALL` of the same branches, so Postgres pushes the
  `ingredient_id` and time filters into each branch. The builder checks `EXPLAIN` for
  `InventoryStockAsOf` over the all-ingredient read before and after, and the plan must still
  use the per-table indexes.
- The pinning test (integration, `internal/inventory`): a fixture ledger per ingredient
  covering a SET, deltas, receipts, a voided receipt, productions in and out, a voided
  production, sales before and after a SET, and a sale at exactly a SET instant. At local-day
  boundaries, `LoadStock(instant)` must equal the closing running balance of the card built over
  `[from, instant)`, compared after `Round3`. Day boundaries are where both are exactly defined:
  `StockCard` takes Closing from `LoadStock` because the card places a day's sales at the end of
  their segment (see `stockreads.go:313-316` and the INV-2 plan), so mid-day instants are out of
  scope. This pins the baseline rule that lives in both SQL and Go.
- If the test finds a disagreement at a day boundary, that is a stock-card bug, not part of this
  refactor: the builder stops goal 5 at that point, records the failing case, and reports it
  rather than changing visible balances.
- A sixth movement kind then means: one view branch, one `Entry*` constant, and a fixture row
  in the pinning test.

### 6. Shared test fixtures

- `internal/testdb/fixtures` (test-only helpers, raw SQL through `sqlc.Queries`, no slice
  imports): `Actor(t, q, roles...) command.Actor`, `OpenShift(t, q, openedBy) uuid.UUID`, and the
  menu seed the sales and preparation envs share.
- The five `seedActor` copies (inventory, features, preparation, sales, store) and the two
  `seedOpenShift` copies call it. A slice whose helper returns a slice-local alias type
  (`sales.Actor`, `preparation.Actor`) works unchanged, since those are aliases of
  `command.Actor`.
- If a copy differs in what it seeds (for example extra rows only one slice needs), that slice
  keeps a thin local wrapper.

## Left to the builder

- Exact names of helpers and files, within the shapes above.
- Whether to delete the pass-through executors in shift and tables after goal 1.
- Which handlers in each slice fit the `BindCommand` shape.
- The view's column types and the migration number.

## Acceptance

- `make` targets for Go unit and integration tests, `golangci-lint`, web `vitest`, `tsc` and
  `eslint` all pass.
- No route test or web test changes its expected codes, statuses or messages, except tests added
  for the shift retry fix and the catalog gate.
- Swagger and the generated web client do not change (no DTO shape change; the new
  `IdempotencyKey()` methods are not serialized).
