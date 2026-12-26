# Design Specification: Inventory Business Reports, Excel Export, and Loose-Coupled Printing (Phase R2)

**Status:** Draft (pending user review)
**Scope:** Wave 2 of 2 — Inventory Extension reports plugged into the `/manage/reports` navigation group and built on the Wave 1 reporting foundations (`internal/platform/xlsx`, `apps/web/src/lib/printing/`, `ReportsToolbar`, `ReportBarChart`).
**Packages:**
- Backend: `apps/server/internal/platform/xlsx` (decimal style addition), `apps/server/internal/inventory/` (new report queries, handlers, DTOs, `.xlsx` exporter), `apps/server/sql/queries/inventory_reports.sql`, migration `apps/server/internal/platform/database/migrations/000031_add_inventory_reports_indexes.sql`, OpenAPI Swagger regeneration
- Frontend: `apps/web/src/lib/printing/builders/inventory-report.ts`, `apps/web/src/features/reports/components/reports-toolbar.tsx` (extensible export config), `apps/web/src/features/inventory-reports/`, routes under `apps/web/src/routes/_app/manage/reports/{stock-movement,gross-profit,purchasing,shrinkage}.tsx`, redirect in `apps/web/src/routes/_app/manage/recipes.tsx`, sidebar update in `apps/web/src/features/manage/lib/tabs.ts`, Orval TS client regeneration
- Docs: `spec/decisions.md` (ADR-089), `ROADMAP.md`

---

## 1. Purpose

Wave 1 (`df37dba`) delivered Core POS business reports (Overview, Products, Shifts, Operations), pure-Go `.xlsx` export, and loose-coupled printing under `/manage/reports`. Meanwhile, the optional Inventory Extension already captures immutable stock receipts, batch productions, stock adjustments (`OPENING`, `DAMAGED`, `EXPIRED`, `CORRECTION`, `OTHER`), active/voided consumption snapshots with recorded `line_cost_vnd`, and current ingredient costs — yet Managers still lack operational inventory analytics:

1. **No Stock Movement (`Nhập – Xuất – Tồn`) report:** `/manage/stock` shows only a point-in-time snapshot; Managers cannot see opening stock, receipts, batch production ins/outs, sales consumption, adjustments, closing stock, and estimated stock valuation for a period.
2. **No Purchasing Cost (`Chi phí nhập hàng`) report:** Managers cannot analyze total ingredient spend over a period, spend share by ingredient, weighted average purchase prices, or unit-cost price hikes relative to prior purchases.
3. **No Shrinkage & Stocktake (`Hao hụt & Kiểm kê`) report:** Brew waste (`preparation_units.state = 'WASTED'`) and stock write-offs (`DAMAGED`, `EXPIRED`, `CORRECTION`, `OTHER`) are scattered across separate tables with no unified loss breakdown or audit log.
4. **Fragmented Gross Profit (`Lãi gộp & Giá vốn`) report:** The existing `GET /inventory/reports/gross-profit` view sits inside `/manage/recipes?view=report` without Excel `.xlsx` export, A4 printing, or shared period navigation with the rest of `/manage/reports`.

### Goals

1. Deliver four dedicated Inventory report screens under the **Báo cáo** sidebar group (all gated by Store Feature `inventory` and capability `inventory.view_costs`):
   - **Nhập – Xuất – Tồn** (`/manage/reports/stock-movement`)
   - **Lãi gộp & Giá vốn** (`/manage/reports/gross-profit`, consolidating `/manage/recipes?view=report`)
   - **Chi phí nhập hàng** (`/manage/reports/purchasing`)
   - **Hao hụt & Kiểm kê** (`/manage/reports/shrinkage`)
2. Provide formatted multi-sheet **Excel (`.xlsx`)** export (`GET /inventory/reports/export.xlsx`) supporting full-workbook (5 sheets) and per-section export via `internal/platform/xlsx` (never CSV).
3. Support **A4** printing for all four Inventory reports through the Wave 1 loose-coupled `PrintDocument` + `PrintTransport` architecture (`apps/web/src/lib/printing/`).
4. Preserve strict Core POS ↔ Inventory decoupling (`internal/inventory/decoupling_test.go` passes untouched; `internal/reports` never imports `internal/inventory`).

### Non-goals

- **FIFO / historical moving-average lot costing:** Open POS tracks current ingredient unit costs and exact recorded sale/receipt costs without lot-layer ledgers. Opening/closing stock valuation and estimated adjustment write-off values use the current latest `Book.UnitCost`, matching `/manage/stock` 100%, with an explicit UI/print/Excel disclosure.
- **Supplier entity master or accounts-payable aging:** `inventory_stock_receipts` records `note` rather than a normalized supplier table; supplier-entity analytics are out of scope.
- **Automated low-stock reorder thresholds / purchase orders:** Reorder planning is outside reporting scope.
- **TCP/IP or Bluetooth printer transports:** Deferred until hardware integration; Wave 2 emits pure `PrintDocument` ASTs that work automatically with any future `PrintTransport`.

### Anti-goals

- **Core POS depending on Inventory.** Removing `internal/inventory` must continue to leave Core POS compiling and running cleanly.
- **Valuation mismatch with `/manage/stock`.** Positive stock valuation must apply the exact same `Book.UnitCost` and positive-only sum rules as `stockRows` in `internal/inventory/stockreads.go`.
- **Counting `OPENING` stock declarations or voided receipts as loss/spend.** `OPENING` adjustments establish initial inventory and must never inflate shrinkage; voided receipts/productions/consumptions must never inflate spend or outflows.
- **Duplicating Gross Profit UI across two routes.** `/manage/recipes?view=report` redirects cleanly to `/manage/reports/gross-profit`, leaving `/manage/recipes` focused solely on menu recipe costing.

---

## 2. Decisions Taken in Conversation

1. **Four separate sidebar entries under `Báo cáo`:** `Nhập – Xuất – Tồn`, `Lãi gộp & Giá vốn`, `Chi phí nhập hàng`, and `Hao hụt & Kiểm kê` appear directly in the `Báo cáo` sidebar group (below the 4 Core POS reports) whenever Store Feature `inventory` is enabled and the actor holds `inventory.view_costs`.
2. **Consolidating Gross Profit:** `/manage/recipes?view=report` redirects to `/manage/reports/gross-profit`; `/manage/recipes` drops the redundant segmented toggle and renders `CostingView` directly.
3. **Current-cost valuation for stock & adjustments:** Opening stock value, closing stock value, and stock adjustment loss/gain estimates use current latest `Book.UnitCost` (matching `/manage/stock`), clearly labeled as estimated at current unit cost. Receipt spend uses exact `inventory_stock_receipt_lines.amount_vnd`; sales COGS and brew waste (`WASTED`) use exact recorded `inventory_consumption_lines.line_cost_vnd`.
4. **Parallel extension endpoints in `internal/inventory`:** Keep `GET /inventory/reports/gross-profit` backward compatible and add `stock-movement`, `purchasing`, `shrinkage`, and `export.xlsx` under `/api/v1/inventory/reports/*`.

---

## 3. Architecture & Boundaries

### 3.1 Backend Ownership & Decoupling

- All new Inventory report logic lives in `apps/server/internal/inventory/` alongside existing `report.go` and `stockreads.go`.
- `apps/server/internal/reports` (Core POS) remains completely unaware of `internal/inventory`.
- `apps/server/internal/inventory` imports `apps/server/internal/platform/xlsx` (allowed by `decoupling_test.go`, which checks Core → Inventory, not Inventory → Platform).
- All read queries live in a dedicated sqlc file `apps/server/sql/queries/inventory_reports.sql` (every query prefixed with `InventoryReport`) so `inventory.sql` stays focused on operational CRUD and ledger queries.

### 3.2 Authorization, Feature Gating & Audit Policy

- Every `/api/v1/inventory/reports/*` route mounts in `internal/inventory/routes.go` using the existing `costs` middleware chain:
  1. `authn.RequireAuth()`
  2. `features.RequireEnabled(s.Runner.Queries(), FeatureKey)` (`403 FEATURE_DISABLED` when `inventory` is off)
  3. `authn.RequireCapability(CapViewCosts)` (`inventory.view_costs`, held exclusively by `MANAGER`)
- Every service method executes inside `executeRead(ctx, r.runner, actor, CapViewCosts, ...)` (`REPEATABLE READ` read-only transaction), which re-verifies session, enabled status, and `inventory.view_costs` and audits denials as `inventory.authorization_denied` (already mapped in `internal/audit/areas.go`; no new audit event types required).

### 3.3 Period Semantics & Feature-Off Warnings

- Every endpoint accepts the same query parameters as `GET /inventory/reports/gross-profit`:
  - `from` (required, RFC 3339 timestamp, inclusive)
  - `to` (required, RFC 3339 timestamp, exclusive)
  - `tz_offset_minutes` (optional integer, default `0`, range `[-720, 840]`)
- Validation reuses `validatePeriod(from, to, tzOffsetMinutes)`: `from < to`, duration `<= 366 days`, offset within `[-720, 840]`. Invalid input returns `400 INVALID_PERIOD`.
- Every JSON report response includes `disabled_intervals: []features.Interval` from `features.OffIntervals(ctx, q, FeatureKey, query.From, query.To)`, so Managers are explicitly warned if the Inventory feature was disabled during any part of the selected period.

---

## 4. Backend API Contracts & Calculation Rules

### 4.1 `GET /api/v1/inventory/reports/stock-movement`

Returns period movement and valuation for all Ingredients (active first, then retired, alphabetical — matching `InventoryListIngredients`).

#### Calculation Rules

- **Opening & Closing Quantities:**
  - `opening_qty`: `LoadStock(ctx, q, ids, query.From)` (`nil` when the ingredient had no stock baseline before `from`).
  - `closing_qty`: `LoadStock(ctx, q, ids, query.To)` (`nil` when the ingredient had no stock baseline before `to`).
  - `closing_negative`: `closing_qty != nil && *closing_qty < 0`.
- **Period Movements (non-voided rows in `[from, to)`):**
  - `receipt_in_qty`: `SUM(l.stock_quantity)` from `inventory_stock_receipt_lines` joined to `inventory_stock_receipts` where `r.voided_at IS NULL AND r.occurred_at >= from AND r.occurred_at < to`.
  - `receipt_in_value_vnd` (`int64`): `SUM(l.amount_vnd)` over the same non-voided receipt lines (exact spend).
  - `production_in_qty`: `SUM(p.yield_stock_quantity)` from `inventory_batch_productions` where `p.voided_at IS NULL AND p.recorded_at >= from AND p.recorded_at < to`.
  - `production_out_qty`: `SUM(pl.stock_quantity)` from `inventory_batch_production_lines` joined to `inventory_batch_productions` where `p.voided_at IS NULL AND p.recorded_at >= from AND p.recorded_at < to`.
  - `sale_out_qty`: `SUM(cl.quantity)` from `inventory_consumption_lines` joined to `inventory_consumptions` where `c.status = 'ACTIVE' AND c.recorded_at >= from AND c.recorded_at < to`.
  - `sale_out_value_vnd` (`float64`, rounded 2 decimals): `SUM(COALESCE(cl.line_cost_vnd, 0))` over the same `ACTIVE` consumption lines (exact recorded COGS), plus `uncosted_sale_lines` (`int64`, count of lines with `line_cost_vnd IS NULL`).
  - `adjustment_net_qty`: from `inventory_stock_adjustments` where `recorded_at >= from AND recorded_at < to`:
    - `SUM(CASE WHEN mode = 'DELTA' THEN stock_delta ELSE COALESCE(stock_delta, target_stock_quantity) END)`.
    - Note: when a `SET` adjustment resets from a previous baseline, `stock_delta = target - stock_before`; when a `SET` (typically `OPENING`) establishes the first baseline from `NULL`, `target_stock_quantity` represents the initial stock added.
  - `baseline_reset_count` (`int64`): count of `mode = 'SET'` rows in `[from, to)`. UI shows a badge when `> 0` because a `SET` baseline absorbs any backdated entries dated at or before the `SET` instant (per Inventory spec §3.1).
  - `has_activity`: `true` if any of `receipt_in_qty`, `production_in_qty`, `sale_out_qty`, `production_out_qty`, `adjustment_net_qty`, or `baseline_reset_count` is non-zero.
- **Current-Cost Valuation (matches `stockRows` in `stockreads.go`):**
  - Load `Book` via `LoadBook(ctx, q)`.
  - `unit_cost_vnd`: `*float64` from `Book.UnitCost(ing.ID)` (rounded 4 decimals; `nil` if uncosted).
  - `opening_value_vnd`: `*float64` = `Round2(*opening_qty * *unit_cost_vnd)` when `opening_qty != nil && *opening_qty > 0 && unit_cost_vnd != nil`, else `nil`.
  - `closing_value_vnd`: `*float64` = `Round2(*closing_qty * *unit_cost_vnd)` when `closing_qty != nil && *closing_qty > 0 && unit_cost_vnd != nil`, else `nil`.
  - `feature_gap`: computed via `featureGaps(ctx, q, closingLevels, min(query.To, now))`.
- **Totals:**
  - `opening_value_vnd` (`float64`): sum of non-nil `opening_value_vnd`.
  - `receipt_in_value_vnd` (`int64`): sum of `receipt_in_value_vnd`.
  - `sale_out_value_vnd` (`float64`): sum of `sale_out_value_vnd`.
  - `closing_value_vnd` (`float64`): sum of non-nil `closing_value_vnd`.
  - `tracked_ingredient_count` (`int64`): rows where `opening_qty != nil || closing_qty != nil`.
  - `negative_stock_count` (`int64`): rows where `closing_negative == true`.
  - `uncosted_ingredient_count` (`int64`): rows with `unit_cost_vnd == nil` that have positive opening/closing stock or activity in period.
  - `uncosted_sale_lines` (`int64`): total active consumption lines in period lacking a recorded cost.

#### Response Shape (`StockMovementReportResponse`)

```json
{
  "from": "2026-12-01T00:00:00+07:00",
  "to": "2026-12-27T00:00:00+07:00",
  "totals": {
    "opening_value_vnd": 12450000,
    "receipt_in_value_vnd": 8900000,
    "sale_out_value_vnd": 7320000,
    "closing_value_vnd": 13680000,
    "tracked_ingredient_count": 28,
    "negative_stock_count": 1,
    "uncosted_ingredient_count": 2,
    "uncosted_sale_lines": 0
  },
  "rows": [
    {
      "ingredient_id": "...",
      "name": "Cà phê hạt Arabica",
      "kind": "RAW",
      "stock_unit": "g",
      "retired": false,
      "opening_qty": 5000,
      "receipt_in_qty": 10000,
      "receipt_in_value_vnd": 3200000,
      "production_in_qty": 0,
      "sale_out_qty": 8400,
      "sale_out_value_vnd": 2688000,
      "production_out_qty": 0,
      "adjustment_net_qty": -120,
      "baseline_reset_count": 0,
      "closing_qty": 6480,
      "closing_negative": false,
      "unit_cost_vnd": 320,
      "opening_value_vnd": 1600000,
      "closing_value_vnd": 2073600,
      "has_activity": true,
      "feature_gap": false
    }
  ],
  "disabled_intervals": []
}
```

### 4.2 `GET /api/v1/inventory/reports/gross-profit`

Existing endpoint (`internal/inventory/report.go`) — response contract stays 100% unchanged (`GrossProfitResponse`: `from`, `to`, `totals`, `items` with `sizes`, `days`, `disabled_intervals`). Reused directly by `/manage/reports/gross-profit`, `GET /inventory/reports/export.xlsx`, and `buildGrossProfitPrintDocument`.

### 4.3 `GET /api/v1/inventory/reports/purchasing`

Analyzes ingredient purchasing spend and unit-cost movement from `inventory_stock_receipts` (`occurred_at >= from AND occurred_at < to`).

#### Calculation Rules

- **Non-voided receipts (`r.voided_at IS NULL`):**
  - `summary`:
    - `total_spend_vnd` (`int64`): sum of `l.amount_vnd`
    - `receipt_count` (`int64`): distinct non-voided receipts in period
    - `line_count` (`int64`): total receipt lines in period
    - `unique_ingredients` (`int64`): distinct `ingredient_id` purchased in period
    - `avg_receipt_vnd` (`int64`): `int64(math.Round(float64(total_spend_vnd) / float64(receipt_count)))` (`0` when `receipt_count == 0`)
    - `voided_receipt_count` (`int64`) & `voided_amount_vnd` (`int64`): counts and spend of receipts with `occurred_at in [from, to)` and `voided_at IS NOT NULL` (audit visibility only; excluded from `total_spend_vnd` and `daily`/`ingredients`).
  - `daily`: grouped by local date `((r.occurred_at AT TIME ZONE 'UTC') + make_interval(mins => tz_offset_minutes))::date`, sorted ascending:
    - `date` (`YYYY-MM-DD`), `receipt_count` (`int64`), `spend_vnd` (`int64`).
  - `ingredients`: grouped by `ingredient_id`, sorted by `total_spend_vnd DESC, ingredient_name ASC`:
    - `ingredient_id`, `ingredient_name`, `stock_unit`, `retired`
    - `receipt_count` (`int64`), `total_stock_qty` (`float64`, rounded 3 decimals), `total_spend_vnd` (`int64`)
    - `spend_share_pct` (`*float64`, rounded 1 decimal; `nil` when `total_spend_vnd == 0`)
    - `avg_unit_cost_vnd` (`float64`, rounded 4 decimals): `float64(total_spend_vnd) / total_stock_qty` (weighted average price in period)
    - `min_unit_cost_vnd` (`float64`, rounded 4 decimals): `MIN(l.amount_vnd::numeric / l.stock_quantity)` across period receipt lines
    - `max_unit_cost_vnd` (`float64`, rounded 4 decimals): `MAX(l.amount_vnd::numeric / l.stock_quantity)` across period receipt lines
    - `latest_unit_cost_vnd` (`float64`, rounded 4 decimals): unit cost of the latest receipt line in period (`ORDER BY r.occurred_at DESC, r.id DESC, l.position DESC`)
    - `prev_unit_cost_vnd` (`*float64`, rounded 4 decimals): unit cost of the latest non-voided receipt line for that ingredient with `r.occurred_at < from` (`nil` if never purchased before `from`)
    - `price_change_pct` (`*float64`, rounded 1 decimal): `(latest_unit_cost_vnd - *prev_unit_cost_vnd) / *prev_unit_cost_vnd * 100` when `prev_unit_cost_vnd != nil && *prev_unit_cost_vnd > 0`, else `nil`.
- `disabled_intervals`: `features.OffIntervals(ctx, q, FeatureKey, query.From, query.To)`.

#### Response Shape (`PurchasingReportResponse`)

```json
{
  "from": "...",
  "to": "...",
  "summary": {
    "total_spend_vnd": 8900000,
    "receipt_count": 6,
    "line_count": 18,
    "unique_ingredients": 11,
    "avg_receipt_vnd": 1483333,
    "voided_receipt_count": 1,
    "voided_amount_vnd": 450000
  },
  "daily": [
    { "date": "2026-12-20", "receipt_count": 2, "spend_vnd": 3400000 }
  ],
  "ingredients": [
    {
      "ingredient_id": "...",
      "ingredient_name": "Sữa tươi không đường",
      "stock_unit": "ml",
      "retired": false,
      "receipt_count": 4,
      "total_stock_qty": 48000,
      "total_spend_vnd": 1680000,
      "spend_share_pct": 18.9,
      "avg_unit_cost_vnd": 35,
      "min_unit_cost_vnd": 34,
      "max_unit_cost_vnd": 36,
      "latest_unit_cost_vnd": 36,
      "prev_unit_cost_vnd": 34,
      "price_change_pct": 5.9
    }
  ],
  "disabled_intervals": []
}
```

### 4.4 `GET /api/v1/inventory/reports/shrinkage`

Unifies brew waste (`preparation_units.state = 'WASTED'`) and non-opening stock adjustments (`DAMAGED`, `EXPIRED`, `CORRECTION`, `OTHER`) in `[from, to)`.

#### Calculation Rules

- **Source 1 — Brew Waste (`WASTED`):**
  - Query `inventory_consumption_lines cl` joined to `inventory_consumptions c` (`c.status = 'ACTIVE' AND c.recorded_at >= from AND c.recorded_at < to`) and `preparation_units pu` (`pu.state = 'WASTED'`).
  - Exact `brew_waste_qty = SUM(cl.quantity)` and exact `brew_waste_cost_vnd = SUM(COALESCE(cl.line_cost_vnd, 0))` per ingredient, plus `wasted_unit_count` (distinct `c.preparation_unit_id`) and `uncosted_waste_lines` (count where `cl.line_cost_vnd IS NULL`).
- **Source 2 — Stock Adjustments (`DAMAGED`, `EXPIRED`, `CORRECTION`, `OTHER`):**
  - Query `inventory_stock_adjustments a` where `a.recorded_at >= from AND a.recorded_at < to AND a.reason <> 'OPENING' AND a.stock_delta IS NOT NULL AND a.stock_delta <> 0`.
  - Why exclude `reason = 'OPENING'` and `stock_delta IS NULL`? `OPENING` declares initial stock (not shrinkage), and a `SET` on an untracked ingredient has no prior baseline to measure a variance against.
  - Valuation: for each row, look up `unitCost, ok := book.UnitCost(a.IngredientID)`:
    - If `a.StockDelta < 0`: loss quantity = `-a.StockDelta`; if `ok`, `loss_value_vnd = Round2(-a.StockDelta * unitCost)`, else increment `uncosted_adjustment_count`.
    - If `a.StockDelta > 0`: gain quantity = `a.StockDelta`; if `ok`, `gain_value_vnd = Round2(a.StockDelta * unitCost)`, else increment `uncosted_adjustment_count`.
- **Aggregations:**
  - `summary`:
    - `brew_waste_cost_vnd` (`float64`, exact)
    - `wasted_unit_count` (`int64`)
    - `damaged_loss_value_vnd` (`float64`, estimated)
    - `expired_loss_value_vnd` (`float64`, estimated)
    - `other_loss_value_vnd` (`float64`, estimated — negative `CORRECTION` + negative `OTHER`)
    - `adjustment_gain_value_vnd` (`float64`, estimated — positive `CORRECTION` / `OTHER` / `DAMAGED` / `EXPIRED`)
    - `total_loss_value_vnd` (`float64`: `Round2(brew_waste_cost_vnd + damaged_loss_value_vnd + expired_loss_value_vnd + other_loss_value_vnd)`)
    - `adjustment_entry_count` (`int64`): total non-opening adjustment entries with non-zero delta
    - `uncosted_entries_count` (`int64`): `uncosted_waste_lines + uncosted_adjustment_count`
  - `by_reason` (fixed order: `WASTED`, `DAMAGED`, `EXPIRED`, `CORRECTION`, `OTHER`):
    - `reason`, `entry_count`, `negative_count`, `positive_count`, `loss_value_vnd`, `gain_value_vnd`, `net_value_vnd` (`gain - loss`), `uncosted_count`.
  - `by_ingredient` (only ingredients with brew waste or non-opening adjustments in period, sorted by `total_loss_value_vnd DESC, ingredient_name ASC`):
    - `ingredient_id`, `ingredient_name`, `stock_unit`, `retired`, `unit_cost_vnd` (`*float64`)
    - `brew_waste_qty`, `brew_waste_cost_vnd`
    - `damaged_qty` (positive loss magnitude), `expired_qty` (positive loss magnitude), `other_loss_qty` (positive loss magnitude), `gain_qty` (positive surplus magnitude)
    - `adjustment_loss_value_vnd`, `adjustment_gain_value_vnd`, `total_loss_value_vnd` (`brew_waste_cost_vnd + adjustment_loss_value_vnd`)
  - `adjustments`: up to 200 most recent adjustments matching the exact filter above (`reason <> 'OPENING' AND stock_delta IS NOT NULL AND stock_delta <> 0`, `ORDER BY recorded_at DESC, id DESC`), each with `id`, `recorded_at`, `ingredient_id`, `ingredient_name`, `stock_unit`, `mode`, `reason`, `note`, `stock_delta`, `estimated_value_vnd` (`*float64`, signed: negative for loss, positive for gain), `actor_name`, plus `adjustments_truncated` (`bool`, true when `adjustment_entry_count > 200`).
- `disabled_intervals`: `features.OffIntervals(ctx, q, FeatureKey, query.From, query.To)`.

### 4.5 `GET /api/v1/inventory/reports/export.xlsx`

- Query params: `from`, `to`, `tz_offset_minutes`, and optional `section` (`all` default, or `stock_movement`, `gross_profit`, `purchasing`, `shrinkage`). Invalid `section` returns `400 INVALID_SECTION` (`ErrInvalidSection`).
- Executes all needed queries inside **one single `REPEATABLE READ` transaction** via `executeRead(..., CapViewCosts, ...)` so sheets reflect one consistent point-in-time snapshot.
- Streams OOXML `.xlsx` built with `internal/platform/xlsx` (`(*xlsx.Workbook).Encode(w)`):
  - `Content-Type: application/vnd.openxmlformats-officedocument.spreadsheetml.sheet`
  - `Content-Disposition: attachment; filename="bao-cao-kho-YYYY-MM-DD_YYYY-MM-DD.xlsx"` (or `bao-cao-kho-<section>-YYYY-MM-DD_YYYY-MM-DD.xlsx` when a single section is requested).
- **Platform `xlsx` extension:** Add `StyleDecimal` (`#,##0.###`) and `StyleTotalDecimal` (`#,##0.###`, bold + total border/fill) to `apps/server/internal/platform/xlsx/{workbook.go,xml.go}` so fractional stock quantities and unit costs render cleanly without rounding to integers.
- **Sheets (5 sheets when `section=all`):**
  1. `Nhap_Xuat_Ton` — metadata banner (store name, period, generated time, current-cost valuation note, disabled-interval warning if any), KPI summary rows, full ingredient movement table + totals row, frozen header.
  2. `Lai_Gop_Mon` — Gross Profit totals + item/size breakdown (`Món`, `Size`, `Số phần`, `Doanh thu`, `Giá vốn`, `Lãi gộp`, `Tỷ suất %`, `Hao hụt pha chế`).
  3. `Lai_Gop_Ngay` — Daily Gross Profit table (`Ngày`, `Số phần`, `Doanh thu`, `Giá vốn`, `Lãi gộp`, `Tỷ suất %`, `Hao hụt pha chế`) + totals row.
  4. `Chi_Phi_Nhap` — Purchasing summary + voided receipt note + ingredient purchasing table (`Nguyên liệu`, `ĐVT`, `Số phiếu`, `Lượng nhập`, `Tổng chi`, `Tỷ trọng %`, `Giá BQ kỳ`, `Giá thấp nhất`, `Giá cao nhất`, `Giá gần nhất`, `Giá kỳ trước`, `Biến động %`) + daily purchasing table.
  5. `Hao_Hut_Kiem_Ke` — Shrinkage summary + breakdown by reason + breakdown by ingredient + adjustment audit log (up to 200 rows; notes if truncated).

---

## 5. Database Migration (`000031_add_inventory_reports_indexes.sql`)

Two targeted, non-blocking indexes for period range scans:

```sql
CREATE INDEX IF NOT EXISTS inventory_adjustment_recorded_index
    ON inventory_stock_adjustments (recorded_at DESC);

CREATE INDEX IF NOT EXISTS inventory_production_line_production_index
    ON inventory_batch_production_lines (production_id);
```

All other tables (`inventory_consumptions`, `inventory_stock_receipts`, `inventory_batch_productions`, `inventory_stock_receipt_lines`, `inventory_consumption_lines`) already have period and join indexes from migrations `000019` and `000020`.

---

## 6. Frontend Architecture & UX

### 6.1 Navigation, Guards & Redirect

- **`apps/web/src/features/manage/lib/tabs.ts`:**
  - Add 4 tabs to `MANAGE_TABS` under `group: "Báo cáo"` after `Vận hành & Thất thoát`, each with `capability: "inventory.view_costs"` and `feature: INVENTORY_FEATURE`:
    - `/manage/reports/stock-movement` — `Nhập – Xuất – Tồn` (icon `ArrowLeftRight`)
    - `/manage/reports/gross-profit` — `Lãi gộp & Giá vốn` (icon `TrendingUp`)
    - `/manage/reports/purchasing` — `Chi phí nhập hàng` (icon `ShoppingCart`)
    - `/manage/reports/shrinkage` — `Hao hụt & Kiểm kê` (icon `AlertTriangle`)
  - Because `MANAGE_CAPABILITIES` filters out feature-gated tabs (`!t.feature`), turning off `inventory` cleanly hides all 4 tabs with zero side effects on `/manage` landing.
- **Route guards:**
  - `apps/web/src/routes/_app/manage/reports.tsx`: keep `validateSearch: validateReportSearch` so URL period parameters (`?preset=&from=&to=`) persist seamlessly across all 8 report tabs; relax layout `beforeLoad` to allow actors with EITHER `reports.view` OR `inventory.view_costs`, and enforce exact capability per child route:
    - Core POS routes (`/reports`, `/reports/products`, `/reports/shifts`, `/reports/operations`): `beforeLoad: () => requireCapability("reports.view")`.
    - Inventory report routes (`/reports/stock-movement`, `/reports/gross-profit`, `/reports/purchasing`, `/reports/shrinkage`): `beforeLoad` checks `requireCapability("inventory.view_costs")` + `await requireStoreFeature(INVENTORY_FEATURE)` and wraps the component in `<StoreFeatureGate featureKey={INVENTORY_FEATURE}>`.
- **Gross Profit redirect (`apps/web/src/routes/_app/manage/recipes.tsx`):**
  - Keep `validateSearch` accepting `view?: "costing" | "report"` via `parseRecipesView` so legacy bookmarks to `/manage/recipes?view=report` parse cleanly, and in `beforeLoad` execute `if (search.view === "report") throw redirect({ to: "/manage/reports/gross-profit" })`.
  - Remove the segmented view switcher from `RecipesView` / `RecipesRouteView` and render `<CostingView />` directly. Existing `GrossProfitKpis`, `GrossProfitChart`, `ReportItemsTable`, and `ReportWarnings` are reused inside the new `GrossProfitReportView`.

### 6.2 Shared Toolbar & Components

- **Extensible `ReportsToolbar` (`apps/web/src/features/reports/components/reports-toolbar.tsx`):**
  - Keep existing Core POS usage (`section="overview" | "products" | "shifts" | "operations"`) 100% backward compatible.
  - Add an optional `exportConfig?: { allLabel: string; allHint: string; sectionLabel: string; sectionHint: string; onDownload: (target: "all" | "section") => Promise<string> }` prop so Inventory report screens reuse the exact same toolbar layout, presets, custom date inputs, Refresh button, Print A4 button, and Excel export popover (`Xuất toàn bộ báo cáo Kho (5 sheet)` + `Xuất tab hiện tại`).
- **Four Inventory Report Views** (`apps/web/src/features/inventory-reports/`):
  - `api/use-inventory-reports.ts`: TanStack Query hooks (`useStockMovementReport`, `usePurchasingReport`, `useShrinkageReport`, plus reusing existing `useGrossProfit` or wrapping it with `ResolvedReportRange`) with `placeholderData: keepPreviousData`, plus `downloadInventoryReportsXLSX(range, section)` (calls `void resolveForbidden(error)` on 403 and parses blob errors into Vietnamese messages via a shared error helper).
  - `components/stock-movement-view.tsx`: 4 KPI cards, valuation & disabled-interval notices, search + kind filter + `Chỉ hiện có phát sinh` + `Hiện NL đã ngưng` controls, movement table with negative-stock highlight and `feature_gap` / `Chốt kiểm kê` badges, A4 Print (disabled while `isFetching`).
  - `components/gross-profit-report-view.tsx`: `ReportsToolbar` + `GrossProfitKpis` + `ReportWarnings` + `GrossProfitChart` + `ReportItemsTable`, A4 Print (disabled while `isFetching`).
  - `components/purchasing-view.tsx`: 4 KPI cards (including voided receipts count/amount), daily spend `ReportBarChart`, ingredient spend & price-trend table with color-coded `price_change_pct` badges, A4 Print (disabled while `isFetching`).
  - `components/shrinkage-view.tsx`: 5 KPI cards (Total loss, Brew waste, Damaged, Expired, Correction/Other + gain note), reason summary table, ingredient shrinkage ranking table, recent adjustments audit table (with truncation notice if `adjustments_truncated`), A4 Print (disabled while `isFetching`).
- **Error Handling:** Separate `try/catch` for API requests vs local `printService.print(doc)` failures; Vietnamese error mapping for `INVALID_PERIOD`, `INVALID_SECTION`, `FEATURE_DISABLED`, `401`, `403`, and network errors.

### 6.3 Loose-Coupled A4 Printing (`apps/web/src/lib/printing/builders/inventory-report.ts`)

Four pure functions producing `PrintDocument` ASTs (layout `"a4"`, zero DOM or `window.print()` calls):

1. `buildStockMovementPrintDocument(input)` — Header, Meta (period, printed at, printed by), KPI KV block, Valuation & Disabled-interval notes, Movement table (capped/filtered to active or moved items with clear count if filtered, plus total valuation row), Footer.
2. `buildGrossProfitPrintDocument(input)` — Header, Meta, Gross Profit KPI KV block, Item & Size margin table, Daily summary table, Completeness/Disabled-interval/Refund notes, Footer.
3. `buildPurchasingPrintDocument(input)` — Header, Meta, Purchasing KPI KV block (incl. voided count/amount), Ingredient spend & price-change table, Daily spend table, Footer.
4. `buildShrinkagePrintDocument(input)` — Header, Meta, Shrinkage KPI KV block, Breakdown by Reason table, Top Ingredients by loss table, Valuation & Disabled-interval notes, Footer.

Every screen invokes `await printService.print(doc)`, preserving full transport independence for future TCP/IP ESC/POS and Bluetooth adapters.

---

## 7. Testing & Verification Plan

1. **Backend Unit Tests:**
   - `internal/platform/xlsx/workbook_test.go`: verify `StyleDecimal` and `StyleTotalDecimal` render proper OOXML number format `#,##0.###` and preserve fractional values.
   - `internal/inventory/report_stock_movement_test.go`, `report_purchasing_test.go`, `report_shrinkage_test.go`, `report_export_test.go`: pure math tests covering nil baselines, negative stock excluded from valuation, `SET` baseline resets, `OPENING` excluded from shrinkage, `WASTED` + adjustment aggregation, weighted average unit cost & `price_change_pct`, zero denominators (`nil` pct), and `.xlsx` zip/XML verification across all 5 sheets + formula sanitization.
2. **Backend PostgreSQL Integration Tests (`-race -tags=integration`):**
   - Seed a realistic lifecycle: `RAW` + `PREPARED` ingredients, prior-period receipt (for `prev_unit_cost_vnd`), in-period receipt + voided receipt, batch production + voided production, completed sales + `WASTED` prep unit, `OPENING` / `DAMAGED` / `EXPIRED` / `CORRECTION` (`DELTA` & `SET`) adjustments, plus feature toggle off/on window for `disabled_intervals`.
   - Assert exact JSON figures for `stock-movement`, `purchasing`, `shrinkage`, and full + per-section `export.xlsx` (including HTTP headers and parseable zip sheets).
   - Assert authorization & feature matrix: `MANAGER` succeeds (`200`), `CASHIER` and `BARISTA` receive `403`, unauthenticated receives `401`, feature `inventory` off receives `403`, invalid period/section receives `400`.
   - Confirm `TestCoreDoesNotImportInventory` passes unchanged.
3. **Frontend Tests & Build:**
   - `apps/web/src/lib/printing/inventory-report.test.ts`: unit tests for all 4 pure print builders (populated, empty, warnings, null percentages).
   - `apps/web/src/features/inventory-reports/lib/*.test.ts`: filtering, formatting, and error-mapping unit tests.
   - Update `apps/web/src/features/manage/lib/tabs.test.ts` (and existing `recipes` tests if any) to verify the 4 new feature-gated tabs and `/manage/recipes?view=report` redirect.
4. **Full Verification Gates:**
   - `sqlc generate`, `swag init`, Orval regeneration (`bun run api:generate`)
   - `go vet ./...`, `golangci-lint run ./...`, `go test ./...`, `go test -race -tags=integration ./internal/inventory/...`
   - `oxlint`, `bun test`, `bun run build`
5. **Documentation:**
   - Append **ADR-089** to `spec/decisions.md` documenting Inventory Reports placement under `internal/inventory` + current-cost valuation policy.
   - Update `ROADMAP.md` to mark Wave 2 (Inventory Reports) complete upon merge.
