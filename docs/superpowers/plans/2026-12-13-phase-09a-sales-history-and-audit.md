# Phase 09a: Sales history and Audit history Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A "Lịch sử" screen with two tabs: "Đơn đã bán" lists Completed Sales (Cashier: current Shift; Manager: any ≤31-day window). "Nhật ký" lets a Manager browse every Audit Event and open one bill's whole story.

**Architecture:** One migration adds `audit_events.service_session_id`. A SQL resolver function fills it through a `BEFORE INSERT` trigger and a backfill. A new read-only slice `internal/audit` serves `GET /audit-events`, and `internal/sales` gains `GET /sales/completed-sales`. Both are keyset-paged reads on the shared command pipeline. The web replaces the `/history` placeholder with two child routes.

**Tech Stack:** Go 1.x, Echo, sqlc, PostgreSQL, swaggo; React, TanStack Router/Query, orval, shadcn/ui, bun test.

**Spec:** `docs/superpowers/specs/2026-12-13-phase-09a-sales-history-and-audit-design.md` (read it first; section numbers below refer to it).

## Global Constraints

- Every read uses the slice's `ExecuteRead` (read-only REPEATABLE READ, authority reloaded inside the transaction, ADR-048).
- Windows are half-open `[from, to)` and at most 31 days. Over the limit → 400 `response.ErrInvalid`.
- `limit` is 1–100, default 50. Cursors are opaque, bound to the window and every filter. A cursor reused with different filters → 400.
- Order is `(completed_at DESC, id DESC)` for sales and `(occurred_at DESC, id DESC)` for audit.
- The audit read requires `audit.inspect` (Manager only). The sales list requires `sales.operate`. A caller without `audit.inspect` is scoped to the active Shift (OPEN or CLOSING).
- Slices never import each other's packages. `internal/audit` imports only `platform/*`, `auth`, `response` and `sqlc`.
- Stored event types are never renamed. Existing Audit Event rows are never rewritten, except for filling the new column.
- Money is whole VND `int64`. Web money uses `formatVND`; web times are shown in `Asia/Ho_Chi_Minh`.
- Commit messages carry no `Co-Authored-By` trailer. One branch (`phase-09a-history-audit`), one commit per task, one PR at the end.
- Commands run from the repo root: `task server:sqlc`, `task server:swagger`, `task web:codegen`, `task server:test`, `task server:test-integration-fast` (needs `task db:up`), `task web:test`, `task web:lint`, `task check`.

## Review Focus

1. **Local day boundaries.** "Hôm nay" at 00:30 Vietnam time must cover that local day, not the UTC day. Pinned in Task 6 (`periodRange` tests).
2. **Cashier across a Shift change.** While the Shift is CLOSING, a Cashier still sees its sales. Once a new Shift opens, the old Shift's sales disappear from the Cashier's list. Pinned in Task 5.
3. **A sale with no Payment.** A fully comped sale at 0 đ, or any sale whose Payments were all voided, still appears with `paid_vnd = 0` and `methods = []`. A LEFT JOIN must not drop it. Pinned in Task 5.
4. **Search the way staff type it.** `q=k7q` finds `K7Q2M9`, and `q=ban 2` finds a sale at "Bàn 2" (normalized name). Pinned in Task 5.
5. **A cursor reused with changed filters.** Returns 400, never a silently wrong page. Pinned in Task 4 and Task 5.

---

### Task 1: Audit Session link (migration, resolver, trigger, backfill)

**Files:**
- Create: `apps/server/internal/platform/database/migrations/000025_add_audit_service_session.sql`
- Modify: `apps/server/internal/platform/database/sqlc/*` (regenerated; `AuditEvent` gains `ServiceSessionID uuid.NullUUID`)
- Test: `apps/server/internal/sales/audit_link_integration_test.go`

**Interfaces:**
- Produces: column `audit_events.service_session_id UUID NULL REFERENCES service_sessions(id) ON DELETE RESTRICT`; SQL function `audit_event_service_session(details jsonb) RETURNS uuid` (STABLE); trigger `audit_events_service_session_fill` (BEFORE INSERT, sets the column only when NULL); indexes `idx_audit_events_service_session (service_session_id, occurred_at DESC, id DESC) WHERE service_session_id IS NOT NULL`, `idx_audit_events_actor (actor_id, occurred_at DESC, id DESC)`, and `idx_audit_events_occurred_at` rebuilt as `(occurred_at DESC, id DESC)`.

- [ ] **Step 1: Write the failing test** `TestAuditServiceSessionResolver`. It uses `newSalesEnv` and builds one dine-in session with a committed draft, a cash payment and a submitted Order, so each id kind exists. It inserts raw `audit_events` rows (`event_type` `TEST_LINK`) through `db.ExecContext`, one per key: `service_session_id`, `surviving_service_session_id`, `into_service_session_id`, `check_id`, `surviving_check_id`, `source_check_id`, `payment_id`, `refund_id` (skip it if no refund helper is handy), `order_draft_id`, `preparation_unit_id`, `unit_id`. It asserts that each row's `service_session_id` equals the session id. It also asserts that `{"check_id": "<random uuid>"}`, `{}` and `{"item_id": "<uuid>"}` stay NULL, and that a row inserted with an explicit `service_session_id` keeps it.
- [ ] **Step 2: Run** `task server:test-integration-fast -- -run TestAuditServiceSessionResolver ./internal/sales/` → FAIL: column does not exist.
- [ ] **Step 3: Write the migration.** The resolver tries keys in the order of spec §5.2 and returns the first non-NULL hit. Each lookup casts with a guard against malformed text: `CASE WHEN details->>'k' ~* '^[0-9a-f-]{36}$' THEN (details->>'k')::uuid END`. Chains are Check → `checks.service_session_id`, `payments.check_id`, `refunds.check_id`, `order_drafts.service_session_id`, and `preparation_units.order_item_id` → `order_items.order_id` → `orders.service_session_id`. Confirm each table and column name against migrations 000008–000014 and 000024. The backfill is `UPDATE audit_events SET service_session_id = audit_event_service_session(details) WHERE service_session_id IS NULL;`, run after the trigger is created. Follow `000021_create_store_profile.sql` for the function and trigger style. Then run `task server:sqlc`.
- [ ] **Step 4: Run** the Step 2 command → PASS. Then run `task server:test` and `task server:test-integration-fast` → PASS. Existing insert queries keep working because the column is nullable.
- [ ] **Step 5: Commit** `feat(audit): link Audit Events to their Service Session`.

### Task 2: Guard test, every sales and preparation event links to its Session

**Files:**
- Test: `apps/server/internal/sales/audit_link_guard_integration_test.go`
- Modify, only if the test finds a gap: the audit details struct of the offending event (add a `service_session_id` or `check_id` field).

**Interfaces:**
- Consumes: Task 1 column and trigger; existing `salesEnv` helpers (`StartDineIn`, `AddDraftItem`, `Commit`, `splitToNewCheck`, `payCash`, `payManualQR`, `Submit`, `FulfillAll`, `Close`); the comp, refund, payment-void and session-merge helpers in `comp_integration_test.go`, `refund_*_integration_test.go`, `payment_void*_integration_test.go` and `session_merge*_integration_test.go` (reuse them; do not copy them).

- [ ] **Step 1: Write the test** `TestEverySessionEventLinksToItsSession`. Record `start := time.Now()` and run two flows.
  - Flow A, one dine-in sale: start, add 3 items, commit, split one item to a new Check, pay cash on one Check, pay QR on the other, void the cash payment and pay cash again, submit, `FulfillAll`, comp one unit through Waste, refund, close.
  - Flow B, a Session Merge: start two dine-in Sessions on two Tables, commit and submit both, then merge B into A.

  Query every `audit_events` row with `occurred_at >= start` whose `event_type` does not match `^(SALES_SHIFT_|SHIFT_|CASH_MOVEMENT_|catalog\.|TABLE_(CREATED|RENAMED|AVAILABILITY_CHANGED)$|STAFF_|INVENTORY_|STORE_)` and does not end in `.authorization_denied`. Assert that each row's `service_session_id` is the Session of its flow. For Flow B, the absorbed Session's pre-merge rows carry B, and the merge row and later rows carry A. On failure, list every offending `event_type` with its details.
  In the same test, add a secrets scan (spec §6.3): no `details::text` of any row since `start` contains the PIN or the login code of any staff member the env seeded. The comp, refund and void in Flow A are Manager-approved, so the approver's credentials were in play.
- [ ] **Step 2: Run** `task server:test-integration-fast -- -run TestEverySessionEventLinksToItsSession ./internal/sales/`. If it fails, add the missing key to that event's details struct (the spec §5.2 fix), never a resolver special case. Re-run → PASS.
- [ ] **Step 3: Commit** `test(audit): guard that sales and preparation events link to their Session`.

### Task 3: `internal/audit` areas

**Files:**
- Create: `apps/server/internal/audit/areas.go`, `apps/server/internal/audit/doc.go`
- Create: `apps/web/src/features/history/lib/audit-event-types.json`
- Test: `apps/server/internal/audit/areas_test.go`

**Interfaces:**
- Produces (Go, package `audit`): `type Area string` with constants `AreaSales="sales"`, `AreaShift="shift"`, `AreaPreparation="preparation"`, `AreaCatalog="catalog"`, `AreaStaff="staff"`, `AreaInventory="inventory"`, `AreaTables="tables"`, `AreaStore="store"`, `AreaOther="other"`; `func ParseArea(s string) (Area, bool)` (rejects `other`); `func AreaOf(eventType string) Area`; `func EventTypesIn(areas []Area) []string` (sorted, from the explicit map; catalog contributes its known types).
- Produces (JSON, consumed by Task 8): `[{"type": "CASH_PAYMENT_RECORDED", "area": "sales"}, …]`, sorted by type.

- [ ] **Step 1: Write the failing tests.**
  - `TestAreaOfMapsEveryDeclaredEventType`: walks `../` with `go/parser`, skipping `_test.go` and `sqlc/`, and collects every string `const` whose name starts with `Event`. For each value except `PROBE_DONE` and `probe.*`, it asserts `AreaOf(v) != AreaOther`.
  - `TestAreaOfBusinessMeaning`: `CHECK_SETTLED`, `CHECK_CHARGE_ADJUSTED` and `TABLE_ASSIGNMENT_CREATED` → `sales`; `TABLE_RENAMED` → `tables`; `SALES_SHIFT_OPENED` and `CASH_MOVEMENT_RECORDED` → `shift`; `catalog.item.repriced` → `catalog`; `features.authorization_denied` → `store`; `sales.authorization_denied` → `sales`; `X_UNKNOWN` → `other`.
  - `TestWebEventTypesFileInSync`: builds the JSON from the map and compares it with `../../../web/src/features/history/lib/audit-event-types.json`. When env `UPDATE_AUDIT_TYPES=1` is set, it writes the file instead.
- [ ] **Step 2: Run** `cd apps/server && go test ./internal/audit/` → FAIL (package missing).
- [ ] **Step 3: Implement `areas.go`.** It holds an explicit `map[string]Area` for the upper-case types (spec §6.4 table), plus the rules `catalog.` prefix → catalog, `features.` prefix → store, and `<slice>.authorization_denied` → that slice's area. The slices are `sales`, `shift`, `preparation`, `catalog`, `staff`, `inventory`, `tables`, `store`, `features`. `doc.go` states that the slice is read-only and imports no other slice.
- [ ] **Step 4: Run** `cd apps/server && UPDATE_AUDIT_TYPES=1 go test ./internal/audit/ -run TestWebEventTypesFileInSync`, then `go test ./internal/audit/` → PASS.
- [ ] **Step 5: Commit** `feat(audit): map every event type to a business area`.

### Task 4: `GET /audit-events` and `GET /audit-events/actors`; retire the catalog audit read

**Files:**
- Create: `apps/server/sql/queries/audit.sql`, `apps/server/internal/audit/{executor.go,list.go,cursor.go,dto.go,http.go,routes.go,slices.go}`
- Modify: `apps/server/cmd/api/main.go`, `apps/server/sqlc.yaml` (only if queries are listed per file)
- Delete: `apps/server/internal/catalog/audit_query.go`, the `/catalog/audit-events` route and `handleGetAuditEvents` in `internal/catalog/{routes.go,http_reads.go}`, catalog's `AuditEventResponse` if unused, the `ListAuditEvents` query in `sql/queries/catalog.sql`, and their tests
- Test: `apps/server/internal/audit/{testmain_integration_test.go,list_integration_test.go,cursor_test.go,swagger_test.go}`

**Interfaces:**
- Consumes: Task 1 column, Task 3 `ParseArea` and `EventTypesIn`.
- Produces (sqlc): `ListAuditEventsPage(ctx, ListAuditEventsPageParams{OccurredFrom, OccurredTo sql.NullTime; ActorID uuid.NullUUID; EventTypes []string /* empty = any */; ServiceSessionIDs []uuid.UUID /* empty = any */; CursorOccurredAt sql.NullTime; CursorID uuid.NullUUID; RowLimit int32})` returns rows with `audit_events.*`, `actor_display_name sql.NullString` and `service_number sql.NullString`. `ListAuditActors(ctx)` returns `(id, display_name)` of distinct actors, ordered by name. `ListMergedSessionIDs(ctx, sessionID)` returns the session itself plus every session absorbed into it, recursively (a `WITH RECURSIVE` over `session_merges`).
- Produces (Go): `type ListAuditEventsQuery struct{ OccurredFrom, OccurredTo *time.Time; ActorID *uuid.UUID; Areas []Area; EventType string; ServiceSessionID *uuid.UUID; Limit int; Cursor string }`; `type AuditEventResponse struct{ ID uuid.UUID; EventType string; Area Area; OccurredAt time.Time; Actor *ActorRef; StaffSessionID *uuid.UUID; ServiceSessionID *uuid.UUID; ServiceNumber *string; Details json.RawMessage }` (json snake_case, `staff_session_id` for `session_id`); `type ActorRef struct{ ID uuid.UUID; DisplayName string }`; `type AuditEventPageResponse struct{ Items []AuditEventResponse; NextCursor string }`; handlers `ListAuditEventsHandler.Handle(ctx, Actor, ListAuditEventsQuery) (AuditEventPageResponse, error)` and `ListAuditActorsHandler.Handle(ctx, Actor) ([]ActorRef, error)`; `const OpListAuditEvents = "audit.list_events"`, `OpListAuditActors = "audit.list_actors"`, `CapAuditInspect = "audit.inspect"`.
- HTTP: `GET /api/v1/audit-events?occurred_from&occurred_to&actor_id&area(repeatable)&event_type&service_session_id&limit&cursor`, and `GET /api/v1/audit-events/actors`. Both are behind `authn.RequireAuth()` and `authn.RequireCapability("audit.inspect")`.

- [ ] **Step 1: Write the failing tests** in `list_integration_test.go`. Seed staff with the testdb helpers and insert audit rows directly with controlled `occurred_at`, as `internal/shift/history_integration_test.go` does.
  - `TestListAuditEventsRequiresAuditInspect`: a Cashier and a Barista get the authorization error, and a denial row is written per the policy.
  - `TestListAuditEventsWindow`: a window is required unless `service_session_id` is given; 32 days → invalid; rows outside `[from, to)` are excluded.
  - `TestListAuditEventsFilters`: by actor, by `area=sales&area=shift`, by exact `event_type`.
  - `TestListAuditEventsBySessionIncludesMerged`: rows linked to A, to B (merged into A through a seeded `session_merges` row) and to C. Filtering by A returns the A and B rows only, with no window.
  - `TestListAuditEventsCursorTie`: three rows share one `occurred_at`; paging with `limit=2` returns all three exactly once.
  - `TestListAuditEventsCursorBoundToFilters` (Review Focus 5): a cursor from an `area=sales` page sent with `area=shift` → invalid.
  - `TestAuditHTTP`: 200 for a Manager, 403 for a Cashier, shapes per `AuditEventResponse`, and `/audit-events/actors` lists the seeded actors.

  `cursor_test.go` covers round-trip, a tampered token and a filter mismatch.
- [ ] **Step 2: Run** `task server:test-integration-fast -- ./internal/audit/` → FAIL.
- [ ] **Step 3: Implement.** Follow `internal/shift/history.go` for the window validation, keyset cursor and handler shape, and `internal/staff/{slices.go,routes.go,executor.go}` for wiring a slice on `command.Runner` with a denial policy (`DenialEventType: "audit.authorization_denied"`). The cursor payload is `{v, occurred_at, id, filter_hash}`, where `filter_hash` is the SHA-256 of the normalized query without the cursor and limit. Areas resolve to `EventTypesIn(areas)` and are filtered in SQL with `event_type = ANY(@event_types)`. The `service_session_id` filter resolves through `ListMergedSessionIDs` first. Add swag annotations and run `task server:sqlc` and `task server:swagger`. Delete the catalog audit read (see Files) and its tests.
- [ ] **Step 4: Run** `task server:test`, then `task server:test-integration-fast` → PASS. `cd apps/server && go vet ./...` → clean.
- [ ] **Step 5: Commit** `feat(audit): Manager audit history read; retire /catalog/audit-events`.

### Task 5: `GET /sales/completed-sales`

**Files:**
- Modify: `apps/server/sql/queries/sales.sql`, `apps/server/internal/sales/{domain.go,dto.go,routes.go,http.go}`
- Create: `apps/server/internal/sales/completed_sale_list.go`, `apps/server/internal/sales/completed_sale_cursor.go`
- Test: `apps/server/internal/sales/completed_sale_list_integration_test.go`, `apps/server/internal/sales/completed_sale_cursor_test.go`

**Interfaces:**
- Produces (sqlc): `ListCompletedSaleSummaries(ctx, params{CompletedFrom, CompletedTo sql.NullTime; SalesShiftID uuid.NullUUID; Query sql.NullString; Method sql.NullString; CompletedBy uuid.NullUUID; CursorCompletedAt sql.NullTime; CursorID uuid.NullUUID; RowLimit int32})`. Each row is one Completed Sale with the §4.3 fields. Money comes from sub-selects mirroring `GetShiftReconciliationTotals`: `charge_vnd` is the sum over its Checks of base allocations minus every Charge Adjustment, `paid_vnd` sums non-voided payments, `refunded_vnd` sums completed refunds, `methods` is the distinct methods of non-voided payments, and `has_corrections` is true when any of these exist: void, refund, comp, POST_SALE adjustment. `table_names` comes from `table_assignments` joined to `tables`, ordered by `sequence`, all assignments. `q` matches `service_number ILIKE upper(q) || '%'` or any assigned table whose `normalized_name` contains the normalized `q`; reuse the catalog name normalizer's SQL or Go equivalent.
- Produces (Go): `const OpListCompletedSales = "sales.list_completed_sales"`; `type ListCompletedSalesQuery struct{ CompletedFrom, CompletedTo *time.Time; Query, Method string; CompletedBy *uuid.UUID; Limit int; Cursor string }`; `type CompletedSaleSummaryResponse struct{ ID, ServiceSessionID, SalesShiftID uuid.UUID; ServiceNumber, ServiceMode string; TableNames []string; CompletedAt time.Time; CompletedBy StaffRef; ItemCount int64; ChargeVND, PaidVND, RefundedVND int64; Methods []string; HasCorrections bool }`; `type CompletedSaleListResponse struct{ Scope string /* "ALL" | "CURRENT_SHIFT" */; Items []CompletedSaleSummaryResponse; NextCursor string }`; `ListCompletedSalesHandler.Handle(ctx, Actor, ListCompletedSalesQuery) (CompletedSaleListResponse, error)`. Reuse an existing staff-ref type in `sales/dto.go` if one exists; otherwise add `StaffRef{ID uuid.UUID; DisplayName string}`.
- HTTP: `GET /api/v1/sales/completed-sales`, registered before `/:id`.

- [ ] **Step 1: Write the failing tests.**
  - `TestListCompletedSalesManagerWindow`: two sales in the window and one outside; a Manager with no window → invalid; 32 days → invalid.
  - `TestListCompletedSalesCashierScope` (Review Focus 2): a Cashier with no window sees only the active Shift's sales. With the Shift moved to CLOSING the Cashier still sees them. After the Shift is closed and a new one opened, the Cashier gets an empty list. With no active Shift, the result is empty with `scope=CURRENT_SHIFT` and no error. A Manager sees `scope=ALL`.
  - `TestListCompletedSalesMoneyMatchesDetail`: one sale with a split, a voided-then-repaid cash payment, a QR payment, a comp and a refund. The list row's `charge_vnd`, `paid_vnd` and `refunded_vnd` equal the sums over `GetCompletedSale`'s Checks (`ChargeVND`, `TotalAppliedVND - TotalVoidedVND`, `TotalRefundedVND`); `methods = ["CASH","MANUAL_QR"]`; `has_corrections = true`.
  - `TestListCompletedSalesNoPayment` (Review Focus 3): a sale whose every unit was comped to 0 đ is listed with `paid_vnd = 0` and `methods = []`.
  - `TestListCompletedSalesSearch` (Review Focus 4): `q` is a lowercase prefix of the service number; `q="ban 2"` matches a sale at Table "Bàn 2"; `method=MANUAL_QR` and `completed_by` filter correctly.
  - `TestListCompletedSalesCursor`: three sales share one `completed_at`, set by direct `UPDATE completed_sales` in the test; paging with `limit=2` returns each exactly once. A cursor reused with a different `method` → invalid (Review Focus 5).
  - `TestListCompletedSalesBaristaDenied`: no `sales.operate` → authorization error.
- [ ] **Step 2: Run** `task server:test-integration-fast -- -run TestListCompletedSales ./internal/sales/` → FAIL.
- [ ] **Step 3: Implement.** Use `command.ExecuteRead` with the `ReadContext.Capabilities` to decide scope: the caller holds `audit.inspect` → `ALL`, else load the active Shift id (a sales-owned query; do not import `shift`) and pass `SalesShiftID`. The cursor follows the Task 4 shape (`{v, completed_at, id, filter_hash}`, with scope included in the hash). Add swag annotations, then run `task server:sqlc` and `task server:swagger`.
- [ ] **Step 4: Run** `task server:test` and `task server:test-integration-fast` → PASS.
- [ ] **Step 5: Commit** `feat(sales): list and search Completed Sales, Cashier scoped to the current Shift`.

### Task 6: Web, `/history` shell and the "Đơn đã bán" list

**Files:**
- Regenerate: `apps/web/src/api/generated/**` (`task web:codegen`)
- Modify: `apps/web/src/components/layout/nav-items.ts`, `apps/web/src/routes/_app/history.tsx`
- Create: `apps/web/src/routes/_app/history/index.tsx`, `apps/web/src/features/history/lib/{tabs.ts,period.ts,period.test.ts,sales-filters.ts,sales-filters.test.ts}`, `apps/web/src/features/history/api/use-completed-sales.ts`, `apps/web/src/features/history/components/{history-layout.tsx,sales-history-tab.tsx,sales-history-row.tsx,period-picker.tsx,history-components.test.tsx}`
- Delete: `apps/web/src/features/history/components/history-view.tsx`

**Interfaces:**
- Consumes: the orval hooks generated for `GET /sales/completed-sales`, `GET /audit-events` and `GET /audit-events/actors`.
- Produces: `type PeriodPreset = "today" | "yesterday" | "last7" | "custom"`; `periodRange(preset: PeriodPreset, now: Date, custom?: {from: string; to: string}): {from: string; to: string}`, which returns ISO instants of `Asia/Ho_Chi_Minh` local-midnight boundaries, half-open, rejecting more than 31 days; `HISTORY_TABS: readonly {to: "/history" | "/history/audit"; label: string; capability: string}[]` with `[{"/history","Đơn đã bán","sales.operate"},{"/history/audit","Nhật ký","audit.inspect"}]`; `toCompletedSalesParams(filters: SalesFilters, scope: "manager" | "cashier"): GetSalesCompletedSalesParams`; `useCompletedSales(filters)` built on `useInfiniteQuery` with `getNextPageParam = last.next_cursor || undefined`.

- [ ] **Step 1: Write the failing tests.**
  - `period.test.ts` (Review Focus 1): at `2026-12-13T17:30:00Z`, which is 00:30 on 14/12 in Vietnam, `today` → `{from: "2026-12-13T17:00:00.000Z", to: "2026-12-14T17:00:00.000Z"}`; `yesterday` is the previous local day; `last7` is the 7 local days ending tomorrow 00:00; a custom range of 32 days throws.
  - `sales-filters.test.ts`: a Manager's filters map to `completed_from`/`completed_to`/`q`/`method`/`completed_by`; a Cashier's omit the window; empty strings are dropped.
  - `history-components.test.tsx`: `visibleNavItems(["preparation.operate"])` excludes "Lịch sử". The tab bar hides "Nhật ký" without `audit.inspect`. A list response with `scope: "CURRENT_SHIFT"` renders the "Ca hiện tại" label and no period picker. A row renders the number, tables or "Mang về", item count, `formatVND(charge_vnd)`, the method labels ("Tiền mặt", "VietQR"), the cashier, and the ↩ mark when `has_corrections`. Empty states read "Chưa có đơn nào trong ca này" and "Không có đơn phù hợp".
- [ ] **Step 2: Run** `task web:test` → FAIL.
- [ ] **Step 3: Implement.**
  - Nav: add `capabilities: ["sales.operate"]` to `/history`.
  - `_app/history.tsx` becomes the layout route: `beforeLoad: () => requireAnyCapability(["sales.operate"])`, rendering `HistoryLayout`, a tab bar from `HISTORY_TABS` filtered by capability (model it on `ManageLayout`), plus `<Outlet/>`.
  - `history/index.tsx` renders `SalesHistoryTab`: search input with a 300 ms debounce, method select, staff select (Manager only, fed by `/audit-events/actors` so the Cashier never calls it), period picker (Manager only), rows, and a "Xem thêm" button. A row click sets search param `sale=<id>`; the sheet comes in Task 7.
  - Delete the placeholder.
- [ ] **Step 4: Run** `task web:test` and `task web:lint` → PASS.
- [ ] **Step 5: Commit** `feat(web): Lịch sử shell and Đơn đã bán list`.

### Task 7: Web, sale detail sheet

**Files:**
- Create: `apps/web/src/features/history/components/{sale-detail-sheet.tsx,sale-detail-sheet.test.tsx}`
- Modify: `apps/web/src/routes/_app/history/index.tsx` (search param `sale`)

**Interfaces:**
- Consumes: the orval hook for `GET /sales/completed-sales/{id}`; `SalesCompletedSaleResponse`.
- Produces: `<SaleDetailSheet saleId={string | undefined} onClose={() => void} canInspectAudit={boolean} />`. Its link navigates to `/history/audit?session=<service_session_id>&number=<service_number>`.

- [ ] **Step 1: Write the failing test** `sale-detail-sheet.test.tsx`, using a fixture `SalesCompletedSaleResponse` with two Checks, a voided payment, a refund and a post-sale comp. It renders the header (number, tables, time, cashier), every Order item with its modifiers, the per-Check `charge_vnd`, payments with method and transaction reference, the voided payment struck through, the refund and comp lines, and the preparation timeline. "Xem nhật ký của đơn này" is present only when `canInspectAudit`.
- [ ] **Step 2: Run** `task web:test` → FAIL.
- [ ] **Step 3: Implement** with the shadcn `Sheet`, reusing the existing money and time formatters and any POS check/payment presentational component that already renders these shapes. Search `features/pos` first.
- [ ] **Step 4: Run** `task web:test` and `task web:lint` → PASS.
- [ ] **Step 5: Commit** `feat(web): Completed Sale detail sheet`.

### Task 8: Web, "Nhật ký" tab

**Files:**
- Create: `apps/web/src/routes/_app/history/audit.tsx`, `apps/web/src/features/history/lib/{audit-labels.ts,audit-labels.test.ts,audit-details.ts,audit-details.test.ts,audit-filters.ts}`, `apps/web/src/features/history/api/use-audit-events.ts`, `apps/web/src/features/history/components/{audit-tab.tsx,audit-row.tsx,audit-tab.test.tsx}`

**Interfaces:**
- Consumes: Task 3 `audit-event-types.json`, the orval hooks for `/audit-events` and `/audit-events/actors`, and `periodRange` and `PeriodPicker` from Task 6.
- Produces: `AREA_LABELS: Record<Area, string>` (spec §6.4 labels); `AUDIT_EVENT_LABELS: Record<string, string>`; `auditEventLabel(type: string): string` (falls back to the raw type); `detailEntries(details: unknown): {key: string; label: string; value: string | DetailEntry[]}[]`, which formats `*_vnd` with `formatVND`, ISO timestamps as local `HH:mm:ss dd/MM/yyyy`, UUIDs shortened to their first 8 characters, nested arrays and objects recursively. Route search params: `{session?: string; number?: string}`.

- [ ] **Step 1: Write the failing tests.**
  - `audit-labels.test.ts`: every entry in `audit-event-types.json` whose area is `sales`, `shift`, `preparation` or `staff` has a non-empty `AUDIT_EVENT_LABELS` entry.
  - `audit-details.test.ts`: `{applied_amount_vnd: 109000}` → "109.000 đ"; a UUID is shortened; a nested array becomes sub-entries.
  - `audit-tab.test.tsx`: the route guard redirects without `audit.inspect`; area chips map to repeated `area` params; arriving with `?session=…&number=K7Q2M9` shows a removable "Đơn K7Q2M9" chip and sends `service_session_id` with no window; a row shows time, actor name, label, and the bill number when linked; expanding shows `detailEntries`.
- [ ] **Step 2: Run** `task web:test` → FAIL.
- [ ] **Step 3: Implement.** `audit.tsx` has `beforeLoad: () => requireAnyCapability(["audit.inspect"])` and `validateSearch` for `session` and `number`. Write Vietnamese labels for every sales, shift, preparation and staff type in the JSON (about 60), in the voice of the existing UI copy (for example `CASH_PAYMENT_RECORDED` → "Thu tiền mặt", `PAYMENT_VOIDED` → "Hủy thanh toán", `SERVICE_SESSION_MERGED` → "Gộp bàn", `*.authorization_denied` → "Bị từ chối quyền").
- [ ] **Step 4: Run** `task web:test` and `task web:lint` → PASS.
- [ ] **Step 5: Commit** `feat(web): Nhật ký tab for Managers`.

### Task 9: Records, full check, UAT

**Files:**
- Modify: `spec/decisions.md` (ADR-073), `docs/backlog/phase-09-post-shift-corrections-and-audit.md`, `ROADMAP.md`, the spec's status line

- [ ] **Step 1: Append ADR-073** "Audit Events carry a Service Session link; the audit read is Manager-only." It covers the DB-trigger link and why it is a navigation aid only, the single Manager projection (answering the ticket's per-role projection question), the Cashier's current-Shift Completed Sales list as their operational history, and the retirement of `/catalog/audit-events`.
- [ ] **Step 2: Split the ticket.** Under "09a (delivered)", tick the criteria this phase meets: Manager audit inspection by identity, actor, time and event type; Cashier and Barista history limits; no PIN in audit; integration tests for authorization, filtering and projections; the Manager history interface. Leave the correction criteria under "09b, ready-for-design". In `ROADMAP.md`, the 09 row reads "09a done, 09b ready-for-design", Phase 10 stays blocked by 09b, and a "Delivered" line links the spec.
- [ ] **Step 3: Run** `task check` and `task server:test-integration-fast`, then `task codegen` followed by `git status --porcelain` → no generated drift.
- [ ] **Step 4: UAT (operator).** Run `task db:up`, `task server:run` and `task web:dev`, then:
  - Open a Shift and make one takeaway and one dine-in sale. On the dine-in sale, use Swagger to split a Check, void a Payment, comp a unit and refund it.
  - As the Cashier, find both sales by typing part of the number, then open the detail.
  - As a Manager, pick "Hôm nay", open the dine-in sale, then "Xem nhật ký của đơn này". The whole story is there with the right names.
  - Filter Nhật ký by staff and by "Ca & quỹ".
  - As a Barista, "Lịch sử" is absent and `/history` redirects to `/no-access`.
- [ ] **Step 5: Commit** `docs: record Phase 09a (ADR-073, ticket split, roadmap)`.
