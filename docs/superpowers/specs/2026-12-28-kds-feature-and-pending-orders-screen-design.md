# Configurable KDS Store Feature & Dedicated Pending Orders Screen — Design Specification

- **Date:** 2026-12-28
- **Status:** Approved
- **Scope:** Store Feature switch `kds` ("Bếp KDS", seeded `true`), direct 1-step counter fulfillment endpoint `POST /api/v1/preparation/units/fulfill` (when `kds` is OFF), KDS route/API/workspace gating, Operations Report support for direct-fulfilled units (`ReportsGetKDSSpeed` & `ReportsGetStaffActivity`), `BatchProductionButton` availability in `/manage/stock` (and `/orders` when `kds` is OFF), and a new dedicated Pending Orders screen (`/orders` — "Đơn đang chờ") displaying full line items for every active Service Session.

---

## 1. Intent & Why

Currently, **Bếp KDS** (`/kds`) is unconditionally required for every cafe using Open POS:
- Every submitted Order creates `PreparationUnit` rows in `QUEUED`.
- `EvaluateClosureReadiness` blocks closing a `ServiceSession` into a `CompletedSale` until every `PreparationUnit` reaches a terminal state (`FULFILLED`, `CANCELLED`, or `WASTED`).
- Only `/kds` (which requires `preparation.operate`, a capability `CASHIER` does not hold) can advance units through the 3-step chain `QUEUED → IN_PREPARATION → READY → FULFILLED`.
- Meanwhile, the cashier's **"Đơn đang chờ"** view is only a narrow slide-over drawer (`PendingOrdersDrawer`, opened via F4 on `/`) showing a truncated 1-line summary (`"Cà phê sữa, Trà đào +2 món"`) with no individual line items and no direct completion controls.

For **small cafes** operating from a single counter (no dedicated kitchen/bar display tablet), a separate KDS screen adds unnecessary friction. Operators want:
1. A **store-wide Manager switch** to turn **Bếp KDS** OFF (or back ON) in **Quản lý > Cài đặt > Tính năng cửa hàng**, hiding the KDS screen and KDS workspace when not needed.
2. A **dedicated "Đơn đang chờ" (`/orders`) screen** available at all times (whether KDS is ON or OFF) that lists every active order with its **full line items** (item name, quantity, size, modifiers, preparation note, and status).
3. When **KDS is OFF**, a fast, counter-friendly workflow on `/orders`: after the cashier creates/submits an order, it appears in **Đơn đang chờ** as **Đang pha chế**; staff tap **"Đã giao khách"** on each line item (or **"Giao hết món"** for the whole order), and once all items are delivered and paid, tap **"Hoàn thành"** right there to close the sale.

---

## 2. Goals, Non-Goals, and Anti-Goals

### Goals
- Add a Manager-controlled Store Feature **`kds`** (default `true` for backward compatibility) in **Quản lý > Cài đặt > Tính năng cửa hàng**.
- Gate KDS UI surfaces (`/kds` navigation tab, `/kds` route, and the `"Pha chế KDS"` option in `/auth/workspace`) and KDS-only backend endpoints behind `kds = true`.
- Keep `POST /api/v1/preparation/units/cancel` (`sales.operate`) working regardless of `kds`, and keep `preparation_stations` independent so cafes without KDS can still split thermal kitchen tickets if desired.
- Add `POST /api/v1/preparation/units/fulfill` in `internal/preparation` allowing staff with `sales.operate` (Cashiers and Managers) to directly transition active units (`QUEUED`, `IN_PREPARATION`, `READY`) to `FULFILLED` in 1 step **only when `kds` is OFF**.
- Build a dedicated **`/orders` ("Đơn đang chờ")** screen accessible to `sales.operate`, always shown as a top-level tab in `PosHeader`, displaying full line items for both Takeaway and Dine-In active sessions with realtime updates.
- Support direct **"Đã giao khách"** (per line item) and **"Giao hết món"** (whole order) actions on `/orders` when `kds` is OFF, and direct **"Hoàn thành"** (session closure) on `/orders` whenever a session is `READY_TO_CLOSE` (both when `kds` is ON and OFF).
- Keep **Nấu mẻ** (`BatchProductionButton`) accessible when `inventory` is ON and `kds` is OFF by mounting it in `/manage/stock` (and in `/orders` header actions when `kds` is OFF).
- Update **Báo cáo Vận hành** (`ReportsGetKDSSpeed` & `ReportsGetStaffActivity`) so direct-fulfilled units contribute truthfully to total completion time (`avg_total_seconds`, `p90_total_seconds`) and staff prepared-unit counts without double-counting KDS units or fabricating intermediate stage timings.
- Keep the existing F4 **`PendingOrdersDrawer`** on `/` as a compact quick-switcher with a button to jump to the full `/orders` screen.

### Non-Goals
- Do **not** weaken `CloseServiceSession` (`EvaluateClosureReadiness`): a `ServiceSession` still requires every `PreparationUnit` to reach a terminal state and every Check to settle with zero pending refund before closing.
- Do **not** give `CASHIER` the `preparation.operate` capability or open KDS-only flows (Waste, Remake, State Correction, KDS Queue) to Cashiers.
- Do **not** build an embedded payment modal inside `/orders` — collecting payment or editing drafts navigates to `/` with that session selected (`selectPosSession`), preserving one canonical checkout path.
- Do **not** alter inventory consumption timing (consumption still records at Submit and voids on Cancellation as today).

### Anti-Goals (Failure Conditions)
- **Stuck orders when toggling KDS mid-shift:** Turning `kds` OFF while orders already have units in `IN_PREPARATION` or `READY` must never leave those sessions unclosable.
- **Bypassing KDS when KDS is ON:** When `kds` is ON, `POST /api/v1/preparation/units/fulfill` must reject requests server-side so counter staff cannot silently skip the kitchen workflow.
- **Fake preparation history:** Recording synthetic `IN_PREPARATION` / `READY` transitions that never occurred. Direct counter fulfillment must record the truthful single transition (`QUEUED → FULFILLED`, `IN_PREPARATION → FULFILLED`, or `READY → FULFILLED`).
- **Role redirect loops:** Redirecting a Barista-only account (holding `preparation.operate` without `sales.operate` or `manage`) from `/kds` to `/` or `/manage` when `kds` is turned OFF, which would trigger infinite redirects.

---

## 3. Constraints & Architectural Alignment

- **ADR-024 (Sales / Preparation Boundary):** `internal/sales` creates `PreparationUnit` rows at Submit and inspects their state at closure; `internal/preparation` owns **all** `preparation_units` state transitions. The new direct fulfillment command therefore lives in `internal/preparation`, never in `internal/sales`.
- **ADR-027 (Preparation Transition History as Business Data):** `preparation_unit_transitions` is part of the `CompletedSale` record. Its CHECK constraint (`preparation_unit_transition_states_valid`) currently admits only `('READY', 'FULFILLED')` for fulfillment and must be extended via migration to also admit `('QUEUED', 'FULFILLED')` and `('IN_PREPARATION', 'FULFILLED')`.
- **Store Features Pattern (`internal/platform/features` & `features/store-features`):**
  - Unlike opt-in features (`inventory`, `guest_qr_order`) that default to `false`, `kds` is a pre-existing core capability seeded `TRUE` (matching `blind_shift_count` in migration `000038`).
  - Backend checks use `features.EnabledOrDefault(ctx, q, features.KeyKDS, true)` and a matching route middleware `features.RequireEnabledOrDefault(q, features.KeyKDS, true)` returning `403 FEATURE_DISABLED` when OFF.
  - Frontend reads `isKdsEnabled(map)` returning `map?.[KDS_FEATURE] !== false` so KDS does not flicker away while `/features` is still loading.
- **Realtime Change Signals (ADR-079):** `wireChanges` already publishes `features` (invalidating `/features`) and `preparation` (invalidating `KDS_QUEUE`, `SESSIONS`, `TABLE_MAP`) after commit. No new change topic is required.
- **Existing Read Projection Reuse:** `GET /api/v1/sales/service-sessions` (`ServiceSessionResponse`) already projects `draft`, `checks` (with `allocations`), `orders` (with `items`), and `preparation_units` (with `id`, `order_item_id`, `unit_number`, `state`, `item_name`, `size_name`, `modifiers`, `preparation_note`, `queued_at`, `priority`, `station_name`). `/orders` requires no new backend read endpoint.

---

## 4. Approaches Considered

### Approach 1 — Dedicated `POST /api/v1/preparation/units/fulfill` Command (when `kds` is OFF) + Always-On `/orders` Screen *(Selected)*
- Seed Store Feature `kds` (`TRUE` by default).
- Gate KDS-only routes & UI surfaces on `kds = true`.
- Add `POST /api/v1/preparation/units/fulfill` in `internal/preparation` requiring `sales.operate` and `kds = false`, atomically moving active units (`QUEUED` / `IN_PREPARATION` / `READY`) straight to `FULFILLED` with truthful transition rows and `PREPARATION_UNIT_FULFILLED` audit events.
- Add an always-visible `/orders` ("Đơn đang chờ") tab showing full line items; when `kds` is OFF it reveals 1-tap **"Đã giao khách"** (per line item) and **"Giao hết món"** (per order), plus **"Hoàn thành"** once ready to close.
- **Trade-offs:** Adds one migration, one backend command, and Swagger/Orval regeneration, while keeping domain boundaries, closure invariants, audit trails, and role permissions clean and truthful.

### Approach 2 — Auto-Fulfill Inside `CloseServiceSession` When `kds` is OFF *(Rejected)*
- Skip per-item fulfillment altogether; allow `CloseServiceSession` to force all remaining units to `FULFILLED` in 1 click when `kds = false`.
- **Why rejected:** Loses per-item delivery tracking on multi-item and dine-in orders (violating the requested *"nhấn đã giao khách → xong đủ hết thì nhấn hoàn thành"* workflow) and crosses the ADR-024 boundary by letting `internal/sales` mutate `preparation_units`.

### Approach 3 — Frontend Chains `BulkAdvance` 3 Times When `kds` is OFF *(Dropped)*
- Relax `BulkAdvance` capability when `kds = false` and have the browser issue 3 sequential requests (`IN_PREPARATION`, `READY`, `FULFILLED`).
- **Why dropped:** Non-atomic on cafe LAN (partial failures leave inconsistent states), fabricates fake `IN_PREPARATION` and `READY` timestamps in `CompletedSale.PreparationHistory`, and pollutes audit logs.

---

## 5. Detailed Design

### 5.1 Database Migration & Store Feature `kds`

- **Migration (`000039_add_kds_feature_and_direct_fulfill.sql`):**
  1. Seed the Store Feature (default `TRUE` so existing cafes keep KDS unchanged on upgrade):
     ```sql
     INSERT INTO store_features (key, enabled)
     VALUES ('kds', TRUE)
     ON CONFLICT (key) DO NOTHING;
     ```
  2. Extend `preparation_unit_transitions`'s `preparation_unit_transition_states_valid` CHECK constraint to keep all existing pairs and add:
     - `('QUEUED', 'FULFILLED')`
     - `('IN_PREPARATION', 'FULFILLED')`
- **Backend feature constant & middleware (`internal/platform/features`):**
  - Export `KeyKDS = "kds"`.
  - Add `RequireEnabledOrDefault(q *sqlc.Queries, key string, defaultVal bool) echo.MiddlewareFunc` that calls `EnabledOrDefault` and responds with the existing `403 FEATURE_DISABLED` (`"Tính năng chưa được bật"`) when disabled.
- **Settings UI (`apps/web/src/features/store-features/lib/store-features.ts`):**
  - Export `KDS_FEATURE = "kds"` and `isKdsEnabled(map)` (`map?.[KDS_FEATURE] !== false`).
  - Export `useKdsEnabled()` in `use-store-features.ts`.
  - Add row to `STORE_FEATURES`:
    - **Label:** `Bếp KDS`
    - **Hint:** `Áp dụng cho toàn cửa hàng. Khi bật: hiển thị màn hình Bếp KDS để pha chế theo 3 bước (Chờ pha → Đang pha → Đã xong → Đã giao). Khi tắt: ẩn màn hình Bếp KDS; thu ngân đánh dấu "Đã giao khách" trực tiếp trên màn Đơn đang chờ.`
    - **Off warning:** `Màn hình Bếp KDS và lựa chọn khu vực Pha chế KDS sẽ bị ẩn trên toàn bộ thiết bị. Các đơn đang mở vẫn tiếp tục được giao món và hoàn tất ngay trên màn Đơn đang chờ. Tài khoản chỉ có vai trò Pha chế sẽ không thấy màn hình KDS cho tới khi bật lại.`

---

### 5.2 Backend APIs & Domain Changes (`internal/preparation`)

#### A. Gating KDS-Only Routes (`apps/server/internal/preparation/routes.go`)
- Store `queries *sqlc.Queries` on `preparation.Slices` (already passed into `NewSlices(db, queries)`).
- Apply `features.RequireEnabledOrDefault(s.queries, features.KeyKDS, true)` **after** `RequireAuth()` and `RequireCapability(...)` on all KDS-only routes:
  - `GET /preparation/queue`
  - `POST /preparation/units/:unit_id/advance`
  - `POST /preparation/units/advance-many`
  - `POST /preparation/alerts/:alert_id/acknowledge`
  - `POST /preparation/units/:unit_id/waste`
  - `POST /preparation/wastes/:waste_id/remake`
  - `POST /preparation/units/correct-state`
- Keep `POST /preparation/units/cancel` **ungated** (always available to `sales.operate` for cancelling pre-prep `QUEUED` items from POS).
- Register the new static route before parameterized `:unit_id` routes:
  - `POST /preparation/units/fulfill` with `authn.RequireAuth()`, `authn.RequireCapability(CapSalesOperate)`.

#### B. Direct Fulfillment Command: `POST /api/v1/preparation/units/fulfill`
- **Constants & errors (`domain.go`, `errors.go`):**
  - `OpFulfillUnits = "preparation.fulfill_units"`
  - `EventPreparationUnitFulfilled = "PREPARATION_UNIT_FULFILLED"`
  - `FulfillStatusFulfilled = "FULFILLED"` / `FulfillStatusFailed = "FAILED"`
  - `ErrKDSModeActive = errors.New("kds is enabled; advance units through the preparation queue")` → mapped to `409 Conflict`, code `"KDS_MODE_ACTIVE"`.
- **Request DTO (`FulfillUnitsCommand`):**
  ```go
  type FulfillUnitsCommand struct {
      RequestID          uuid.UUID   `json:"request_id" validate:"required"`
      PreparationUnitIDs []uuid.UUID `json:"preparation_unit_ids" validate:"required,min=1,max=50"`
  }
  ```
- **Response DTO (`FulfillUnitsResponse`):**
  ```go
  type FulfillUnitOutcome struct {
      PreparationUnitID uuid.UUID     `json:"preparation_unit_id"`
      Status            string        `json:"status"` // "FULFILLED" or "FAILED"
      Unit              *UnitResponse `json:"unit,omitempty"`
      Code              string        `json:"code,omitempty"` // "UNIT_NOT_FOUND" or "INVALID_TRANSITION"
  }

  type FulfillUnitsResponse struct {
      Outcomes []FulfillUnitOutcome `json:"outcomes"`
  }
  ```
- **Validation & Execution Semantics (`fulfill.go`):**
  1. Boundary validation before transaction: `request_id` non-nil, `1 <= len(preparation_unit_ids) <= 50`, no zero UUIDs. Deduplicate preserving first-seen order (`normalizeBulkSelection`) and compute UUID-sorted lock order (`sortedBulkSelection`) to prevent deadlocks, matching `BulkAdvanceHandler`.
  2. Inside `ExecuteMutation` (with `Required: []string{CapSalesOperate}`):
     - Check `kdsOn, err := features.EnabledOrDefault(ctx, mc.Queries, features.KeyKDS, true)`. If `kdsOn`, return `ErrKDSModeActive` (`409 KDS_MODE_ACTIVE`).
     - For each `unitID` in `lockOrder`, inside `withUnitSavepoint`:
       - Lock unit via `LockPreparationUnit`. Missing → per-unit `FAILED` (`UNIT_NOT_FOUND`).
       - Check `IsDirectFulfillSource(unit.State)` (`QUEUED`, `IN_PREPARATION`, or `READY`). Any terminal state (`FULFILLED`, `CANCELLED`, `WASTED`) → per-unit `FAILED` (`INVALID_TRANSITION`).
       - Read `occurredAt` via `GetPreparationCurrentTime`.
       - Call `SetPreparationUnitState(id, StateFulfilled, occurredAt)` (preserves existing `in_preparation_at`, which stays `NULL` for units fulfilled directly from `QUEUED`).
       - Call `InsertPreparationUnitTransition(unit.ID, unit.State, StateFulfilled, actor.StaffID, actor.SessionID, occurredAt)`.
       - Reload unit via `loadUnit` and collect an audit record with `EventType: EventPreparationUnitFulfilled`, details `{ "preparation_unit_id", "prior_state", "resulting_state": "FULFILLED" }`.
     - Batch-write all collected `PREPARATION_UNIT_FULFILLED` audit events via `InsertAuditEventsBatch`.
     - Return `200 OK` with `Outcomes` ordered to match the normalized caller selection.
  3. On commit, `preparationSlices.Runner` automatically emits the `preparation` change signal via existing `wireChanges`, refreshing active sessions, tables, and KDS across all terminals.
- **Audit label (`apps/web/src/features/history/lib/audit-labels.ts`):**
  - Add `PREPARATION_UNIT_FULFILLED: "Giao món trực tiếp"` so the Audit Log renders human-readable Vietnamese copy.

#### C. Operations Report Updates (`internal/reports` & sqlc)
Update the two Operations Report queries in `apps/server/internal/platform/database/sqlc/` (via their `.sql` source queries + `sqlc generate`) so cafes operating with `kds = false` get accurate speed and staff metrics without affecting KDS-mode figures:
1. **`ReportsGetKDSSpeed` (`total_stats` CTE):**
   - Measure total completion time using `COALESCE(ready_at, fulfilled_at)` (requires `>= queued_at`) instead of `ready_at` alone:
     - When `kds` is ON and units pass through `READY`, `ready_at` is non-null, so `avg_total_seconds` and `p90_total_seconds` remain identical to today.
     - When `kds` is OFF (`QUEUED → FULFILLED` or `IN_PREPARATION → FULFILLED` with `ready_at IS NULL`), `avg_total_seconds` and `p90_total_seconds` fall back to `fulfilled_at - queued_at`.
   - Keep `wait_stats`, `prep_stats`, and `handoff_stats` unchanged (they stay `NULL` → `—` for units that skipped KDS stages; intermediate timings are never fabricated).
2. **`ReportsGetStaffActivity` (`prepared_by_staff` CTE):**
   - Include direct counter fulfillments alongside KDS completions while avoiding double-counting:
     ```sql
     WHERE (
       (prior_state = 'IN_PREPARATION' AND resulting_state = 'READY')
       OR (prior_state IN ('QUEUED', 'IN_PREPARATION') AND resulting_state = 'FULFILLED')
     )
       AND occurred_at >= $1::timestamptz
       AND occurred_at < $2::timestamptz
     ```
   - Excluding `('READY', 'FULFILLED')` ensures KDS handoffs are never double-counted, while direct fulfillments (`QUEUED → FULFILLED` or mid-shift `IN_PREPARATION → FULFILLED`) credit the staff member who fulfilled the unit.
3. **Frontend `OperationsPanel` (`operations-view.tsx`) & `KdsStageChart`:**
   - Ensure `KdsStageChart` / `KdsSummarySection` renders `avg_total_seconds` and `p90_total_seconds` cleanly even when stage breakdowns (`avg_wait_seconds`, `avg_prep_seconds`, `avg_handoff_seconds`) are `null`, and adapt the section heading subtly when `!kdsEnabled` (e.g., `"Tốc độ ra món"` instead of `"Tốc độ pha chế (KDS)"`). Existing XLSX export columns (`apps/server/internal/reports/export.go`) automatically inherit the updated `KDSSpeedSummary` and `StaffActivityRow` values.

---

### 5.3 Frontend — Store Feature `kds` Gating & Navigation

1. **Navigation (`apps/web/src/components/layout/nav-items.ts` & `pos-header.tsx`):**
   - Add `/orders` nav item:
     - `to: "/orders"`, `label: "Đơn đang chờ"`, `icon: ClipboardList`, `capabilities: ["sales.operate"]`.
     - Place directly after `Sơ đồ bàn` (`/tables`) and before `Bếp KDS` (`/kds`).
   - Filter `/kds` out of `visibleNavItems(held, featureMap)` when `!isKdsEnabled(featureMap)`.
   - `PosHeader` reads `useStoreFeatures().map` and passes it to `visibleNavItems`.
2. **`/kds` Route Guard & Mid-Session Gate (`apps/web/src/routes/_app/kds.tsx` & `kds-view.tsx`):**
   - In `beforeLoad`: after `requireCapability("preparation.operate")`, load `/features` (matching `requireStoreFeature` pattern, defaulting to `true` on load error/missing key) and if `map[KDS_FEATURE] === false`, throw `redirect` to `"/orders"` when caller holds `sales.operate`, else `"/no-access"`.
   - Wrap `<KdsView>` in a gate (extending `StoreFeatureGate` with optional `defaultEnabled?: boolean` and `redirectTo?: string`, or a small `KdsFeatureGate`) so if a Manager turns `kds` OFF while a tablet is open on `/kds`, the SSE `features` invalidation (or `403 FEATURE_DISABLED` from KDS polling/actions) displays a brief notice and redirects cleanly to `/orders` (if `sales.operate`) or `/no-access` (if Barista-only).
   - In `KdsView` / `usePreparationActions`: if a KDS API call returns `403 FEATURE_DISABLED`, invalidate `GET /features` (matching existing `refreshFeaturesOnDisabled` pattern).
3. **Workspace Picker (`apps/web/src/features/auth/components/workspace-picker.tsx`):**
   - Fetch `useStoreFeatures()` (`/auth/workspace` runs right after PIN login when the session is already authenticated, so `GET /features` is authorized).
   - When `!isKdsEnabled(map)`, omit the `"preparation"` (`Pha chế KDS`) card from `CHOICES`.
   - If the initially selected/remembered workspace was `"preparation"` and it is hidden, fall back to `"cashier"` (when holding `sales.operate`) or `"manager"` (when holding `MANAGER` role).
   - *(Edge case)* If a Barista-only user logs in while `kds` is OFF and has no `"cashier"` or `"manager"` workspace option, show a clear inline message explaining that **Bếp KDS** is currently turned off store-wide and to contact a Manager.
4. **Batch Production ("Nấu mẻ") Accessibility *(design call)*:**
   - Currently `BatchProductionButton` (`apps/web/src/features/inventory/components/batch-production-dialog.tsx`) is only mounted in `apps/web/src/routes/_app/kds.tsx`. Turning `kds` OFF while `inventory` is ON would otherwise hide the only UI entry point for recording batch productions.
   - Mount `<BatchProductionButton />` in `/manage/stock` (`apps/web/src/features/inventory/components/stock-view.tsx`, inside the `"Mẻ nấu"` tab header) so Managers can always record batch productions from Inventory regardless of `kds`.
   - Also pass `<BatchProductionButton />` via `headerActions` on `/orders` (`apps/web/src/routes/_app/orders.tsx`) when `!kdsEnabled` (keeping core `/orders` decoupled from `inventory`, matching `/kds`'s composition pattern; the button itself already self-guards on `inventory` feature enabled + `inventory.record_batches`).

---

### 5.4 Frontend — Dedicated Pending Orders Screen (`/orders`)

#### Route & Data
- **Route:** `apps/web/src/routes/_app/orders.tsx`, guarded by `requireCapability("sales.operate")`.
- **Feature directory:** `apps/web/src/features/pending-orders/` (reusing existing phase/pricing/dine-in/print helpers from `@/features/pos` and `@/features/printing`).
- **Data source:** `useActiveSessions(true)` (`GET /sales/service-sessions`) — polled at active cadence and refreshed instantly by SSE `sales`, `preparation`, `tables`, and `catalog` topics.
- **Mutations:**
  - `useFulfillUnits()` wrapping generated `POST /preparation/units/fulfill`:
    - Supports chunking automatically if a single "Giao hết món" click has >50 active units.
    - Invalidates `getGetSalesServiceSessionsQueryKey()` and the affected session's detail query on completion.
    - If server returns `409 KDS_MODE_ACTIVE`, invalidates `getGetFeaturesQueryKey()` and shows a toast explaining that KDS was just turned ON.
    - If all requested units in a click already reached `FULFILLED` from another terminal (`INVALID_TRANSITION`), silently refreshes the session list instead of showing a scary error; surfaces an error toast only on genuine failures.
  - Direct session closure (`usePostSalesServiceSessionsIdClose`) right from `/orders`:
    - Uses one idempotent `request_id` per close attempt per session.
    - Shows a success toast (with optional quick receipt print when applicable) and removes the closed session from the waiting list via query invalidation.

#### Header Controls, Filters & Sorting *(dual-state dine-in rule — design call)*
- Leave `dineInPhase` in `apps/web/src/features/pos/lib/dine-in.ts` unchanged so `PendingOrdersDrawer` and `TablesView` preserve their exact existing single-phase labels.
- On `/orders`, **decouple status badges and filter pills from the mutually-exclusive `PosPhase` enum** because unpaid dine-in tables routinely have both undelivered drinks (`hasActiveUnits = activeUnitIds.length > 0`) and an open bill (`hasOpenCheck = selectOpenCheck(session) !== null`):
  - **Badges on each order card:**
    - If `phase === "READY_TO_CLOSE"`: single badge `Sẵn sàng hoàn tất` (green).
    - Else show every active operational state that applies:
      - `Đang pha chế` (info) whenever `hasActiveUnits` is true.
      - `Chờ thu tiền` (warning) whenever `hasOpenCheck` is true (so an unpaid dine-in order waiting for drinks shows **both** `Đang pha chế` and `Chờ thu tiền`; once all drinks are delivered, only `Chờ thu tiền` remains).
      - `Chờ gửi bếp` (warning) whenever `hasUnsubmittedWork` is true.
      - `Đang soạn` (muted) whenever `hasEditableDraft && draftItems.length > 0` (or session has no orders/checks yet).
  - **Filter pills (orthogonal matching, counts computed from the same predicates):**
    - Service mode: `Tất cả` | `Mang về` | `Tại chỗ`
    - Status filter:
      - `Tất cả`
      - `Đang pha chế` — matches any session with `hasActiveUnits` (both takeaway and unpaid dine-in waiting for drinks!).
      - `Sẵn sàng hoàn tất` — matches `phase === "READY_TO_CLOSE"`.
      - `Chờ thu tiền` — matches any session with `hasOpenCheck`.
      - `Khác` — matches sessions with `hasUnsubmittedWork` or editable draft items not yet submitted.
- Top toolbar on `/orders`:
  - Page title **"Đơn đang chờ"** with active count badge and **"Sẵn sàng hoàn tất"** counter badge.
  - Mode indicator pill when KDS is OFF (subtle badge: `"Chế độ giao món trực tiếp"` so staff understand why "Đã giao khách" buttons are shown).
  - Search input filtering by `#service_number`, table name, or item name.
  - Sorting reuses `toPendingOrders` priority (`READY_TO_CLOSE` first, then `AWAITING_SUBMIT`, then oldest-first `created_at ASC` so longest-waiting orders stay visible at the top).

#### Line-Item Projection Model (Pure Function)
For each active `ServiceSessionResponse`, project a clean list of display line items (`PendingOrderLineItem[]`):
1. **Submitted order lines (grouped by `order_item_id`, plus any Remake units grouped cleanly under a `"Làm lại"` badge):**
   - Pulls item name, size, modifiers, preparation note, and unit states from `session.preparation_units` (preserving order submission sequence across rounds; for multi-round dine-in sessions, optionally label `"Lượt 1"`, `"Lượt 2"` when `session.orders.length > 1`).
   - Computes per-line counts:
     - `totalCount`: non-cancelled/non-wasted units (or total units if all were cancelled/wasted)
     - `activeUnitIds`: unit IDs currently in `QUEUED`, `IN_PREPARATION`, or `READY`
     - `fulfilledCount`, `queuedCount`, `inPrepCount`, `readyCount`, `cancelledCount`, `wastedCount`
   - **Display when `kds` is OFF:**
     - Active line (`activeUnitIds.length > 0`): shows `quantity × itemName`, detail line (`Size · Modifiers`), italic `Ghi chú: ...` if present, progress badge if partially delivered (`1/2 đã giao`), and a 1-tap **"Đã giao khách"** button targeting `activeUnitIds`.
     - Completed line (all non-cancelled/wasted units `FULFILLED`): shows muted/struck check badge `✓ Đã giao`.
     - Cancelled / Wasted line: shows muted badge `Đã hủy` / `Hủy bỏ (hỏng)` with no fulfill button.
   - **Display when `kds` is ON:**
     - Shows the same full item details (quantity, name, size, modifiers, note) plus live KDS status chip(s) (`Chờ pha`, `Đang pha`, `Đã xong`, `✓ Đã giao`, `Đã hủy`, `Hỏng` — showing breakdown counts if units in one line are in different columns). No "Đã giao khách" button.
2. **Unsubmitted committed items (`allocations` with `!submitted && !withdrawn`):**
   - Shown with amber badge `Chờ gửi bếp` (reminds staff a paid or committed round has not been sent yet).
3. **Editable draft items (`session.draft.state === "EDITABLE"`):**
   - Shown with muted badge `Đang soạn` (so dine-in tables currently adding a new round show complete context).

#### Order Card Footer Actions
- Left side: total VND (`formatVND(order.totalVnd)`) + progress text (`"2/3 món xong"` when submitted units exist).
- Right side actions (contextual to phase & `kds`):
  - **Primary action:**
    - If `phase === "READY_TO_CLOSE"`: **"Hoàn thành"** (closes session directly into `CompletedSale`).
    - Else if `!kdsEnabled && allActiveUnitIds.length > 0`: **"Giao hết món"** (fulfills all remaining active units on that order in one tap).
    - Else if `phase === "AWAITING_PAYMENT"`: **"Thu tiền"** (calls `selectPosSession(sessionId)` and navigates to `/`).
    - Else if `phase === "AWAITING_SUBMIT"` or `phase === "DRAFTING"`: **"Mở trên POS"** (calls `selectPosSession(sessionId)` and navigates to `/`).
  - **Secondary actions:**
    - **"Mở POS"** button/link (when primary isn't already "Mở trên POS", so staff can always add a round, cancel a queued item, split/manage tables, or collect payment on POS).
    - Operational reprint controls (reprint kitchen ticket, reprint cup labels, print pre-check, reprint receipt) gated by existing `kitchen_ticket_printing` / `cup_label_printing` features and session phase — reusing the exact same printing hooks/components as `PendingOrderRow`.

#### Relationship with Existing F4 Drawer (`PendingOrdersDrawer`)
- Keep `PendingOrdersButton` ("Đơn chờ (N) F4") and `PendingOrdersDrawer` on `/` unchanged as a quick compact switcher for cashiers staying on the menu screen.
- Add a **"Xem toàn màn hình"** button in `PendingOrdersDrawer`'s `SheetHeader` that closes the drawer and navigates to `/orders`.

---

## 6. Edge Cases & Verification Requirements

### Edge Cases to Cover
1. **Mid-shift KDS OFF:** Units currently in `IN_PREPARATION` or `READY` are accepted by `POST /preparation/units/fulfill` and transition cleanly (`IN_PREPARATION → FULFILLED`, `READY → FULFILLED`).
2. **Mid-shift KDS ON:** Clicking a stale "Đã giao khách" button on `/orders` receives `409 KDS_MODE_ACTIVE`, triggers `/features` refetch, and hides direct fulfill buttons immediately.
3. **Mid-shift KDS OFF on KDS tablet:** SSE `features` event or `403 FEATURE_DISABLED` redirects `/kds` to `/orders` (if `sales.operate`) or `/no-access` (if Barista-only).
4. **Dine-in unpaid order fulfilled first:** When KDS is OFF and staff mark all dine-in items "Đã giao khách" before the customer pays, `allUnitsTerminal` becomes true while `openCheck` still has `balance_vnd > 0`; phase stays `AWAITING_PAYMENT`, so card footer shows **"Thu tiền"** (never prematurely attempts `CloseServiceSession`).
5. **Partial cancellation + fulfill:** If 1 of 2 units in a line was cancelled via POS, `activeUnitIds` contains only the remaining `QUEUED` unit; fulfilling it completes the line cleanly.
6. **Concurrent fulfill clicks:** Two cashiers tapping "Đã giao khách" on the same order simultaneously: first succeeds (`FULFILLED`), second receives per-unit `FAILED / INVALID_TRANSITION` (or idempotent replay on same `request_id`), refreshes the list, and shows the fulfilled state without error noise.

### Testing Requirements
- **Backend Integration Tests (`internal/preparation`, `internal/platform/features`, `internal/reports`):**
  - Migration seeds `kds = true` and `preparation_unit_transitions` accepts `('QUEUED', 'FULFILLED')` and `('IN_PREPARATION', 'FULFILLED')`.
  - When `kds = true`: existing KDS routes work; `POST /preparation/units/fulfill` returns `409 KDS_MODE_ACTIVE`.
  - When `kds = false`: KDS-only routes (`GET /preparation/queue`, `advance`, `advance-many`, `waste`, `remake`, `correct-state`, `acknowledge`) return `403 FEATURE_DISABLED`; `POST /preparation/units/cancel` still succeeds; `POST /preparation/units/fulfill` succeeds for `CASHIER` and `MANAGER` (denied `403` for `BARISTA`), transitions `QUEUED` / `IN_PREPARATION` / `READY` → `FULFILLED`, records transition rows & `PREPARATION_UNIT_FULFILLED` audit events, handles mixed valid/terminal/missing IDs via savepoints, replays idempotently on same `request_id`, and allows `CloseServiceSession` to succeed immediately after all units are fulfilled and check is settled.
  - Operations Report (`internal/reports`): `ReportsGetKDSSpeed` computes `avg_total_seconds` and `p90_total_seconds` from `fulfilled_at - queued_at` for direct-fulfilled units while keeping `avg_wait_seconds`/`avg_prep_seconds`/`avg_handoff_seconds` nil when skipped (and preserves exact `ready_at` math for KDS units); `ReportsGetStaffActivity` credits `QUEUED → FULFILLED` and `IN_PREPARATION → FULFILLED` to `units_prepared_count` without double-counting `READY → FULFILLED`.
- **API Generation:** Regenerate Swagger (`swag`) and frontend Orval API client/models (`bun run generate:api` or project task).
- **Frontend Unit & Component Tests:**
  - `store-features.test.ts`: `isKdsEnabled` default-true behavior (`undefined` → `true`, `{ kds: true }` → `true`, `{ kds: false }` → `false`).
  - `nav-items.test.ts`: `/orders` always visible for `sales.operate`; `/kds` hidden when `kds: false` and shown when `kds: true` or `undefined`.
  - `workspace-picker.test.tsx`: hides `"Pha chế KDS"` and falls back from remembered `"preparation"` when `kds: false`.
  - `pending-orders` line-item projection & filter tests: grouping by `order_item_id`, Remake separation, partial fulfillment counts, cancelled/wasted units, draft & unsubmitted items, and orthogonal dual-badge / filter behavior for unpaid dine-in orders waiting for drinks.
  - `pending-orders-view.test.tsx`: renders full line items; when `kds` is OFF shows **"Đã giao khách"** + **"Giao hết món"** and calls fulfill mutation; when `kds` is ON shows live KDS badges and hides fulfill buttons; when `READY_TO_CLOSE` calls close mutation directly; filters and search work cleanly.
  - `stock-view` & `operations-view` tests: verifies `BatchProductionButton` mounts in `/manage/stock` `"Mẻ nấu"` tab and `OperationsPanel` displays total/P90 speed cleanly when intermediate KDS stage timings are null.

---

## 7. Left to the Builder

- Exact grid column counts, responsive breakpoints, card spacing, and badge colors consistent with existing `apps/web` design tokens.
- Whether multi-round dine-in orders show round dividers (`Lượt 1`, `Lượt 2`) or a flat chronological line-item list with subtle round tags.
- Whether `FulfillUnits` exposes a single-unit helper internally or shares the savepoint/audit-batching pattern directly with `BulkAdvanceHandler`.
- Whether clicking **"Hoàn thành"** on `/orders` shows a lightweight toast + "In hóa đơn" button or opens the existing `CompletedSaleDialog` (keep it fast and non-blocking for high-volume counter use).
- Recording the KDS Store Feature & direct fulfillment transition rule in `spec/decisions.md` and `CONTEXT.md` if project ADRs are updated alongside implementation.
