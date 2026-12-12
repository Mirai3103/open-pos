# BA-5 Service Session Operations Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Let staff merge two dine-in Service Sessions into one bill ("Gộp bàn"), cancel a takeaway or empty a dine-in round in one tap ("Hủy đơn" / "Hủy bàn"), and withdraw a stuck unsubmitted round from a Session that already has an Order.

**Architecture:** Three new commands in `internal/sales` on the existing `ExecuteMutation` pipeline: Withdraw Round reuses Phase 08's withdrawal code, Clear Order Draft deletes the editable draft's items, and Merge Service Sessions reparents the absorbed Session's drafts, Orders and Checks onto the survivor, folds the open Checks, moves Tables, and records a `session_merges` row (spec approach 1). The web adds buttons and dialogs to the POS only; Hủy đơn on takeaway reuses the existing Abandon command.

**Tech Stack:** Go 1.x, Echo, PostgreSQL, sqlc, swag; React, TanStack Query, Orval, bun test.

**Spec:** `docs/superpowers/specs/2026-12-12-ba-5-service-session-operations-design.md`

## Global Constraints

- Every mutation runs through `ExecuteMutation` with a `request_id`, requires `CapSalesOperate`, and writes its Audit Event in the same transaction (ADR-048). None needs Manager Approval.
- Money is whole VND `int64`. A merge must leave the survivor's open-Check charge equal to the exact sum of both open charges. Use `AddCharge` for every addition.
- Never edit a Payment, Committed Item, price, Refund, or a Charge Adjustment's amount. The only rewritten columns are `service_session_id` on `order_drafts`, `orders` and `checks`; `check_id` on `charge_allocations` and on `LIVE_CHECK` `charge_adjustments` of a folded Check; and `checks.state`/`charge_vnd`/`merged_into_check_id` through the existing `MarkCheckMerged`.
- Error codes, all HTTP 409: `NOTHING_TO_WITHDRAW`, `SESSION_MERGE_SAME_SESSION`, `SESSION_MERGE_DINE_IN_ONLY`, `SESSION_MERGE_DRAFT_PENDING`, `SESSION_MERGE_ROUND_UNSUBMITTED`, `SESSION_MERGE_RECOVERY_PENDING`, `SESSION_MERGE_OPEN_CHECK_PAID`. The existing codes are `SERVICE_SESSION_NOT_FOUND`, `SERVICE_SESSION_ALREADY_CLOSED`, `OPEN_SALES_SHIFT_REQUIRED` and `EDITABLE_DRAFT_NOT_FOUND`. The spec's "SERVICE_SESSION_CLOSED" means the existing `SERVICE_SESSION_ALREADY_CLOSED`.
- Audit event types: `ROUND_WITHDRAWN`, `ORDER_DRAFT_CLEARED`, `SERVICE_SESSION_MERGED`.
- Vietnamese UI copy, verbatim from the spec: "Hủy đơn #007?" (with the real Service Number), "Xóa các món đang soạn?", "Hủy bàn 4? Bàn sẽ được trả trống." (with the real table label), "Bỏ đợt chưa gửi bếp", "Bàn 4 đã gộp vào Bàn 3", "Gộp Bàn 4 vào bàn nào?", the confirm line "Gộp **Bàn 4** (1 đợt · 60.000đ) vào **Bàn 3** (2 đợt · 185.000đ)?", and `SESSION_MERGE_DRAFT_PENDING` → "Gửi bếp hoặc xóa món đang soạn ở bàn này trước".
- One branch, one pull request, one commit per task. No `Co-Authored-By` trailer in any commit.
- Go integration tests use the `integration` build tag and need `make docker-up`. Run them with `make test-integration-fast` or `go test -count=1 -tags=integration ./internal/sales/ -run <Name>`.

## Review Focus

1. **A merge racing a Payment, Commit or Cancellation on either Session** must end in a whole merge or a clean refusal or retry (40P01), never half. Pinned in Task 4: `TestSessionMergeAgainstConcurrentPayment` and `...ConcurrentCommit`.
2. **Two Sessions sharing a Table** (a Table may carry several Sessions): merging must not assign the Table twice to the survivor. Pinned in Task 3: `TestSessionMergeSharedTableIsHeldOnce`.
3. **The survivor has no open Check** because its bill is already settled, and the guests order more after joining. The absorbed open Check must stay the one open Check, and collection must work. Pinned in Task 3: `TestSessionMergeIntoSettledSurvivorKeepsAbsorbedCheckOpen`.
4. **A POS tab still showing Bàn 4 after another terminal merged it** must follow the Session to Bàn 3, not drop it or keep sending commands to a dead Session. Pinned in Task 6: the `nextSessionPointer` tests.
5. **A dine-in round withdrawn while a new draft is already open**, or withdrawn twice. A replay returns the same result; a new request answers `NOTHING_TO_WITHDRAW`. Pinned in Task 1: `TestWithdrawRoundReplayAndSecondRequest`.

---

## File map

| File | Responsibility |
| --- | --- |
| `internal/platform/database/migrations/000024_add_session_merge.sql` | `MERGED` Session state, `merged_into_service_session_id`, `session_merges` table (Task 3) |
| `sql/queries/sales.sql` | new queries per task; `FindBlockingDraft` and `GetServiceSession` change |
| `internal/sales/checkout_recovery.go` | extract the shared withdrawal body (Task 1) |
| `internal/sales/round_withdrawal.go` | Withdraw Round handler (Task 1) |
| `internal/sales/draft_clear.go` | Clear Order Draft handler (Task 2) |
| `internal/sales/session_merge.go` | Merge Service Sessions handler, preconditions, effects (Task 3) |
| `internal/sales/closure.go` | withdrawn allocations are not unsubmitted (Task 1) |
| `internal/sales/{domain,errors,dto,http,routes,projection}.go` | constants, sentinels, DTOs, routes, projection field |
| `internal/sales/*_integration_test.go` | one test file per command, plus `session_merge_concurrency_integration_test.go` |
| `CONTEXT.md`, `spec/decisions.md` | Session Merge term, ADR-071, ADR-072 |
| `api/openapi/*`, `web/src/api/generated/**` | regenerated (Task 5) |
| `web/src/lib/error-messages.ts` | Vietnamese text for the new codes (Task 5) |
| `web/src/features/pos/lib/session-actions.ts` | pure rules: which cancel button shows, merge candidates, pointer following (Task 6) |
| `web/src/features/pos/api/use-session-actions.ts` | mutation hooks for abandon, clear, withdraw, merge (Task 6) |
| `web/src/features/pos/components/{draft-panel,check-panel-actions,dine-in-panel,dine-in-actions,dine-in-header}.tsx` | buttons (Tasks 7, 8) |
| `web/src/features/pos/components/confirm-action-dialog.tsx` | one shared confirm dialog (Task 7) |
| `web/src/features/pos/components/withdraw-round-dialog.tsx` | reason picker (Task 8) |
| `web/src/features/pos/components/merge-session-dialog.tsx` | Gộp bàn dialog (Task 9) |
| `ROADMAP.md`, `docs/backlog/backend-alignment.md` | BA-5 delivered (Task 10) |

---

### Task 1: Withdraw Round, and the two rule changes it needs

**Files:**
- Modify: `internal/sales/checkout_recovery.go`, `internal/sales/closure.go`, `internal/sales/domain.go`, `internal/sales/errors.go`, `internal/sales/http.go`, `internal/sales/routes.go`, `internal/sales/routes_test.go`, `sql/queries/sales.sql`, `spec/decisions.md`
- Create: `internal/sales/round_withdrawal.go`, `internal/sales/round_withdrawal_integration_test.go`
- Test: `internal/sales/closure_test.go`

**Interfaces:**
- Produces: `NewWithdrawRoundHandler(*Runner) *WithdrawRoundHandler`, `Handle(ctx, Actor, CheckoutRecoveryCommand) (int, ServiceSessionResponse, error)`; `OpWithdrawRound = "sales.withdraw_round"`; `EventRoundWithdrawn = "ROUND_WITHDRAWN"`; `ErrNothingToWithdraw` mapped to `NOTHING_TO_WITHDRAW`; route `POST /sales/service-sessions/:id/withdraw-round`; `Slices.WithdrawRound`.
- Produces (internal, reused by nothing else yet): `withdrawDraftCharges(ctx, q, actor, target awaitingSubmissionTarget, occurredAt time.Time) (chargeWithdrawal, error)`. It holds steps 2 to 4 of `applyCancelAwaitingSubmission`: insert adjustments, lower each Check, mark the draft `CANCELLED`.

- [ ] **Step 1: Write the failing tests** in `round_withdrawal_integration_test.go`, on `newRecoveryEnv`. Add a helper `stuckRound(t) (session, checkID)`: `commitDineInDraft(t, 1)` (Coffee ×2 = 50,000), `Submit`, `TryStartNewDraft`, `AddDraftItem(TeaID)`, `Commit`. The Check charge is 70,000 and round 2 is unsent. Also add `withdrawRound(t, sessionID, requestID)` mirroring `cancelWithRequestID`.
  - `TestWithdrawRoundUnpaid`: status 200; the Check is still `OPEN` with `ChargeVND == 50000`; the Tea allocation has `Withdrawn == true`; one `WITHDRAWAL` adjustment; `RequireDraftState` sees a `CANCELLED` draft; `countAuditEvents(EventRoundWithdrawn) == 1`. Then `TryStartNewDraft` succeeds, and `payCash(check, 50000, 50000)`, `FulfillAll`, `Close` succeed.
  - `TestWithdrawRoundPaid`: pay 70,000 before withdrawing. After: the Check is `SETTLED` with `PendingRefundVND == 20000`.
  - `TestWithdrawRoundRefusals`: a Session with no Order (`commitDineInDraft` only) gives `ErrNothingToWithdraw`; a Session with an Order and nothing unsent gives `ErrNothingToWithdraw`; a closed Session gives `ErrServiceSessionClosed`.
  - `TestWithdrawRoundReplayAndSecondRequest`: the same request id returns the same projection with still one audit event; a new request id gives `ErrNothingToWithdraw`.
  - In `closure_test.go`, `TestClosureIgnoresWithdrawnAllocations`: a projection whose only unsubmitted allocation has `Withdrawn: true` gives `AllWorkSubmitted == true`.
  - In `TestRouteRegistration`, add `"POST /api/v1/sales/service-sessions/:id/withdraw-round": true`.

- [ ] **Step 2: Run them and confirm they fail.** Run `go test -count=1 -tags=integration ./internal/sales/ -run 'WithdrawRound|ClosureIgnoresWithdrawn|RouteRegistration'`. Expected: build failure on `NewWithdrawRoundHandler`.

- [ ] **Step 3: Implement.**
  - Extract `withdrawDraftCharges` from `applyCancelAwaitingSubmission`, which then calls it. Its behaviour must stay the same, so the existing Phase 08 tests must still pass.
  - `WithdrawRoundHandler`: validate with `ValidateCheckoutRecoveryCommand`, fingerprint `checkoutRecoveryFingerprint`, op `OpWithdrawRound`.
  - Locking: `lockOpenShiftForRecovery`, then `q.LockServiceSessionForSubmission` (`ACTIVE`, else `ErrServiceSessionClosed`), then `q.SessionHasOrder`. Without an Order, return `ErrNothingToWithdraw`. Then `q.LockSubmittableDraft` (no row → `ErrNothingToWithdraw`), `q.LockSessionChecksForRecovery`, and `withdrawDraftCharges`.
  - Audit details have the same shape as `AWAITING_SUBMISSION_CANCELLED`, under `EventRoundWithdrawn`.
  - HTTP: `handleWithdrawRound` through `handleCheckoutRecovery`, with a swag comment like `handleCancelAwaitingSubmission`.
  - `FindBlockingDraft` in `sales.sql`: change `state IN ('EDITABLE','CANCELLED')` to `state = 'EDITABLE' OR (state = 'CANCELLED' AND NOT EXISTS (SELECT 1 FROM orders o2 WHERE o2.service_session_id = order_drafts.service_session_id))`. Update its comment to cite ADR-072, then `make sqlc`.
  - `closure.go`: count an allocation as unsubmitted only when `!allocation.Submitted && !allocation.Withdrawn`.
  - Append ADR-072 to `spec/decisions.md`: "A withdrawn round blocks new rounds only in an orderless Session". Context: the BA-5 stuck round. Decision: the two rule changes above. Consequences: it narrows ADR-066's blocking consequence.

- [ ] **Step 4: Run the tests and confirm they pass.** Run the same command plus `-run 'CancelAwaiting|Abandon|Closure'`. Expected: PASS, with the Phase 08 tests still green.

- [ ] **Step 5: Commit.** `git commit -m "feat(sales): withdraw a stuck round from a Session with an Order (BA-5)"`

---

### Task 2: Clear Order Draft

**Files:**
- Create: `internal/sales/draft_clear.go`, `internal/sales/draft_clear_integration_test.go`
- Modify: `internal/sales/{domain,dto,http,routes,routes_test}.go`, `sql/queries/sales.sql`

**Interfaces:**
- Produces: `ClearOrderDraftCommand{RequestID uuid.UUID json:"request_id"; ServiceSessionID uuid.UUID json:"-"}` with an `IdempotencyKey()` method like `CheckoutRecoveryCommand`'s; `NewClearOrderDraftHandler(*Runner) *ClearOrderDraftHandler` with `Handle(ctx, Actor, ClearOrderDraftCommand) (int, ServiceSessionResponse, error)`; `OpClearOrderDraft = "sales.clear_order_draft"`; `EventOrderDraftCleared = "ORDER_DRAFT_CLEARED"`; route `POST /sales/service-sessions/:id/draft/clear`; `Slices.ClearDraft`; query `DeleteOrderDraftItems(ctx, orderDraftID) ([]uuid.UUID, error)` (`DELETE ... WHERE order_draft_id = $1 RETURNING id`; option rows cascade).

- [ ] **Step 1: Write the failing tests** in `draft_clear_integration_test.go`, on `newSalesEnv`:
  - `TestClearOrderDraftEmptiesTheRound`: a dine-in Session with a submitted Order, then `TryStartNewDraft` and two items added. Clearing returns 200; `Draft` is not nil, `Draft.State == "EDITABLE"` and `len(Draft.Items) == 0`; `len(Orders) == 1` is unchanged; `countAuditEvents(EventOrderDraftCleared) == 1` and its details carry `removed_draft_item_ids` of length 2 and `removed_item_count: 2`.
  - `TestClearOrderDraftEmptyIsNoOp`: clearing an already empty draft with a new request id returns 200 and still writes 1 audit event.
  - `TestClearOrderDraftWithoutEditableDraft`: a takeaway after `Commit` gives `ErrEditableDraftNotFound`.
  - Route registration line `"POST /api/v1/sales/service-sessions/:id/draft/clear": true`.

- [ ] **Step 2: Run and confirm failure.** Run `go test -count=1 -tags=integration ./internal/sales/ -run 'ClearOrderDraft|RouteRegistration'`. Expected: build failure.

- [ ] **Step 3: Implement.** In the handler body, call `lockEditableDraft`, then `DeleteOrderDraftItems`, then `LoadServiceSession`. When no rows were deleted, return `AuditRecord{}`: `command.ExecuteMutation` writes no audit for an empty `EventType` (`internal/platform/command/mutation.go:213`). Add the HTTP handler with `httpx.BindCommand[ClearOrderDraftCommand](c, "id")` and a swag comment. Run `make sqlc`.

- [ ] **Step 4: Run and confirm pass.** Same command. Expected: PASS.

- [ ] **Step 5: Commit.** `git commit -m "feat(sales): clear an Order Draft in one action (BA-5)"`

---

### Task 3: Merge Service Sessions

**Files:**
- Create: `internal/platform/database/migrations/000024_add_session_merge.sql`, `internal/sales/session_merge.go`, `internal/sales/session_merge_integration_test.go`
- Modify: `sql/queries/sales.sql`, `internal/sales/{domain,errors,dto,http,routes,routes_test,projection}.go`, `internal/sales/testmain_integration_test.go` (add `session_merges` to `truncateSalesTables`)

**Interfaces:**
- Produces: `StateMerged = "MERGED"`; `MergeServiceSessionsCommand{RequestID uuid.UUID json:"request_id"; ServiceSessionID uuid.UUID json:"-"; IntoServiceSessionID uuid.UUID json:"into_service_session_id"}` with `IdempotencyKey()`; `NewMergeServiceSessionsHandler(*Runner) *MergeServiceSessionsHandler` with `Handle(ctx, Actor, MergeServiceSessionsCommand) (int, ServiceSessionResponse, error)`, which returns the **survivor's** projection; `OpMergeServiceSessions = "sales.merge_service_sessions"`; `EventServiceSessionMerged = "SERVICE_SESSION_MERGED"`; route `POST /sales/service-sessions/:id/merge`; `Slices.MergeSessions`; `ServiceSessionResponse.MergedIntoServiceSessionID *uuid.UUID json:"merged_into_service_session_id"`.
- Sentinels (Global Constraints codes): `ErrSessionMergeSameSession`, `ErrSessionMergeDineInOnly`, `ErrSessionMergeDraftPending`, `ErrSessionMergeRoundUnsubmitted`, `ErrSessionMergeRecoveryPending`, `ErrSessionMergeOpenCheckPaid`.

**Migration `000024`** (rerunnable, in the style of `000017`):
- `service_sessions` gains `merged_into_service_session_id UUID REFERENCES service_sessions(id) ON DELETE RESTRICT`.
- `service_session_state_valid` becomes `state IN ('ACTIVE','CLOSED','ABANDONED','MERGED')`.
- New constraint `service_session_merge_link_valid CHECK ((state = 'MERGED') = (merged_into_service_session_id IS NOT NULL))`.
- `session_merges`:
  - `id`;
  - `absorbed_service_session_id`, UNIQUE;
  - `surviving_service_session_id`;
  - `absorbed_service_number TEXT`;
  - `sales_shift_id`, `actor_staff_identity_id`, `staff_access_session_id`;
  - `occurred_at`;
  - `moved_order_draft_ids UUID[]`, `moved_order_ids UUID[]`, `moved_check_ids UUID[]`, `folded_check_ids UUID[]`, all `NOT NULL`;
  - `CHECK (absorbed_service_session_id <> surviving_service_session_id)`.

  Foreign keys are `ON DELETE RESTRICT`. Add `COMMENT ON TABLE` naming the owner `internal/sales` (BA-5).

**New queries** (names fixed for later tasks):
- `LockServiceSessionsForMerge(ids []uuid.UUID)` → `id, service_number, service_mode, state, sales_shift_id`, `ORDER BY id FOR UPDATE`.
- `ListSessionDraftFacts(sessionID)` → `id, state, item_count, has_order`, one row per draft.
- `ReparentSessionDrafts(from, to) RETURNING id`, `ReparentSessionOrders(from, to) RETURNING id`, `ReparentSessionChecks(from, to) RETURNING id`.
- `DeleteEmptyOrderDraft(id)`.
- `RepointLiveChargeAdjustments(fromCheckID, toCheckID)`, for `scope = 'LIVE_CHECK'` only.
- `MarkServiceSessionMerged(id, into)`.
- `InsertSessionMerge(...) RETURNING id`.
- `GetServiceSession` also returns `merged_into_service_session_id`.

Reuse: `lockOpenShiftForRecovery`, `LockSessionChecksForRecovery`, `CountPaymentsForChecks`, `LockCurrentOpenCheck`, `ListCheckAllocationQuantities`, `MoveAllocationsToCheck`, `SetCheckCharge`, `MarkCheckMerged`, `LockCurrentTableAssignments`, `releaseTableAssignments`, `nextAssignmentSequence`, `assignTables`, `writeAssignmentAudits`, `LoadServiceSession`.

- [ ] **Step 1: Write the failing tests** in `session_merge_integration_test.go`. Add a helper `orderedDineIn(t, tableID, itemID)`: `StartDineIn`, `AddDraftItem`, `Commit`, `Submit`. The fixture is Bàn 1 (`env.TableID`) as survivor B with Coffee (25,000), and a second table `seedTable(t, env.DB, "Bàn 2")` as absorbed A with Tea (20,000). Add `mergeSessions(t, absorbedID, intoID, requestID)` mirroring `mergeChecks`.
  - `TestSessionMergeMovesEverything`:
    - The response is B's. It has exactly 1 `OPEN` Check with `ChargeVND == 45000` holding both allocations, and A's former Check is in B's `Checks` as `MERGED` with `ChargeVND == 0` and `merged_into_check_id` set to B's open Check.
    - `len(Orders) == 2`; `len(PreparationUnits) == 2`; the Table names are `["Bàn 1","Bàn 2"]`.
    - `GetSessionOK(A)` has `State == "MERGED"` and `MergedIntoServiceSessionID == B`.
    - Counts: `count(*) FROM session_merges == 1`; `countAuditEvents(EventServiceSessionMerged) == 1`; `TABLE_ASSIGNMENT_RELEASED` and `TABLE_ASSIGNMENT_CREATED` each rose by 1.
    - Then `payCash(openCheck, 45000, 45000)`, `FulfillAll(B)` and `Close(B)` succeed with one Completed Sale; `TryClose(A)` gives `ErrServiceSessionClosed`.
  - `TestSessionMergeFoldsACancelledItem`: absorbed A orders Tea ×2, then cancels one unit through `preparation.NewCancelUnitsHandler(...)` exactly as `completed_sale_integration_test.go:108` does. After the merge, B's open Check `ChargeVND == 25000 + 20000` (A's net charge); the `CANCELLATION` adjustment's `check_id` is B's open Check (direct SQL); no row in `charge_adjustments` still points at a `MERGED` Check.
  - `TestSessionMergeKeepsASettledCheck`: A pays its 20,000 in full first (Check `SETTLED`). After the merge, that Check is in B's projection, still `SETTLED`, with its 1 Payment; B's open Check is unchanged at 25,000.
  - `TestSessionMergeIntoSettledSurvivorKeepsAbsorbedCheckOpen`: B pays 25,000 first. After the merge, the only `OPEN` Check is A's former Check, now under B, at 20,000.
  - `TestSessionMergeSharedTableIsHeldOnce`: A opens on Bàn 1 and Bàn 2 (`SetSessionTables`). After the merge, B holds Bàn 1 and Bàn 2 once each: `count(*) FROM table_assignments WHERE service_session_id = B AND released_at IS NULL == 2`.
  - `TestSessionMergeRejections`, table-driven. Each case is the spec §4.2 rule and its sentinel:
    - same id → `ErrSessionMergeSameSession`;
    - takeaway on either side → `ErrSessionMergeDineInOnly`;
    - A has a draft item → `ErrSessionMergeDraftPending`;
    - A has a committed unsent round → `ErrSessionMergeRoundUnsubmitted`;
    - A is orderless and paid-unsubmitted (`commitDineInDraft` then pay) → `ErrSessionMergeRecoveryPending`;
    - B is the same on the survivor side → `ErrSessionMergeRecoveryPending`;
    - A's open Check has a Payment (partial `payCash(…, 10000, 10000)`) → `ErrSessionMergeOpenCheckPaid`;
    - A is closed → `ErrServiceSessionClosed`;
    - an unknown id → `ErrServiceSessionNotFound`.

    Each rejection leaves both projections unchanged.
  - `TestSessionMergeAllowsAWithdrawnRound`: A has an Order and a round withdrawn with Task 1's command. The merge succeeds, and the `CANCELLED` draft is now under B.
  - `TestSessionMergeReplay`: the same request id returns the same response with 1 `session_merges` row; a new request id against A gives `ErrServiceSessionClosed`.
  - Route registration line `"POST /api/v1/sales/service-sessions/:id/merge": true`.

- [ ] **Step 2: Run and confirm failure.** Run `go test -count=1 -tags=integration ./internal/sales/ -run 'SessionMerge|RouteRegistration'`. Expected: build failure.

- [ ] **Step 3: Write the migration and queries, then run `make sqlc`.**

- [ ] **Step 4: Implement `session_merge.go`.** The order inside the mutation body is fixed, because it is the lock order (spec §4.5):
  1. Reject identical ids before the transaction (`ErrSessionMergeSameSession`).
  2. `lockOpenShiftForRecovery`, then `LockServiceSessionsForMerge([A,B])`. Missing → `ErrServiceSessionNotFound`; not `ACTIVE` → `ErrServiceSessionClosed`; not `DINE_IN` → `ErrSessionMergeDineInOnly`; `sales_shift_id` ≠ the open Shift → `ErrOpenShiftRequired`.
  3. `ListSessionDraftFacts` for both. For A: an `EDITABLE` draft with `item_count > 0` → `ErrSessionMergeDraftPending`; a `COMMITTED` draft with `!has_order` → `ErrSessionMergeRoundUnsubmitted`.
  4. `LockSessionChecksForRecovery(A)`, then `(B)`, and `LoadServiceSession` for both. Either Session whose `Orders` is empty and which has `AwaitingSubmission` or a `CANCELLED` draft → `ErrSessionMergeRecoveryPending`. `CountPaymentsForChecks` over the `OPEN` Check ids of both > 0 → `ErrSessionMergeOpenCheckPaid`.
  5. Delete A's empty `EDITABLE` draft if any, then reparent drafts, Orders and Checks A→B.
  6. Fold. The target is `LockCurrentOpenCheck(B)`, taken before reparenting so that it is B's own. If B had none, the target is A's most recent `OPEN` Check. For every other absorbed `OPEN` Check: move all its allocations with `MoveAllocationsToCheck`, `RepointLiveChargeAdjustments`, raise the target with `AddCharge` and `SetCheckCharge`, then `MarkCheckMerged`.
  7. Tables: release A's current assignments with `releaseTableAssignments`, then assign to B those Table ids B does not already hold, through `nextAssignmentSequence`, `assignTables` and `writeAssignmentAudits(EventTableAssignmentCreated)`. Skip `lockAndValidateTables`; the spec says availability is not rechecked.
  8. `MarkServiceSessionMerged(A, B)` and `InsertSessionMerge`.
  9. Return `LoadServiceSession(B)` and the `SERVICE_SESSION_MERGED` audit, whose details are listed in spec §4.3 item 7.

  Also: `projection.go` fills `MergedIntoServiceSessionID`; the HTTP handler uses `httpx.BindCommand[MergeServiceSessionsCommand](c, "id")` and carries a swag comment.

- [ ] **Step 5: Run and confirm pass.** Run the Step 2 command plus `-run 'Abandon|Close|ListActive'`. Expected: PASS.

- [ ] **Step 6: Commit.** `git commit -m "feat(sales): merge two dine-in Service Sessions (BA-5)"`

---

### Task 4: Merge under concurrency, and the decision record

**Files:**
- Create: `internal/sales/session_merge_concurrency_integration_test.go`
- Modify: `CONTEXT.md`, `spec/decisions.md`

**Interfaces:**
- Consumes: Task 3's handler and helpers. Follow the goroutine-and-barrier pattern of `TestAbandonAgainstConcurrentCommit` in `checkout_recovery_integration_test.go`.

- [ ] **Step 1: Write the tests.**
  - `TestSessionMergeAgainstConcurrentPayment`: merge A→B races `payCash(B's open Check, 25000, 25000)`. Each side either succeeds or fails with a 40P01 or a domain conflict. Always, afterwards: `SUM(charge_vnd)` over the non-`MERGED` Checks of both Sessions == 45000; `count(*) FROM session_merges` ∈ {0,1}; at most one Check of both Sessions is `OPEN`. If the merge landed, every Check is under B; if it did not, A's Checks are still under A.
  - `TestSessionMergeAgainstConcurrentCommit`: A has a draft item and a `Commit` on A races the merge. Afterwards, exactly one of two outcomes holds: the merge was refused with `ErrSessionMergeDraftPending` or `ErrSessionMergeRoundUnsubmitted` and the commit landed under A, or the commit failed with `ErrServiceSessionClosed` and the merge landed.
  - `TestSessionMergeAgainstConcurrentCancellation`: a Cancellation of A's queued unit races the merge. Afterwards, no `charge_adjustments` row points at a `MERGED` Check, and B's open charge equals the sum of the remaining live allocations.

- [ ] **Step 2: Run them.** Run `go test -count=1 -race -tags=integration ./internal/sales/ -run 'SessionMergeAgainst' -count=5`. Expected: PASS on every repeat. If a run deadlocks without a 40P01, fix the lock order in Task 3's file, not the test.

- [ ] **Step 3: Record the decision.**
  - Add **Session Merge** to `CONTEXT.md` with the spec §3 text, and amend **Service Session**.
  - Append ADR-071 to `spec/decisions.md`, "Session Merge reparents the absorbed Session's work". It covers approach 1 and its trade-off, adjustments following their allocations, one open Check after a merge, no undo, the Preparation Unit Service Number left unchanged, and the lock order with its 40P01 contract.

- [ ] **Step 4: Run the whole sales package.** Run `go test -count=1 -tags=integration ./internal/sales/ ./internal/preparation/ ./internal/shift/ ./internal/tables/`. Expected: PASS.

- [ ] **Step 5: Commit.** `git commit -m "test(sales): Session Merge under concurrency; ADR-071 and Session Merge term"`

---

### Task 5: Regenerate the API, and the error messages

**Files:**
- Modify: `api/openapi/*` (generated), `web/src/api/generated/**` (generated), `web/src/lib/error-messages.ts`
- Test: `web/src/lib/error-messages.test.ts` (create if absent)

- [ ] **Step 1: Regenerate.** Run `make swagger`, then `cd web && bun run codegen`. Expected: the generated client gains `usePostSalesServiceSessionsIdWithdrawRound`, `usePostSalesServiceSessionsIdDraftClear` and `usePostSalesServiceSessionsIdMerge`, and `SalesServiceSessionResponse.merged_into_service_session_id`. Use the exact generated names from here on.

- [ ] **Step 2: Write the failing test.** `error-messages.test.ts` asserts that every one of the seven new codes in Global Constraints has an entry in `ERROR_MESSAGES`, and that `SESSION_MERGE_DRAFT_PENDING` maps to "Gửi bếp hoặc xóa món đang soạn ở bàn này trước".

- [ ] **Step 3: Add the messages.**
  - `NOTHING_TO_WITHDRAW`: "Không có đợt món nào đang chờ gửi bếp để bỏ."
  - `SESSION_MERGE_SAME_SESSION`: "Không thể gộp một bàn vào chính nó."
  - `SESSION_MERGE_DINE_IN_ONLY`: "Chỉ gộp được các bàn khách ngồi tại chỗ."
  - `SESSION_MERGE_ROUND_UNSUBMITTED`: "Bàn này còn đợt món chưa gửi bếp. Gửi bếp hoặc bỏ đợt đó trước."
  - `SESSION_MERGE_RECOVERY_PENDING`: "Một trong hai bàn đang chờ hoàn tiền hoặc chờ gửi bếp. Xử lý xong rồi gộp."
  - `SESSION_MERGE_OPEN_CHECK_PAID`: "Hóa đơn đang mở đã có thanh toán, không gộp được. Báo quản lý."

- [ ] **Step 4: Run.** Run `cd web && bun test src/lib/error-messages.test.ts && bunx tsc -b`. Expected: PASS, with no type errors.

- [ ] **Step 5: Commit.** `git commit -m "chore: regenerate API client for BA-5; Vietnamese messages for its codes"`

---

### Task 6: Web rules and hooks

**Files:**
- Create: `web/src/features/pos/lib/session-actions.ts`, `web/src/features/pos/lib/session-actions.test.ts`, `web/src/features/pos/api/use-session-actions.ts`
- Modify: `web/src/features/pos/lib/phase.ts` (`hasUnsubmittedWork` skips `withdrawn`), `web/src/features/pos/api/use-pos-session.ts`

**Interfaces:**
- Produces, all pure, in `session-actions.ts`:
  - `type CancelAction = "abandon-takeaway" | "clear-draft" | "abandon-table" | null`.
  - `cancelActionFor(session, surface: "draft" | "check" | "dine-in-panel"): CancelAction`. On `"draft"`, takeaway gives `abandon-takeaway` and dine-in gives `clear-draft` when the editable draft has items. On `"check"`, a takeaway gives `abandon-takeaway` when it `canAbandon`. On `"dine-in-panel"`, dine-in gives `abandon-table` when it `canAbandon`.
  - `canAbandon(session): boolean`: no Orders, and every live Check has `pending_refund_vnd == 0` and `total_applied_vnd == 0`. Use the projection fields the generated model has; match Abandon's server rule "valid Payments equal completed Refunds".
  - `canWithdrawRound(session, sendError: string | null): boolean`: dine-in, `orders.length > 0`, `hasUnsubmittedWork(session)`, and `sendError !== null`.
  - `interface MergeCandidate { sessionId: string; tableLabel: string; rounds: number; openTotalVnd: number }`, and `mergeCandidates(self, active: SalesServiceSessionResponse[]): MergeCandidate[]`: other `ACTIVE` dine-in Sessions, where `rounds` is `orders.length` and `openTotalVnd` sums the `OPEN` live Checks' `balance_vnd`.
  - `mergeConfirmLine(from: MergeCandidate, into: MergeCandidate): string` returns exactly `Gộp ${from.tableLabel} (${from.rounds} đợt · ${formatVND(from.openTotalVnd)}) vào ${into.tableLabel} (${into.rounds} đợt · ${formatVND(into.openTotalVnd)})?`.
  - `nextSessionPointer(session, isError): { action: "keep" } | { action: "drop" } | { action: "follow"; sessionId: string }`.
- Produces in `use-session-actions.ts`: `useSessionActions(sessionId)` returning `{ abandon(reason: "CUSTOMER_REQUEST" | "CUSTOMER_LEFT"), clearDraft(), withdrawRound(reason: string, note?: string), merge(intoSessionId: string), isPending }`. Each uses a retryable request id the way `use-close-session.ts` does, writes the returned projection into `getGetSalesServiceSessionsIdQueryKey(...)`, and invalidates `getGetSalesServiceSessionsQueryKey()` and the tables overview key.

- [ ] **Step 1: Write the failing tests** in `session-actions.test.ts`, with fixtures built like those in `dine-in.test.ts`:
  - `cancelActionFor` covers each row of spec §5, including: a dine-in draft with no items gives `null`; a takeaway holding a payment on `"check"` gives `null`; a dine-in with an Order on `"dine-in-panel"` gives `null`.
  - `canWithdrawRound`: false without a send error, and false with no Orders.
  - `mergeCandidates` excludes self, takeaway Sessions and non-`ACTIVE` ones.
  - `mergeConfirmLine` for Bàn 4 (1 đợt, 60.000) into Bàn 3 (2 đợt, 185.000) equals the Global Constraints line, without the `**`, formatted through `formatVND`.
  - `nextSessionPointer`: `MERGED` with an into-id gives follow to that id; `ABANDONED` gives drop; `CLOSED` and `ACTIVE` give keep; an error gives drop.
  - `hasUnsubmittedWork` is false when the only unsubmitted allocation is `withdrawn`.

- [ ] **Step 2: Run and confirm failure.** Run `cd web && bun test src/features/pos/lib`. Expected: FAIL, module not found.

- [ ] **Step 3: Implement** `session-actions.ts` and the `phase.ts` change. In `use-pos-session.ts`, replace the `shouldDropSessionPointer` use with `nextSessionPointer`. On `follow`, call `switchSession(sessionId)` and hand the caller a one-shot message, "Bàn 4 đã gộp vào Bàn 3", built from the absorbed Session's `sessionTableLabel` and the new Session's label once loaded. Keep `shouldDropSessionPointer` exported if other code imports it, delegating to `nextSessionPointer`. Then write `use-session-actions.ts`.

- [ ] **Step 4: Run.** Run `cd web && bun test src/features/pos && bunx tsc -b`. Expected: PASS.

- [ ] **Step 5: Commit.** `git commit -m "feat(web): rules and hooks for BA-5 session actions"`

---

### Task 7: Hủy đơn and Hủy bàn buttons

**Files:**
- Create: `web/src/features/pos/components/confirm-action-dialog.tsx`, with its `.test.tsx`
- Modify: `draft-panel.tsx` (+ test), `check-panel-actions.tsx` (+ test), `dine-in-panel.tsx`, `dine-in-actions.tsx` (+ test), `pos-order-panel.tsx`, `pos-view.tsx`

**Interfaces:**
- Consumes: `cancelActionFor`, `useSessionActions`.
- Produces: `ConfirmActionDialog({ open, title, confirmLabel, isPending, onConfirm, onClose })`, built on `@/components/ui/dialog` like the existing dialogs. `DraftPanel`, `CheckPanelActions` and `DineInActions` each gain `onCancelAction?: () => void` and `cancelAction: CancelAction`. `pos-view.tsx` owns the confirm state and calls the hook.

- [ ] **Step 1: Write the failing tests** (SSR `renderToString`, as in `draft-panel.test.tsx`):
  - `DraftPanel` with `cancelAction="abandon-takeaway"` renders an enabled "Hủy đơn" button; with `null` it renders it disabled.
  - `CheckPanelActions` with `"abandon-takeaway"` renders "Hủy đơn".
  - `DineInActions` with `"abandon-table"` renders "Hủy bàn"; with `null` it does not render it.
  - `ConfirmActionDialog` renders its title text when open.

- [ ] **Step 2: Run and confirm failure.** Run `cd web && bun test src/features/pos/components`. Expected: FAIL.

- [ ] **Step 3: Implement.**
  - The confirm titles are "Hủy đơn #{service_number}?", "Xóa các món đang soạn?", and "Hủy {sessionTableLabel}? Bàn sẽ được trả trống." (the spec's "Hủy bàn 4?" written with the label).
  - On confirm, `abandon-takeaway` calls `abandon("CUSTOMER_REQUEST")` from the draft and `abandon("CUSTOMER_LEFT")` from the check panel, then `clearSession()`. `clear-draft` calls `clearDraft()`. `abandon-table` calls `abandon("CUSTOMER_REQUEST")`, then `leaveToFloor()`.
  - Errors go to `setErrorMessage(messageForError(err))`.
  - Remove the "Disabled until BA-5" comment and the old disabled title.

- [ ] **Step 4: Run.** Run `cd web && bun test src/features/pos && bunx tsc -b && bun run lint`. Expected: PASS.

- [ ] **Step 5: Commit.** `git commit -m "feat(web): Hủy đơn and Hủy bàn on the POS (BA-5)"`

---

### Task 8: Bỏ đợt chưa gửi bếp

**Files:**
- Create: `web/src/features/pos/components/withdraw-round-dialog.tsx`, with its `.test.tsx`
- Modify: `dine-in-panel.tsx`, `pos-order-panel.tsx`, `pos-view.tsx`

**Interfaces:**
- Consumes: `canWithdrawRound`, `useSessionActions().withdrawRound`.
- Produces: `WithdrawRoundDialog({ open, isPaid, isPending, onConfirm(reason, note), onClose })`.
  - Reasons with labels: `SYSTEM_FAILURE` "Lỗi gửi bếp" (preselected), `CUSTOMER_REQUEST` "Khách yêu cầu", `CUSTOMER_LEFT` "Khách đã rời đi", `OTHER` "Khác".
  - `OTHER` requires a note of at most 200 characters before confirm enables.
  - When `isPaid`, show "Đợt này đã thu tiền. Sau khi bỏ, cần hoàn tiền cho khách."

- [ ] **Step 1: Write the failing tests.**
  - The dialog renders all four labels, the paid warning only when `isPaid`, and a disabled confirm when `OTHER` is chosen with an empty note. Test the enable rule as a pure exported `canConfirmWithdraw(reason, note)`.
  - `DineInPanel` renders "Bỏ đợt chưa gửi bếp" next to the send-error alert when given `canWithdraw: true`.

- [ ] **Step 2: Run and confirm failure.** Run `cd web && bun test src/features/pos/components`. Expected: FAIL.

- [ ] **Step 3: Implement**, passing `canWithdrawRound(session, dineIn.sendError)` down. `isPaid` is true when any live Check holding the unsent allocations has `total_applied_vnd > 0`.

- [ ] **Step 4: Run.** Run `cd web && bun test src/features/pos && bunx tsc -b`. Expected: PASS.

- [ ] **Step 5: Commit.** `git commit -m "feat(web): withdraw a stuck round from the dine-in panel (BA-5)"`

---

### Task 9: Gộp bàn dialog

**Files:**
- Create: `web/src/features/pos/components/merge-session-dialog.tsx`, with its `.test.tsx`
- Modify: `dine-in-header.tsx` (+ test if one exists), `dine-in-panel.tsx`, `pos-order-panel.tsx`, `pos-view.tsx`

**Interfaces:**
- Consumes: `mergeCandidates`, `mergeConfirmLine`, `useActiveSessions(true)` from `use-pos.ts`, `useSessionActions().merge`.
- Produces: `MergeSessionDialog({ session, candidates, isPending, onMerge(intoId), onClose })`. It shows the title "Gộp {tableLabel} vào bàn nào?", one button per candidate labelled `{tableLabel} · {rounds} đợt · {formatVND(openTotalVnd)}`, then on selection the `mergeConfirmLine` text and "Xác nhận gộp". With no candidates it shows "Không có bàn nào khác đang phục vụ". `DineInHeader` gains `onMerge: () => void` and a "Gộp bàn" button beside "Đổi bàn".

- [ ] **Step 1: Write the failing tests.**
  - The dialog with two candidates renders both labels; with one selected it renders the confirm line; with none it renders the empty text.
  - The header renders "Gộp bàn".

- [ ] **Step 2: Run and confirm failure.** Run `cd web && bun test src/features/pos/components`. Expected: FAIL.

- [ ] **Step 3: Implement.**
  - After a successful merge, `switchSession(intoId)` so the POS shows the survivor, and close the dialog. The merge response is the survivor's projection; write it into the query cache.
  - On error, `setErrorMessage(messageForError(err))` and keep the dialog open.
  - Add `mergeSessions.isOpen` to the `usePosHotkeys` `blocked` list, as `changeTables.isOpen` is.

- [ ] **Step 4: Run.** Run `cd web && bun test && bunx tsc -b && bun run lint`. Expected: PASS.

- [ ] **Step 5: Commit.** `git commit -m "feat(web): Gộp bàn from the dine-in header (BA-5)"`

---

### Task 10: Docs and full verification

**Files:**
- Modify: `ROADMAP.md`, `docs/backlog/backend-alignment.md`

- [ ] **Step 1: Update docs.**
  - In `backend-alignment.md`, change the status line to "BA-1, BA-2, BA-5 and BA-6 done; BA-3 deferred; BA-4 ready-for-design". Add a "BA-5 done (UAT pending)" paragraph that links the spec and records that Tách món was dropped (no real case, 2026-12-12).
  - In `ROADMAP.md`, update the BA row the same way, add the BA-5 spec link next to BA-2's line, and raise the ADR count to seventy-one.

- [ ] **Step 2: Run everything.** Run `make check && make test-integration-fast && cd web && bun test && bunx tsc -b && bun run lint && bun run build`. Expected: all green. Paste the summary lines into the PR description.

- [ ] **Step 3: Commit.** `git commit -m "docs: BA-5 delivered"`

- [ ] **Step 4: UAT on the dev stack** (`make run`, web dev server), with the user, before merge:
  1. Open Bàn 1 and Bàn 2, order on each, merge Bàn 2 into Bàn 1, check the KDS shows both tables, pay once, close.
  2. Takeaway Hủy đơn, while drafting and after commit.
  3. Dine-in Hủy đơn on a round; Hủy bàn on an empty table.
  4. Force a send failure (stop the API between commit and submit), then Bỏ đợt chưa gửi bếp.
