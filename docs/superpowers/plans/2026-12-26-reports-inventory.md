# Inventory Business Reports, Excel Export & Loose-Coupled Printing (Wave 2) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build Wave 2 Inventory business reports (`Nhập – Xuất – Tồn`, `Lãi gộp & Giá vốn`, `Chi phí nhập hàng`, `Hao hụt & Kiểm kê`), formatted 5-sheet `.xlsx` export, and loose-coupled A4 printing inside the Inventory Extension and `/manage/reports`.

**Architecture:** Extend `apps/server/internal/inventory` with 4 new read endpoints (`stock-movement`, `purchasing`, `shrinkage`, `export.xlsx`) alongside existing `gross-profit`, all gated by `features.RequireEnabled("inventory")` + `CapViewCosts` (`inventory.view_costs`) and reusing `internal/platform/xlsx` (with a new `#,##0.###` decimal style). On the web client, add 4 feature-gated sidebar tabs under `Báo cáo`, redirect `/manage/recipes?view=report` to `/manage/reports/gross-profit`, extend `ReportsToolbar` for custom export config, and emit pure `PrintDocument` ASTs through `apps/web/src/lib/printing/`.

**Tech Stack:** Go 1.24 (`echo`, `sqlc`, `swag`, stdlib `archive/zip` + `encoding/xml`), PostgreSQL 18, React 19, TypeScript, TanStack Router, TanStack Query, Orval, Tailwind CSS v4, Bun test.

**Spec:** [docs/superpowers/specs/2026-12-26-reports-inventory-design.md](../specs/2026-12-26-reports-inventory-design.md)

## Global Constraints

- **Core POS ↔ Inventory decoupling:** `internal/reports` and all Core packages MUST NOT import `internal/inventory` (`TestCoreDoesNotImportInventory` must pass). `internal/inventory` MAY import `internal/platform/xlsx`.
- **Excel `.xlsx` only (never CSV):** Zero new Go or JS dependencies; protect ADR-076 `< 30 MB` RSS budget.
- **Authorization & Feature Gate:** All `/api/v1/inventory/reports/*` endpoints require `RequireAuth()`, `features.RequireEnabled(..., "inventory")`, and `CapViewCosts` (`inventory.view_costs`), re-verified inside `executeRead` (`REPEATABLE READ`).
- **Valuation rule:** Opening/closing stock values and adjustment shrinkage/gain values use current latest `Book.UnitCost` (matching `stockRows` in `internal/inventory/stockreads.go` — only positive stock is valued; negative stock has `nil` value). Receipt spend uses exact `inventory_stock_receipt_lines.amount_vnd`; sales COGS and brew waste (`WASTED`) use exact recorded `inventory_consumption_lines.line_cost_vnd`.
- **Exclusions:** Voided receipts/productions/consumptions are excluded from spend/outflow totals (voided receipt count/amount reported separately in Purchasing). `reason = 'OPENING'` and `stock_delta IS NULL` are excluded from Shrinkage loss/gain totals and adjustment audit logs.
- **Loose-coupled printing:** Zero `window.print()` calls in React components; screens build pure `PrintDocument` ASTs and invoke `printService.print(doc)`. Disable Print A4 while `isFetching` under `keepPreviousData`.
- **Error handling & i18n:** All user-facing UI labels, print labels, Excel sheet headers, and error messages are in Vietnamese; imperative `403` calls invoke `void resolveForbidden(error)`.
- **Shell environment:** Windows PowerShell 5.1; Go CLI tools (`sqlc`, `swag`, `golangci-lint`) live in `C:\Users\Laffy\go\bin` (prepend to `$env:Path` when invoking). Local PostgreSQL integration URL: `$env:TEST_DATABASE_URL = "postgres://cafe_pos:cafe_pos_dev@localhost:5432/cafe_pos_test?sslmode=disable"`.

---

## File Structure

### Backend (`apps/server/`)
- `internal/platform/xlsx/workbook.go` & `xml.go` & `workbook_test.go` — Add `StyleDecimal` (`#,##0.###`) and `StyleTotalDecimal` for fractional stock quantities and unit costs.
- `internal/platform/database/migrations/000031_add_inventory_reports_indexes.sql` — Add `inventory_adjustment_recorded_index` and `inventory_production_line_production_index`.
- `sql/queries/inventory_reports.sql` — Dedicated set-based sqlc queries prefixed with `InventoryReport*`.
- `internal/inventory/errors.go` — Add `ErrInvalidSection` → `400 INVALID_SECTION`.
- `internal/inventory/report_stock_movement.go` & `report_stock_movement_test.go` — `StockMovement` service + DTOs + pure aggregation/valuation unit tests.
- `internal/inventory/report_purchasing.go` & `report_purchasing_test.go` — `Purchasing` service + DTOs + unit tests.
- `internal/inventory/report_shrinkage.go` & `report_shrinkage_test.go` — `Shrinkage` service + DTOs + unit tests.
- `internal/inventory/report_export.go` & `report_export_test.go` — 5-sheet `.xlsx` workbook builder + single-tx `ExportXLSX` service + zip/XML unit tests.
- `internal/inventory/http_reports.go` & `routes.go` — Echo handlers + Swagger annotations + route registration under `/inventory/reports/*`.
- `internal/inventory/report_inventory_integration_test.go` — PostgreSQL `-race -tags=integration` lifecycle, math, export, and authz/feature tests.

### Frontend (`apps/web/`)
- `src/lib/printing/builders/inventory-report.ts` & `src/lib/printing/inventory-report.test.ts` — 4 pure A4 `PrintDocument` builders + unit tests.
- `src/features/manage/lib/tabs.ts` & `tabs.test.ts` — Add 4 feature-gated Inventory report tabs under `"Báo cáo"`.
- `src/routes/_app/manage/reports.tsx` & `reports/{index,products,shifts,operations}.tsx` — Layout allows `reports.view` or `inventory.view_costs`; Core POS children enforce `reports.view`.
- `src/routes/_app/manage/recipes.tsx` & `src/features/inventory/components/recipes-view.tsx` — Redirect `?view=report` to `/manage/reports/gross-profit`; render `<CostingView />` directly.
- `src/features/reports/components/reports-toolbar.tsx` — Add optional `exportConfig` prop (backward compatible).
- `src/features/inventory-reports/lib/format.ts` & `format.test.ts` — Quantity/price/reason formatting, Stock Movement filtering, Vietnamese error mapper.
- `src/features/inventory-reports/api/use-inventory-reports.ts` & `use-inventory-reports.test.ts` — TanStack Query hooks + `downloadInventoryReportsXLSX` with `resolveForbidden`.
- `src/features/inventory-reports/components/{stock-movement-view,gross-profit-report-view,purchasing-view,shrinkage-view}.tsx` & `inventory-reports-views.test.tsx`.
- `src/routes/_app/manage/reports/{stock-movement,gross-profit,purchasing,shrinkage}.tsx` — Feature-gated + `inventory.view_costs` guarded routes.

### Docs
- `spec/decisions.md` — Append ADR-089.
- `ROADMAP.md` — Mark Wave 2 Inventory Reports complete.

---

### Task 1: Platform `xlsx` Decimal Styles, Migration `000031`, and SQL Queries (`sqlc generate`)

**Files:**
- Modify: `apps/server/internal/platform/xlsx/workbook.go:13-25`
- Modify: `apps/server/internal/platform/xlsx/xml.go:53-59,154-188`
- Test: `apps/server/internal/platform/xlsx/workbook_test.go`
- Create: `apps/server/internal/platform/database/migrations/000031_add_inventory_reports_indexes.sql`
- Create: `apps/server/sql/queries/inventory_reports.sql`
- Generated: `apps/server/internal/platform/database/sqlc/inventory_reports.sql.go`

**Interfaces:**
- Consumes: existing `apps/server/internal/platform/xlsx` package and schema from migrations `000019`, `000020`, `000023`.
- Produces:
  - `xlsx.StyleDecimal`, `xlsx.StyleTotalDecimal` (`StyleID` constants, style indices 10 and 11, numFmtId 166 `#,##0.###`)
  - Generated sqlc methods on `*sqlc.Queries`:
    - `InventoryReportReceiptMovements`
    - `InventoryReportProductionInMovements`
    - `InventoryReportProductionOutMovements`
    - `InventoryReportSaleMovements`
    - `InventoryReportAdjustmentMovements`
    - `InventoryReportPurchasingSummary`
    - `InventoryReportPurchasingVoided`
    - `InventoryReportPurchasingDaily`
    - `InventoryReportPurchasingByIngredient`
    - `InventoryReportPurchasingPriorCosts`
    - `InventoryReportBrewWasteSummary`
    - `InventoryReportBrewWasteByIngredient`
    - `InventoryReportShrinkageAdjustments`
    - `InventoryReportGetStoreName`

- [ ] **Step 1: Write failing unit test for `StyleDecimal` and `StyleTotalDecimal`**

In `apps/server/internal/platform/xlsx/workbook_test.go`, append:

```go
func TestWorkbook_DecimalStyles(t *testing.T) {
	wb := NewWorkbook()
	s := wb.AddSheet("Kho")
	s.AddRow(TextCell("SL", StyleHeaderRight), TextCell("Tổng", StyleHeaderRight))
	s.AddRow(FloatCell(12.5, StyleDecimal), FloatCell(0.125, StyleTotalDecimal))

	var buf bytes.Buffer
	require.NoError(t, wb.Encode(&buf))

	files := readZipEntries(t, buf.Bytes())
	styles := files["xl/styles.xml"]
	assert.Contains(t, styles, `numFmtId="166" formatCode="#,##0.###"`)
	assert.Contains(t, styles, `<cellXfs count="12">`)

	sheet := files["xl/worksheets/sheet1.xml"]
	assert.Contains(t, sheet, `s="10"><v>12.5</v>`)
	assert.Contains(t, sheet, `s="11"><v>0.125</v>`)
}
```
*(Inspect `workbook_test.go` first to match its existing helper name for reading zip entries.)*

- [ ] **Step 2: Run test to verify failure**

Run: `cd apps/server; go test ./internal/platform/xlsx -run TestWorkbook_DecimalStyles -v`
Expected: FAIL (`undefined: StyleDecimal`).

- [ ] **Step 3: Implement `StyleDecimal` and `StyleTotalDecimal` in `internal/platform/xlsx`**

In `apps/server/internal/platform/xlsx/workbook.go`:
```go
const (
	StyleText StyleID = iota
	StyleTitle
	StyleMeta
	StyleHeaderLeft
	StyleHeaderRight
	StyleVND
	StylePct
	StyleTotalText
	StyleTotalVND
	StyleTotalPct
	StyleDecimal
	StyleTotalDecimal
)
```

In `apps/server/internal/platform/xlsx/xml.go`:
- Update `clampStyle` upper bound from `StyleTotalPct` to `StyleTotalDecimal`.
- In `stylesXML`:
  - Update `<numFmts count="3">` and add `<numFmt numFmtId="166" formatCode="#,##0.###"/>`.
  - Update `<cellXfs count="12">` and append:
    - `<xf numFmtId="166" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1" applyAlignment="1"><alignment horizontal="right"/></xf>`
    - `<xf numFmtId="166" fontId="3" fillId="0" borderId="2" xfId="0" applyNumberFormat="1" applyFont="1" applyBorder="1" applyAlignment="1"><alignment horizontal="right"/></xf>`

- [ ] **Step 4: Run `xlsx` tests to verify pass**

Run: `cd apps/server; go test ./internal/platform/xlsx -v`
Expected: PASS.

- [ ] **Step 5: Create migration `000031_add_inventory_reports_indexes.sql`**

Create `apps/server/internal/platform/database/migrations/000031_add_inventory_reports_indexes.sql`:

```sql
-- 000031: Period-scan and join indexes for Inventory Reports (Wave 2).

CREATE INDEX IF NOT EXISTS inventory_adjustment_recorded_index
    ON inventory_stock_adjustments (recorded_at DESC);

CREATE INDEX IF NOT EXISTS inventory_production_line_production_index
    ON inventory_batch_production_lines (production_id);
```

- [ ] **Step 6: Create `apps/server/sql/queries/inventory_reports.sql` and run `sqlc generate`**

Create `apps/server/sql/queries/inventory_reports.sql`:

```sql
-- Inventory Reports queries (Wave 2). Every name starts with InventoryReport.

-- name: InventoryReportReceiptMovements :many
SELECT l.ingredient_id,
       coalesce(sum(l.stock_quantity), 0)::numeric AS stock_qty,
       coalesce(sum(l.amount_vnd), 0)::bigint AS amount_vnd
FROM inventory_stock_receipt_lines l
JOIN inventory_stock_receipts r ON r.id = l.receipt_id
WHERE r.voided_at IS NULL
  AND r.occurred_at >= sqlc.arg(from_at)::timestamptz
  AND r.occurred_at < sqlc.arg(to_at)::timestamptz
GROUP BY l.ingredient_id;

-- name: InventoryReportProductionInMovements :many
SELECT p.ingredient_id,
       coalesce(sum(p.yield_stock_quantity), 0)::numeric AS stock_qty
FROM inventory_batch_productions p
WHERE p.voided_at IS NULL
  AND p.recorded_at >= sqlc.arg(from_at)::timestamptz
  AND p.recorded_at < sqlc.arg(to_at)::timestamptz
GROUP BY p.ingredient_id;

-- name: InventoryReportProductionOutMovements :many
SELECT pl.ingredient_id,
       coalesce(sum(pl.stock_quantity), 0)::numeric AS stock_qty
FROM inventory_batch_production_lines pl
JOIN inventory_batch_productions p ON p.id = pl.production_id
WHERE p.voided_at IS NULL
  AND p.recorded_at >= sqlc.arg(from_at)::timestamptz
  AND p.recorded_at < sqlc.arg(to_at)::timestamptz
GROUP BY pl.ingredient_id;

-- name: InventoryReportSaleMovements :many
SELECT cl.ingredient_id,
       coalesce(sum(cl.quantity), 0)::numeric AS stock_qty,
       coalesce(sum(coalesce(cl.line_cost_vnd, 0)), 0)::numeric AS cost_vnd,
       count(*) FILTER (WHERE cl.line_cost_vnd IS NULL)::bigint AS uncosted_lines
FROM inventory_consumption_lines cl
JOIN inventory_consumptions c ON c.id = cl.consumption_id
WHERE c.status = 'ACTIVE'
  AND c.recorded_at >= sqlc.arg(from_at)::timestamptz
  AND c.recorded_at < sqlc.arg(to_at)::timestamptz
GROUP BY cl.ingredient_id;

-- name: InventoryReportAdjustmentMovements :many
SELECT a.ingredient_id,
       coalesce(sum(CASE
           WHEN a.mode = 'DELTA' THEN a.stock_delta
           ELSE coalesce(a.stock_delta, a.target_stock_quantity)
       END), 0)::numeric AS net_qty,
       count(*) FILTER (WHERE a.mode = 'SET')::bigint AS set_count
FROM inventory_stock_adjustments a
WHERE a.recorded_at >= sqlc.arg(from_at)::timestamptz
  AND a.recorded_at < sqlc.arg(to_at)::timestamptz
GROUP BY a.ingredient_id;

-- name: InventoryReportPurchasingSummary :one
SELECT count(DISTINCT r.id)::bigint AS receipt_count,
       count(l.id)::bigint AS line_count,
       count(DISTINCT l.ingredient_id)::bigint AS unique_ingredients,
       coalesce(sum(l.amount_vnd), 0)::bigint AS total_spend_vnd
FROM inventory_stock_receipts r
JOIN inventory_stock_receipt_lines l ON l.receipt_id = r.id
WHERE r.voided_at IS NULL
  AND r.occurred_at >= sqlc.arg(from_at)::timestamptz
  AND r.occurred_at < sqlc.arg(to_at)::timestamptz;

-- name: InventoryReportPurchasingVoided :one
SELECT count(DISTINCT r.id)::bigint AS voided_receipt_count,
       coalesce(sum(l.amount_vnd), 0)::bigint AS voided_amount_vnd
FROM inventory_stock_receipts r
JOIN inventory_stock_receipt_lines l ON l.receipt_id = r.id
WHERE r.voided_at IS NOT NULL
  AND r.occurred_at >= sqlc.arg(from_at)::timestamptz
  AND r.occurred_at < sqlc.arg(to_at)::timestamptz;

-- name: InventoryReportPurchasingDaily :many
SELECT ((r.occurred_at AT TIME ZONE 'UTC') + make_interval(mins => sqlc.arg(tz_offset_minutes)::int))::date AS day,
       count(DISTINCT r.id)::bigint AS receipt_count,
       coalesce(sum(l.amount_vnd), 0)::bigint AS spend_vnd
FROM inventory_stock_receipts r
JOIN inventory_stock_receipt_lines l ON l.receipt_id = r.id
WHERE r.voided_at IS NULL
  AND r.occurred_at >= sqlc.arg(from_at)::timestamptz
  AND r.occurred_at < sqlc.arg(to_at)::timestamptz
GROUP BY day
ORDER BY day ASC;

-- name: InventoryReportPurchasingByIngredient :many
WITH latest AS (
    SELECT DISTINCT ON (l.ingredient_id)
           l.ingredient_id,
           (l.amount_vnd::numeric / l.stock_quantity)::numeric AS latest_unit_cost
    FROM inventory_stock_receipt_lines l
    JOIN inventory_stock_receipts r ON r.id = l.receipt_id
    WHERE r.voided_at IS NULL
      AND r.occurred_at >= sqlc.arg(from_at)::timestamptz
      AND r.occurred_at < sqlc.arg(to_at)::timestamptz
    ORDER BY l.ingredient_id, r.occurred_at DESC, r.id DESC, l.position DESC
)
SELECT l.ingredient_id,
       i.name AS ingredient_name,
       i.stock_unit_code,
       (i.retired_at IS NOT NULL)::boolean AS retired,
       count(DISTINCT r.id)::bigint AS receipt_count,
       coalesce(sum(l.stock_quantity), 0)::numeric AS total_stock_qty,
       coalesce(sum(l.amount_vnd), 0)::bigint AS total_spend_vnd,
       min(l.amount_vnd::numeric / l.stock_quantity)::numeric AS min_unit_cost,
       max(l.amount_vnd::numeric / l.stock_quantity)::numeric AS max_unit_cost,
       lat.latest_unit_cost::numeric AS latest_unit_cost
FROM inventory_stock_receipt_lines l
JOIN inventory_stock_receipts r ON r.id = l.receipt_id
JOIN inventory_ingredients i ON i.id = l.ingredient_id
JOIN latest lat ON lat.ingredient_id = l.ingredient_id
WHERE r.voided_at IS NULL
  AND r.occurred_at >= sqlc.arg(from_at)::timestamptz
  AND r.occurred_at < sqlc.arg(to_at)::timestamptz
GROUP BY l.ingredient_id, i.name, i.stock_unit_code, i.retired_at, lat.latest_unit_cost
ORDER BY total_spend_vnd DESC, lower(i.name) ASC;

-- name: InventoryReportPurchasingPriorCosts :many
SELECT DISTINCT ON (l.ingredient_id)
       l.ingredient_id,
       (l.amount_vnd::numeric / l.stock_quantity)::numeric AS prior_unit_cost
FROM inventory_stock_receipt_lines l
JOIN inventory_stock_receipts r ON r.id = l.receipt_id
WHERE r.voided_at IS NULL
  AND r.occurred_at < sqlc.arg(before_at)::timestamptz
  AND l.ingredient_id = ANY(sqlc.arg(ingredient_ids)::uuid[])
ORDER BY l.ingredient_id, r.occurred_at DESC, r.id DESC, l.position DESC;

-- name: InventoryReportBrewWasteSummary :one
SELECT count(DISTINCT c.preparation_unit_id)::bigint AS wasted_unit_count
FROM inventory_consumptions c
JOIN preparation_units pu ON pu.id = c.preparation_unit_id
WHERE c.status = 'ACTIVE'
  AND pu.state = 'WASTED'
  AND c.recorded_at >= sqlc.arg(from_at)::timestamptz
  AND c.recorded_at < sqlc.arg(to_at)::timestamptz;

-- name: InventoryReportBrewWasteByIngredient :many
SELECT cl.ingredient_id,
       i.name AS ingredient_name,
       i.stock_unit_code,
       (i.retired_at IS NOT NULL)::boolean AS retired,
       coalesce(sum(cl.quantity), 0)::numeric AS wasted_qty,
       coalesce(sum(coalesce(cl.line_cost_vnd, 0)), 0)::numeric AS waste_cost_vnd,
       count(*) FILTER (WHERE cl.line_cost_vnd IS NULL)::bigint AS uncosted_lines
FROM inventory_consumption_lines cl
JOIN inventory_consumptions c ON c.id = cl.consumption_id
JOIN preparation_units pu ON pu.id = c.preparation_unit_id
JOIN inventory_ingredients i ON i.id = cl.ingredient_id
WHERE c.status = 'ACTIVE'
  AND pu.state = 'WASTED'
  AND c.recorded_at >= sqlc.arg(from_at)::timestamptz
  AND c.recorded_at < sqlc.arg(to_at)::timestamptz
GROUP BY cl.ingredient_id, i.name, i.stock_unit_code, i.retired_at
ORDER BY waste_cost_vnd DESC, lower(i.name) ASC;

-- name: InventoryReportShrinkageAdjustments :many
SELECT a.id,
       a.recorded_at,
       a.ingredient_id,
       i.name AS ingredient_name,
       i.stock_unit_code,
       (i.retired_at IS NOT NULL)::boolean AS retired,
       a.mode,
       a.reason,
       a.note,
       a.stock_delta::numeric AS stock_delta,
       s.display_name AS actor_name
FROM inventory_stock_adjustments a
JOIN inventory_ingredients i ON i.id = a.ingredient_id
JOIN staff_identities s ON s.id = a.actor_staff_identity_id
WHERE a.recorded_at >= sqlc.arg(from_at)::timestamptz
  AND a.recorded_at < sqlc.arg(to_at)::timestamptz
  AND a.reason <> 'OPENING'
  AND a.stock_delta IS NOT NULL
  AND a.stock_delta <> 0
ORDER BY a.recorded_at DESC, a.id DESC;

-- name: InventoryReportGetStoreName :one
SELECT coalesce(
    (SELECT store_name FROM store_profile LIMIT 1),
    'Cửa hàng'
)::text AS store_name;
```

Run:
```powershell
$env:Path = "C:\Users\Laffy\go\bin;$env:Path"
cd apps/server; sqlc generate; go vet ./...
```
Expected: `sqlc generate` generates `internal/platform/database/sqlc/inventory_reports.sql.go` cleanly and `go vet ./...` passes with 0 errors.

- [ ] **Step 7: Commit**

```powershell
git add apps/server/internal/platform/xlsx apps/server/internal/platform/database/migrations/000031_add_inventory_reports_indexes.sql apps/server/sql/queries/inventory_reports.sql apps/server/internal/platform/database/sqlc
git commit -m "feat(inventory): add decimal xlsx styles, report indexes, and inventory report queries"
```

---

### Task 2: Backend Report Services (`StockMovement`, `Purchasing`, `Shrinkage`) + Unit Tests

**Files:**
- Modify: `apps/server/internal/inventory/errors.go` (add `ErrInvalidSection` → `INVALID_SECTION`)
- Create: `apps/server/internal/inventory/report_stock_movement.go`
- Create: `apps/server/internal/inventory/report_stock_movement_test.go`
- Create: `apps/server/internal/inventory/report_purchasing.go`
- Create: `apps/server/internal/inventory/report_purchasing_test.go`
- Create: `apps/server/internal/inventory/report_shrinkage.go`
- Create: `apps/server/internal/inventory/report_shrinkage_test.go`

**Interfaces:**
- Consumes: `Reads`, `executeRead`, `CapViewCosts`, `validatePeriod`, `LoadStock`, `LoadBook`, `featureGaps`, `features.OffIntervals`, `Round2`, `Round3`, `Round4`, `cleanZero`, and sqlc queries from Task 1.
- Produces:
  - `ErrInvalidSection` (`400 INVALID_SECTION`)
  - `ReportPeriodQuery` (struct `{ From time.Time; To time.Time; TZOffsetMinutes int }`)
  - `StockMovementReportResponse`, `StockMovementTotals`, `StockMovementRow`
  - `PurchasingReportResponse`, `PurchasingSummary`, `PurchasingDay`, `PurchasingIngredientRow`
  - `ShrinkageReportResponse`, `ShrinkageSummary`, `ShrinkageReasonRow`, `ShrinkageIngredientRow`, `ShrinkageAdjustmentRow`
  - `(*Reads).StockMovement(ctx, actor, query) (StockMovementReportResponse, error)`
  - `(*Reads).Purchasing(ctx, actor, query) (PurchasingReportResponse, error)`
  - `(*Reads).Shrinkage(ctx, actor, query) (ShrinkageReportResponse, error)`
  - Package-internal tx helpers `loadStockMovement(ctx, q, query, now)`, `loadGrossProfit(ctx, q, query)`, `loadPurchasing(ctx, q, query)`, `loadShrinkage(ctx, q, query)` so Task 3's `ExportXLSX` runs all 4 inside ONE `REPEATABLE READ` transaction without duplicating logic!

- [ ] **Step 1: Add `ErrInvalidSection` to `errors.go` and helper `round1` / `ReportPeriodQuery`**

In `apps/server/internal/inventory/errors.go`:
- Add `ErrInvalidSection = errors.New("invalid report export section")` in `var (...)`.
- Add `badRequest(ErrInvalidSection, "INVALID_SECTION")` in `httpErrors`.

- [ ] **Step 2: Write failing unit tests for `StockMovement`, `Purchasing`, and `Shrinkage` pure builders**

Create `apps/server/internal/inventory/report_stock_movement_test.go`:
- Test `buildStockMovement`:
  - Active ingredient with opening 5000g, receipt 10000g (3,200,000 VND), sale 8400g (2,688,000 VND), adj -120g, closing 6480g, unit cost 320 VND/g → `opening_value_vnd = 1600000`, `closing_value_vnd = 2073600`, `has_activity = true`.
  - Negative closing stock (`-50g`) → `closing_negative = true`, `closing_value_vnd == nil`, `totals.NegativeStockCount == 1`, NOT subtracted from `totals.ClosingValueVND`.
  - Untracked ingredient (`opening == nil`, `closing == nil`) with no activity → `has_activity = false`, `opening_value_vnd == nil`, `closing_value_vnd == nil`, excluded from `TrackedIngredientCount`.
  - Uncosted ingredient with positive closing stock → `unit_cost_vnd == nil`, `closing_value_vnd == nil`, increments `totals.UncostedIngredientCount`.
  - Ingredient with `set_count = 1` → `BaselineResetCount == 1`, `HasActivity == true`.

Create `apps/server/internal/inventory/report_purchasing_test.go`:
- Test `buildPurchasingReport`:
  - Two ingredients (total spend 2,000,000 + 500,000 = 2,500,000; 3 receipts) → `avg_receipt_vnd = 833333` (`math.Round`), `spend_share_pct = 80.0` and `20.0`.
  - Prior cost exists (34 -> latest 36) → `price_change_pct = 5.9`; no prior cost → `prev_unit_cost_vnd == nil`, `price_change_pct == nil`.
  - Voided receipts tracked separately (`VoidedReceiptCount`, `VoidedAmountVND`) and excluded from `TotalSpendVND`.
  - Zero receipts → `avg_receipt_vnd == 0`, empty slices `[]` (not `nil`).

Create `apps/server/internal/inventory/report_shrinkage_test.go`:
- Test `buildShrinkageReport`:
  - Combines brew waste (`WASTED`, exact `line_cost_vnd = 12000`) + `DAMAGED` (`-100g` @ 250 = `25000` loss) + `EXPIRED` (`-50g` @ 250 = `12500` loss) + `CORRECTION` (`-20g` loss `5000` and `+40g` gain `10000`) + uncosted ingredient adjustment (`uncosted_count` increments).
  - Verifies `total_loss_value_vnd = 12000 + 25000 + 12500 + 5000 = 54500`, `adjustment_gain_value_vnd = 10000`.
  - Verifies `by_reason` always has fixed order `WASTED`, `DAMAGED`, `EXPIRED`, `CORRECTION`, `OTHER`.
  - Verifies `adjustments` truncates at 200 entries with `adjustments_truncated = true` when 205 rows are supplied while totals still include all 205 rows.

- [ ] **Step 3: Run unit tests to verify they fail**

Run: `cd apps/server; go test ./internal/inventory -run "TestBuildStockMovement|TestBuildPurchasing|TestBuildShrinkage" -v`
Expected: FAIL (undefined types/functions).

- [ ] **Step 4: Implement `report_stock_movement.go`, `report_purchasing.go`, `report_shrinkage.go`, and extract `loadGrossProfit` in `report.go`**

Implementation notes:
- All JSON slices initialize to empty slices (`[]T{}`), never `nil`, so JSON always serializes `[]` not `null`.
- Extract `func loadGrossProfit(ctx context.Context, q *sqlc.Queries, query GrossProfitQuery) (GrossProfitResponse, error)` in `apps/server/internal/inventory/report.go` (called by `(*Reads).GrossProfit` AND Task 3's `ExportXLSX`).
- In `report_stock_movement.go`:
  - `gapUntil := query.To; if now.Before(gapUntil) { gapUntil = now }` before calling `featureGaps(ctx, q, closingLevels, gapUntil)`.
  - Round quantities with `Round3`, VND values with `Round2`, unit cost with `Round4`, percentages with `round1(v) = math.Round(v*10) / 10`.
  - Check `cleanZero` on every float64 field so JSON never emits `-0`.
- In `report_purchasing.go`:
  - `AvgReceiptVND`: `if summary.ReceiptCount > 0 { avg = int64(math.Round(float64(summary.TotalSpendVnd) / float64(summary.ReceiptCount))) }`.
  - Format `day.Day.Format("2006-01-02")` for `PurchasingDay.Date`.
  - Query `InventoryReportPurchasingPriorCosts` only when `len(ingredientIDs) > 0`.
- In `report_shrinkage.go`:
  - Constant `maxShrinkageAdjustmentLog = 200`.
  - Aggregate all adjustment rows for `summary`, `by_reason`, and `by_ingredient`, then copy at most `maxShrinkageAdjustmentLog` rows into `adjustments` and set `AdjustmentsTruncated = len(adjRows) > maxShrinkageAdjustmentLog`.
  - Sort `by_ingredient` by `TotalLossValueVND DESC`, then `strings.ToLower(IngredientName) ASC`.

- [ ] **Step 5: Run all `internal/inventory` unit tests + `go vet`**

Run: `cd apps/server; go test ./internal/inventory -v; go vet ./...`
Expected: PASS, 0 vet errors.

- [ ] **Step 6: Commit**

```powershell
git add apps/server/internal/inventory/errors.go apps/server/internal/inventory/report.go apps/server/internal/inventory/report_stock_movement.go apps/server/internal/inventory/report_stock_movement_test.go apps/server/internal/inventory/report_purchasing.go apps/server/internal/inventory/report_purchasing_test.go apps/server/internal/inventory/report_shrinkage.go apps/server/internal/inventory/report_shrinkage_test.go
git commit -m "feat(inventory): implement stock movement, purchasing, and shrinkage report services"
```

---

### Task 3: Inventory `.xlsx` Exporter, HTTP Handlers, Routes, Swagger & Orval Regeneration

**Files:**
- Create: `apps/server/internal/inventory/report_export.go`
- Create: `apps/server/internal/inventory/report_export_test.go`
- Create: `apps/server/internal/inventory/http_reports.go`
- Modify: `apps/server/internal/inventory/routes.go:44-46`
- Generated: `apps/server/api/openapi/*`, `apps/web/src/api/generated/*`

**Interfaces:**
- Consumes: `loadStockMovement`, `loadGrossProfit`, `loadPurchasing`, `loadShrinkage`, `ErrInvalidSection`, `xlsx.NewWorkbook`, `xlsx.StyleDecimal`, `xlsx.StyleTotalDecimal`, `xlsx.StyleVND`, `xlsx.StylePct`, `periodFromQuery`.
- Produces:
  - Export sections: `ExportSectionAll = "all"`, `ExportSectionStockMovement = "stock_movement"`, `ExportSectionGrossProfit = "gross_profit"`, `ExportSectionPurchasing = "purchasing"`, `ExportSectionShrinkage = "shrinkage"`
  - `(*Reads).ExportXLSX(ctx, actor, query, section) (filename string, data []byte, err error)`
  - HTTP routes on `v1`:
    - `GET /inventory/reports/stock-movement`
    - `GET /inventory/reports/purchasing`
    - `GET /inventory/reports/shrinkage`
    - `GET /inventory/reports/export.xlsx`
  - Orval generated hooks & models in `apps/web/src/api/generated/endpoints/inventory/inventory.ts` and `apps/web/src/api/generated/models/inventory*`.

- [ ] **Step 1: Write failing unit tests for `report_export.go`**

Create `apps/server/internal/inventory/report_export_test.go`:
- `TestValidateExportSection`: accepts `""` (defaults to `"all"`), `"all"`, `"stock_movement"`, `"gross_profit"`, `"purchasing"`, `"shrinkage"`; rejects `"bogus"` with `ErrInvalidSection`.
- `TestBuildInventoryWorkbook_AllSections`: passes populated `StockMovementReportResponse`, `GrossProfitResponse`, `PurchasingReportResponse`, `ShrinkageReportResponse` (including formula-injection ingredient name `"=SUM(A1)"` and `disabled_intervals`), encodes to bytes, opens with `archive/zip`, asserts exactly 5 sheets in order (`Nhap_Xuat_Ton`, `Lai_Gop_Mon`, `Lai_Gop_Ngay`, `Chi_Phi_Nhap`, `Hao_Hut_Kiem_Ke`), asserts formula cell is prefixed with `'=SUM(A1)`, asserts valuation note & `disabled_intervals` note appear, asserts decimal cells use `StyleDecimal`.
- `TestBuildInventoryWorkbook_SingleSections`: verifies each individual section emits only its sheet(s) (`gross_profit` emits `Lai_Gop_Mon` + `Lai_Gop_Ngay`; others emit 1 sheet each).

- [ ] **Step 2: Run unit test to verify failure**

Run: `cd apps/server; go test ./internal/inventory -run "TestValidateExportSection|TestBuildInventoryWorkbook" -v`
Expected: FAIL (undefined functions).

- [ ] **Step 3: Implement `report_export.go`, `http_reports.go`, and mount routes in `routes.go`**

In `apps/server/internal/inventory/report_export.go`:
- Load store display name via `q.InventoryReportGetStoreName(ctx)` and exporter display name via `q.InventoryListStaffNames(ctx, []uuid.UUID{actor.StaffID})`.
- Execute all required loaders inside ONE `executeRead(ctx, r.runner, actor, CapViewCosts, ...)` transaction.
- Build filename using local period dates:
  - `section == "all"`: `bao-cao-kho-YYYY-MM-DD_YYYY-MM-DD.xlsx`
  - otherwise: `bao-cao-kho-<section>-YYYY-MM-DD_YYYY-MM-DD.xlsx`
- Write sheets using `xlsx.StyleVND`, `xlsx.StyleDecimal`, `xlsx.StylePct`, `xlsx.StyleTotalVND`, `xlsx.StyleTotalDecimal`, `xlsx.StyleTotalPct`, `SetFreezeRow(...)`, Vietnamese headers, and explicit valuation & disabled-interval banners.

In `apps/server/internal/inventory/http_reports.go`:
- Helper `reportPeriodFromQuery(c echo.Context) (ReportPeriodQuery, error)` reusing `periodFromQuery(c)` + `tz_offset_minutes` parsing (same error wrapping `ErrInvalidPeriod`).
- Swagger-annotated handlers:
  - `handleStockMovementReport` (`@Router /inventory/reports/stock-movement [get]`)
  - `handlePurchasingReport` (`@Router /inventory/reports/purchasing [get]`)
  - `handleShrinkageReport` (`@Router /inventory/reports/shrinkage [get]`)
  - `handleExportInventoryReportsXLSX` (`@Router /inventory/reports/export.xlsx [get]`, `@Param section query string false "Workbook section to export" Enums(all, stock_movement, gross_profit, purchasing, shrinkage)`, `@Produce application/vnd.openxmlformats-officedocument.spreadsheetml.sheet`, `@Success 200 {file} file`, sets `Content-Disposition: attachment; filename="..."`, `Cache-Control: no-store`, returns `c.Blob(http.StatusOK, xlsxContentType, data)`).

In `apps/server/internal/inventory/routes.go`:
- Register the 4 new routes under `costs...` right next to `/inventory/reports/gross-profit`:
```go
	v1.GET("/inventory/reports/gross-profit", s.handleGrossProfit, costs...)
	v1.GET("/inventory/reports/stock-movement", s.handleStockMovementReport, costs...)
	v1.GET("/inventory/reports/purchasing", s.handlePurchasingReport, costs...)
	v1.GET("/inventory/reports/shrinkage", s.handleShrinkageReport, costs...)
	v1.GET("/inventory/reports/export.xlsx", s.handleExportInventoryReportsXLSX, costs...)
```

- [ ] **Step 4: Run Go tests, regenerate Swagger + Orval client, verify compilation**

Run:
```powershell
$env:Path = "C:\Users\Laffy\go\bin;$env:Path"
cd apps/server; go test ./internal/inventory -v; go vet ./...
swag init -g cmd/api/main.go -o api/openapi --parseDependency --parseInternal
cd ../web; bun run api:generate
```
*(Verify the exact `swag init` flags in `apps/server/Makefile` or `package.json` before running.)*
Expected: All Go unit tests pass, Swagger updated cleanly, Orval generates `useGetInventoryReportsStockMovement`, `useGetInventoryReportsPurchasing`, `useGetInventoryReportsShrinkage`, `getInventoryReportsExportXlsx` (verify blob response type in Orval config matches `getReportsExportXlsx`).

- [ ] **Step 5: Commit**

```powershell
git add apps/server/internal/inventory/report_export.go apps/server/internal/inventory/report_export_test.go apps/server/internal/inventory/http_reports.go apps/server/internal/inventory/routes.go apps/server/api/openapi apps/web/src/api/generated
git commit -m "feat(inventory): add inventory reports xlsx export, HTTP routes, and OpenAPI client"
```

---

### Task 4: Backend PostgreSQL Integration Tests (`-race -tags=integration`)

**Files:**
- Create: `apps/server/internal/inventory/report_inventory_integration_test.go`

**Interfaces:**
- Consumes: `newInvEnv(t)`, `invTestDB`, `queries()`, `inventory.NewSlices`, `inventory.NewCommands`, `inventory.NewReads`, `inventory.RegisterRoutes`, Echo test requests.
- Produces: Comprehensive end-to-end PostgreSQL verification of migration `000031`, all 4 new endpoints, `export.xlsx` (all & per-section), `disabled_intervals`, authz matrix, and `TestCoreDoesNotImportInventory`.

- [ ] **Step 1: Write `report_inventory_integration_test.go`**

Cover these integration test functions:
1. `TestInventoryReports_FullLifecycle`:
   - Enable feature `inventory`, seed `newInvEnv(t)`.
   - Record a prior-period receipt for `Powder` (`occurred_at = from - 2 days`, 1000g for 200,000 VND → `200 VND/g`) so `opening_qty` and `prev_unit_cost_vnd` are populated.
   - Start period `from`.
   - Record an in-period receipt for `Powder` (2000g for 500,000 VND → `250 VND/g`, `+25.0%` price change) and a second receipt then **void** it (verify excluded from `receipt_in_qty` and `total_spend_vnd`, counted in `voided_receipt_count = 1`).
   - Record a batch production of `Base` (1 batch = 1000 ml `Base`, consumes 250g `Powder`) and a second batch production then **void** it (verify voided production excluded).
   - Submit 3 coffees, `WasteAndRemake` 1 unit, `Cancel` 1 unit.
   - Record adjustments: `OPENING` (`SET` on `Sugar` = 500g — must NOT appear in Shrinkage), `DAMAGED` (`DELTA` `-50g` on `Powder`), `EXPIRED` (`DELTA` `-20g` on `Condensed`), `CORRECTION` (`DELTA` `+10g` on `Powder` with note).
   - Temporarily toggle feature `inventory` off then back on so `disabled_intervals` is non-empty on all reports.
   - Assert exact numbers for `StockMovement`, `Purchasing`, `Shrinkage`, and `ExportXLSX` (both `"all"` = 5 sheets and each individual section).
2. `TestInventoryReports_HTTPAuthzAndValidation`:
   - Mount `inventory.NewSlices(...).RegisterRoutes(v1, authn)` on an Echo test instance.
   - Verify `MANAGER` receives `200` on all 4 endpoints (`stock-movement`, `purchasing`, `shrinkage`, `export.xlsx` with `application/vnd.openxmlformats-officedocument.spreadsheetml.sheet` + valid zip).
   - Verify `CASHIER` and `BARISTA` receive `403`.
   - Verify unauthenticated receives `401`.
   - Verify feature `inventory` disabled receives `403`.
   - Verify invalid period (`from >= to`) receives `400 INVALID_PERIOD` and invalid `section=nope` receives `400 INVALID_SECTION`.

- [ ] **Step 2: Run PostgreSQL integration tests with `-race` + decoupling test + linter**

Run:
```powershell
$env:Path = "C:\Users\Laffy\go\bin;$env:Path"
$env:TEST_DATABASE_URL = "postgres://cafe_pos:cafe_pos_dev@localhost:5432/cafe_pos_test?sslmode=disable"
cd apps/server
go test -race -tags=integration ./internal/inventory -run "TestInventoryReports_|TestGrossProfit|TestCoreDoesNotImportInventory" -v
golangci-lint run ./internal/inventory/... ./internal/platform/xlsx/...
```
Expected: All tests PASS, 0 lint issues.

- [ ] **Step 3: Commit**

```powershell
git add apps/server/internal/inventory/report_inventory_integration_test.go
git commit -m "test(inventory): add PostgreSQL integration tests for Wave 2 inventory reports"
```

---

### Task 5: Loose-Coupled A4 Print Builders for Inventory Reports

**Files:**
- Create: `apps/web/src/lib/printing/builders/inventory-report.ts`
- Create: `apps/web/src/lib/printing/inventory-report.test.ts`

**Interfaces:**
- Consumes: `PrintDocument`, `PrintBlock` from `../types`, helpers from `./labels` (`buildStoreLines`, `formatDateTime`, `formatPrintFooter`, `formatPrintPercent`, `formatVND`).
- Produces:
  - `buildStockMovementPrintDocument(input: StockMovementPrintInput): PrintDocument`
  - `buildGrossProfitPrintDocument(input: GrossProfitPrintInput): PrintDocument`
  - `buildPurchasingPrintDocument(input: PurchasingPrintInput): PrintDocument`
  - `buildShrinkagePrintDocument(input: ShrinkagePrintInput): PrintDocument`

- [ ] **Step 1: Write failing unit tests in `apps/web/src/lib/printing/inventory-report.test.ts`**

Cover:
- Each of the 4 builders returns `layout: "a4"`, store header, meta block (`Kỳ báo cáo`, `Ngày in`, `Người in`), KPI `kv` block, tables with Vietnamese headers, and footer.
- `buildStockMovementPrintDocument` includes valuation note (`ước tính theo đơn giá hiện tại`), renders `—` for null opening/closing quantities, and includes `disabled_intervals` note when present.
- `buildGrossProfitPrintDocument` renders item rows and indented size rows (`  Size M`), completeness/refund notes, and empty-state note when no sales.
- `buildPurchasingPrintDocument` displays voided receipt note when `voided_receipt_count > 0` and formats `price_change_pct` (`+5.9%`, `-2.0%`, `—`).
- `buildShrinkagePrintDocument` displays `WASTED`/`DAMAGED`/`EXPIRED`/`CORRECTION`/`OTHER` Vietnamese labels and empty-state note when no shrinkage.

- [ ] **Step 2: Run test to verify failure**

Run: `cd apps/web; bun test src/lib/printing/inventory-report.test.ts`
Expected: FAIL (module not found).

- [ ] **Step 3: Implement `apps/web/src/lib/printing/builders/inventory-report.ts`**

Pure functions only — zero DOM, zero React, zero `window.print()`. Use Orval generated models (`InventoryStockMovementReportResponse`, `InventoryGrossProfitResponse`, `InventoryPurchasingReportResponse`, `InventoryShrinkageReportResponse`).

- [ ] **Step 4: Run printing tests**

Run: `cd apps/web; bun test src/lib/printing/`
Expected: All tests PASS.

- [ ] **Step 5: Commit**

```powershell
git add apps/web/src/lib/printing/builders/inventory-report.ts apps/web/src/lib/printing/inventory-report.test.ts
git commit -m "feat(web): add loose-coupled A4 print builders for inventory reports"
```

---

### Task 6: Sidebar Tabs, Route Guards, Recipes Redirect, Extensible `ReportsToolbar` & Inventory Reports API/Lib

**Files:**
- Modify: `apps/web/src/features/manage/lib/tabs.ts` & `apps/web/src/features/manage/lib/tabs.test.ts`
- Modify: `apps/web/src/routes/_app/manage/reports.tsx`
- Modify: `apps/web/src/routes/_app/manage/reports/{index,products,shifts,operations}.tsx`
- Modify: `apps/web/src/routes/_app/manage/recipes.tsx`
- Modify: `apps/web/src/features/inventory/components/recipes-view.tsx`
- Modify: `apps/web/src/features/reports/components/reports-toolbar.tsx`
- Create: `apps/web/src/features/inventory-reports/lib/format.ts` & `format.test.ts`
- Create: `apps/web/src/features/inventory-reports/api/use-inventory-reports.ts` & `use-inventory-reports.test.ts`

**Interfaces:**
- Consumes: Orval generated inventory report hooks/fetchers, `ResolvedReportRange`, `toReportApiParams`, `resolveForbidden`, `requireAnyCapability`, `requireCapability`, `requireStoreFeature`.
- Produces:
  - 4 new `ManageTab` entries under `"Báo cáo"` gated by `capability: "inventory.view_costs"`, `feature: INVENTORY_FEATURE`
  - `ReportsToolbarProps.exportConfig` optional prop
  - `useStockMovementReport`, `useGrossProfitReport`, `usePurchasingReport`, `useShrinkageReport`, `downloadInventoryReportsXLSX`, `inventoryReportErrorMessage`, `InventoryReportExportSection`
  - `formatStockQty`, `formatUnitCost`, `formatSignedPercent`, `SHRINKAGE_REASON_LABELS`, `filterStockMovementRows`

- [ ] **Step 1: Write failing tests for tabs, format helpers, and inventory report hooks**

1. Update `apps/web/src/features/manage/lib/tabs.test.ts`:
   - Verify when `inventory` feature is OFF, `permittedTabs(["reports.view", "inventory.view_costs"], [])` excludes the 4 inventory report tabs.
   - Verify when `inventory` feature is ON, `permittedTabs(["reports.view", "inventory.view_costs"], ["inventory"])` includes `/manage/reports/stock-movement`, `/manage/reports/gross-profit`, `/manage/reports/purchasing`, `/manage/reports/shrinkage` inside the `"Báo cáo"` group.
   - Verify `activeTabLabel` matches each new path.
2. Create `apps/web/src/features/inventory-reports/lib/format.test.ts`:
   - Test `formatStockQty` (`null -> "—"`, `1250 -> "1.250"`, `12.5 -> "12,5"`, `-0 -> "0"`), `filterStockMovementRows` (query, kind, `onlyWithActivity`, `showRetired`), `SHRINKAGE_REASON_LABELS`.
3. Create `apps/web/src/features/inventory-reports/api/use-inventory-reports.test.ts`:
   - Test `inventoryReportExportFilename` (`all` vs per-section) and `inventoryReportErrorMessage` (`INVALID_PERIOD`, `INVALID_SECTION`, `FEATURE_DISABLED`, `UNKNOWN` `401`/`403`).

- [ ] **Step 2: Run tests to verify failure**

Run: `cd apps/web; bun test src/features/manage/lib/tabs.test.ts src/features/inventory-reports/`
Expected: FAIL.

- [ ] **Step 3: Implement tabs, route guards, recipes redirect, `ReportsToolbar` extension, and `inventory-reports/{lib,api}`**

1. `tabs.ts`: add 4 routes to `ManageTab["to"]` union and `MANAGE_TABS` under `group: "Báo cáo"` with `capability: "inventory.view_costs"` and `feature: INVENTORY_FEATURE`.
2. `routes/_app/manage/reports.tsx`: change `beforeLoad` to `requireAnyCapability(["reports.view", "inventory.view_costs"])`.
3. `routes/_app/manage/reports/{index,products,shifts,operations}.tsx`: add `beforeLoad: () => requireCapability("reports.view")` on each Core POS child route.
4. `routes/_app/manage/recipes.tsx`: in `beforeLoad: async ({ search }) => { ... }`, if `search.view === "report"` throw `redirect({ to: "/manage/reports/gross-profit" })`.
5. `features/inventory/components/recipes-view.tsx`: render `<CostingView />` directly in `RecipesRouteView` (check existing tests in `features/inventory/lib/recipes-view.test.ts` and keep `parseRecipesView` intact!).
6. `features/reports/components/reports-toolbar.tsx`: add optional `exportConfig?: ReportsToolbarExportConfig` prop; when omitted, preserve exact Wave 1 `downloadReportsXLSX` behavior.
7. Implement `features/inventory-reports/lib/format.ts` and `features/inventory-reports/api/use-inventory-reports.ts` (in `downloadInventoryReportsXLSX`, call `void resolveForbidden(error)` on catch and map errors via `inventoryReportErrorMessage`).

- [ ] **Step 4: Run tests to verify pass**

Run: `cd apps/web; bun test src/features/manage/ src/features/inventory/ src/features/reports/ src/features/inventory-reports/`
Expected: All tests PASS.

- [ ] **Step 5: Commit**

```powershell
git add apps/web/src/features/manage apps/web/src/routes/_app/manage/reports.tsx apps/web/src/routes/_app/manage/reports/ apps/web/src/routes/_app/manage/recipes.tsx apps/web/src/features/inventory/components/recipes-view.tsx apps/web/src/features/reports/components/reports-toolbar.tsx apps/web/src/features/inventory-reports
git commit -m "feat(web): wire inventory report navigation, recipes redirect, toolbar export config, and hooks"
```

---

### Task 7: Four Inventory Report Views & TanStack Router Routes

**Files:**
- Create: `apps/web/src/features/inventory-reports/components/stock-movement-view.tsx`
- Create: `apps/web/src/features/inventory-reports/components/gross-profit-report-view.tsx`
- Create: `apps/web/src/features/inventory-reports/components/purchasing-view.tsx`
- Create: `apps/web/src/features/inventory-reports/components/shrinkage-view.tsx`
- Create: `apps/web/src/features/inventory-reports/components/inventory-reports-views.test.tsx`
- Create: `apps/web/src/routes/_app/manage/reports/stock-movement.tsx`
- Create: `apps/web/src/routes/_app/manage/reports/gross-profit.tsx`
- Create: `apps/web/src/routes/_app/manage/reports/purchasing.tsx`
- Create: `apps/web/src/routes/_app/manage/reports/shrinkage.tsx`
- Generated: `apps/web/src/routeTree.gen.ts`

**Interfaces:**
- Consumes: `ReportsToolbar`, `ReportBarChart`, `resolveReportRange`, `useStockMovementReport`, `useGrossProfitReport`, `usePurchasingReport`, `useShrinkageReport`, `downloadInventoryReportsXLSX`, `build*PrintDocument`, `printService`, `useStoreInfo`, `useSessionStore`, `GrossProfitKpis`, `GrossProfitChart`, `ReportItemsTable`, `ReportWarnings`, `StoreFeatureGate`, `requireStoreFeature`.
- Produces: 4 complete interactive Inventory report pages mounted under `/manage/reports/{stock-movement,gross-profit,purchasing,shrinkage}`.

- [ ] **Step 1: Write component tests in `inventory-reports-views.test.tsx`**

Verify static/DOM rendering & pure behavior:
- `StockMovementView`: renders 4 KPI cards, valuation disclosure note, negative stock styling, `Chốt kiểm kê` & `Thiếu lịch sử` badges, and filters rows by search/kind/`Chỉ hiện có phát sinh`/`Hiện NL đã ngưng`.
- `GrossProfitReportView`: renders `ReportsToolbar`, `GrossProfitKpis`, `ReportWarnings`, `GrossProfitChart`, and `ReportItemsTable`.
- `PurchasingView`: renders 4 KPI cards (including voided receipt count/amount), daily `ReportBarChart`, and ingredient table with color-coded `price_change_pct`.
- `ShrinkageView`: renders 5 KPI cards, reason breakdown table (`Hao hụt pha chế`, `Hư hỏng`, `Hết hạn`, `Chênh lệch kiểm kê`, `Khác`), ingredient ranking, and adjustments log + truncation note when `adjustments_truncated` is true.
- Print buttons disable while `isFetching` is true, and local `printService.print()` errors are caught cleanly without calling `inventoryReportErrorMessage`.

- [ ] **Step 2: Implement the 4 view components and 4 route files**

Key implementation requirements on every view:
- Use `getRouteApi("/_app/manage/reports")` (or own route) for `useSearch` / `useNavigate` so `?preset=&from=&to=` syncs cleanly.
- Pass `exportConfig` to `ReportsToolbar`:
  - `allLabel: "Xuất toàn bộ báo cáo Kho"`
  - `allHint: "Nhập–Xuất–Tồn, Lãi gộp, Nhập hàng & Hao hụt (5 sheet)"`
  - `sectionLabel: "Xuất tab hiện tại"`
  - `sectionHint`: specific to each screen
  - `onDownload: (target) => downloadInventoryReportsXLSX(range, target === "all" ? "all" : sectionKey)`
- Separate `try/catch` around `printService.print(doc)` with Vietnamese fallback toast `"Không thể mở bản in. Vui lòng thử lại."`
- Disable print when `!data || isFetching || isPrinting`.
- Every route file checks `requireCapability("inventory.view_costs")` + `await requireStoreFeature(INVENTORY_FEATURE)` in `beforeLoad` and wraps the view in `<StoreFeatureGate featureKey={INVENTORY_FEATURE}>`.

- [ ] **Step 3: Run tests, lint, and production build (also regenerates `routeTree.gen.ts`)**

Run:
```powershell
cd apps/web
bun run build
bun test
bun run lint
```
Expected: `routeTree.gen.ts` updated, `tsc -b && vite build` succeeds, all Bun tests pass, 0 oxlint errors (and 0 warnings in new files).

- [ ] **Step 4: Commit**

```powershell
git add apps/web/src/features/inventory-reports apps/web/src/routes/_app/manage/reports apps/web/src/routeTree.gen.ts
git commit -m "feat(web): implement Wave 2 inventory report views and routes"
```

---

### Task 8: Documentation (`ADR-089` & `ROADMAP.md`) + Final End-to-End Verification

**Files:**
- Modify: `spec/decisions.md` (append ADR-089)
- Modify: `ROADMAP.md` (mark Wave 2 Inventory Reports complete)

- [ ] **Step 1: Append ADR-089 to `spec/decisions.md` and update `ROADMAP.md`**

- `ADR-089 — Inventory Reports Inside the Inventory Extension and Current-Cost Valuation`: document why Inventory Reports live under `internal/inventory` behind `features.RequireEnabled("inventory")` + `inventory.view_costs` (preserving Core POS decoupling), why `/manage/recipes?view=report` redirects to `/manage/reports/gross-profit`, and why opening/closing stock valuation and adjustment write-offs use current `Book.UnitCost` (matching `/manage/stock`) while receipts and sales/brew waste use exact recorded amounts.
- Update `ROADMAP.md` to reflect Wave 2 Inventory Reports completion alongside Wave 1 Core POS Reports.

- [ ] **Step 2: Run full end-to-end verification across Backend & Frontend**

Run:
```powershell
$env:Path = "C:\Users\Laffy\go\bin;$env:Path"
$env:TEST_DATABASE_URL = "postgres://cafe_pos:cafe_pos_dev@localhost:5432/cafe_pos_test?sslmode=disable"
cd apps/server
go vet ./...
golangci-lint run ./...
go test ./internal/platform/xlsx/... ./internal/inventory/... ./internal/reports/... ./internal/audit/... ./internal/auth/...
go test -race -tags=integration ./internal/inventory/...
cd ../web
bun run lint
bun test
bun run build
```
Expected: Every single command exits `0` with 0 errors and all tests passing.

- [ ] **Step 3: Commit docs**

```powershell
git add spec/decisions.md ROADMAP.md
git commit -m "docs: record ADR-089 and mark Wave 2 inventory reports complete in ROADMAP"
```
