# Design Specification: Core POS Business Reports, Excel Export, and Loose-Coupled Printing (Phase R1)

**Status:** Draft (pending user review)
**Scope:** Wave 1 of 2 — Core POS reports (independent of the Inventory Extension). Wave 2 (Inventory Reports: Stock Movement, Purchasing, Shrinkage, and unifying Gross Profit) will plug into the same `/manage/reports` navigation group and reuse `internal/platform/xlsx` and `apps/web/src/lib/printing`.
**Packages:**
- Backend: new `apps/server/internal/platform/xlsx`, new read-only slice `apps/server/internal/reports`, `apps/server/sql/queries/reports.sql`, migration `000030_add_reports_indexes.sql`, capability update in `apps/server/internal/auth/domain.go`, audit area mapping in `apps/server/internal/audit/areas.go`, route wiring in `apps/server/cmd/api/`
- Frontend: new `apps/web/src/lib/printing/`, new `apps/web/src/features/reports/`, new routes under `apps/web/src/routes/_app/manage/reports*`, sidebar update in `apps/web/src/features/manage/lib/tabs.ts`, handover print button in `apps/web/src/features/shift/`
- Docs: `spec/decisions.md`, `ROADMAP.md`

---

## 1. Purpose

Today, Open POS records complete immutable operational and financial facts (sales, payments, voids, refunds, comps, cancellations, wastes, remakes, KDS transitions, cash movements, and shift closures), yet Managers have no unified business reporting surface:

1. The only analytical report is Gross Profit (`/manage/recipes?view=report`), which belongs to the optional Inventory Extension and disappears when inventory is off.
2. `/history` lists individual completed sales and audit events but provides no totals, trends, peak hours, product rankings, or operational loss summaries.
3. Closed Shift history exists in the backend (`GET /shifts`, `GET /shifts/{shiftId}`) with no web UI.
4. Managers cannot export structured `.xlsx` workbooks for accounting or print A4 business summaries, and Cashiers/Managers cannot print an 80mm/A4 shift handover slip.

### Goals

1. Provide four realistic Core POS reports under a dedicated **Báo cáo** section in `/manage`:
   - **Tổng quan & Doanh thu** (Overview, Revenue & Cashflow)
   - **Thực đơn & Món bán** (Menu, Categories, Sizes, Slow Movers & Modifiers)
   - **Ca làm việc & Đối soát** (Closed Shift History, Period Summary & Shift Detail Drawer)
   - **Vận hành & Thất thoát** (Losses/Adjustments by Reason, KDS Speed & Staff Activity)
2. Export formatted multi-sheet **Excel (`.xlsx`)** workbooks directly from authoritative server queries (never CSV).
3. Support direct **A4** business report printing and **80mm / A4** shift handover slip printing through a **loose-coupled `PrintDocument` + `PrintTransport`** architecture ready for future TCP/IP (ESC/POS) and Bluetooth printers.
4. Keep strict role boundaries: business reports and Excel export are Manager-only; Cashiers can only print the handover slip for a shift they opened, reconciled, or closed.

### Non-goals

- **Inventory reports** (Stock Movement / Nhập–Xuất–Tồn, Purchasing Cost, Inventory Shrinkage, migrating/unifying Gross Profit into `/manage/reports`) — deferred to **Wave 2** so Core POS remains strictly independent of the Inventory Extension (`CONTEXT.md`).
- **TCP/IP (port 9100) and Bluetooth printer drivers** — out of scope for Wave 1; Wave 1 defines the `PrintTransport` abstraction and ships `BrowserPrintTransport` (`@media print`).
- **Customer order receipts / fiscal e-invoices** — still gated by the receipt boundary in `docs/backlog/open-questions.md`, though they can later reuse `apps/web/src/lib/printing/`.
- **Configurable business-day cutoff (e.g., 04:00–04:00)** — calendar-day local boundaries (`00:00–24:00`) plus per-Shift reporting cover cafe operations cleanly without shifting accounting dates.
- **Materialized rollup tables or scheduled ETL jobs** — all metrics are queried directly from immutable PostgreSQL records.

### Anti-goals

- **Accounting drift against Shift Reconciliation or Completed Sales.** Every number must derive from the same append-only facts used by `internal/shift` and `internal/sales`.
- **Cross-slice Go imports.** `internal/reports` must not import `internal/sales`, `internal/shift`, `internal/preparation`, or `internal/inventory`.
- **Role/data leakage.** A Cashier or Barista must never access business report endpoints or another staff member's shift handover.
- **Single-binary bloat.** Adding heavy `.xlsx` or chart dependencies must not jeopardize ADR-076's `< 30 MB` RSS budget.

---

## 2. Decisions Taken in Conversation

1. **Two-wave split:** Wave 1 delivers Core POS reports + shared `.xlsx` and printing foundations; Wave 2 delivers Inventory reports on the same foundation.
2. **Excel `.xlsx` only (no CSV):** Formatted multi-sheet `.xlsx` generated on the server by a lightweight pure-Go stdlib package (`internal/platform/xlsx`).
3. **Authorization:** Reports hub and Excel export are Manager-only (`reports.view`). Cashiers may only print the handover slip for their own shift from `/shift`.
4. **Time & live-state semantics:** Standard local calendar-day windows (`[from, to)` + `tz_offset_minutes`), plus per-shift browsing under **Ca làm việc & Đối soát**. Revenue counts finalized sales/cashflow only; active unpaid/open dine-in sessions appear as a separate informational indicator when the window includes today and are never added to revenue.
5. **Loose-coupled printing:** Structured `PrintDocument` AST separated from `PrintTransport` adapters so future TCP/IP or Bluetooth transports require zero changes to report or shift screens.

---

## 3. Approaches Considered

### 3.1 Backend Slice & Queries

| Approach | Trade-off |
| --- | --- |
| **A. Dedicated read-only slice `internal/reports` with set-based SQL queries (`sql/queries/reports.sql`)** | Clean ownership of cross-table reads (sales + shift + preparation); zero cross-slice Go imports; `REPEATABLE READ` snapshot consistency via `command.ExecuteRead`; matches `internal/audit` precedent (ADR-073). |
| B. Scatter report endpoints across `internal/sales`, `internal/shift`, and `internal/preparation` | Bloats `internal/sales`; cross-domain reports (overview, operations, multi-sheet export) have no natural single owner. |
| C. Pre-aggregated rollup tables updated by hooks | Complex invalidation on voids, refunds, comps, and future post-shift corrections (Phase 09b); unnecessary for single-cafe volume (~100k orders/year). |

**Chosen: A.**

### 3.2 Excel `.xlsx` Generation

| Approach | Trade-off |
| --- | --- |
| **A. Pure Go stdlib `internal/platform/xlsx` (`archive/zip` + `encoding/xml`)** | Zero external dependencies; ~250–300 lines; negligible binary size and RSS impact (protects ADR-076 `< 30 MB` budget); streams sheets into zip; full control over styles, `#,##0` VND format, freeze panes, column widths, and formula-injection sanitization; reusable in Wave 2. |
| B. `github.com/xuri/excelize/v2` | Feature-rich (charts, pivot tables, reader), but adds ~8–15 MB binary size and higher memory overhead for capabilities POS reports do not need. |
| C. Client-side JS library (`exceljs` / SheetJS) | Bloats frontend bundle, splits calculation authority across client and server, and forces multi-endpoint client aggregation before export. |

**Chosen: A.**

### 3.3 Printing Architecture

| Approach | Trade-off |
| --- | --- |
| **A. 3-layer `API JSON` → `PrintDocument` AST → `PrintTransport` interface (`BrowserPrintTransport` in Wave 1)** | Zero coupling between UI/data and output device; adding TCP/IP ESC/POS or Bluetooth later is one new adapter; document builders are pure functions trivial to unit-test. |
| B. Direct React JSX + `@media print` CSS coupled inside each screen | Faster initially, but requires rewriting templates when adding ESC/POS thermal network or Bluetooth printing. |

**Chosen: A.**

---

## 4. Authorization & Audit Policy

1. **New capability `reports.view`**:
   - Added to the `MANAGER` role's capability set in `apps/server/internal/auth/domain.go`. No database migration is required because capabilities are derived in Go from `staff_operational_roles`.
   - Required by all `/api/v1/reports/*` endpoints except `/api/v1/reports/shifts/{shiftId}/handover`.
2. **Dual-path authorization on `GET /api/v1/reports/shifts/{shiftId}/handover`**:
   - Runs inside `command.ExecuteRead` so the actor's session, enabled state, and capabilities are reloaded inside the `REPEATABLE READ` transaction (ADR-048).
   - Allowed if:
     - Actor holds `reports.view` (Manager — can view/print any shift in `CLOSING` or `CLOSED` state), **OR**
     - Actor holds `sales_shift.operate` (Cashier) **AND** the target shift is in `CLOSING` or `CLOSED` state **AND** the actor is either `sales_shifts.opened_by_staff_identity_id`, `shift_reconciliations.started_by_staff_identity_id`, or `shift_closures.closer_staff_identity_id`.
   - Otherwise returns `403 FORBIDDEN` (and if the shift ID does not exist and actor holds `reports.view`, returns `404 NOT_FOUND`; for a non-Manager caller without access, return `403 FORBIDDEN` without leaking whether an arbitrary shift UUID exists).
3. **Security denial auditing**:
   - `internal/reports` configures a `command.Policy` with `AuditReadDenials: true` and `DenialEventType: "reports.authorization_denied"`, matching `internal/audit`.
   - `apps/server/internal/audit/areas.go` maps `"reports.authorization_denied"` to area `staff` (consistent with ADR-073) so Managers can filter report access denials in Nhật ký.

---

## 5. Accounting & Metric Definitions

All monetary values are exact whole VND (`int64` / `BIGINT`). Percentages are `float64` rounded to 1 decimal place (nullable when denominator is `0`). All time filters use the half-open interval `[from, to)` (`ts >= from AND ts < to`). Day and hour buckets convert timestamps using the client-supplied `tz_offset_minutes` via `time.FixedZone("client", tzOffsetMinutes*60)` (or PostgreSQL `(ts AT TIME ZONE 'UTC') + make_interval(mins => tz_offset_minutes)`).

### 5.1 Overview & Cashflow (`GET /api/v1/reports/overview`)

To guarantee numbers never contradict Shift Reconciliation or Completed Sales, **Sales Revenue** (accrual on finalized sales) and **Actual Cashflow** (receipts minus completed refunds in the period) are computed cleanly and shown side by side:

1. **Completed Sales scope** (`completed_sales.completed_at ∈ [from, to)`):
   - `completed_sales_count`: count of `completed_sales` in `[from, to)`.
   - **Billable units**: `preparation_units` belonging to orders of those `completed_sales`, excluding units with `priority = 'REMAKE'` and excluding units having a `preparation_cancellations` row (withdrawn before preparation).
   - `units_sold`: count of billable units.
   - `gross_sales_vnd`: sum of `committed_items.unit_price_vnd` across billable units. *(Because `committed_items.unit_price_vnd` freezes item/size price plus selected modifier surcharges, summing per non-remake, non-cancelled unit equals the pre-comp commercial value of the completed sale.)*
   - `comp_vnd`: sum of `charge_adjustments.amount_vnd` where `kind = 'COMP'` and either:
     - `scope = 'LIVE_CHECK'` on a `completed_sale` with `completed_at ∈ [from, to)`, or
     - `scope = 'POST_SALE'` with `charge_adjustments.created_at ∈ [from, to)`.
     *(Attributing `POST_SALE` comps to their own occurrence date keeps past closed days stable while still reflecting post-sale waivers in the period they occur and balancing multi-day totals exactly.)*
   - `cancelled_vnd`: sum of `charge_adjustments.amount_vnd` where `kind = 'CANCELLATION'` and `created_at ∈ [from, to)` (informational deduction metric; cancelled units are already excluded from `gross_sales_vnd`).
   - `refunded_vnd`: sum of `refunds.amount_vnd` joined with `refund_completions` where `refund_completions.completed_at ∈ [from, to)` (cashflow outflow metric).
   - **`net_revenue_vnd` = `gross_sales_vnd - comp_vnd`**. *(Refunds are NOT subtracted again here because every Refund in Open POS is strictly allocated against a `CANCELLATION`, `COMP`, or `WITHDRAWAL` `charge_adjustment` — subtracting both `comp_vnd` and `refunded_vnd` would double-deduct. Meanwhile, `refunded_vnd` IS subtracted on the Actual Cashflow side below, so settled sales and cashflow reconcile to the exact VND across single-day and multi-day periods. If post-sale comps exceed a quiet day's gross sales, `net_revenue_vnd` may be negative and is displayed truthfully.)*
   - `average_order_value_vnd` (`*int64`): `round(net_revenue_vnd / completed_sales_count)` when `completed_sales_count > 0`, else `null`.
2. **Actual Cashflow scope** (receipts & completed refunds occurring in `[from, to)`, matching Shift Reconciliation):
   - **Valid Payments**: `payments` where `received_at ∈ [from, to)` and `NOT EXISTS (SELECT 1 FROM payment_voids pv WHERE pv.payment_id = payments.id)`.
   - **Completed Refunds**: `refunds` joined with `refund_completions` where `refund_completions.completed_at ∈ [from, to)`.
   - Per payment method (`CASH`, `MANUAL_QR`):
     - `received_vnd`: sum of valid `payments.applied_amount_vnd`.
     - `received_count`: count of valid `payments`.
     - `refunded_vnd`: sum of completed `refunds.amount_vnd`.
     - `refunded_count`: count of completed `refunds`.
     - `net_collected_vnd` = `received_vnd - refunded_vnd`.
     - `share_pct` (`*float64`): share of total positive `net_collected_vnd` across methods (`null` if total ≤ 0).
   - `total_net_collected_vnd` = `cash.net_collected_vnd + manual_qr.net_collected_vnd`.
3. **Previous-period comparison**:
   - For finished periods (`now ∉ [from, to)`), computed over `[from - duration, from)` where `duration = to - from` (`previous_period_partial = false`).
   - For ongoing periods (`now ∈ [from, to)`, e.g. `"Hôm nay"` or `"7 ngày"`), computed over `[from - duration, from - duration + (now - from))` so a partial day compares against the same elapsed time in the prior period (`previous_period_partial = true`).
   - Returns `previous_totals` (`net_revenue_vnd`, `total_net_collected_vnd`, `completed_sales_count`, `units_sold`, `average_order_value_vnd`, `deductions_vnd` where `deductions_vnd = comp_vnd + cancelled_vnd`). The UI computes delta % when previous > 0 (otherwise shows `—`).
4. **Live Active indicator (`live_active`, nullable)**:
   - Included **only** when `now ∈ [from, to)` (i.e., the requested range covers the current moment).
   - Counts `service_sessions` with `state = 'ACTIVE'`, their open `checks` net charges (`SUM(checks.charge_vnd)` where `checks.state IN ('OPEN', 'SETTLED')` on active sessions), and net valid payments received minus completed refunds on those active sessions. Displayed in a distinct informational banner and **never** added to `net_revenue_vnd`.
5. **Service Modes breakdown (`DINE_IN`, `TAKEAWAY`)**:
   - Grouped by `service_sessions.service_mode` over `completed_sales` in `[from, to)`: `sales_count`, `units_sold`, `net_revenue_vnd`, `average_order_value_vnd`, `share_pct`.
6. **Daily & Hourly Series**:
   - `days[]`: one bucket per local calendar day in `[from, to)`, zero-filled on the server so API JSON, Excel export, and UI always receive identical contiguous day rows: `date` (`YYYY-MM-DD`), `sales_count`, `units_sold`, `cash_net_vnd`, `manual_qr_net_vnd`, `refunded_vnd`, `comp_vnd`, `net_revenue_vnd`.
   - `hours[]`: 24 contiguous buckets (`hour`: `0..23`), zero-filled on the server, aggregated across the selected period by local hour of `completed_sales.completed_at`: `hour`, `sales_count`, `units_sold`, `net_revenue_vnd`.

### 5.2 Products & Menu (`GET /api/v1/reports/products`)

Scoped to billable units of `completed_sales` with `completed_at ∈ [from, to)` (excluding `REMAKE` and `preparation_cancellations`), subtracting unit-level `COMP` adjustments (`charge_adjustments` where `kind = 'COMP'` linked by `preparation_unit_id`):

- **`categories[]`**: grouped by `category_name` (from `committed_items.category_name` snapshot): `category_name`, `units_sold`, `gross_revenue_vnd`, `comp_vnd`, `net_revenue_vnd`, `share_pct`, ordered by `net_revenue_vnd DESC, units_sold DESC`.
- **`items[]`**: grouped by `(menu_item_id, item_name, category_name)` with nested `sizes[]` (`size_name`, `units_sold`, `net_revenue_vnd`):
  - Also appends currently active, non-retired `menu_items` that had **0 units sold** in `[from, to)` (marked `units_sold: 0, net_revenue_vnd: 0`) so Managers can sort ascending to spot slow/zero movers without a separate query.
- **`modifiers[]`**: joined via `committed_item_modifier_options` for billable units in `[from, to)`, grouped by `(modifier_group_name, modifier_option_name)`: `group_name`, `option_name`, `selection_count` (counted per billable unit), `surcharge_total_vnd`, ordered by `selection_count DESC, surcharge_total_vnd DESC`.

### 5.3 Shifts & Reconciliation (`GET /api/v1/reports/shifts` & `GET /api/v1/reports/shifts/{shiftId}/handover`)

1. **Period Shifts Report (`GET /api/v1/reports/shifts`)**:
   - Queries `shift_closures` where `closed_at ∈ [from, to)` (allowing up to 366 days, unlike `GET /shifts` which keeps its 31-day paged contract unchanged).
   - For each closed shift, joins opener/closer staff names, counts `completed_sales` closed during that shift (`service_sessions.sales_shift_id = shift.id` and `completed_sales` exists), and returns all immutable closure reconciliation totals (`opening_float_vnd`, `pay_in_vnd`, `pay_out_vnd`, `cash_payment_vnd`, `cash_payment_void_vnd`, `cash_refund_vnd`, `expected_cash_vnd`, `observed_cash_vnd`, `cash_difference_vnd`, `expected_manual_qr_received_vnd`, `observed_manual_qr_received_vnd`, `manual_qr_received_difference_vnd`, `manual_qr_refund_vnd`, `observed_manual_qr_refunded_vnd`, `manual_qr_refunded_difference_vnd`, `has_discrepancy`).
   - Returns period **`summary`**: `closed_shifts_count`, `discrepancy_shifts_count`, `total_net_cash_sales_vnd`, `total_net_qr_sales_vnd`, `total_pay_in_vnd`, `total_pay_out_vnd`, `total_cash_difference_vnd`, `total_qr_received_difference_vnd`, `total_qr_refunded_difference_vnd`.
   - Returns **`active_shift`** (nullable): if a shift currently exists with `state IN ('OPEN', 'CLOSING')`, returns its `id`, `state`, `opened_at`, `opener`, `opening_float_vnd`.
   - Clicking a closed shift opens a detail drawer that fetches `GET /api/v1/shifts/{shiftId}` (already implemented!) for full count history, QR observations, cash movements, and discrepancy reasons, plus a **In phiếu kết ca** button.
2. **Shift Handover Slip (`GET /api/v1/reports/shifts/{shiftId}/handover`)**:
   - Returns everything needed to print a complete shift handover slip in one call:
     - `store`: `store_name`, `address`, `hotline` (from `store_profile`).
     - `shift`: `id`, `state` (`CLOSING` | `CLOSED`), `opened_at`, `closed_at` (nullable if `CLOSING`), `opener`, `closer` (nullable if `CLOSING`), `approver` (nullable).
     - `sales_summary`: `completed_sales_count`, `units_sold`, `gross_sales_vnd`, `comp_vnd`, `cancelled_vnd`, `refunded_vnd`, `net_revenue_vnd` (`gross_sales_vnd - comp_vnd`), `cancelled_units`, `wasted_units`, `remake_units` for `service_sessions.sales_shift_id = shiftId` (with `comp_vnd` covering comps recorded in that shift via `charge_adjustments.sales_shift_id = shiftId`).
     - `reconciliation`: all expected, observed (latest count / observation if `CLOSING`, final closure figures if `CLOSED`), and difference fields for Cash, Manual QR Received, Manual QR Refunded, plus `opening_float_vnd`, `pay_in_vnd`, `pay_out_vnd`.
     - `cash_movements[]`: all `cash_movements` of the shift (`occurred_at`, `method`, `amount_vnd`, `reason`, `note`, `initiated_by`, `approved_by`).
     - `discrepancies[]`: all `shift_discrepancies` (when `CLOSED`).

### 5.4 Operations, Losses, KDS & Staff (`GET /api/v1/reports/operations`)

Scoped to event timestamps in `[from, to)`:

1. **Losses & Adjustments (`losses`)**:
   - Summary totals (count + `amount_vnd`) for 6 categories:
     - `cancellations` (`preparation_cancellations`, amount from linked `charge_adjustments`)
     - `wastes` (`preparation_wastes`, unit price snapshot from `committed_items`)
     - `remakes` (`preparation_remakes`, unit price snapshot for operational visibility; clearly labelled as replacement cost reference, not direct revenue deduction)
     - `comps` (`sales_comps`, amount from linked `charge_adjustments`)
     - `refunds` (`refunds` joined with `refund_completions`, `refunds.amount_vnd`)
     - `payment_voids` (`payment_voids` joined with `payments`, `payments.applied_amount_vnd`)
   - `by_reason[]`: grouped by `(kind, reason)` with `count` and `amount_vnd`, ordered by `count DESC, amount_vnd DESC`.
   - `recent_incidents[]`: newest 50 incidents across those 6 tables with `occurred_at`, `kind`, `item_or_label`, `amount_vnd`, `reason`, `note`, `actor_name`, `approver_name` (nullable), `service_session_id` (nullable, so clicking navigates to `/history?sale=...` or `/history/audit`).
2. **KDS Preparation Speed (`kds`)**:
   - Evaluated on `preparation_units` with `queued_at ∈ [from, to)`:
     - `total_units`, `fulfilled_units`, `cancelled_units`, `wasted_units`, `remake_units`, `waste_rate_pct` (`wasted_units / (total_units - cancelled_units)` when denominator > 0, else `null`).
     - Timings in seconds (computed from `preparation_units.queued_at`, `in_preparation_at`, and first `preparation_unit_transitions.occurred_at` where `resulting_state = 'READY'` and `resulting_state = 'FULFILLED'`):
       - `avg_wait_seconds` (`queued_at → in_preparation_at`)
       - `avg_prep_seconds` (`in_preparation_at → ready_at`)
       - `avg_total_seconds` (`queued_at → ready_at`)
       - `p90_total_seconds` (`PERCENTILE_CONT(0.9)` of `queued_at → ready_at`)
       - `avg_handoff_seconds` (`ready_at → fulfilled_at`)
3. **Staff Activity (`staff[]`)**:
   - One row per `staff_identity` having any activity in `[from, to)`:
     - `staff_id`, `display_name`, `login_code`, `roles[]`
     - `completed_sales_count` (where `completed_by_staff_identity_id = staff`)
     - `payments_collected_vnd` & `payments_count` (valid payments where `actor_staff_identity_id = staff`)
     - `units_prepared_count` (distinct `preparation_unit_id` transitioned to `READY` by `staff`)
     - `cancellations_count`, `wastes_count`, `refunds_count`, `payment_voids_count` (where `actor_staff_identity_id = staff`).

---

## 6. Backend Design

### 6.1 Package Layout

```text
apps/server/internal/
  platform/
    xlsx/
      workbook.go        # Workbook, Sheet, Cell, StyleID, Column builders
      xml.go             # OOXML zip assembly ([Content_Types].xml, _rels, xl/workbook.xml, xl/styles.xml, xl/worksheets/sheetN.xml)
      sanitize.go        # XML escaping + formula-injection neutralization
      workbook_test.go   # Unit tests verifying zip integrity, XML structure, Vietnamese UTF-8, styles, sanitization
  reports/
    executor.go          # ExecuteRead wrapper on platform/command with reports.authorization_denied policy
    period.go            # Period validation (from < to, <= 366 days, tz_offset_minutes in [-720, 840])
    overview.go          # Overview & cashflow read + aggregation
    products.go          # Products, categories, sizes, slow movers & modifiers read
    shifts.go            # Period shifts summary + shift handover slip read (dual-path auth)
    operations.go        # Losses, KDS speed & staff activity read
    export.go            # Builds 6-sheet (or single-section) .xlsx via internal/platform/xlsx
    dto.go               # Response DTOs with Swagger annotations
    http.go              # Echo HTTP handlers + route registration under /api/v1/reports
    *_test.go            # Unit tests for calculations and validation
    *_integration_test.go # PostgreSQL template-DB integration tests
```

### 6.2 REST Endpoints

| Method & Path | Auth | Query Params | Response |
| --- | --- | --- | --- |
| `GET /api/v1/reports/overview` | `reports.view` | `from`, `to`, `tz_offset_minutes` | `200` `APIResponse[OverviewReportResponse]` |
| `GET /api/v1/reports/products` | `reports.view` | `from`, `to`, `tz_offset_minutes` | `200` `APIResponse[ProductsReportResponse]` |
| `GET /api/v1/reports/shifts` | `reports.view` | `from`, `to`, `tz_offset_minutes` | `200` `APIResponse[ShiftsReportResponse]` |
| `GET /api/v1/reports/shifts/:shiftId/handover` | `reports.view` OR (`sales_shift.operate` & own shift) | — | `200` `APIResponse[ShiftHandoverResponse]` |
| `GET /api/v1/reports/operations` | `reports.view` | `from`, `to`, `tz_offset_minutes` | `200` `APIResponse[OperationsReportResponse]` |
| `GET /api/v1/reports/export.xlsx` | `reports.view` | `from`, `to`, `tz_offset_minutes`, `section` (`all` default \| `overview` \| `products` \| `shifts` \| `operations`) | `200` `application/vnd.openxmlformats-officedocument.spreadsheetml.sheet` |

All JSON endpoints use Swagger annotations so `swag init` + `orval` regenerate strongly typed hooks and DTOs in `apps/web/src/api/generated/`.

### 6.3 Database Migration (`000030_add_reports_indexes.sql`)

Index-only migration (no table mutations, zero downtime, backward-compatible):

```sql
CREATE INDEX IF NOT EXISTS idx_payments_received_at ON payments (received_at);
CREATE INDEX IF NOT EXISTS idx_refund_completions_completed_at ON refund_completions (completed_at);
CREATE INDEX IF NOT EXISTS idx_shift_closures_closed_at ON shift_closures (closed_at);
CREATE INDEX IF NOT EXISTS idx_preparation_units_queued_at ON preparation_units (queued_at);
CREATE INDEX IF NOT EXISTS idx_preparation_cancellations_occurred_at ON preparation_cancellations (occurred_at);
CREATE INDEX IF NOT EXISTS idx_preparation_wastes_occurred_at ON preparation_wastes (occurred_at);
CREATE INDEX IF NOT EXISTS idx_sales_comps_occurred_at ON sales_comps (occurred_at);
CREATE INDEX IF NOT EXISTS idx_cash_movements_occurred_at ON cash_movements (occurred_at);
CREATE INDEX IF NOT EXISTS idx_charge_adjustments_created_at ON charge_adjustments (created_at);
```

*(Note: `completed_sales(completed_at)` already has an index from migration `000026`.)*

---

## 7. Excel Export Design (`internal/platform/xlsx`)

### 7.1 Minimal OOXML Package

`internal/platform/xlsx` writes standard SpreadsheetML 2007+ `.xlsx` archives directly into any `io.Writer`:
- Files inside archive: `[Content_Types].xml`, `_rels/.rels`, `xl/workbook.xml`, `xl/_rels/workbook.xml.rels`, `xl/styles.xml`, `xl/worksheets/sheet1.xml..sheetN.xml`.
- Uses inline strings (`t="inlineStr"`) so no shared-string table needs to be buffered in memory, keeping RAM tiny and streaming fast.
- Predefined styles (`xl/styles.xml`):
  - `0`: Normal text (left)
  - `1`: Title (14pt bold)
  - `2`: Meta / Subtitle (10pt muted gray)
  - `3`: Table header left (10pt bold, `#F3F4F6` fill, bottom thin border)
  - `4`: Table header right (10pt bold, `#F3F4F6` fill, bottom thin border, right-aligned)
  - `5`: Integer / VND (`#,##0`, right-aligned)
  - `6`: Percentage (`0.0%`, right-aligned)
  - `7`: Total label (bold, top thin border, bottom double border)
  - `8`: Total VND (bold, `#,##0`, top thin border, bottom double border, right-aligned)
  - `9`: Total percentage (bold, `0.0%`, top thin border, bottom double border, right-aligned)
- Automatic column width calculation based on rune length (+ padding for Vietnamese diacritics, capped at 48 chars).
- Frozen header row (`<sheetViews><sheetView><pane ySplit="..." state="frozen"/></sheetView></sheetViews>`) on every data table sheet.
- **Formula-injection defense:** Any string cell starting with `=`, `+`, `-`, `@`, `\t`, or `\r` is prefixed with `'` before XML escaping.

### 7.2 Workbook Sheets (`GET /api/v1/reports/export.xlsx`)

When `section=all`, the workbook contains 6 sheets (every sheet begins with Store Name, Report Title, Period, Exported At, Exported By):
1. `Tong quan` — KPI summary, Payment Methods table, Service Modes table.
2. `Theo ngay` — Daily breakdown table + Total row.
3. `Theo gio` — 24-hour (`00:00–23:00`) breakdown table + Total row.
4. `Mon ban & Topping` — Category table, Item/Size table, and Modifier/Topping table.
5. `Ca lam viec` — Closed shifts list (times, staff, float, cash/QR expected vs observed, differences, pay-in/pay-out) + Total row.
6. `Van hanh & Nhan vien` — Losses summary, Losses by Reason, KDS metrics, and Staff Activity table.

When `section` is `overview`, `products`, `shifts`, or `operations`, only the corresponding sheet(s) are written. Response sets `Content-Disposition: attachment; filename="bao-cao-kinh-doanh-YYYY-MM-DD_YYYY-MM-DD.xlsx"`.

---

## 8. Loose-Coupled Printing Architecture (`apps/web/src/lib/printing/`)

### 8.1 Three-Layer Separation

```text
API JSON (ShiftHandoverResponse / OverviewReportResponse / ...)
        │
        ▼  Pure functions (zero React/DOM/ESC-POS imports)
PrintDocument AST (blocks: header, meta, divider, section, kv, table, note, signatures, footer)
        │
        ▼  PrintTransport interface (swappable per device/printer type)
┌─────────────────────────┬──────────────────────────┬───────────────────────────┐
│ BrowserPrintTransport   │ EscPosTcpTransport       │ EscPosBluetoothTransport  │
│ (Wave 1 — @media print) │ (Future — LAN IP:9100)   │ (Future — BT / Desktop)   │
└─────────────────────────┴──────────────────────────┴───────────────────────────┘
```

### 8.2 Core Types (`apps/web/src/lib/printing/types.ts`)

```ts
export type PrintPaperSize = "80mm" | "a4";

export type PrintBlock =
  | { type: "header"; title: string; subtitle?: string; lines?: string[] }
  | { type: "meta"; items: ReadonlyArray<{ label: string; value: string }> }
  | { type: "divider"; style?: "solid" | "dashed" }
  | { type: "section"; title: string }
  | { type: "kv"; rows: ReadonlyArray<{ label: string; value: string; emphasis?: "normal" | "bold" | "danger" }> }
  | {
      type: "table";
      columns: ReadonlyArray<{ label: string; align?: "left" | "right" }>;
      rows: ReadonlyArray<ReadonlyArray<string>>;
      totals?: ReadonlyArray<string>;
    }
  | { type: "note"; text: string }
  | { type: "signatures"; labels: ReadonlyArray<string> }
  | { type: "footer"; text: string };

export interface PrintDocument {
  id: string;
  title: string;
  defaultPaper: PrintPaperSize;
  blocks: readonly PrintBlock[];
}

export interface PrintTransport {
  readonly id: string;
  readonly supportedPapers: readonly PrintPaperSize[];
  print(doc: PrintDocument, options: { paper: PrintPaperSize }): Promise<void>;
}
```

### 8.3 Wave 1 Builders & Default Transport

- **`builders/shift-handover.ts`**: `buildShiftHandoverDocument(data: ReportsShiftHandoverResponse, printedBy: string, printedAt: Date): PrintDocument` (`defaultPaper: "80mm"`).
  - Sections: Store header & "PHIẾU KẾT CA" → Shift metadata (shift code, open/close times, opener/closer/approver) → Sales summary (orders, units, net revenue, cancellations/wastes/comps/refunds) → Cash fund reconciliation (opening float, cash sales, pay-in, pay-out, cash refunds, expected, observed, difference) → VietQR reconciliation (expected/observed/diff received & refunded) → Cash movements list (if any) → Discrepancy reasons (if any) → 2 signature lines ("Thu ngân bàn giao", "Quản lý xác nhận") → Footer timestamp.
- **`builders/business-report.ts`**: `buildBusinessReportDocument(...)` (`defaultPaper: "a4"`).
  - Sections: Store header & "BÁO CÁO KINH DOANH" → Period & printer metadata → KPI summary → Payment methods & service modes → Daily breakdown table → Top items table (when loaded).
- **`transports/browser-print.ts`**: `BrowserPrintTransport` renders `PrintDocument` into a dedicated `#open-pos-print-root` portal styled with `@media print` rules (`@page` sized cleanly for `80mm auto` or `A4 portrait`, black-on-white high contrast, `break-inside: avoid` on sections/rows), invokes `window.print()`, and cleans up on `afterprint`.
- **`service.ts`**: `PrintService` registry with default `BrowserPrintTransport` and device paper preference persisted in `localStorage` (`open-pos.print.handoverPaper`: `"80mm" | "a4"`). Future TCP/IP or Bluetooth transports register here without touching any feature component.

---

## 9. Frontend Design (`apps/web/src/features/reports/`)

### 9.1 Navigation & Routes

Update `apps/web/src/features/manage/lib/tabs.ts` to add `"Báo cáo"` as the first sidebar group:
- `GROUPS = ["Báo cáo", "Thực đơn", "Kho", "Quán"]`
- Tabs (all gated by `capability: "reports.view"`):
  - `/manage/reports` — **Tổng quan & Doanh thu** (icon `BarChart3`)
  - `/manage/reports/products` — **Thực đơn & Món bán** (icon `Coffee`)
  - `/manage/reports/shifts` — **Ca làm việc & Đối soát** (icon `Clock`)
  - `/manage/reports/operations` — **Vận hành & Thất thoát** (icon `ShieldAlert`)
- `/manage/index.tsx` redirects to the first permitted tab (so Managers land directly on `/manage/reports`, while Baristas/Cashiers keep landing on their permitted tab).
- *(Wave 2 will add **Báo cáo Kho & Lãi gộp** into the same `"Báo cáo"` group with `feature: INVENTORY_FEATURE`.)*

### 9.2 Shared Report Chrome

All 4 report pages share `ReportsToolbar`:
- **Period preset chips**: `Hôm nay`, `Hôm qua`, `7 ngày`, `30 ngày`, `Tháng này`, `Tháng trước`, `Tùy chọn` (with date inputs validated to `<= 366` days).
- Synced via URL search params (`?preset=...&from=...&to=...`) so switching between the 4 report tabs preserves the active date range!
- Right-side actions:
  - **Làm mới** (manual refetch with subtle spinner).
  - **In báo cáo** (A4 via `PrintService`).
  - **Xuất Excel** dropdown button: "Xuất toàn bộ kỳ (6 sheet)" & "Xuất tab hiện tại" — downloads `.xlsx` via axios `responseType: "blob"` with loading state and error toast.

### 9.3 Charts & Visual Consistency

- Follow the codebase's zero-dependency accessible chart pattern from `gross-profit-chart.tsx`: lightweight SVG/HTML bar charts with keyboard focus, hover/focus tooltips, semantic theme tokens (`bg-primary`, `bg-success`, `bg-destructive`), and collapsible accessible data tables.
- Works offline on LAN, supports both light and dark themes, and adds zero charting library bloat to the web bundle.

### 9.4 Shift Handover Print Entry Points

1. **In `/shift`** (`apps/web/src/features/shift/components/closing-reconciliation-view.tsx` and immediately after successful shift closure):
   - Add an **In phiếu kết ca** button with a quick `80mm / A4` toggle. Calls `GET /api/v1/reports/shifts/{shiftId}/handover`, builds `PrintDocument`, and prints via `PrintService`. Available to both the Cashier who operates that shift and Managers.
2. **In `/manage/reports/shifts`**:
   - Shift detail drawer displays full closed shift data (`GET /api/v1/shifts/{shiftId}`) and includes the same **In phiếu kết ca (80mm / A4)** control.

---

## 10. Performance, Security & Error Handling

- **Snapshot consistency:** Every report handler runs inside `command.ExecuteRead` (`REPEATABLE READ`, read-only transaction), so multi-query endpoints see one exact point in time.
- **Bounded work:** Period strictly capped at 366 days (`400 INVALID_INPUT` if `from >= to`, span > 366 days, or `tz_offset_minutes` outside `[-720, 840]`). Recent incidents capped at 50 rows.
- **No background polling spam:** Reports use TanStack Query with `staleTime: 30_000` and `refetchOnWindowFocus: false`, refreshed on period change or manual **Làm mới**.
- **Error states:** Network or server failures render an inline alert with a **Thử lại** button; empty periods render clear Vietnamese empty states ("Chưa có dữ liệu trong khoảng thời gian này") rather than broken charts or `NaN%`.

---

## 11. Testing Strategy

1. **Go Unit Tests (`internal/platform/xlsx`, `internal/reports`)**:
   - `xlsx`: valid ZIP archive, required OOXML entries parse cleanly as XML, Vietnamese UTF-8 preserved, numeric/percent styles applied, formula-injection inputs (`=1+1`, `+cmd`, `-1`, `@SUM`) neutralized with `'`.
   - `reports`: period validation edge cases, timezone bucketing across midnight UTC vs UTC+7, zero-division safety (`AOV = null`, `share_pct = null`, `waste_rate_pct = null`), Remake excluded from revenue/units, Payment Void excluded from cashflow.
2. **Go PostgreSQL Integration Tests (`internal/reports/*_integration_test.go`)**:
   - Seed realistic multi-shift, multi-day cafe transactions: dine-in & takeaway sales, split checks, cash & Manual QR payments, a voided payment, a pre-prep cancellation, a waste + remake + comp, a completed refund, cash pay-in/pay-out, a closed shift with discrepancy, and an active open session.
   - Verify exact numbers across all 5 JSON endpoints and verify `export.xlsx` returns valid `.xlsx` bytes containing expected sheet names and totals.
   - Verify authorization matrix: Manager allowed everywhere; Cashier gets `403` (plus `reports.authorization_denied` audit row) on `/reports/overview`, `/products`, `/shifts`, `/operations`, `/export.xlsx`, and on another staff's shift handover, but gets `200` on their own shift handover; Barista gets `403` everywhere.
3. **Frontend Tests (`bun test`)**:
   - Period range helpers & preset calculations (including leap years, month boundaries, `<= 366` day guard).
   - Pure `PrintDocument` builders (`buildShiftHandoverDocument`, `buildBusinessReportDocument`) verifying every block and formatted VND figure.
   - `BrowserPrintTransport` & `PrintService` paper preference behavior.
   - Sidebar visibility & route guards (`reports.view` required for `/manage/reports*`; hidden for Cashier/Barista).
   - Component render tests (loading, error, empty, populated states) for all 4 report views and the shift handover print trigger.

---

## 12. Architecture Decisions to Record (`spec/decisions.md`)

When implementing this spec, append ADRs recording:
1. **`internal/reports` read-only slice & `reports.view` capability** (including the dual-path own-shift handover rule).
2. **`internal/platform/xlsx` pure-Go stdlib OOXML writer** (chosen over `excelize` to preserve ADR-076's single-binary and `< 30 MB` RSS budget, shared with Wave 2 Inventory Reports).
3. **Loose-coupled `PrintDocument` + `PrintTransport` frontend architecture** (decoupling print content from browser/TCP-IP/Bluetooth transports).
