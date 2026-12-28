# Configurable KDS Store Feature & Dedicated Pending Orders Screen Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Turn Bếp KDS into a Manager-controlled Store Feature (`kds`, default `true`), add a dedicated `/orders` ("Đơn đang chờ") screen with full line items and 1-step counter fulfillment (`POST /api/v1/preparation/units/fulfill`) when KDS is OFF, keep Batch Production accessible in `/manage/stock`, and extend Operations Reports to measure direct-fulfilled units accurately.

**Architecture:** `internal/platform/features` provides default-true middleware gating KDS-only routes in `internal/preparation` while `internal/preparation` owns the new `FulfillUnitsHandler` (preserving ADR-024 and ADR-027 with truthful `QUEUED/IN_PREPARATION → FULFILLED` transitions). `internal/reports` updates two sqlc queries (`ReportsGetKDSSpeed` and `ReportsGetStaffActivity`) with zero double-counting. On the web SPA (`apps/web`), `/orders` reuses `GET /sales/service-sessions` with a pure line-item projection model and orthogonal status filters, while `PosHeader`, `/kds`, and `WorkspacePicker` react immediately to the `kds` Store Feature.

**Tech Stack:** Go 1.25, Echo v4, PostgreSQL, sqlc, Swaggo, React 19, TypeScript, TanStack Router, TanStack Query, Orval, Vitest, Tailwind CSS.

**Spec:** [2026-12-28-kds-feature-and-pending-orders-screen-design.md](../specs/2026-12-28-kds-feature-and-pending-orders-screen-design.md)

## Global Constraints

- **ADR-024 (Sales / Preparation Boundary):** All `preparation_units` state transitions live in `internal/preparation`; `internal/sales` closure rules (`EvaluateClosureReadiness`) remain untouched.
- **ADR-027 (Truthful Transition History):** Never synthesize fake `IN_PREPARATION` or `READY` rows; record the actual `(prior_state, 'FULFILLED')` transition.
- **Default-True Feature Semantics:** `kds` seeds `TRUE` in DB; missing key or unloaded frontend map resolves to `true` (`EnabledOrDefault(..., true)` / `map?.["kds"] !== false`) so existing KDS deployments never flicker or break.
- **Role Boundaries:** Do not grant `preparation.operate` to `CASHIER`; `POST /preparation/units/fulfill` requires `sales.operate` and runs **only** when `kds == false`. `POST /preparation/units/cancel` stays ungated.
- **UI Copy & Tokens:** All user-facing copy is natural Vietnamese using existing shadcn/Tailwind tokens; follow `Taskfile.yml` commands (`task codegen`, `task check`, `task server:test-integration`).

## Review Focus

1. **Unpaid dine-in order waiting for drinks on `/orders`:** Must show both `Đang pha chế` and `Chờ thu tiền` badges, match both filter pills, allow `Đã giao khách` / `Giao hết món` when KDS is OFF, and show `Thu tiền` (never `Hoàn thành`) once all drinks are delivered while the Check is still open. *(Pinned in Tasks 5 & 6.)*
2. **Stale "Đã giao khách" click racing Manager enabling KDS mid-shift:** Server rejects with `409 KDS_MODE_ACTIVE`; client invalidates `GET /features` and displays a clear Vietnamese notice while hiding direct-fulfill buttons. *(Pinned in Tasks 2 & 6.)*
3. **Barista-only staff when `kds` is OFF:** Direct navigation or mid-session KDS switch-off on `/kds` redirects to `/no-access` (never `/` or `/manage`, preventing redirect loops); `/auth/workspace` hides `"Pha chế KDS"` and displays an inline explanation rather than a broken form. *(Pinned in Task 4.)*
4. **Large order (>50 active units) clicking "Giao hết món":** Backend enforces 1..50 units per request; `useFulfillUnits` automatically chunks into sequential ≤50-unit batches with distinct `request_id`s. *(Pinned in Task 5.)*
5. **Operations Report accuracy for direct-fulfilled vs KDS units:** `ReportsGetKDSSpeed` computes `avg_total_seconds` & `p90_total_seconds` via `COALESCE(ready_at, fulfilled_at) - queued_at` while keeping skipped stage timings `NULL` (rendered as `—`, never `0s` in `KdsStageChart`); `ReportsGetStaffActivity` credits `QUEUED/IN_PREPARATION → FULFILLED` without double-counting `READY → FULFILLED`. *(Pinned in Tasks 3 & 7.)*

---

## File Map

| Area | Files | Responsibility |
|---|---|---|
| DB & Features | `apps/server/internal/platform/database/migrations/000039_add_kds_feature_and_direct_fulfill.sql`<br>`apps/server/internal/platform/features/features.go`<br>`apps/server/internal/platform/features/http.go` | Seed `kds = TRUE`, relax `preparation_unit_transition_states_valid` CHECK for direct fulfill, export `KeyKDS` and `RequireEnabledOrDefault`. |
| Preparation API | `apps/server/internal/preparation/domain.go`<br>`apps/server/internal/preparation/dto.go`<br>`apps/server/internal/preparation/errors.go`<br>`apps/server/internal/preparation/fulfill.go` *(new)*<br>`apps/server/internal/preparation/http.go`<br>`apps/server/internal/preparation/routes.go` | Gate KDS-only routes on `kds = true`; implement `POST /preparation/units/fulfill` (`sales.operate`, `kds = false`). |
| Reports SQL & Codegen | `apps/server/sql/queries/reports.sql`<br>`apps/server/internal/platform/database/sqlc/*` *(generated)*<br>`apps/server/api/openapi/*` *(generated)*<br>`apps/web/src/api/generated/*` *(generated)* | Update `ReportsGetKDSSpeed` & `ReportsGetStaffActivity`; regenerate sqlc, swagger, and Orval hooks/models. |
| Frontend Feature Gate & Nav | `apps/web/src/features/store-features/lib/store-features.ts`<br>`apps/web/src/features/store-features/api/use-store-features.ts`<br>`apps/web/src/features/store-features/components/store-feature-gate.tsx`<br>`apps/web/src/components/layout/nav-items.ts`<br>`apps/web/src/components/layout/pos-header.tsx`<br>`apps/web/src/routes/_app/kds.tsx`<br>`apps/web/src/features/kds/api/use-preparation-queue.ts`<br>`apps/web/src/features/kds/api/use-preparation-actions.ts`<br>`apps/web/src/features/auth/components/workspace-picker.tsx`<br>`apps/web/src/features/history/lib/audit-labels.ts`<br>`apps/web/src/lib/error-messages.ts` | Register `kds` switch in Settings, add `/orders` nav item, hide/gate `/kds` and `"Pha chế KDS"` workspace when OFF, add audit & error labels. |
| Pending Orders Logic & Hooks | `apps/web/src/features/pending-orders/lib/line-items.ts` *(new)*<br>`apps/web/src/features/pending-orders/api/use-fulfill-units.ts` *(new)*<br>`apps/web/src/features/pending-orders/api/use-quick-close-session.ts` *(new)* | Pure line-item & orthogonal filter/badge projection, chunked fulfill mutation, idempotent direct close mutation. |
| Pending Orders Screen & Drawer | `apps/web/src/features/pending-orders/components/pending-order-card.tsx` *(new)*<br>`apps/web/src/features/pending-orders/components/pending-orders-view.tsx` *(new)*<br>`apps/web/src/routes/_app/orders.tsx` *(new)*<br>`apps/web/src/features/pos/components/pending-orders-drawer.tsx` | Full `/orders` page with line items, filters, search, direct fulfill & close, reprint menu; add "Xem toàn màn hình" shortcut to F4 drawer. |
| Inventory & Reports UI | `apps/web/src/features/inventory/components/stock-view.tsx`<br>`apps/web/src/features/reports/components/charts/kds-stage-chart.tsx`<br>`apps/web/src/features/reports/components/operations-view.tsx` | Mount `BatchProductionButton` in `/manage/stock`; render `KdsStageChart` & `OperationsPanel` cleanly when stage breakdowns are `null` / `kds` is OFF. |

---

### Task 1: Database Migration & Default-True Store Feature Middleware

**Files:**
- Create: `apps/server/internal/platform/database/migrations/000039_add_kds_feature_and_direct_fulfill.sql`
- Modify: `apps/server/internal/platform/features/features.go`
- Modify: `apps/server/internal/platform/features/http.go`
- Test: `apps/server/internal/platform/features/features_integration_test.go`

**Interfaces:**
- Produces:
  - `features.KeyKDS = "kds"` in `apps/server/internal/platform/features/features.go`
  - `features.RequireEnabledOrDefault(q *sqlc.Queries, key string, defaultVal bool) echo.MiddlewareFunc` in `apps/server/internal/platform/features/http.go`
  - Seeded row `('kds', TRUE)` in `store_features` and updated CHECK constraint `preparation_unit_transition_states_valid` allowing `('QUEUED', 'FULFILLED')` and `('IN_PREPARATION', 'FULFILLED')`.

- [ ] **Step 1: Write failing integration tests in `apps/server/internal/platform/features/features_integration_test.go`**

Add two integration tests:
- `TestKDSFeatureSeededOn`: calls `features.Enabled(ctx, queries, features.KeyKDS)` and asserts `on == true`.
- `TestRequireEnabledOrDefault`: exercises `features.RequireEnabledOrDefault(queries, features.KeyKDS, true)` via an Echo test request:
  - Returns `200` when `kds` is `true`.
  - After setting `kds = false` via `SetFeatureHandler`, returns `403` with JSON error code `"FEATURE_DISABLED"`.
  - For an unseeded key `"missing_default_on"` with `defaultVal = true`, returns `200`; with `defaultVal = false`, returns `403` `"FEATURE_DISABLED"`.

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test -count=1 -tags=integration ./internal/platform/features -run "TestKDSFeatureSeededOn|TestRequireEnabledOrDefault"` (in `apps/server`)
Expected: FAIL (`KeyKDS` / `RequireEnabledOrDefault` undefined).

- [ ] **Step 3: Create migration `000039_add_kds_feature_and_direct_fulfill.sql`**

In `apps/server/internal/platform/database/migrations/000039_add_kds_feature_and_direct_fulfill.sql`:
- Insert `('kds', TRUE)` into `store_features` with `ON CONFLICT (key) DO NOTHING`.
- Drop and recreate `preparation_unit_transition_states_valid` on `preparation_unit_transitions` keeping all 9 existing `(prior_state, resulting_state)` pairs from migration `000014` and adding `('QUEUED', 'FULFILLED')` and `('IN_PREPARATION', 'FULFILLED')`.

- [ ] **Step 4: Add `KeyKDS` and `RequireEnabledOrDefault` to `internal/platform/features`**

- In `apps/server/internal/platform/features/features.go`: add `KeyKDS = "kds"` alongside `KeyBlindShiftCount`.
- In `apps/server/internal/platform/features/http.go`: implement `RequireEnabledOrDefault(q *sqlc.Queries, key string, defaultVal bool) echo.MiddlewareFunc` calling `EnabledOrDefault(c.Request().Context(), q, key, defaultVal)` and returning the same `403 FEATURE_DISABLED` error as `RequireEnabled`. Refactor `RequireEnabled` to delegate to `RequireEnabledOrDefault(q, key, false)`.

- [ ] **Step 5: Run tests and verify they pass**

Run: `go test -count=1 -race -tags=integration ./internal/platform/features` (in `apps/server`)
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add apps/server/internal/platform/database/migrations/000039_add_kds_feature_and_direct_fulfill.sql apps/server/internal/platform/features/
git commit -m "feat(server): seed kds store feature and allow direct fulfill transitions"
```

---

### Task 2: Direct Fulfillment Command (`POST /preparation/units/fulfill`) & KDS Route Gating

**Files:**
- Create: `apps/server/internal/preparation/fulfill.go`
- Create: `apps/server/internal/preparation/fulfill_integration_test.go`
- Modify: `apps/server/internal/preparation/domain.go`
- Modify: `apps/server/internal/preparation/dto.go`
- Modify: `apps/server/internal/preparation/errors.go`
- Modify: `apps/server/internal/preparation/http.go`
- Modify: `apps/server/internal/preparation/routes.go`

**Interfaces:**
- Consumes: `features.KeyKDS`, `features.EnabledOrDefault`, `features.RequireEnabledOrDefault` (Task 1); existing `normalizeBulkSelection`, `sortedBulkSelection`, `withUnitSavepoint`, `loadUnit`, `ExecuteMutation`.
- Produces:
  - `POST /api/v1/preparation/units/fulfill` (`FulfillUnitsCommand` → `200 OK` `FulfillUnitsResponse`)
  - Domain constants: `OpFulfillUnits = "preparation.fulfill_units"`, `EventPreparationUnitFulfilled = "PREPARATION_UNIT_FULFILLED"`, `FulfillStatusFulfilled = "FULFILLED"`, `FulfillStatusFailed = "FAILED"`, `IsDirectFulfillSource(state string) bool`
  - Error sentinel: `ErrKDSModeActive` mapped to `409 Conflict`, code `"KDS_MODE_ACTIVE"`.
  - KDS-only routes gated by `features.RequireEnabledOrDefault(s.queries, features.KeyKDS, true)` (`GET /preparation/queue`, `POST /preparation/units/:unit_id/advance`, `POST /preparation/units/advance-many`, `POST /preparation/alerts/:alert_id/acknowledge`, `POST /preparation/units/:unit_id/waste`, `POST /preparation/wastes/:waste_id/remake`, `POST /preparation/units/correct-state`). `POST /preparation/units/cancel` remains ungated.

- [ ] **Step 1: Write failing integration tests in `apps/server/internal/preparation/fulfill_integration_test.go`**

Cover every contract case and Review Focus #2:
- `TestFulfillUnitsRejectedWhenKDSOn`: with default `kds = true`, `POST /api/v1/preparation/units/fulfill` as Cashier returns `409` with code `"KDS_MODE_ACTIVE"`.
- `TestKDSRoutesGatedWhenKDSOff`: toggle `kds = false`; assert `GET /preparation/queue`, `POST /preparation/units/:id/advance`, `POST /preparation/units/advance-many`, `POST /preparation/units/:id/waste`, `POST /preparation/units/correct-state` all return `403` with code `"FEATURE_DISABLED"`, while `POST /preparation/units/cancel` still succeeds (`200`) for Cashier on a `QUEUED` unit.
- `TestFulfillUnitsDirectFromAllActiveStates`: toggle `kds = false`; create 3 units in `QUEUED`, `IN_PREPARATION` (advanced before toggling KDS off), and `READY` (advanced before toggling KDS off). Call `POST /preparation/units/fulfill` as **Cashier** (`sales.operate`):
  - Returns `200`, all 3 outcomes `status == "FULFILLED"` with `unit.state == "FULFILLED"`.
  - `preparation_unit_transitions` records truthful `('QUEUED', 'FULFILLED')`, `('IN_PREPARATION', 'FULFILLED')`, `('READY', 'FULFILLED')` rows (no synthetic `IN_PREPARATION`/`READY` rows for the `QUEUED` unit; its `in_preparation_at` stays `NULL`).
  - `audit_events` records 3 `PREPARATION_UNIT_FULFILLED` rows with `prior_state` and `resulting_state = "FULFILLED"`.
  - `CloseServiceSession` immediately succeeds into a `CompletedSale`.
- `TestFulfillUnitsAuthorizationAndSavepoints`:
  - Barista-only (`preparation.operate` without `sales.operate`) gets `403`.
  - Manager (`sales.operate`) succeeds.
  - Batch with `[validQueuedID, alreadyFulfilledID, unknownID]` returns `200` with outcomes `[FULFILLED, FAILED/INVALID_TRANSITION, FAILED/UNIT_NOT_FOUND]` in caller order.
  - Replaying the same `request_id` returns the identical cached `200` response without inserting duplicate transition or audit rows.
  - Boundary validation: `0` IDs, `51` IDs, or zero UUID returns `400 INVALID_INPUT`.

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test -count=1 -tags=integration ./internal/preparation -run "TestFulfillUnits|TestKDSRoutesGated"` (in `apps/server`)
Expected: FAIL (handler/symbols not defined).

- [ ] **Step 3: Add domain constants, DTOs, and error mapping**

- `apps/server/internal/preparation/domain.go`: add `OpFulfillUnits = "preparation.fulfill_units"`, `EventPreparationUnitFulfilled = "PREPARATION_UNIT_FULFILLED"`, `FulfillStatusFulfilled = "FULFILLED"`, `FulfillStatusFailed = "FAILED"`, and `IsDirectFulfillSource(state string) bool` returning `true` for `StateQueued`, `StateInPreparation`, `StateReady`.
- `apps/server/internal/preparation/dto.go`: add `FulfillUnitsCommand`, `FulfillUnitOutcome`, `FulfillUnitsResponse` with JSON and validator tags matching the spec.
- `apps/server/internal/preparation/errors.go`: add `ErrKDSModeActive` mapped in `httpErrors` to `http.StatusConflict`, code `"KDS_MODE_ACTIVE"`.

- [ ] **Step 4: Implement `FulfillUnitsHandler` in `apps/server/internal/preparation/fulfill.go`**

Implement `NewFulfillUnitsHandler(runner *Runner) *FulfillUnitsHandler` and `Handle(ctx, actor, cmd) (int, FulfillUnitsResponse, error)`:
- Validate request bounds (`1..50` non-zero UUIDs, non-nil `RequestID`), deduplicate via `normalizeBulkSelection`, lock in `sortedBulkSelection` order.
- Inside `ExecuteMutation` (`Required: []string{CapSalesOperate}`): check `features.EnabledOrDefault(ctx, mc.Queries, features.KeyKDS, true)` and return `ErrKDSModeActive` if `true`.
- Inside `withUnitSavepoint` per locked unit: `LockPreparationUnit` → check `IsDirectFulfillSource(unit.State)` → `GetPreparationCurrentTime` → `SetPreparationUnitState(unit.ID, StateFulfilled, occurredAt)` → `InsertPreparationUnitTransition` → `loadUnit`.
- Batch-insert `EventPreparationUnitFulfilled` audit rows via `InsertAuditEventsBatch` (same pattern as `writeAdvanceAudits`).

- [ ] **Step 5: Wire routes and HTTP handler in `routes.go` and `http.go`**

- Store `queries *sqlc.Queries` on `preparation.Slices` in `routes.go`; initialize `FulfillUnits: NewFulfillUnitsHandler(runner)`.
- Add `kdsGate := features.RequireEnabledOrDefault(s.queries, features.KeyKDS, true)` and attach it after `RequireCapability(CapPreparationOperate)` on the 7 KDS-only routes.
- Register `v1.POST("/preparation/units/fulfill", s.handleFulfillUnits, authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))` before `/preparation/units/:unit_id/...`.
- Add `handleFulfillUnits` with full Swaggo annotations (`@Router /preparation/units/fulfill [post]`) in `apps/server/internal/preparation/http.go`.

- [ ] **Step 6: Run all preparation & sales integration tests**

Run: `go test -count=1 -race -tags=integration ./internal/preparation ./internal/sales` (in `apps/server`)
Expected: PASS (all new tests and all existing KDS/sales tests green because `kds` defaults to `true`).

- [ ] **Step 7: Commit**

```bash
git add apps/server/internal/preparation/
git commit -m "feat(preparation): add direct fulfill command and gate KDS routes on kds feature"
```

---

### Task 3: Operations Report Queries (`ReportsGetKDSSpeed` & `ReportsGetStaffActivity`) & Full Codegen

**Files:**
- Modify: `apps/server/sql/queries/reports.sql`
- Regenerate: `apps/server/internal/platform/database/sqlc/*`, `apps/server/api/openapi/*`, `apps/web/src/api/generated/*`
- Test: `apps/server/internal/reports/operations_integration_test.go`

**Interfaces:**
- Consumes: Direct fulfill transitions `('QUEUED', 'FULFILLED')` and `('IN_PREPARATION', 'FULFILLED')` (Tasks 1–2).
- Produces:
  - Updated `ReportsGetKDSSpeed` & `ReportsGetStaffActivity` sqlc queries.
  - Generated Orval frontend client `usePostPreparationUnitsFulfill`, `postPreparationUnitsFulfill`, and models `PreparationFulfillUnitsCommand`, `PreparationFulfillUnitsResponse`, `PreparationFulfillUnitOutcome`.

- [ ] **Step 1: Write failing integration test in `apps/server/internal/reports/operations_integration_test.go`**

Add `TestOperationsReportDirectFulfilledUnits` (pins Review Focus #5):
- Scenario A (KDS OFF, direct fulfill): seed a `QUEUED` unit fulfilled directly (`QUEUED → FULFILLED` at `queued_at + 120s`) by Cashier A, and a second unit advanced to `IN_PREPARATION` at `+30s` then directly fulfilled (`IN_PREPARATION → FULFILLED` at `+90s`) by Cashier A.
  - Assert `kds.total_units == 2`, `kds.fulfilled_units == 2`.
  - Assert `kds.avg_total_seconds` equals average of `120` and `90` (`105`), `kds.p90_total_seconds` is non-nil (`117`), `kds.avg_prep_seconds == nil`, `kds.avg_handoff_seconds == nil`.
  - Assert Cashier A's `units_prepared_count == 2`.
- Scenario B (KDS ON, normal flow): add a third unit going `QUEUED → IN_PREPARATION (+10s) → READY (+40s) → FULFILLED (+60s)` by Barista B.
  - Assert that unit's total time uses `ready_at - queued_at` (`40s`, not `60s`) and Barista B's `units_prepared_count == 1` (never `2` — `READY → FULFILLED` is not double-counted).

- [ ] **Step 2: Run test to verify it fails**

Run: `go test -count=1 -tags=integration ./internal/reports -run TestOperationsReportDirectFulfilledUnits` (in `apps/server`)
Expected: FAIL (`avg_total_seconds` ignores direct-fulfilled units and Cashier A's `units_prepared_count == 0`).

- [ ] **Step 3: Update `apps/server/sql/queries/reports.sql`**

- In `ReportsGetKDSSpeed`, update `total_stats` CTE to compute `COALESCE(ready_at, fulfilled_at)` where `COALESCE(ready_at, fulfilled_at) IS NOT NULL AND COALESCE(ready_at, fulfilled_at) >= queued_at`. Leave `wait_stats`, `prep_stats`, `handoff_stats` unchanged.
- In `ReportsGetStaffActivity`, update `prepared_by_staff` CTE `WHERE` clause to:
  ```sql
  WHERE (
      (prior_state = 'IN_PREPARATION' AND resulting_state = 'READY')
      OR (prior_state IN ('QUEUED', 'IN_PREPARATION') AND resulting_state = 'FULFILLED')
  )
    AND occurred_at >= $1::timestamptz
    AND occurred_at < $2::timestamptz
  ```

- [ ] **Step 4: Run `task codegen` to regenerate sqlc, Swagger, and Orval client**

Run: `task codegen` (at repo root)
Expected: exit 0; `apps/server/internal/platform/database/sqlc/reports.sql.go`, `apps/server/api/openapi/swagger.*`, and `apps/web/src/api/generated/endpoints/preparation/preparation.ts` now include `postPreparationUnitsFulfill` / `usePostPreparationUnitsFulfill`.

- [ ] **Step 5: Run report unit + integration tests and swagger test**

Run: `go test -count=1 -race -tags=integration ./internal/reports ./internal/preparation -run "TestOperations|TestSwagger"` (in `apps/server`)
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add apps/server/sql/queries/reports.sql apps/server/internal/platform/database/sqlc/ apps/server/api/openapi/ apps/web/src/api/generated/ apps/server/internal/reports/operations_integration_test.go
git commit -m "feat(reports): include direct-fulfilled units in operations report and regenerate API client"
```

---

### Task 4: Frontend Store Feature `kds`, Navigation, `/kds` Gate, Workspace Picker & Labels

**Files:**
- Modify: `apps/web/src/features/store-features/lib/store-features.ts`
- Modify: `apps/web/src/features/store-features/api/use-store-features.ts`
- Modify: `apps/web/src/features/store-features/components/store-feature-gate.tsx`
- Modify: `apps/web/src/components/layout/nav-items.ts`
- Modify: `apps/web/src/components/layout/pos-header.tsx`
- Modify: `apps/web/src/routes/_app/kds.tsx`
- Modify: `apps/web/src/features/kds/api/use-preparation-queue.ts`
- Modify: `apps/web/src/features/kds/api/use-preparation-actions.ts`
- Modify: `apps/web/src/features/auth/components/workspace-picker.tsx`
- Modify: `apps/web/src/features/history/lib/audit-labels.ts`
- Modify: `apps/web/src/lib/error-messages.ts`
- Tests:
  - Modify/Create: `apps/web/src/features/store-features/lib/store-features.test.ts`
  - Create/Modify: `apps/web/src/components/layout/nav-items.test.ts`
  - Create/Modify: `apps/web/src/features/auth/components/workspace-picker.test.tsx`

**Interfaces:**
- Produces:
  - `KDS_FEATURE = "kds"`, `isKdsEnabled(map: FeatureMap | undefined): boolean` (`map?.[KDS_FEATURE] !== false`), `useKdsEnabled(): boolean`
  - `kdsDisabledRedirectTarget(capabilities: readonly string[]): "/orders" | "/no-access"`
  - `visibleNavItems(held: readonly string[], featureMap?: FeatureMap): NavItem[]` (includes `{ to: "/orders", label: "Đơn đang chờ", icon: ClipboardList, capabilities: ["sales.operate"] }`; hides `/kds` when `!isKdsEnabled(featureMap)`)
  - `StoreFeatureGate` accepting optional `defaultEnabled?: boolean` and `redirectTo?: string`.

- [ ] **Step 1: Write failing unit/component tests**

- In `store-features.test.ts`: assert `isKdsEnabled(undefined) === true`, `isKdsEnabled({}) === true`, `isKdsEnabled({ kds: true }) === true`, `isKdsEnabled({ kds: false }) === false`; assert `STORE_FEATURES` includes `key: "kds"` with label `"Bếp KDS"`; assert `kdsDisabledRedirectTarget(["sales.operate"]) === "/orders"` and `kdsDisabledRedirectTarget(["preparation.operate"]) === "/no-access"` (Review Focus #3).
- In `nav-items.test.ts`: assert `visibleNavItems(["sales.operate", "preparation.operate"], { kds: true })` includes both `/orders` and `/kds`; with `{ kds: false }` includes `/orders` and omits `/kds`; with `undefined` includes both.
- In `workspace-picker.test.tsx`: when `kds: false`:
  - Hides `"Pha chế KDS"` card.
  - When remembered workspace is `"preparation"` and user has `sales.operate`, defaults selection to `"cashier"`.
  - When user is Barista-only (`["preparation.operate"]`, no `sales.operate`, no `MANAGER` role), renders inline notice explaining Bếp KDS is turned off and disables submit (Review Focus #3).

- [ ] **Step 2: Run tests to verify they fail**

Run: `bun run test src/features/store-features src/components/layout/nav-items.test.ts src/features/auth/components/workspace-picker.test.tsx` (in `apps/web`)
Expected: FAIL.

- [ ] **Step 3: Implement `kds` Store Feature helpers, gate, nav items, `/kds` guard, workspace picker, and labels**

- `store-features.ts`: add `KDS_FEATURE = "kds"`, `isKdsEnabled`, `kdsDisabledRedirectTarget`, optional `defaultEnabled` parameter on `gateDecision`, and the `Bếp KDS` entry in `STORE_FEATURES` (verbatim copy from spec §5.1).
- `use-store-features.ts`: add `useKdsEnabled()` and `requireKdsFeature()` (loads `/features`, defaults `true` on error/missing key, redirects to `kdsDisabledRedirectTarget(capabilities)` when `map[KDS_FEATURE] === false`).
- `store-feature-gate.tsx`: add optional `defaultEnabled = false` and `redirectTo = "/manage"` props.
- `nav-items.ts` & `pos-header.tsx`: add `"/orders"` to `NavItem["to"]` and `NAV_ITEMS` right after `"/tables"`; filter `"/kds"` via `isKdsEnabled(featureMap)`; pass `useStoreFeatures().map` from `PosHeader`. *(Note: keep route type happy by creating a minimal placeholder `apps/web/src/routes/_app/orders.tsx` or declaring it cleanly — if TanStack Router routeTree needs `/orders` to typecheck in this task, create the stub route in `apps/web/src/routes/_app/orders.tsx` guarded by `requireCapability("sales.operate")` now and fill it in Task 6.)*
- `routes/_app/kds.tsx`: chain `await requireKdsFeature()` after `requireCapability("preparation.operate")` in `beforeLoad`, and wrap `<KdsView>` in `<StoreFeatureGate featureKey={KDS_FEATURE} defaultEnabled redirectTo={kdsDisabledRedirectTarget(capabilities)}>`.
- `use-preparation-queue.ts` & `use-preparation-actions.ts`: on `isFeatureDisabledError(error)`, invalidate `getGetFeaturesQueryKey()`.
- `workspace-picker.tsx`: read `useStoreFeatures()`, filter `"preparation"` out of visible choices when `!isKdsEnabled(map)`, filter choices by user capability/role when falling back from `"preparation"`, and render the Barista-only disabled notice when zero choices remain.
- `audit-labels.ts`: add `PREPARATION_UNIT_FULFILLED: "Giao món trực tiếp"`.
- `error-messages.ts`: add `KDS_MODE_ACTIVE: "Bếp KDS đang bật, vui lòng thao tác trên màn hình Bếp KDS."`.

- [ ] **Step 4: Run targeted tests and web lint**

Run: `bun run test src/features/store-features src/components/layout src/features/auth src/features/kds; bun run lint` (in `apps/web`)
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add apps/web/src/features/store-features/ apps/web/src/components/layout/ apps/web/src/routes/_app/kds.tsx apps/web/src/routes/_app/orders.tsx apps/web/src/routeTree.gen.ts apps/web/src/features/kds/ apps/web/src/features/auth/ apps/web/src/features/history/lib/audit-labels.ts apps/web/src/lib/error-messages.ts
git commit -m "feat(web): gate KDS screen and workspace behind kds store feature and add orders nav tab"
```

---

### Task 5: Pending Orders Line-Item Projection Model & Fulfillment / Quick-Close Hooks

**Files:**
- Create: `apps/web/src/features/pending-orders/lib/line-items.ts`
- Create: `apps/web/src/features/pending-orders/lib/line-items.test.ts`
- Create: `apps/web/src/features/pending-orders/api/use-fulfill-units.ts`
- Create: `apps/web/src/features/pending-orders/api/use-fulfill-units.test.ts`
- Create: `apps/web/src/features/pending-orders/api/use-quick-close-session.ts`

**Interfaces:**
- Consumes: `SalesServiceSessionResponse`, `toPendingOrders` (`@/features/pos/lib/pending-orders`), `selectOpenCheck`, `hasUnsubmittedWork` (`@/features/pos/lib/phase`), generated `postPreparationUnitsFulfill` & `usePostSalesServiceSessionsIdClose`.
- Produces:
  - `PendingOrderLineItem`, `PendingOrderStatusBadge`, `PendingOrderStatusFilter` (`"all" | "in_preparation" | "ready_to_close" | "awaiting_payment" | "other"`), `PendingOrderModeFilter` (`"all" | "TAKEAWAY" | "DINE_IN"`), `PendingOrderCardModel`
  - `projectSessionLineItems(session: SalesServiceSessionResponse): PendingOrderLineItem[]`
  - `buildPendingOrderCards(sessions: SalesServiceSessionResponse[] | undefined): PendingOrderCardModel[]`
  - `filterPendingOrderCards(cards: readonly PendingOrderCardModel[], filters: { mode: PendingOrderModeFilter; status: PendingOrderStatusFilter; query: string }): PendingOrderCardModel[]`
  - `countByStatusFilter(cards: readonly PendingOrderCardModel[]): Record<PendingOrderStatusFilter, number>`
  - `useFulfillUnits(): { fulfillUnits: (unitIds: string[], sessionId?: string) => Promise<FulfillUnitsResult>; isPending: boolean; pendingUnitIds: ReadonlySet<string> }`
  - `useQuickCloseSession(): { closeSession: (sessionId: string) => Promise<QuickCloseResult>; closingSessionId: string | null }`

- [ ] **Step 1: Write failing unit tests in `line-items.test.ts` and `use-fulfill-units.test.ts`**

- In `line-items.test.ts` (pins Review Focus #1):
  - Groups 3 units with same `order_item_id` into 1 `submitted` line item with `quantity: 3`, `activeUnitIds` containing only `QUEUED`/`IN_PREPARATION`/`READY` IDs, `fulfilledCount`, and per-state breakdown counts.
  - Separates `priority === "REMAKE"` units into a distinct line item flagged `isRemake: true`.
  - Excludes `CANCELLED`/`WASTED` units from `activeUnitIds`; marks line as cancelled/wasted when all units are cancelled/wasted; shows partial cancellation cleanly when 1 of 2 units is cancelled.
  - Includes unsubmitted committed allocations (`!submitted && !withdrawn`) as `kind: "unsubmitted"` and editable draft items as `kind: "draft"`.
  - **Dine-in dual-badge & orthogonal filter test:** An unpaid dine-in session with `QUEUED` units produces badges `["IN_PREPARATION", "AWAITING_PAYMENT"]`, matches BOTH `status: "in_preparation"` AND `status: "awaiting_payment"`, has `allActiveUnitIds.length > 0`, and once all units become `FULFILLED` while the check is still `OPEN`, produces badge `["AWAITING_PAYMENT"]` only (never `"READY_TO_CLOSE"`).
  - Search filters case-insensitively by `serviceNumber`, `tableLabel`, and any line item's `itemName`.
- In `use-fulfill-units.test.ts` (pins Review Focus #4 & #2):
  - Passing 65 unit IDs issues 2 sequential `postPreparationUnitsFulfill` calls (50 IDs, then 15 IDs) with distinct `request_id`s.
  - When server responds with `409 KDS_MODE_ACTIVE`, invalidates `getGetFeaturesQueryKey()` and returns `{ ok: false, kdsModeActive: true, message }`.
  - When all outcomes return `FAILED / INVALID_TRANSITION` (concurrent already-fulfilled race), invalidates sessions query and returns `{ ok: true, fulfilledCount: 0, alreadyHandled: true }`.

- [ ] **Step 2: Run tests to verify they fail**

Run: `bun run test src/features/pending-orders` (in `apps/web`)
Expected: FAIL (files not found).

- [ ] **Step 3: Implement `line-items.ts`, `use-fulfill-units.ts`, and `use-quick-close-session.ts`**

- `line-items.ts`: implement pure projection, orthogonal badge derivation (`hasActiveUnits`, `hasOpenCheck`, `hasUnsubmittedWork`, `hasEditableDraft`), filter predicates, counts, and search.
- `use-fulfill-units.ts`: chunk into batches of `50` (`FULFILL_BATCH_SIZE = 50`), track in-flight `pendingUnitIds`, invalidate `getGetSalesServiceSessionsQueryKey()` (+ session detail key when provided) on settle, handle `409 KDS_MODE_ACTIVE` by invalidating `getGetFeaturesQueryKey()`.
- `use-quick-close-session.ts`: maintain a per-session `request_id` map (cleared on success) so retries are idempotent; call `postSalesServiceSessionsIdClose`; invalidate sessions and completed-sales queries on success.

- [ ] **Step 4: Run tests and verify they pass**

Run: `bun run test src/features/pending-orders` (in `apps/web`)
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add apps/web/src/features/pending-orders/
git commit -m "feat(web): add pending orders line-item projection and direct fulfill hooks"
```

---

### Task 6: Dedicated Pending Orders Screen (`/orders`) & F4 Drawer Shortcut

**Files:**
- Create: `apps/web/src/features/pending-orders/components/pending-order-card.tsx`
- Create: `apps/web/src/features/pending-orders/components/pending-orders-view.tsx`
- Create: `apps/web/src/features/pending-orders/components/pending-orders-view.test.tsx`
- Modify: `apps/web/src/routes/_app/orders.tsx`
- Modify: `apps/web/src/features/pos/components/pending-orders-drawer.tsx`
- Modify: `apps/web/src/features/pos/components/pending-orders-drawer.test.tsx`

**Interfaces:**
- Consumes: `PendingOrderCardModel`, `buildPendingOrderCards`, `filterPendingOrderCards`, `countByStatusFilter`, `useFulfillUnits`, `useQuickCloseSession` (Task 5); `useKdsEnabled` (Task 4); `useActiveSessions`, `selectPosSession`, `useOperationalPrint`, `useCustomerPrint`, `PrintActionMenu`, `BatchProductionButton`.
- Produces:
  - `PendingOrdersView({ headerActions?: ReactNode })` mounted on `/orders`
  - `PendingOrdersDrawer` header link `"Xem toàn màn hình"` navigating to `/orders`.

- [ ] **Step 1: Write failing component tests in `pending-orders-view.test.tsx` and update `pending-orders-drawer.test.tsx`**

- In `pending-orders-view.test.tsx`:
  - Renders full line items (item name, quantity, size, modifiers, preparation note) for active sessions.
  - When `kds` is **OFF**: shows **"Đã giao khách"** on each active line item and **"Giao hết món"** on the card footer; clicking **"Đã giao khách"** invokes `fulfillUnits` with that line's `activeUnitIds`; clicking **"Giao hết món"** invokes `fulfillUnits` with `card.allActiveUnitIds`.
  - When `kds` is **ON**: renders live KDS state badges (`Chờ pha`, `Đang pha`, `Đã xong`, `Đã giao`) and renders **no** `"Đã giao khách"` or `"Giao hết món"` buttons.
  - When `card.phase === "READY_TO_CLOSE"`: renders **"Hoàn thành"** button (both KDS ON and OFF) and invokes `closeSession(sessionId)`.
  - For unpaid dine-in with active units (Review Focus #1): renders both `"Đang pha chế"` and `"Chờ thu tiền"` badges, shows both under the `"Đang pha chế"` filter, and when all units are fulfilled (check still open) shows **"Thu tiền"** (navigating to `/` after `selectPosSession`) instead of **"Hoàn thành"**.
  - Service mode filter (`Mang về` / `Tại chỗ`), status filter, and search input narrow cards accurately.
- In `pending-orders-drawer.test.tsx`:
  - Verifies `"Xem toàn màn hình"` button in the drawer header closes the drawer and navigates to `/orders`.

- [ ] **Step 2: Run tests to verify they fail**

Run: `bun run test src/features/pending-orders/components src/features/pos/components/pending-orders-drawer.test.tsx` (in `apps/web`)
Expected: FAIL.

- [ ] **Step 3: Build `PendingOrderCard`, `PendingOrdersView`, `/orders` route, and F4 drawer link**

- `pending-order-card.tsx`:
  - Header: `#serviceNumber` (+ `tableLabel` for dine-in), service mode pill, orthogonal status badge(s), elapsed time (`formatAge`), and `formatVND(totalVnd)`.
  - Body: full line-item list (`PendingOrderLineItem[]`) showing quantity × name, `Size · Modifiers`, italic `Ghi chú`, Remake badge if `isRemake`, partial progress (`1/2 đã giao`) or KDS state breakdown chips; when `!kdsEnabled && line.activeUnitIds.length > 0`, show compact 44px touch-friendly **"Đã giao khách"** button.
  - Footer: progress text (`done/total món xong`), secondary **"Mở POS"** button + operational reprint buttons (when enabled), and primary CTA (`Hoàn thành` → `Giao hết món` when `!kdsEnabled` → `Thu tiền` → `Mở trên POS`).
- `pending-orders-view.tsx`:
  - Top bar with title **"Đơn đang chờ"**, count & ready-to-close badges, `"Chế độ giao món trực tiếp"` pill when `!kdsEnabled`, `headerActions` slot, service-mode pills, orthogonal status filter pills with counts, and search box.
  - Responsive grid of `PendingOrderCard`s with loading skeleton, error + retry banner, empty state, and non-blocking success/error toast (with quick "In hóa đơn" trigger when a sale closes if appropriate).
  - Wires `useOperationalPrint` & `useCustomerPrint` so reprint actions match `PendingOrderRow`.
- `apps/web/src/routes/_app/orders.tsx`: render `<OrdersPage />` guarded by `requireCapability("sales.operate")`, passing `headerActions={!kdsEnabled ? <BatchProductionButton /> : undefined}` into `<PendingOrdersView />`.
- `apps/web/src/features/pos/components/pending-orders-drawer.tsx`: add **"Xem toàn màn hình"** button in `SheetHeader` that calls `onClose()` and `navigate({ to: "/orders" })`.

- [ ] **Step 4: Run tests and web lint**

Run: `bun run test src/features/pending-orders src/features/pos/components/pending-orders-drawer.test.tsx; bun run lint` (in `apps/web`)
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add apps/web/src/features/pending-orders/ apps/web/src/routes/_app/orders.tsx apps/web/src/features/pos/components/pending-orders-drawer.tsx apps/web/src/features/pos/components/pending-orders-drawer.test.tsx
git commit -m "feat(web): add dedicated pending orders screen with line items and direct fulfillment"
```

---

### Task 7: Inventory `BatchProductionButton` in `/manage/stock` & Operations Report UI Polish

**Files:**
- Modify: `apps/web/src/features/inventory/components/stock-view.tsx`
- Modify: `apps/web/src/features/reports/components/charts/kds-stage-chart.tsx`
- Modify: `apps/web/src/features/reports/components/operations-view.tsx`
- Tests:
  - Modify/Create: `apps/web/src/features/inventory/components/stock-view.test.tsx` (or existing inventory component test file)
  - Modify: `apps/web/src/features/reports/components/reports-views.test.tsx`

**Interfaces:**
- Consumes: `BatchProductionButton` (`@/features/inventory/components/batch-production-dialog`), `useKdsEnabled` (Task 4).
- Produces:
  - `BatchProductionButton` always accessible inside `/manage/stock` (self-guarded by `INVENTORY_FEATURE` + `inventory.record_batches`).
  - `KdsStageChart` & `OperationsPanel` handling null intermediate KDS stage timings cleanly (`—`, no empty 0-width stage bar or fake `0s` cells) and adapting section titles when `!kdsEnabled`.

- [ ] **Step 1: Write failing component tests**

- In `reports-views.test.tsx` (pins Review Focus #5):
  - Render `OperationsPanel` (both `view="chart"` and `view="table"`) with `kds = { total_units: 5, fulfilled_units: 5, avg_total_seconds: 105, p90_total_seconds: 130, avg_wait_seconds: null, avg_prep_seconds: null, avg_handoff_seconds: null }`.
  - Assert `Tổng thời gian ra món TB` and `P90` render formatted durations (not empty state), and intermediate stage cells show `"—"` (never `"0s"`).
  - Assert when `kds` feature is OFF, section heading reads `"Tốc độ ra món"` (not `"(KDS)"`).
- In inventory stock view tests:
  - Assert `StockView` renders the `"Nấu mẻ"` button (`BatchProductionButton`) when `inventory` is ON and session holds `inventory.record_batches` (even when `kds` is OFF).

- [ ] **Step 2: Run tests to verify they fail**

Run: `bun run test src/features/reports/components/reports-views.test.tsx src/features/inventory` (in `apps/web`)
Expected: FAIL.

- [ ] **Step 3: Update `stock-view.tsx`, `kds-stage-chart.tsx`, and `operations-view.tsx`**

- `stock-view.tsx`: render `<BatchProductionButton />` in the top action toolbar beside `"Nhập hàng"` and `"Điều chỉnh"`.
- `kds-stage-chart.tsx`:
  - Keep `hasTiming = stagesSum > 0 || total > 0`.
  - Only render the 3-segment stacked bar when `stagesSum > 0`; when `stagesSum === 0` (direct-fulfill period), hide the empty stacked bar and pass raw nullable `waitSeconds` / `prepSeconds` / `handoffSeconds` into `formatDurationSeconds(...)` so skipped stages display `"—"` instead of `"0s"`.
- `operations-view.tsx`: read `useKdsEnabled()` and pass `"Tốc độ ra món"` / `"Cấu trúc thời gian ra món"` when `!kdsEnabled` (keeping `"(KDS)"` labels when `kdsEnabled`).

- [ ] **Step 4: Run full verification suite**

Run at repo root:
- `task check`
- `task server:test-integration`
- `task web:build`
Expected: ALL PASS (zero lint errors, zero type errors, all Go unit + integration tests and web tests green).

- [ ] **Step 5: Commit**

```bash
git add apps/web/src/features/inventory/ apps/web/src/features/reports/
git commit -m "feat(web): mount batch production in stock view and adapt operations report for direct fulfillment"
```
