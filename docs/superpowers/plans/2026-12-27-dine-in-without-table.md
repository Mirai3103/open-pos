# Two Service Modes, Optional Table: Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** An order is "Tại chỗ" or "Mang về", switchable without losing items while it is a draft, and a "Tại chỗ" order may have no Table.

**Architecture:** The server stops requiring Tables at dine-in start, gains one command that sets a Session's mode, and sends `service_mode` on the bar queue. On the web the mode switch acts on the current order instead of navigating, the Table picker becomes optional, and the floor view reminds staff about orders with no Table.

**Tech Stack:** Go, Echo, sqlc, testify, PostgreSQL; React, TanStack Query, orval, `bun test`.

**Spec:** `docs/superpowers/specs/2026-12-27-dine-in-without-table-design.md`

## Global Constraints

- Mode names shown to people are exactly "Tại chỗ" and "Mang về". API values stay `DINE_IN` and `TAKEAWAY`.
- "tại bàn" stays where it means the physical Table, not the mode: guest QR copy, "Mở phiên mới tại bàn này", the QR card text.
- All UI copy is Vietnamese. Touch targets are at least 48px high (the switch keeps its 44px segments).
- Empty lists are `[]` on the wire, never null.
- No migration. Do not hand-edit `internal/platform/database/sqlc`, `api/openapi` or `apps/web/src/api/generated`; run `task codegen` from the repo root and commit its output with the task that needs it.
- One branch, one commit per task, conventional messages, no Co-Authored-By or AI attribution. Do not push or open a PR.
- Leave the existing uncommitted `go.work.sum`, `skills-lock.json`, `.stitch/`, `.superpowers/run/` and `assets/` out of every commit.

Commands: Go from `apps/server`, web from `apps/web`. `ITEST <pkgs>` below means:

```bash
TEST_DATABASE_URL='postgres://cafe_pos:cafe_pos_dev@localhost:5432/cafe_pos_test?sslmode=disable' \
  go test -count=1 -p 1 -tags=integration <pkgs>
```

Before every commit: Go tasks run `gofmt -l internal cmd` (prints nothing), `go vet ./...`, `go vet -tags=integration ./...` and `go test ./...`; web tasks run `bun run lint`, `bun test` and `bunx tsc -b`.

## Review Focus

1. The cashier taps an item, then the mode switch, before the Session exists: the Session ends up in the last mode tapped, with the item (Task 5 test).
2. Another terminal commits the order while this one still shows the switch: the change is refused, the order is unchanged, and the POS shows why (Task 2 and Task 5 tests).
3. Two terminals set the same mode: the second succeeds and writes no second audit event (Task 2 test).
4. The previous guest was "Tại chỗ" and the cashier starts a new order: it starts as "Mang về", with no Table carried over (Task 5 test).
5. Two orders with no Table are merged or cancelled: the messages name them by number (Task 6 tests).

---

### Task 1: Server opens a dine-in Session with no Table

**Files:**
- Modify: `apps/server/internal/sales/session_start.go`, `dto.go`, `errors.go`, `http.go` (Swagger text), `errors_test.go`
- Modify: `apps/web/src/lib/error-messages.ts`, `apps/web/src/lib/error-messages.test.ts`
- Test: `apps/server/internal/sales/dine_in_integration_test.go`

**Interfaces:**
- Produces: `StartDineInSessionCommand.TableIDs` may be nil or empty. `ErrTableSelectionRequired` and `DINE_IN_TABLE_SELECTION_REQUIRED` no longer exist.

- [ ] **Step 1: Write the failing tests.** Remove the "empty selection" subtest and add:

```go
func TestStartDineInWithoutTables(t *testing.T) {
	// setup as in TestStartDineInAssignsTablesInSelectionOrder, no Tables seeded
	requestID := uuid.New()
	status, resp, err := startDineIn(t, runner, actor, requestID)
	require.NoError(t, err)
	assert.Equal(t, 201, status)
	assert.Equal(t, sales.ModeDineIn, resp.ServiceMode)
	require.NotNil(t, resp.Tables)
	assert.Empty(t, resp.Tables)
	assertAuditEvent(t, db, sales.EventDineInServiceSessionStarted, 1)
	assertAuditEvent(t, db, sales.EventTableAssignmentCreated, 0)

	// nil and [] are the same request
	_, replay, err := sales.NewStartDineInSessionHandler(runner).Handle(context.Background(), actor,
		sales.StartDineInSessionCommand{RequestID: requestID, TableIDs: []uuid.UUID{}})
	require.NoError(t, err)
	assert.Equal(t, resp.ID, replay.ID)

	var tableIDs string
	require.NoError(t, db.QueryRow(`SELECT details->>'table_ids' FROM audit_events WHERE event_type = $1`,
		sales.EventDineInServiceSessionStarted).Scan(&tableIDs))
	assert.Equal(t, "[]", tableIDs)
}
```

- [ ] **Step 2: Add `TestDineInWithoutTableFullService`** in the same file, using the package's existing helpers for commit, submit, pay, advance and close: start with no Table, add an item, commit, submit while unpaid (succeeds), assign a Table with `setTables` (succeeds after submit), open a second round, commit and submit it, pay, deliver every unit, close. Add a subtest that never assigns a Table and also closes.
- [ ] **Step 3: Run** `ITEST ./internal/sales/ -run 'StartDineIn|DineInWithoutTable'`. Expected: FAIL with "at least one table is required".
- [ ] **Step 4: Implement.** Drop the length check, normalize nil `TableIDs` to `[]uuid.UUID{}` before the fingerprint and audit, and skip `assignTables` when it is empty. Delete the sentinel, its mapping, its web message and both test rows. Update the command comment and the endpoint description: "assigned to zero or more Tables".
- [ ] **Step 5: Run** the Step 3 command, then `ITEST ./internal/sales/`. Expected: PASS.
- [ ] **Step 6: Run `task codegen`, then commit:** `feat(sales): open a dine-in session without a table`

---

### Task 2: Server command to set the service mode

**Files:**
- Create: `apps/server/internal/sales/service_mode.go`
- Modify: `apps/server/sql/queries/sales.sql`, `internal/sales/{domain,dto,errors,http,routes}.go`, `internal/audit/areas.go`
- Modify: `apps/web/src/lib/error-messages.ts`, `apps/web/src/features/history/lib/audit-labels.ts`, `audit-details.ts`
- Test: `internal/sales/service_mode_integration_test.go`, plus the rows existing tests need in `errors_test.go`, `routes_test.go` and the web label tests

**Interfaces:**
- Consumes: `releaseTableAssignments`, `q.LockCurrentTableAssignments`, `q.LockServiceSessionForUpdate`, `q.SessionHasOrder`.
- Produces:
  - `PUT /sales/service-sessions/{id}/service-mode`, body `{request_id, service_mode}`, answering 200 with `ServiceSessionResponse`; capability `sales.operate`.
  - `type SetServiceModeCommand struct { RequestID uuid.UUID; ServiceSessionID uuid.UUID (json:"-"); ServiceMode string (json:"service_mode") }`
  - `func NewSetServiceModeHandler(runner *Runner) *SetServiceModeHandler` with `Handle(ctx, actor, cmd) (int, ServiceSessionResponse, error)`
  - `OpSetServiceMode = "sales.set_service_mode"`, `EventServiceModeChanged = "SERVICE_MODE_CHANGED"` (AreaSales), `ErrServiceModeLocked` as 409 `SERVICE_MODE_LOCKED`
  - Generated hook `usePutSalesServiceSessionsIdServiceMode`

Rules, in this order, after `LockServiceSessionForUpdate`: unknown mode is `response.ErrInvalid` (checked before the transaction); missing Session is `ErrServiceSessionNotFound`; not `ACTIVE` is `ErrServiceSessionClosed`; the Session's own Shift not open is `ErrOpenShiftRequired`; already in that mode returns 200 with an empty `AuditRecord`; any Check (whatever its state) or any Order is `ErrServiceModeLocked`; otherwise update the mode, and when it becomes `TAKEAWAY` release all current Tables.

Audit details: `{service_session_id, service_number, from_mode, to_mode}`. Released Tables also write `TABLE_ASSIGNMENT_RELEASED`, as `releaseTableAssignments` already does.

- [ ] **Step 1: Write the failing integration tests**, one function each:
  - `TestSetServiceModeKeepsNumberAndItems`: takeaway with one item at quantity 2 and a note, to `DINE_IN`, then back; `ID`, `ServiceNumber` and `Draft` equal the original each time; two `SERVICE_MODE_CHANGED` events.
  - `TestSetServiceModeToTakeawayReleasesTables`: dine-in at two Tables, to `TAKEAWAY`; `Tables` is empty and not nil; two `TABLE_ASSIGNMENT_RELEASED` events.
  - `TestSetServiceModeRefusedOnceCommitted`: subtests for committed and unpaid, paid, and submitted; `ErrorIs(err, sales.ErrServiceModeLocked)`; mode and Tables unchanged.
  - `TestSetServiceModeSameModeIsANoOp`: succeeds with no audit event, including on a dine-in Session that already has an Order.
  - `TestSetServiceModeRefusesEndedSessionAndClosedShift`: `ErrServiceSessionClosed`, `ErrOpenShiftRequired`.
  - `TestSetServiceModeRejectsUnknownMode`: `"DELIVERY"` and `""` give `response.ErrInvalid`.
  - `TestSwitchedSessionSubmitsUnpaid`: takeaway with an item, to `DINE_IN`, commit, submit without payment succeeds.
- [ ] **Step 2: Run** `ITEST ./internal/sales/ -run SetServiceMode`. Expected: build FAIL, `NewSetServiceModeHandler` undefined.
- [ ] **Step 3: Add the queries** and run `sqlc generate`:

```sql
-- name: SessionHasCheck :one
SELECT EXISTS (SELECT 1 FROM checks WHERE service_session_id = $1) AS has_check;

-- name: UpdateServiceSessionMode :exec
UPDATE service_sessions SET service_mode = $2 WHERE id = $1;
```

- [ ] **Step 4: Implement** the handler, route, Swagger comment (400, 401, 403, 404, 409), error mapping and audit area. Bind the request like `handleSetSessionTables`. Web copy: `SERVICE_MODE_LOCKED` is "Đơn đã chốt hoặc đã gửi bếp, không đổi hình thức được."; the audit event label is "Đổi hình thức phục vụ"; the details labels are `from_mode` "Từ hình thức", `to_mode` "Sang hình thức".
- [ ] **Step 5: Run** `ITEST ./internal/sales/ ./internal/audit/`. Expected: PASS.
- [ ] **Step 6: Run `task codegen`, then the web checks, then commit:** `feat(sales): change a drafted order between dine-in and takeaway`

---

### Task 3: The bar queue carries the service mode

**Files:**
- Modify: `apps/server/sql/queries/preparation.sql` (`ListActivePreparationUnits`), `internal/preparation/dto.go`, `queue.go`
- Test: `internal/preparation/queue_integration_test.go`, `queue_test.go`, `swagger_test.go`

**Interfaces:**
- Produces: `QueueUnitResponse.ServiceMode string` as `json:"service_mode"`; on the web, `PreparationQueueUnitResponse.service_mode?: string`.

- [ ] **Step 1: Write the failing test** `TestActiveQueueCarriesServiceMode`: three submitted Sessions (dine-in at "Bàn 1", dine-in with no Table, paid takeaway) give units with `("DINE_IN", ["Bàn 1"])`, `("DINE_IN", [])`, `("TAKEAWAY", [])`. Extend the `queueUnitFromRow` unit test to assert `ServiceMode`.
- [ ] **Step 2: Run** `ITEST ./internal/preparation/ -run ActiveQueue`. Expected: build FAIL on `ServiceMode`.
- [ ] **Step 3: Implement.** Join `service_sessions AS ss ON ss.id = o.service_session_id`, select `ss.service_mode`, and map it.
- [ ] **Step 4: Run** `ITEST ./internal/preparation/`. Expected: PASS.
- [ ] **Step 5: Run `task codegen`, then commit:** `feat(preparation): send the service mode with each queue unit`

---

### Task 4: One vocabulary, and the bar never guesses the mode

**Files:**
- Modify in `apps/web/src`: `features/kds/lib/board.ts`, `features/kds/components/ticket-card.tsx`, `features/printing/use-operational-print.ts`, `lib/printing/builders/{labels,cup-label,customer-bill,kitchen-ticket}.ts`, `features/pos/components/{check-panel,draft-panel,draft-empty-state,dine-in-header,payment-dialog,pos-payment-dialog,service-mode-switch}.tsx`, `features/settings/components/settings-view.tsx`, `lib/error-messages.ts`
- Modify: `apps/server/internal/reports/export.go`
- Test: the neighboring `*.test.ts(x)` files and the reports export test

**Interfaces:**
- Consumes: `PreparationQueueUnitResponse.service_mode` (Task 3).
- Produces: `BoardTicket.serviceMode: "DINE_IN" | "TAKEAWAY"`.

- [ ] **Step 1: Write the failing tests:**
  - `board.test.ts`: a unit with `service_mode: "DINE_IN"` and `table_names: []` gives `ticket.serviceMode === "DINE_IN"`.
  - Ticket card: that ticket renders "Tại chỗ" and "Chưa có bàn" and not "Mang về"; a takeaway renders "Mang về".
  - `use-operational-print` tests: `printKdsTicket`, `printKdsLabels` and `printSingleKdsLabel` on that ticket print "Tại chỗ" wording.
  - `cup-label.test.ts`: badges `"#18 · Tại chỗ"` and `"#18 · Mang về"`. `customer-bill.test.ts`: `"#25 · Mang về"`, and "Tại chỗ" for dine-in with no Table.
- [ ] **Step 2: Run** `bun test src/features/kds src/features/printing src/lib/printing`. Expected: FAIL.
- [ ] **Step 3: Implement.** Replace the three `ticket.tableNames.length > 0 ? "DINE_IN" : "TAKEAWAY"` expressions with `ticket.serviceMode`. Then change the copy: mode names per Global Constraints; "Đơn mang đi" to "Đơn mang về"; "Khách dùng tại bàn" to "Khách dùng tại chỗ"; the empty state to "Chạm vào món từ thực đơn bên trái để thêm vào đơn"; `TAKEAWAY_TABLE_ASSIGNMENT_NOT_AVAILABLE` to "Đơn mang về không gắn được bàn.". Update existing assertions.
- [ ] **Step 4: Check nothing is left:** `grep -rnEi "mang đi|tại quán" apps/web/src apps/server/internal --include=*.ts --include=*.tsx --include=*.go` prints nothing outside `api/generated`.
- [ ] **Step 5: Run** `bun test` and `go test ./internal/reports/`. Expected: PASS.
- [ ] **Step 6: Commit:** `feat(web): name the modes Tại chỗ and Mang về, and stop guessing them at the bar`

---

### Task 5: The POS session knows its mode

**Files:**
- Modify in `apps/web/src/features/pos`: `api/use-pos.ts`, `api/use-pos-session.ts`, `lib/dine-in.ts`
- Test: `api/use-pos-session.test.ts`, `lib/dine-in.test.ts`, `api/use-pos.test.ts`

**Interfaces:**
- Consumes: `usePutSalesServiceSessionsIdServiceMode` (Task 2), `useStartDineInSession().startDineIn(tableIds, requestId)` (existing).
- Produces:
  - `type ServiceMode = "DINE_IN" | "TAKEAWAY"` in `lib/dine-in.ts`
  - `canSwitchMode(session: SalesServiceSessionResponse | null | undefined): boolean`, true with no Session; otherwise true only when `state` is `ACTIVE` and both `checks` and `orders` are empty
  - `useSetServiceMode()` in `use-pos.ts`, returning `{ setServiceMode(sessionId, mode, requestId): Promise<SalesServiceSessionResponse>, isPending }`; it writes the Session query and invalidates the Session list and the Tables overview
  - `PosSessionHandle` gains `mode: ServiceMode`, `switchMode(mode: ServiceMode): Promise<void>`, `isSwitchingMode: boolean`

Behavior: `mode` is the Session's own mode when there is one, otherwise a local value that starts as `TAKEAWAY`. `clearSession` resets it to `TAKEAWAY`. `ensureSessionId` opens takeaway or dine-in (with `[]`) from the local value. `switchMode` first awaits a Session being created; then with no Session it sets the local value, with a Session already in that mode it does nothing, and otherwise it calls the server. A 409 rereads the Session and rethrows, so the caller shows the message.

Keep the decisions testable without a DOM, as this file already does: put the "which start command" and "what does switchMode do" choices in exported pure functions.

- [ ] **Step 1: Write the failing tests:** `canSwitchMode` for no Session, a draft only, an open Check, a voided or merged Check, an Order, and a CLOSED Session; the start choice for each mode; `switchMode` while creation is pending ends in the last mode tapped with one Session; same mode sends nothing; a 409 rereads and rethrows; `clearSession` after "Tại chỗ" returns to `TAKEAWAY`.
- [ ] **Step 2: Run** `bun test src/features/pos/api src/features/pos/lib`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** Step 2 again. Expected: PASS.
- [ ] **Step 5: Commit:** `feat(pos): let the current order change its service mode`

---

### Task 6: Switch, Table picker and "Đơn mới" on the order panel

**Files:**
- Modify in `apps/web/src/features/pos`: `components/{service-mode-switch,dine-in-header,dine-in-panel,dine-in-actions,draft-panel,change-tables-dialog,pos-order-panel,pos-view}.tsx`, `lib/{dine-in,confirm-copy,session-actions}.ts`
- Create: `components/table-button.tsx`
- Test: the neighboring test files

**Interfaces:**
- Consumes: `mode`, `switchMode`, `isSwitchingMode`, `canSwitchMode` (Task 5).
- Produces:
  - `ServiceModeSwitch` props: `{ mode: ServiceMode; onChange: (mode: ServiceMode) => void; locked: boolean; disabled?: boolean; children?: ReactNode }`. Both segments are buttons with `aria-pressed`; there is no link to `/tables`.
  - `TableButton` props: `{ session: SalesServiceSessionResponse | null; onClick: () => void }`. It reads the Table names with title "Đổi bàn", or "Chọn bàn" in the warning color when there are none.
  - `ChangeTablesDialog` props: `{ isOpen: boolean; session: SalesServiceSessionResponse | null; onClose: () => void; onOpened: (sessionId: string) => void }`. With no Session, saving calls `startDineIn` with the chosen Tables, then `onOpened`; the request id is keyed by the sorted Table ids.
  - `sessionName(session): string` in `lib/dine-in.ts`: the Table names, or `Chưa có bàn #S00008`.

- [ ] **Step 1: Write the failing tests:**
  - Switch: tapping the other segment calls `onChange`; `locked` disables the other segment with title "Đơn đã chốt hoặc đã gửi bếp, không đổi hình thức được"; no `href="/tables"`.
  - Draft panel with no Session: in `DINE_IN` it shows "Đơn tại chỗ" and "Chọn bàn"; in `TAKEAWAY` it shows neither.
  - Dine-in header with no Table: "Chọn bàn", the number and "Đơn mới"; "Đơn mới" calls its handler.
  - Dialog: title "Chọn bàn" when the Session has no Table or there is none, otherwise "Đổi bàn"; Save stays disabled with nothing selected; an occupied Table shows the other numbers.
  - `confirmCopyFor("abandon-table", …)` with no Table: title "Hủy đơn #S00008?", button "Hủy cả đơn"; with a Table it is unchanged. `DineInActions` shows "Hủy cả đơn" instead of "Hủy bàn" when there is no Table.
  - `mergeConfirmLine` and `toMergeCandidate` for two Sessions with no Table contain "Chưa có bàn #S00008" and "Chưa có bàn #S00011"; `tableSnapshot` returns that label with `tableIds: []` for a dine-in Session with no Table; `followNotice` reads "Chưa có bàn #S00008 đã gộp vào Bàn 3".
- [ ] **Step 2: Run** `bun test src/features/pos`. Expected: FAIL.
- [ ] **Step 3: Implement.**
  - `pos-view` passes the switch to both panels, with failures going to `setErrorMessage`. The switch is disabled while `isSwitchingMode`, while a draft edit is pending, or when no Shift is open.
  - "Đơn mới" calls `checkout.nextCustomer` and replaces the old `onTakeaway` prop. "Lưu chờ" on the takeaway draft is unchanged.
  - Cancelling (`abandon-table`) and dismissing the completed sale go to the floor view when the Session had a Table, and stay on the POS with an empty order when it had none.
  - Use `sessionName` in the cancel, merge and follow copy; the pending orders row keeps `sessionTableLabel`, since it already shows the number.
- [ ] **Step 4: Run** Step 2 again, then all of `bun test`. Expected: PASS.
- [ ] **Step 5: Commit:** `feat(pos): switch mode in place and choose a table only when known`

---

### Task 7: The floor view reminds about orders with no Table

**Files:**
- Create in `apps/web/src/features/tables`: `lib/unassigned.ts`, `lib/unassigned.test.ts`, `components/unassigned-orders-strip.tsx`, `components/unassigned-orders-strip.test.tsx`
- Modify: `components/tables-view.tsx`; `features/pos/index.ts` if `useActiveSessions` is not exported

**Interfaces:**
- Consumes: `useActiveSessions(false)`, whose `dataUpdatedAt` is the clock for ages.
- Produces:
  - `unassignedOrders(sessions: SalesServiceSessionResponse[] | null | undefined, nowMs: number): { sessionId: string; serviceNumber: string; minutes: number }[]`: `ACTIVE`, `DINE_IN`, no Tables, oldest first
  - `UnassignedOrdersStrip({ orders, onOpen }: { orders: ReturnType<typeof unassignedOrders>; onOpen: (sessionId: string) => void })`

- [ ] **Step 1: Write the failing tests.** The function excludes takeaway, assigned and non-active Sessions, and orders by `created_at`. The strip renders nothing for `[]`; for two orders it renders "2 đơn chưa có bàn:", "#S00008 · 12 phút" and "#S00011 · vừa xong" (under one minute); a tap calls `onOpen` with the id.
- [ ] **Step 2: Run** `bun test src/features/tables`. Expected: FAIL.
- [ ] **Step 3: Implement.** Place the strip above the grid's section title, outside the overview's loading, error and empty branches, with `onOpen={enterSession}`.
- [ ] **Step 4: Run** Step 2 again. Expected: PASS.
- [ ] **Step 5: Commit:** `feat(tables): remind staff about dine-in orders without a table`

---

### Task 8: Record the decision and check the whole flow

**Files:**
- Modify: `spec/decisions.md` (ADR-098, "A dine-in Session may have no Table, and a draft may change mode"), `CONTEXT.md`, `docs/domain-rationale/01-define-mixed-service-order-lifecycle.md`
- Add: the spec and this plan, if not committed yet

- [ ] **Step 1: Write the docs.** ADR-098 follows the shape of ADR-097 and records the approaches rejected in spec section 2, and why the mode locks at the first Check. `CONTEXT.md`: the Service Session entry says its Table assignments may be none and its mode is fixed once anything is committed. The rationale's "Service mode and tables" list gains the same two facts.
- [ ] **Step 2: Run** `task check` from the repo root, then `ITEST ./...` from `apps/server`. Expected: PASS.
- [ ] **Step 3: Drive the running app** as a cashier and note each result:
  1. Add an item in "Mang về", switch to "Tại chỗ", then back: the number and item stay, and "Đơn chờ" does not grow.
  2. With every Table occupied, send a "Tại chỗ" order with no Table to the bar unpaid: the bar card says "Tại chỗ", and the floor strip lists it.
  3. Choose a Table for it: the strip entry goes and the floor shows the Table occupied.
  4. The mode switch is locked on that order. "Đơn mới" starts an empty "Mang về" order.
  5. Collect payment and close an order that never got a Table.
- [ ] **Step 4: Commit:** `docs: record optional tables and switchable service mode (ADR-098)`
