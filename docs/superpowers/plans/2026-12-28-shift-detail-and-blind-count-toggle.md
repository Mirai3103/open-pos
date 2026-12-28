# Shift Detail, Configurable Blind Shift Count & Upgraded Handover Slip Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a Manager-controlled `blind_shift_count` Store Feature toggle, a unified `GET /api/v1/reports/shifts/:shiftId/detail` endpoint, an upgraded printed **Phiếu kết ca**, a 2-column live `/shift` dashboard with guided reconciliation when blind counting is off, and upgraded Reports shift detail views.

**Architecture:** `internal/platform/features` owns the `blind_shift_count` toggle (seeded `true`, fail-closed) and publishes on a new `features` realtime topic in `internal/platform/changes`. `internal/reports` owns all shift-scoped breakdown SQL queries (reusing ADR-095 shared money views) and serves both the new `GET /api/v1/reports/shifts/:shiftId/detail` endpoint and the extended `GET /api/v1/reports/shifts/:shiftId/handover` endpoint, leaving `internal/shift` and `GET /api/v1/shifts/current` completely untouched. The web app reuses one set of Shift Detail presentation components across `/shift`, Reports active-shift peek, and Reports closed-shift drawer, and extends `buildShiftHandoverDocument` for 80mm/A4 printing.

**Tech Stack:** Go 1.24, Echo v4, PostgreSQL + sqlc, swaggo/swag, React 19, TypeScript, TanStack Query + Orval, TanStack Router, Vitest, Tailwind CSS.

**Spec:** [2026-12-28-shift-detail-and-blind-count-toggle-design.md](file:///E:/Code/pos-cafe/docs/superpowers/specs/2026-12-28-shift-detail-and-blind-count-toggle-design.md)

## Global Constraints

- **Blind-count default & fail-closed:** `blind_shift_count` seeds as `TRUE` in DB; missing feature row on server or unloaded/errored `/features` map on client MUST resolve to `true` (blind).
- **Slice isolation (ADR-012, ADR-046):** `internal/shift` MUST NOT import `internal/sales` or `internal/catalog`, and `GET /api/v1/shifts/current` payload shape MUST remain unchanged.
- **Authorize before parse & audit denials (ADR-097):** `ShiftDetail` and `ShiftHandover` MUST run inside `command.ExecuteRead` with `AuditReadDenials`; non-Managers requesting a non-existent or unauthorized shift receive `403 FORBIDDEN` (never `404`).
- **Shared money views (ADR-095):** SQL queries MUST reuse `valid_payments`, `completed_refunds`, `billable_preparation_units`, `check_financials`, `effective_check_discounts`, and `preparation_unit_discounts(UUID[])`.
- **No non-existent domain placeholders:** Do NOT render VAT, service fee, delivery fee, partner commission, guest headcount, or debt payment slip tabs/cards.
- **Exact Vietnamese copy:** Settings label `Kiểm đếm mù trong ca`, hint and off-warning copied verbatim from Spec §5.1; handover slip section titles `Phương thức thanh toán`, `Món và Nhóm món`, `Nguồn đơn hàng`, `Chương trình khuyến mãi`, `Không có CTKM`.
- **Non-null JSON arrays:** Every slice field in Go DTOs MUST serialize as `[]`, never `null`.

## Review Focus

1. **Mid-shift toggle OFF → ON while `/shift` or `ShiftDetailModal` is open:** Realtime `features` topic invalidates `/features` (plus `403` fallback in `useShiftDetail`), immediately hiding live figures and reverting `/shift` to the blind view (pinned in Task 4 & Task 7).
2. **Live `COMP` on an unclosed `ACTIVE` table during an `OPEN` shift:** `sales_summary.comp_vnd` filters through `completed_sales` so `net_revenue_vnd` stays `0` (never negative) and matches `SUM(categories)` and `SUM(service_modes)` (pinned in Task 3).
3. **Expected cash not divisible by 1,000đ (e.g., `1,330,500 đ`) during guided closing:** Quick-fill ("Điền bằng dự kiến") submits the exact integer `counted_cash_vnd` rather than rounding to `VND_DENOMINATIONS` multiples (pinned in Task 7).
4. **Empty / freshly opened shift or shift with zero promotions:** `average_order_value_vnd` is `null` (rendered `—`), all arrays are `[]`, `payment_methods` & `service_modes` still emit zero rows, and `buildShiftHandoverDocument` omits empty `Món và Nhóm món` while showing `Không có CTKM` cleanly (pinned in Task 3 & Task 5).
5. **Same-shift `POST_SALE` comp on a completed sale:** `orders[].net_total_vnd` matches `SaleDetailSheet` (closed check billed total) and `orders[].post_sale_comp_vnd` carries the post-sale comp so `SUM(orders[].net_total_vnd - orders[].post_sale_comp_vnd) == sales_summary.net_revenue_vnd == SUM(categories[].net_revenue_vnd)` (pinned in Task 3).

---

### Task 1: Store Feature `blind_shift_count`, Fail-Closed Helper & Realtime `features` Topic (Backend)

**Files:**
- Create: `apps/server/internal/platform/database/migrations/000038_add_blind_shift_count_feature.sql`
- Modify: `apps/server/internal/platform/features/features.go`
- Modify: `apps/server/internal/platform/changes/hub.go`
- Modify: `apps/server/cmd/api/main.go:250-314`
- Modify: `spec/decisions.md` (amendment note on ADR-049)
- Test: `apps/server/internal/platform/features/features_integration_test.go`
- Test: `apps/server/internal/platform/changes/hub_test.go`

**Interfaces:**
- Consumes: `sqlc.Queries.GetStoreFeatureEnabled`, `changes.Hub`, `command.Runner.SetChanges`
- Produces:
  - `features.KeyBlindShiftCount = "blind_shift_count"`
  - `features.EnabledOrDefault(ctx context.Context, q *sqlc.Queries, key string, defaultVal bool) (bool, error)`
  - `changes.TopicFeatures Topic = "features"`

- [ ] **Step 1: Write failing tests for `EnabledOrDefault`, seeded `blind_shift_count`, and `TopicFeatures`**

In `apps/server/internal/platform/features/features_integration_test.go`, add `TestBlindShiftCountSeededAndEnabledOrDefault`:
- Assert `features.EnabledOrDefault(ctx, q, features.KeyBlindShiftCount, true)` returns `true, nil` on a freshly migrated DB.
- Assert `features.EnabledOrDefault(ctx, q, "missing_key_xyz", true)` returns `true, nil` and `features.EnabledOrDefault(ctx, q, "missing_key_xyz", false)` returns `false, nil`.
- Toggle `features.KeyBlindShiftCount` to `false` via `SetFeatureHandler`, then assert `features.EnabledOrDefault(ctx, q, features.KeyBlindShiftCount, true)` returns `false, nil`.

In `apps/server/internal/platform/changes/hub_test.go`, add `TestHubPublishesFeaturesTopic`:
- Obtain initial cursor via `hub.Wait(ctx, "", 0)`, call `hub.Publish(changes.TopicFeatures)`, then assert next `hub.Wait(ctx, resp.Cursor, time.Second)` returns `Topics: []changes.Topic{changes.TopicFeatures}` and `Reset: false`.

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test -count=1 ./internal/platform/changes/...` and `go test -count=1 -tags=integration ./internal/platform/features/...` (from `apps/server`)
Expected: FAIL — `KeyBlindShiftCount`, `EnabledOrDefault`, and `TopicFeatures` undefined.

- [ ] **Step 3: Create migration `000038_add_blind_shift_count_feature.sql` and implement backend changes**

1. Create `apps/server/internal/platform/database/migrations/000038_add_blind_shift_count_feature.sql`:
   ```sql
   -- 000038: Seed blind_shift_count Store Feature (default TRUE, preserving ADR-049).
   INSERT INTO store_features (key, enabled)
   VALUES ('blind_shift_count', TRUE)
   ON CONFLICT (key) DO NOTHING;
   ```
2. In `apps/server/internal/platform/features/features.go`:
   - Export `const KeyBlindShiftCount = "blind_shift_count"`.
   - Implement `EnabledOrDefault(ctx context.Context, q *sqlc.Queries, key string, defaultVal bool) (bool, error)` calling `q.GetStoreFeatureEnabled(ctx, key)` and returning `defaultVal, nil` on `sql.ErrNoRows`.
   - Keep `Enabled(ctx, q, key)` delegating to `EnabledOrDefault(ctx, q, key, false)`.
3. In `apps/server/internal/platform/changes/hub.go`:
   - Add `TopicFeatures Topic = "features"` to the `Topic` const block.
4. In `apps/server/cmd/api/main.go`:
   - Pass `featuresSlices *features.Slices` into `wireChanges(...)` and add `featuresSlices.Runner.SetChanges(hub, changes.TopicFeatures)`.
5. In `spec/decisions.md`:
   - Add a brief dated amendment note under `ADR-049` recording that `blind_shift_count` (`store_features`, default `TRUE`) makes open-shift financial detail configurable while keeping `GET /shifts/current` redacted.

- [ ] **Step 4: Run tests and verify they pass**

Run (from `apps/server`):
```powershell
go test -count=1 -race ./internal/platform/changes/... ./cmd/api/...
go test -count=1 -race -tags=integration ./internal/platform/features/...
```
Expected: PASS.

- [ ] **Step 5: Commit**

```powershell
git add apps/server/internal/platform/database/migrations/000038_add_blind_shift_count_feature.sql apps/server/internal/platform/features/ apps/server/internal/platform/changes/ apps/server/cmd/api/main.go spec/decisions.md
git commit -m "feat(features): add blind_shift_count feature and realtime features topic"
```

---

### Task 2: Shift-Scoped Breakdown SQL Queries, DTOs & Pure Builders (`internal/reports`)

**Files:**
- Modify: `apps/server/sql/queries/reports.sql`
- Regenerate: `apps/server/internal/platform/database/sqlc/reports.sql.go` (via `task server:sqlc`)
- Modify: `apps/server/internal/reports/dto.go`
- Create: `apps/server/internal/reports/shift_detail.go`
- Test: `apps/server/internal/reports/shift_detail_test.go`

**Interfaces:**
- Consumes: `valid_payments`, `completed_refunds`, `billable_preparation_units`, `check_financials`, `effective_check_discounts`, `preparation_unit_discounts(UUID[])`, `roundedAverageOrderValue` (`overview.go`)
- Produces:
  - SQLC queries:
    - `ReportsGetShiftSalesSummary` (updated `comp_vnd` to join `completed_sales`)
    - `ReportsGetShiftLiveDrawerTotals(ctx, shiftID)`
    - `ReportsGetShiftPaymentMethods(ctx, shiftID)`
    - `ReportsGetShiftServiceModes(ctx, shiftID)`
    - `ReportsGetShiftCategoryItems(ctx, shiftID)`
    - `ReportsGetShiftPromotions(ctx, shiftID)`
    - `ReportsGetShiftNoPromotionSummary(ctx, shiftID)`
    - `ReportsListShiftOrders(ctx, shiftID)`
    - `ReportsListShiftUnpaidSessions(ctx)`
    - `ReportsListShiftUnpaidItems(ctx)`
  - DTO types in `apps/server/internal/reports/dto.go`:
    `ShiftCategoryItemRow`, `ShiftCategoryBreakdown`, `ShiftPromotionRow`, `ShiftPromotionsSummary`, `ShiftDetailSalesSummary`, `ShiftOrderRow`, `ShiftUnpaidItemRow`, `ShiftUnpaidSessionRow`, `ShiftUnpaidSummary`, `ShiftDetailResponse`, plus extended `HandoverSalesSummary` (`AverageOrderValueVND *int64`) and `ShiftHandoverResponse` (`PaymentMethods`, `ServiceModes`, `Categories`, `Promotions`).
  - Shared internal loader `loadShiftBreakdowns(ctx, q, shiftID) (shiftBreakdowns, error)` and pure builders (`buildShiftCategories`, `buildShiftPromotions`, `buildShiftOrders`, `buildShiftUnpaid`, `buildOpenDrawerReconciliation`) in `shift_detail.go`.

- [ ] **Step 1: Add/update SQL queries in `apps/server/sql/queries/reports.sql` and run `task server:sqlc`**

1. In `ReportsGetShiftSalesSummary`, update the `comp_vnd` scalar subquery to join `completed_sales AS cs ON cs.service_session_id = ss.id` so active-session live comps are excluded until the sale completes.
2. Add the 9 new shift-scoped queries below `ReportsListShiftDiscrepancies` in `reports.sql`:
   - `ReportsGetShiftLiveDrawerTotals :one`: sums `cash_payment_vnd`, `cash_payment_void_vnd`, `cash_refund_vnd`, `manual_qr_payment_vnd`, `manual_qr_payment_void_vnd`, `manual_qr_refund_vnd`, `pay_in_vnd`, `pay_out_vnd` filtered by `sales_shift_id = sqlc.arg(sales_shift_id)::uuid` (same source tables as `internal/shift` reconciliation).
   - `ReportsGetShiftPaymentMethods :many`: mirrors `ReportsGetPaymentMethodTotals` (always emits `CASH` and `MANUAL_QR` via `VALUES`), filtering `valid_payments.sales_shift_id = $1` and `completed_refunds.sales_shift_id = $1`.
   - `ReportsGetShiftServiceModes :many`: mirrors `ReportsGetServiceModeTotals` (always emits `DINE_IN` and `TAKEAWAY`), filtering `completed_sales` joined to `service_sessions` where `ss.sales_shift_id = $1`, and counting only same-shift completed comps (`ca.sales_shift_id = $1` and `ss.sales_shift_id = $1`).
   - `ReportsGetShiftCategoryItems :many`: completed `billable_preparation_units` for `ss.sales_shift_id = $1`, joined with `preparation_unit_discounts(ARRAY(...))` and same-shift completed `charge_adjustments` (`kind = 'COMP'`, `ca.sales_shift_id = $1`), grouped by `(pu.category_name, pu.item_name)` returning `category_name`, `item_name`, `units_sold`, `gross_revenue_vnd`, `discount_vnd`, `comp_vnd`.
   - `ReportsGetShiftPromotions :many`: mirrors `ReportsGetPromotionDiscountTotals` filtered to `ss.sales_shift_id = $1`.
   - `ReportsGetShiftNoPromotionSummary :one`: completed sales in `ss.sales_shift_id = $1` having `NOT EXISTS (SELECT 1 FROM effective_check_discounts e JOIN checks c ON c.id = e.check_id WHERE c.service_session_id = ss.id AND e.amount_vnd > 0)`, returning `sales_count` and `net_revenue_vnd` (using same billable-unit gross - discount - same-shift comp formula).
   - `ReportsListShiftOrders :many`: completed sales in `ss.sales_shift_id = $1` ordered `cs.completed_at DESC, cs.id DESC`, returning `completed_sale_id`, `service_session_id`, `service_number`, `service_mode`, `table_names` (`TEXT[]`), `net_total_vnd` (sum of `check_financials.base_charge_vnd - discount_vnd - live_adjustment_vnd` for `c.state = 'SETTLED'`), `post_sale_comp_vnd` (sum of `POST_SALE` `COMP` adjustments with `ca.sales_shift_id = $1`), `payment_methods` (`TEXT[]` distinct standing methods sorted `CASH`, `MANUAL_QR`), `completed_at`.
   - `ReportsListShiftUnpaidSessions :many`: `ACTIVE` service sessions joined with `check_financials` on `c.state = 'OPEN'`, returning `service_session_id`, `service_number`, `service_mode`, `table_names` (`TEXT[]`), `opened_at`, `unpaid_total_vnd` (`SUM(GREATEST(base_charge_vnd - discount_vnd - live_adjustment_vnd - valid_payment_vnd + completed_live_refund_vnd, 0))`), ordered `ss.opened_at ASC`.
   - `ReportsListShiftUnpaidItems :many`: committed billable items allocated to `OPEN` checks of `ACTIVE` service sessions (`charge_allocations` + `committed_items` + `billable_preparation_units`), grouped by `(ss.id, ci.item_name, ci.size_name)` returning `service_session_id`, `item_name`, `size_name`, `quantity`, `line_total_vnd`.
3. Run `task server:sqlc` and verify clean exit (`0`).

- [ ] **Step 2: Write failing unit tests in `apps/server/internal/reports/shift_detail_test.go`**

Test the pure builders:
- `TestBuildShiftCategoriesGroupsNestsAndSorts`: verifies multiple items across 2 categories roll up exact `UnitsSold`, `GrossRevenueVND`, `DiscountVND`, `CompVND`, `NetRevenueVND`, `SharePct`, sort categories & items by `NetRevenueVND DESC`, and return `[]` (non-nil) when input is empty.
- `TestBuildOpenDrawerReconciliationFormula`: verifies `ExpectedCashVND = float + cashPay - cashVoid - cashRefund + payIn - payOut`, `ExpectedManualQRReceivedVND = qrPay - qrVoid`, and all `Observed*`/`*Difference*` pointers are `nil`.
- `TestBuildShiftUnpaidGroupsItemsAndExcludesZeroBalance`: verifies sessions with unpaid balance or open-check items attach sorted items and roll up `SessionsCount`, `ItemsCount`, `UnpaidTotalVND`; empty input yields non-nil `Sessions: []`.
- `TestBuildShiftOrdersNonNilSlices`: verifies empty `table_names`/`payment_methods` normalize to `[]string{}`.

- [ ] **Step 3: Run unit tests to verify they fail**

Run: `go test -count=1 ./internal/reports -run 'TestBuildShift|TestBuildOpenDrawer'` (from `apps/server`)
Expected: FAIL — types and builder functions not defined yet.

- [ ] **Step 4: Add DTOs to `dto.go` and implement builders + `loadShiftBreakdowns` in `shift_detail.go`**

- Add all DTO structs from Spec §5.2 to `apps/server/internal/reports/dto.go` (including additive `AverageOrderValueVND` on `HandoverSalesSummary` and `PaymentMethods`, `ServiceModes`, `Categories`, `Promotions` on `ShiftHandoverResponse`).
- Implement `buildShiftCategories`, `buildShiftPromotions`, `buildShiftOrders`, `buildShiftUnpaid`, `buildOpenDrawerReconciliation`, and `loadShiftBreakdowns` in `apps/server/internal/reports/shift_detail.go` reusing existing `buildPaymentMethods`, `buildServiceModes`, and `sharePct` helpers from `overview.go` / `products.go`.

- [ ] **Step 5: Run unit tests to verify they pass**

Run: `go test -count=1 -race ./internal/reports/...` (from `apps/server`)
Expected: PASS.

- [ ] **Step 6: Commit**

```powershell
git add apps/server/sql/queries/reports.sql apps/server/internal/platform/database/sqlc/ apps/server/internal/reports/dto.go apps/server/internal/reports/shift_detail.go apps/server/internal/reports/shift_detail_test.go
git commit -m "feat(reports): add shift breakdown queries, DTOs, and builders"
```

---

### Task 3: `GET /api/v1/reports/shifts/:shiftId/detail`, Upgraded `ShiftHandover` & OpenAPI/Orval Codegen

**Files:**
- Modify: `apps/server/internal/reports/executor.go`
- Modify: `apps/server/internal/reports/shift_detail.go`
- Modify: `apps/server/internal/reports/shifts.go`
- Modify: `apps/server/internal/reports/http.go`
- Modify: `apps/server/internal/reports/slices.go`
- Test: `apps/server/internal/reports/shift_detail_integration_test.go`
- Regenerate: `apps/server/api/openapi/*`, `apps/web/src/api/generated/*` (via `task codegen`)

**Interfaces:**
- Consumes: `features.KeyBlindShiftCount`, `features.EnabledOrDefault`, `loadShiftBreakdowns`, `ReportsGetShiftLiveDrawerTotals`, `ReportsListShiftOrders`, `ReportsListShiftUnpaidSessions`, `ReportsListShiftUnpaidItems`
- Produces:
  - `GET /api/v1/reports/shifts/:shiftId/detail` → `200 response.APIResponse{data=ShiftDetailResponse}`
  - Extended `GET /api/v1/reports/shifts/:shiftId/handover` → `200 response.APIResponse{data=ShiftHandoverResponse}` (with `payment_methods`, `service_modes`, `categories`, `promotions`, `sales_summary.average_order_value_vnd`)
  - Generated Orval hooks: `useGetReportsShiftsShiftIdDetail`, `getGetReportsShiftsShiftIdDetailQueryKey`, and updated TypeScript models in `apps/web/src/api/generated/models/`.

- [ ] **Step 1: Write failing integration tests in `apps/server/internal/reports/shift_detail_integration_test.go`**

Using `testworld.New` + `reports.NewSlices` (matching `reports_integration_test.go` & `world_integration_test.go`), write:
1. `TestShiftDetailAuthorizationMatrix`:
   - Manager (`reports.view`) reads `OPEN`, `CLOSING`, `CLOSED` shifts with `blind_shift_count` both `true` and `false` → `200`.
   - Manager reads unknown UUID → `404`; malformed UUID → `400`.
   - Cashier (`sales_shift.operate` only) reads `OPEN` shift with `blind_shift_count = true` → `ErrForbidden` + audit event `reports.authorization_denied` with `operation = "reports.shift_detail"`.
   - Cashier reads `OPEN` shift after toggling `blind_shift_count = false` → `200`.
   - Cashier reads unknown UUID → `ErrForbidden` (never `ErrNotFound`), audited.
   - Cashier who did NOT open/start/close a `CLOSED` shift → `ErrForbidden`, audited; participating Cashier → `200`.
   - Barista (neither capability) with malformed UUID → `ErrForbidden` (auth before parse, ADR-097), audited.
2. `TestShiftDetailOpenShiftAccountingAndUnpaid` *(pins Review Focus #2, #4, #5)*:
   - Fresh empty `OPEN` shift: `average_order_value_vnd == nil`, `categories == []`, `orders == []`, `unpaid.sessions == []`, `payment_methods` has `CASH(0)` & `MANUAL_QR(0)`, `service_modes` has `DINE_IN(0)` & `TAKEAWAY(0)`.
   - Add: (a) completed Dine-In cash sale with 2 items across 2 categories, (b) completed Takeaway VietQR sale with a promotion discount, (c) completed sale with same-shift `POST_SALE` comp + cash refund, (d) Pay-In and Pay-Out cash movements, (e) an `ACTIVE` open table with unpaid items AND a live `COMP` on one item.
   - Assert:
     - `drawer.expected_cash_vnd` matches exact live formula and `observed_cash_vnd == nil`.
     - Active table's live comp is **excluded** from `sales_summary.comp_vnd` so `sales_summary.net_revenue_vnd == SUM(categories[].net_revenue_vnd) == SUM(service_modes[].net_revenue_vnd)`.
     - Each `category.net_revenue_vnd == SUM(category.items[].net_revenue_vnd)`.
     - `SUM(orders[].net_total_vnd - orders[].post_sale_comp_vnd) == sales_summary.net_revenue_vnd`, and the sale with `POST_SALE` comp has `net_total_vnd == billed_total` and `post_sale_comp_vnd > 0`.
     - `promotions.promotions` lists the applied promo with `bill_count == 1`, and `no_promotion_sales_count == 2`.
     - `unpaid.sessions_count == 1`, `unpaid.items_count > 0`, `unpaid.unpaid_total_vnd > 0`.
3. `TestShiftDetailAndHandoverClosedShiftParity`:
   - Close active table, reconcile and close shift.
   - Fetch both `ShiftDetail` and `ShiftHandover`.
   - Assert `unpaid` is empty, `drawer` uses frozen `shift_closures` figures (with non-nil `observed_*` and `*_difference_vnd`), and `payment_methods`, `service_modes`, `categories`, `promotions`, and `sales_summary.average_order_value_vnd` match identically between `ShiftDetail` and `ShiftHandover`.

- [ ] **Step 2: Run integration tests to verify they fail**

Run: `go test -count=1 -tags=integration ./internal/reports -run 'TestShiftDetail'` (from `apps/server`)
Expected: FAIL — `Reads.ShiftDetail` and extended `ShiftHandover` fields not implemented.

- [ ] **Step 3: Implement `Reads.ShiftDetail`, extend `Reads.ShiftHandover`, register route & Swagger docs**

1. Add `OpShiftDetail = "reports.shift_detail"` in `apps/server/internal/reports/executor.go`.
2. In `apps/server/internal/reports/shift_detail.go`: implement `(r *Reads) ShiftDetail(ctx, actor, rawShiftID) (ShiftDetailResponse, error)` following the exact Spec §5.2 authorization matrix (checking `features.EnabledOrDefault(ctx, rc.Queries, features.KeyBlindShiftCount, true)` for Cashier on `OPEN` shift).
3. In `apps/server/internal/reports/shifts.go`: call `loadShiftBreakdowns(ctx, rc.Queries, shiftID)` inside `ShiftHandover`, populate `PaymentMethods`, `ServiceModes`, `Categories`, `Promotions`, and `SalesSummary.AverageOrderValueVND = roundedAverageOrderValue(netRev, sales.CompletedSalesCount)`.
4. In `apps/server/internal/reports/http.go` & `slices.go`: add `handleShiftDetail` with full Swagger annotations (`@Router /reports/shifts/{shiftId}/detail [get]`) and mount `v1.GET("/reports/shifts/:shiftId/detail", s.handleShiftDetail, authMiddleware)`.

- [ ] **Step 4: Run integration tests & existing shift/reports tests**

Run (from `apps/server`):
```powershell
go test -count=1 -race -tags=integration ./internal/reports/... ./internal/shift/...
```
Expected: ALL PASS (including existing blind-count `internal/shift` tests untouched).

- [ ] **Step 5: Regenerate Swagger & Orval API client**

Run (from repo root): `task codegen`
Verify `apps/web/src/api/generated/endpoints/reports/reports.ts` now exports `useGetReportsShiftsShiftIdDetail` and `getGetReportsShiftsShiftIdDetailQueryKey`.

- [ ] **Step 6: Commit**

```powershell
git add apps/server/internal/reports/ apps/server/api/openapi/ apps/web/src/api/generated/
git commit -m "feat(reports): add GET /reports/shifts/:shiftId/detail and extend shift handover"
```

---

### Task 4: Frontend `blind_shift_count` Store Feature, Realtime Invalidation & `useShiftDetail` Hook

**Files:**
- Modify: `apps/web/src/features/store-features/lib/store-features.ts`
- Modify: `apps/web/src/features/realtime/lib/change-topics.ts`
- Modify: `apps/web/src/features/reports/api/use-reports.ts`
- Modify: `apps/web/src/features/shift/api/use-shift.ts`
- Test: `apps/web/src/features/store-features/lib/store-features.test.ts`
- Test: `apps/web/src/features/realtime/lib/change-topics.test.ts` (create if absent, or extend existing)
- Test: `apps/web/src/features/reports/api/use-reports.test.ts`

**Interfaces:**
- Consumes: `useGetReportsShiftsShiftIdDetail`, `getGetReportsShiftsShiftIdDetailQueryKey`, `getGetFeaturesQueryKey`, `signalInterval`, `useRealtimeStore`
- Produces:
  - `BLIND_SHIFT_COUNT_FEATURE = "blind_shift_count"`
  - `isBlindShiftCountOn(map: FeatureMap | undefined): boolean` (fail-closed)
  - `useBlindShiftCountEnabled(): boolean` (in `use-store-features.ts`)
  - `useShiftDetail(shiftId: string | null, options?: { enabled?: boolean; live?: boolean })` returning `{ detail, isPending, isFetching, error, refetch }`

- [ ] **Step 1: Write failing unit tests**

1. In `apps/web/src/features/store-features/lib/store-features.test.ts`:
   - `isBlindShiftCountOn(undefined)` → `true`
   - `isBlindShiftCountOn({})` → `true`
   - `isBlindShiftCountOn({ blind_shift_count: true })` → `true`
   - `isBlindShiftCountOn({ blind_shift_count: false })` → `false`
   - `STORE_FEATURES` includes entry with `key: "blind_shift_count"`, `label: "Kiểm đếm mù trong ca"`.
2. In `apps/web/src/features/realtime/lib/change-topics.test.ts`:
   - `topicMatchesQuery("features", ["/features"])` → `true`
   - `topicMatchesQuery("sales", ["/reports/shifts/abc-123/detail"])` → `true`
   - `topicMatchesQuery("shift", ["/reports/shifts/abc-123/detail"])` → `true`
3. In `apps/web/src/features/reports/api/use-reports.test.ts`:
   - Test that `useShiftDetail` does not fetch when `enabled: false` or `shiftId: null`, and when the query receives a `403` `ApiError`, it invalidates `getGetFeaturesQueryKey()` and removes the cached shift detail query *(pins Review Focus #1)*.

- [ ] **Step 2: Run tests to verify they fail**

Run (from `apps/web`):
```powershell
bun run test src/features/store-features/lib/store-features.test.ts src/features/realtime/lib/change-topics.test.ts src/features/reports/api/use-reports.test.ts
```
Expected: FAIL.

- [ ] **Step 3: Implement feature helper, realtime mapping, `useShiftDetail`, and shift mutation invalidation**

1. In `apps/web/src/features/store-features/lib/store-features.ts`:
   - Export `BLIND_SHIFT_COUNT_FEATURE = "blind_shift_count"` and `isBlindShiftCountOn(map)`.
   - Append the `blind_shift_count` `StoreFeatureDef` to `STORE_FEATURES` using the verbatim Vietnamese `label`, `hint`, and `offWarning` from Spec §5.1.
2. In `apps/web/src/features/store-features/api/use-store-features.ts`:
   - Export `useBlindShiftCountEnabled()` returning `isBlindShiftCountOn(useStoreFeatures().map)`.
3. In `apps/web/src/features/realtime/lib/change-topics.ts`:
   - Add `"features"` to `ChangeTopic` and `ALL_TOPICS`, matching `/^\/features$/`.
   - Add `SHIFT_DETAIL = /^\/reports\/shifts\/[^/]+\/detail$/` under `sales` and `shift` in `TOPIC_QUERIES`.
4. In `apps/web/src/features/reports/api/use-reports.ts`:
   - Export `useShiftDetail(shiftId, { enabled = true, live = false } = {})` wrapping `useGetReportsShiftsShiftIdDetail` with `select: unwrap`, `refetchInterval: live ? signalInterval(healthy, false) : false`, `retry: (count, err) => err?.status === 403 ? false : count < 1`, and an effect/error handler that on `status === 403` invalidates `getGetFeaturesQueryKey()` and removes the query from cache (`removeQueries`).
5. In `apps/web/src/features/shift/api/use-shift.ts`:
   - In `useRecordCashMovement(shiftId)`, also invalidate `getGetReportsShiftsShiftIdDetailQueryKey(shiftId)` in `onSuccess`.

- [ ] **Step 4: Run tests to verify they pass**

Run (from `apps/web`):
```powershell
bun run test src/features/store-features/ src/features/realtime/ src/features/reports/api/use-reports.test.ts src/features/shift/api/use-shift.test.ts
```
Expected: PASS.

- [ ] **Step 5: Commit**

```powershell
git add apps/web/src/features/store-features/ apps/web/src/features/realtime/ apps/web/src/features/reports/api/ apps/web/src/features/shift/api/
git commit -m "feat(web): add blind_shift_count feature, realtime invalidation, and useShiftDetail hook"
```

---

### Task 5: Upgraded Printed Handover Slip (`buildShiftHandoverDocument`)

**Files:**
- Modify: `apps/web/src/lib/printing/builders/shift-handover.ts`
- Create: `apps/web/src/lib/printing/builders/shift-handover.test.ts`

**Interfaces:**
- Consumes: Extended `ReportsShiftHandoverResponse` (`payment_methods`, `service_modes`, `categories`, `promotions`, `sales_summary.average_order_value_vnd`)
- Produces: Updated `buildShiftHandoverDocument(data, printedBy, printedAt): PrintDocument`

- [ ] **Step 1: Write failing tests in `apps/web/src/lib/printing/builders/shift-handover.test.ts`**

Write tests asserting the exact `PrintBlock` sequence:
1. `renders payment methods with counts, nested category+item table, service modes, and promotions`:
   - `Trung bình hóa đơn` row present in `Tổng quan bán hàng trong ca` when `average_order_value_vnd` is non-null.
   - Section `Phương thức thanh toán` with `kv` rows `+Tiền mặt (3)` → `185.000 ₫` and `+VietQR (2)` → `60.000 ₫`.
   - Section `Món và Nhóm món` with `table` columns `Tên | SL | Doanh thu`, category row `["CÀ PHÊ", "10", "150.000 ₫"]` followed by indented item rows `["  Cà phê sữa", "8", "120.000 ₫"]`, `["  Cà phê đen", "2", "30.000 ₫"]`.
   - Section `Nguồn đơn hàng` with `table` columns `Tên | Số HĐ | Doanh thu` (`Tại chỗ`, `Mang về`).
   - Section `Chương trình khuyến mãi` with applied promotion row `["Giảm 10%", "1", "-15.000 ₫"]` AND `["Không có CTKM", "4", "200.000 ₫"]`.
2. `handles empty shift and zero promotions cleanly` *(pins Review Focus #4)*:
   - Omits `Món và Nhóm món` when `categories` is empty.
   - Renders `Trung bình hóa đơn` as `—` (or omits when null) without `NaN`.
   - Renders `Chương trình khuyến mãi` with single row `["Không có CTKM", "0", "0 ₫"]`.

- [ ] **Step 2: Run test to verify it fails**

Run: `bun run test src/lib/printing/builders/shift-handover.test.ts` (from `apps/web`)
Expected: FAIL — new sections missing from `blocks`.

- [ ] **Step 3: Implement the new sections in `apps/web/src/lib/printing/builders/shift-handover.ts`**

Follow Spec §5.3E verbatim:
- Add `Trung bình hóa đơn` row in `Tổng quan bán hàng trong ca` using `formatNullableVND(sales?.average_order_value_vnd)`.
- Insert `Phương thức thanh toán` (`kv` block) right after `Tổng quan bán hàng trong ca`.
- Keep `Đối soát quỹ tiền mặt` and `Đối soát chuyển khoản VietQR`.
- Append `Món và Nhóm món` (`table` block, omitted when `categories.length === 0`), `Nguồn đơn hàng` (`table` block), and `Chương trình khuyến mãi` (`table` block, emitting applied promotions plus `Không có CTKM` when `no_promotion_sales_count > 0 || promotions.length === 0`) before `Thu / Chi trong ca`, `Ghi chú chênh lệch`, `Signatures`, and `Footer`.

- [ ] **Step 4: Run tests to verify they pass**

Run: `bun run test src/lib/printing/` (from `apps/web`)
Expected: PASS.

- [ ] **Step 5: Commit**

```powershell
git add apps/web/src/lib/printing/builders/shift-handover.ts apps/web/src/lib/printing/builders/shift-handover.test.ts
git commit -m "feat(printing): add payment counts, category items, service modes, and promotions to handover slip"
```

---

### Task 6: Shared `ShiftDetailModal` & Reusable Breakdown Components

**Files:**
- Create: `apps/web/src/features/reports/components/shift-detail-sections.tsx`
- Create: `apps/web/src/features/reports/components/shift-detail-modal.tsx`
- Create: `apps/web/src/features/reports/components/shift-detail-modal.test.tsx`

**Interfaces:**
- Consumes: `useShiftDetail`, `SaleDetailSheet` (`@/features/history/components/sale-detail-sheet`), `Modal`, `Badge`, `Button`, `formatVND`, `formatReportTimestamp`
- Produces:
  - Reusable sections exported from `shift-detail-sections.tsx`:
    - `ShiftDetailKpiGrid` (Row 1 + Row 2 KPI cards with optional `onSelectPayIn`, `onSelectPayOut` callbacks)
    - `ShiftPaymentMethodsCard`
    - `ShiftServiceModesCard`
    - `ShiftPromotionsCard`
    - `ShiftCategoriesTable` (category rows + nested/expandable item rows)
    - `ShiftOrdersList` (newest-first rows, `onSelectSale(completedSaleId)`, shows `post_sale_comp_vnd` badge when `> 0`)
    - `ShiftUnpaidPanel` (lists active unpaid sessions + items with navigate shortcut to `/pos` or `/tables`)
    - `ShiftCashMovementsList` (reusable Pay In / Pay Out list with optional method filter `"ALL" | "PAY_IN" | "PAY_OUT"`)
  - `ShiftDetailModal({ shiftId, onClose, live }: ShiftDetailModalProps)` exported from `shift-detail-modal.tsx`

- [ ] **Step 1: Write failing component tests in `apps/web/src/features/reports/components/shift-detail-modal.test.tsx`**

Mock `useShiftDetail` and test:
- Renders full KPI grid (Số dư đầu, DT gộp, Giảm giá, Miễn tính tiền, Hoàn tiền/Hủy, DT thuần, Số hóa đơn, TB hóa đơn, Thu, Chi, Tiền trong két), Phương thức thanh toán, Món và Nhóm món (both category and nested item names), Nguồn đơn hàng, Chương trình khuyến mãi, and Món chưa thanh toán (for `OPEN` shift).
- Does NOT render VAT, Phí dịch vụ, Phí vận chuyển, Hoa hồng đối tác, Tổng số khách, or Phiếu thanh toán nợ.
- Clicking `Thu >`, `Chi >`, or `Món chưa thanh toán >` switches to/opens the matching drill-down view and shows filtered rows (with a back button to return to the overview).
- Renders `—` when `average_order_value_vnd` is `null` and hides the `Món chưa thanh toán` card when `shift.state === "CLOSED"`.

- [ ] **Step 2: Run test to verify it fails**

Run: `bun run test src/features/reports/components/shift-detail-modal.test.tsx` (from `apps/web`)
Expected: FAIL — modules not created yet.

- [ ] **Step 3: Implement `shift-detail-sections.tsx` and `shift-detail-modal.tsx`**

- Build clean, responsive Tailwind components matching Spec §5.3B (using app design tokens `bg-card`, `border-border`, `text-foreground`, `font-mono tabular-nums`, min 44–48px touch targets).
- `ShiftDetailModal` renders inside `@/components/ui/modal` (`max-w-5xl max-h-[90vh] overflow-y-auto`), handles loading/error states, refresh button, inline drill-down tabs (`overview` | `pay_in` | `pay_out` | `unpaid`), and mounts `SaleDetailSheet` when clicking an order.

- [ ] **Step 4: Run tests to verify they pass**

Run: `bun run test src/features/reports/components/shift-detail-modal.test.tsx` (from `apps/web`)
Expected: PASS.

- [ ] **Step 5: Commit**

```powershell
git add apps/web/src/features/reports/components/shift-detail-sections.tsx apps/web/src/features/reports/components/shift-detail-modal.tsx apps/web/src/features/reports/components/shift-detail-modal.test.tsx
git commit -m "feat(reports): add ShiftDetailModal and reusable shift breakdown sections"
```

---

### Task 7: `/shift` 2-Column Live Dashboard & Guided Reconciliation Flow

**Files:**
- Modify: `apps/web/src/features/shift/lib/commands.ts`
- Modify: `apps/web/src/features/shift/components/open-shift-dashboard.tsx`
- Modify: `apps/web/src/features/shift/components/closing-reconciliation-view.tsx`
- Modify: `apps/web/src/features/shift/components/cash-count-dialog.tsx`
- Modify: `apps/web/src/features/shift/components/qr-observation-dialog.tsx`
- Modify: `apps/web/src/features/shift/lib/commands.test.ts`
- Modify: `apps/web/src/features/shift/components/shift-components.test.ts`
- Create: `apps/web/src/features/shift/components/open-shift-dashboard.test.tsx`

**Interfaces:**
- Consumes: `useBlindShiftCountEnabled`, `useShiftDetail`, `ShiftDetailModal`, `ShiftOrdersList`, `ShiftCashMovementsList`, `SaleDetailSheet`
- Produces:
  - `startReconciliationAmountCommand(countedCashVnd: number)` & `cashCountAmountCommand(countedCashVnd: number)` in `commands.ts`
  - Updated `OpenShiftDashboard` (blind ON vs 2-column live OFF + guided start reconciliation)
  - Updated `CashCountDialog({ shiftId, isOpen, onClose, expectedCashVnd?, guidedMode? })`
  - Updated `QRObservationDialog({ shiftId, isOpen, onClose, initialReceived?, initialRefunded?, expectedReceivedVnd?, expectedRefundedVnd?, guidedMode? })`

- [ ] **Step 1: Write failing tests**

1. In `commands.test.ts`: test `startReconciliationAmountCommand(1_330_500)` and `cashCountAmountCommand(1_330_500)` preserve exact non-1000-multiple VND integers *(pins Review Focus #3)*.
2. In `apps/web/src/features/shift/components/open-shift-dashboard.test.tsx`:
   - When `blind_shift_count` is ON (or loading/`undefined`): renders `Nguyên tắc kiểm đếm mù`, does NOT enable `useShiftDetail`, hides `Chi tiết ca`, Start Reconciliation modal has NO expected cash hint and NO quick-fill button.
   - When `blind_shift_count` is OFF: renders 2-column layout with `Chi tiết ca`, tabs `Danh sách đơn hàng` and `Thu / Chi`, clicking `Chi tiết ca` opens `ShiftDetailModal`; Manager (`reports.view`) sees `Xem danh sách ca`, Cashier does not.
   - When `blind_shift_count` toggles from OFF → ON mid-session: immediately unmounts live dashboard & `ShiftDetailModal` and renders the blind view *(pins Review Focus #1)*.
   - In Start Reconciliation modal when blind is OFF with `expected_cash_vnd = 1_330_500`: shows `Tiền mặt dự kiến trong két`, clicking **"Điền bằng dự kiến"** populates `1330500`, shows `Khớp dự kiến`, and submitting calls `startReconciliation` with `{ counted_cash_vnd: 1_330_500 }` *(pins Review Focus #3)*.
3. In `shift-components.test.ts` (or `qr-observation-dialog.test.ts`):
   - `CashCountDialog` and `QRObservationDialog` hide expected hints and 1-tap quick-fill when `guidedMode` is `false` (blind ON), and show + apply expected amounts when `guidedMode` is `true` (blind OFF).

- [ ] **Step 2: Run tests to verify they fail**

Run: `bun run test src/features/shift/` (from `apps/web`)
Expected: FAIL.

- [ ] **Step 3: Implement commands, 2-column `OpenShiftDashboard`, and guided reconciliation dialogs**

1. In `apps/web/src/features/shift/lib/commands.ts`: add `startReconciliationAmountCommand(countedCashVnd: number)` and `cashCountAmountCommand(countedCashVnd: number)` (keep existing denomination wrappers calling them).
2. In `apps/web/src/features/shift/components/open-shift-dashboard.tsx`:
   - Read `const blindCountOn = useBlindShiftCountEnabled();` and call `useShiftDetail(shift.id, { enabled: !blindCountOn, live: true })`.
   - When `blindCountOn` is `true`, render the existing blind layout and close any open `ShiftDetailModal`.
   - When `blindCountOn` is `false`, render the 2-column responsive layout (Left control card + live highlights + `Chi tiết ca` + Nộp/Rút + Đóng ca + Manager `Xem danh sách ca`; Right tabs `Danh sách đơn hàng` using `ShiftOrdersList` + `SaleDetailSheet`, and `Thu / Chi` using `ShiftCashMovementsList`).
   - In the Start Reconciliation modal: when `!blindCountOn`, show expected cash banner, mode switch (**Nhập tổng nhanh** default vs **Đếm theo mệnh giá**), 1-tap **"Điền bằng dự kiến"**, live difference badge, and submit exact `countedCash` via `startReconciliationAmountCommand`.
3. In `closing-reconciliation-view.tsx`, `cash-count-dialog.tsx`, and `qr-observation-dialog.tsx`:
   - Read `const guidedMode = !useBlindShiftCountEnabled();` in `ClosingReconciliationView` and pass `guidedMode` + expected VND props to `CashCountDialog` and `QRObservationDialog`.
   - In `CashCountDialog`: when `guidedMode && expectedCashVnd != null`, show expected reference, quick-total / denomination mode toggle, and **"Điền bằng dự kiến"**.
   - In `QRObservationDialog`: when `guidedMode`, show expected received/refunded hints beside inputs and a 1-tap **"Điền theo dự kiến"** button.

- [ ] **Step 4: Run tests to verify they pass**

Run: `bun run test src/features/shift/` (from `apps/web`)
Expected: PASS.

- [ ] **Step 5: Commit**

```powershell
git add apps/web/src/features/shift/
git commit -m "feat(shift): add 2-column live shift dashboard and guided reconciliation when blind count is off"
```

---

### Task 8: Reports `Báo cáo > Ca làm việc` Active Shift Peek, Upgraded Closed Shift Drawer & Final Verification

**Files:**
- Modify: `apps/web/src/features/reports/components/shifts-view.tsx`
- Modify: `apps/web/src/features/reports/components/shift-detail-drawer.tsx`
- Modify: `apps/web/src/features/reports/components/reports-views.test.tsx`

**Interfaces:**
- Consumes: `useShiftDetail`, `ShiftDetailModal`, `ShiftPaymentMethodsCard`, `ShiftServiceModesCard`, `ShiftPromotionsCard`, `ShiftCategoriesTable`, `ShiftOrdersList`, `SaleDetailSheet`
- Produces: Upgraded `ShiftsPanel` / `ShiftsView` (active shift detail button) and upgraded `ShiftDetailDrawer`

- [ ] **Step 1: Write failing tests in `apps/web/src/features/reports/components/reports-views.test.tsx`**

1. Test `ShiftsPanel` renders **"Xem chi tiết ca"** on the active shift banner and invokes `onInspectActiveShift(activeShift.id)` when clicked (even when `blind_shift_count` is ON).
2. Test `ShiftDetailDrawer` (mocking `useGetShiftsShiftId` and `useShiftDetail`) renders:
   - Upgraded sales summary (Gross, Net, Discount, Comp, Order count, Average order value)
   - `Phương thức thanh toán`, `Nguồn đơn hàng`, `Chương trình khuyến mãi`, `Món và Nhóm món` (with nested item), and `Danh sách đơn hàng trong ca`
   - Existing reconciliation table, cash counts, QR observations, cash movements, discrepancies, and `PrintHandoverButton`.

- [ ] **Step 2: Run test to verify it fails**

Run: `bun run test src/features/reports/components/reports-views.test.tsx` (from `apps/web`)
Expected: FAIL.

- [ ] **Step 3: Implement updates in `shifts-view.tsx` and `shift-detail-drawer.tsx`**

1. In `apps/web/src/features/reports/components/shifts-view.tsx`:
   - Add `onInspectActiveShift?: (shiftId: string) => void` to `ShiftsPanelProps`, render **"Xem chi tiết ca"** button beside **"Mở màn hình ca"** on the active shift banner.
   - In `ShiftsView`, manage `activeDetailShiftId` state and render `<ShiftDetailModal shiftId={activeDetailShiftId} onClose={() => setActiveDetailShiftId(null)} live />`.
2. In `apps/web/src/features/reports/components/shift-detail-drawer.tsx`:
   - Replace `useShiftHandover(shiftId)` with `useShiftDetail(shiftId)` inside `ShiftDetailBody` (keeping `PrintHandoverButton` unchanged).
   - Render shared `ShiftPaymentMethodsCard`, `ShiftServiceModesCard`, `ShiftPromotionsCard`, `ShiftCategoriesTable`, `ShiftOrdersList` (with `SaleDetailSheet` on click), and upgraded `ShiftSalesSummarySection` (adding order count & AOV) alongside all existing immutable reconciliation, attempts, cash movements, and discrepancy sections.

- [ ] **Step 4: Run Reports tests to verify they pass**

Run: `bun run test src/features/reports/` (from `apps/web`)
Expected: PASS.

- [ ] **Step 5: Run full project verification suite**

Run (from repo root):
```powershell
task server:check
task server:test-integration
task web:lint
task web:test
task web:build
```
Expected: ALL PASS with zero lint/type/test errors.

- [ ] **Step 6: Commit**

```powershell
git add apps/web/src/features/reports/
git commit -m "feat(reports): add live shift detail modal and upgrade closed shift detail drawer"
```
