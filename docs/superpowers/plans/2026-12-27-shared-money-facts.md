# Shared Money Facts in SQL — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Define the four shared money facts once in PostgreSQL (`valid_payments`, `completed_refunds`, `billable_preparation_units`, `check_financials`), migrate all 19 eligible SQL queries across five query files to read them with zero performance regression, test Void/Refund/Remake/Cancellation/Waste/Comp edge cases once per fact, and record ADR-095.

**Architecture:** One rerunnable SQL migration (`000036_create_shared_money_views.sql`) adds four plain `CREATE OR REPLACE VIEW` definitions with explicit column lists beside `effective_check_discounts` and `preparation_unit_discounts` (`000034`). All 19 SQL queries across `checkledger.sql`, `shift.sql`, `sales.sql`, `guestorder.sql`, and `reports.sql` are updated to read the views and regenerated via `sqlc generate`. Zero Go business logic, HTTP handler, Swagger, or web client changes are needed.

**Tech Stack:** PostgreSQL 18, sqlc v2, Go (`database/sql` + `pgx/v5`), testify; build tag `integration`.

**Spec:** `docs/superpowers/specs/2026-12-27-shared-money-facts-design.md`. Read it before any task.

## Prerequisites & Global Constraints

- **Rebase / merge prerequisite:** This plan is written against `origin/master` (`a4db8f2`, includes #67) plus PR #77 (`origin/Mirai3103/issue-64`, `11138ca`, adding `internal/checkledger` and `sql/queries/checkledger.sql`). Ensure PR #77 is merged into `master` and rebase this branch onto `origin/master` before starting Task 1. Migration `000035` is reserved by PR #76 (`#60`); this plan creates `000036_create_shared_money_views.sql`. (If `#60` has not yet merged when implementing, `000036` is still valid because the migrator sorts lexically and tracks filenames in `schema_migrations`.)
- Go and `sqlc` commands run from `apps/server`; `git` paths are relative to the repository root.
- **No hand-edits to generated files:** always run `sqlc generate` in `apps/server` after editing `sql/queries/*.sql` or `migrations/*.sql`.
- **No Swagger or web changes:** `task codegen` is not required.
- **Results and Go types must stay identical:** verify `git diff internal/platform/database/sqlc` after each `sqlc generate` shows only SQL string changes (and no Go struct field type regressions to `sql.Null*`).
- **One commit per task**, conventional message, **no `Co-Authored-By` or AI attribution**. Every commit must be green alone. Do not push or open a PR unless asked.
- **Private test database & RAM budget:** never touch other databases or restart Postgres; run only affected packages with `-p 2`:

  ```powershell
  # PowerShell (from apps/server)
  $env:TEST_DATABASE_URL = 'postgres://cafe_pos:cafe_pos_dev@localhost:5432/cafe_pos_w68_test?sslmode=disable'
  ```

## Review Focus

1. **CTE shadowing in `reports.sql` (Task 6):** `ReportsGetOverviewTotals` and `ReportsGetPaymentMethodTotals` currently define CTEs named `valid_payments` and `completed_refunds`. Rename those CTEs to `period_payments` and `period_refunds` so they do not shadow the new views.
2. **Post-sale vs live refunds in `sales.sql` (Task 4):** `ListCompletedSaleSummaries.refunded_vnd` sums *all* `completed_refunds` (live + post-sale), whereas `check_financials.completed_live_refund_vnd` filters `completed_sale_id IS NULL`. Never point `ListCompletedSaleSummaries.refunded_vnd` at `check_financials.completed_live_refund_vnd`.
3. **Partial-void integrity in `checkledger.sql` (Task 2):** `GetCheckLedger` must continue selecting `original_payment_vnd`, `voided_payment_vnd`, and `mismatched_voids` from `check_financials` (not `valid_payment_vnd`) so `checkledger.Open` still catches corrupt partial voids.
4. **Queries intentionally NOT adopting `check_financials`:** `ListGuestSessionChecksSummary` (Task 5), `GetSessionHeldMoney` (Task 4), and `GetGlobalShiftClosureBlockers`'s `awaiting_submission_count` (Task 3) adopt `valid_payments` and `completed_refunds` directly so they avoid redundant `checks` lookups.
5. **No Go signature drift:** `GetCheckLedgerRow`, `GetGlobalShiftClosureBlockersRow`, `ListCompletedSaleSummariesRow`, and all report/guest/shift row structs must keep identical Go field names and non-null types after `sqlc generate`.

## Commit Map

| Task | Commit message | Files touched | Verification |
|---|---|---|---|
| 1 | `feat(db): add shared money views migration and edge-case tests` | `migrations/000036_create_shared_money_views.sql`, `platform/database/money_views_integration_test.go` | `go test -count=1 -p 2 -tags=integration ./internal/platform/database/...` |
| 2 | `refactor(checkledger): read GetCheckLedger from check_financials` | `sql/queries/checkledger.sql`, `sqlc/checkledger.sql.go` | `go test -count=1 -p 2 -tags=integration ./internal/checkledger/...` |
| 3 | `refactor(shift): adopt shared money views in shift queries` | `sql/queries/shift.sql`, `sqlc/shift.sql.go` | `go test -count=1 -p 2 -tags=integration ./internal/shift/...` |
| 4 | `refactor(sales): adopt shared money views in sales queries` | `sql/queries/sales.sql`, `sqlc/sales.sql.go` | `go test -count=1 -p 2 -tags=integration ./internal/sales/...` |
| 5 | `refactor(guestorder): adopt valid_payments and completed_refunds` | `sql/queries/guestorder.sql`, `sqlc/guestorder.sql.go` | `go test -count=1 -p 2 -tags=integration ./internal/guestorder/...` |
| 6 | `refactor(reports): adopt shared money views across report queries` | `sql/queries/reports.sql`, `sqlc/reports.sql.go` | `go test -count=1 -p 2 -tags=integration ./internal/reports/...` |
| 7 | `docs(adr): record ADR-095 and guard against duplicated money predicates` | `spec/decisions.md`, `platform/database/money_views_guard_test.go` | `go test -count=1 ./internal/platform/database/...` + `go vet ./...` |

---

### Task 1: Add migration `000036_create_shared_money_views.sql` and edge-case tests once per fact

**Files (create):**
- `apps/server/internal/platform/database/migrations/000036_create_shared_money_views.sql`
- `apps/server/internal/platform/database/money_views_integration_test.go`

- [ ] **Step 1: Create `000036_create_shared_money_views.sql`**

```sql
-- 000036: Shared read-only SQL views for core money facts (issue #68, ADR-095).
--
-- Defines the four core money predicates once beside effective_check_discounts
-- and preparation_unit_discounts (000034):
--   valid_payments             standing (non-voided) Payments
--   completed_refunds          Refunds with a refund_completions row
--   billable_preparation_units STANDARD units without a Cancellation
--   check_financials           per-Check live financial breakdown
--
-- Every view uses an explicit column list and avoids outer GROUP BY, DISTINCT,
-- LIMIT, or window functions so PostgreSQL pulls it into the caller, pushes
-- filters onto base-table indexes, and prunes unreferenced scalar subqueries.
-- Every statement is rerunnable.

CREATE OR REPLACE VIEW valid_payments AS
SELECT p.id,
       p.check_id,
       p.sales_shift_id,
       p.actor_staff_identity_id,
       p.staff_access_session_id,
       p.applied_amount_vnd,
       p.method,
       p.cash_tendered_vnd,
       p.change_due_vnd,
       p.transaction_reference,
       p.received_at
FROM payments AS p
WHERE NOT EXISTS (
    SELECT 1
    FROM payment_voids AS pv
    WHERE pv.payment_id = p.id
);

CREATE OR REPLACE VIEW completed_refunds AS
SELECT r.id,
       r.check_id,
       r.completed_sale_id,
       r.sales_shift_id,
       r.method,
       r.amount_vnd,
       r.reason,
       r.note,
       r.actor_staff_identity_id,
       r.staff_access_session_id,
       r.approved_by_staff_identity_id,
       r.created_at,
       rc.id AS completion_id,
       rc.transaction_reference,
       rc.completed_by_staff_identity_id,
       rc.staff_access_session_id AS completed_staff_access_session_id,
       rc.completed_at
FROM refunds AS r
JOIN refund_completions AS rc ON rc.refund_id = r.id;

-- A WASTED STANDARD unit stays billable in gross sales: its Remake is excluded
-- by priority = 'STANDARD', and any Comp reduces net revenue via
-- charge_adjustments. preparation_unit_discounts(UUID[]) deliberately reads
-- preparation_units directly because it also needs cancelled units to compute
-- discount_releases.
CREATE OR REPLACE VIEW billable_preparation_units AS
SELECT pu.id,
       pu.order_item_id,
       pu.unit_number,
       pu.state,
       pu.service_number,
       pu.category_name,
       pu.item_name,
       pu.size_name,
       pu.modifiers,
       pu.preparation_note,
       pu.queued_at,
       pu.in_preparation_at,
       pu.priority,
       pu.remake_of_preparation_unit_id,
       pu.station_name,
       pu.skip_kitchen_ticket,
       pu.print_label
FROM preparation_units AS pu
WHERE pu.priority = 'STANDARD'
  AND NOT EXISTS (
      SELECT 1
      FROM preparation_cancellations AS pc
      WHERE pc.preparation_unit_id = pu.id
  );

-- Per-Check live financial breakdown (ADR-095).
-- Composes valid_payments and completed_refunds. Callers that only select a
-- subset of columns pay only for those correlated subqueries because
-- PostgreSQL prunes unreferenced targetlist subqueries after view pull-up.
-- completed_live_refund_vnd excludes post-sale Refunds (completed_sale_id IS
-- NULL); callers that want all completed Refunds read completed_refunds
-- directly.
CREATE OR REPLACE VIEW check_financials AS
SELECT c.id AS check_id,
       c.service_session_id,
       c.state,
       c.charge_vnd AS stored_charge_vnd,
       (c.discounts_locked_at IS NOT NULL)::BOOLEAN AS discounts_locked,
       COALESCE((SELECT SUM(ca.quantity::BIGINT * ci.unit_price_vnd)
                 FROM charge_allocations AS ca
                 JOIN committed_items AS ci ON ci.id = ca.committed_item_id
                 WHERE ca.check_id = c.id), 0)::BIGINT AS base_charge_vnd,
       COALESCE((SELECT SUM(cda.amount_vnd)
                 FROM check_discounts AS cd
                 JOIN check_discount_allocations AS cda
                   ON cda.check_discount_id = cd.id
                 WHERE cd.check_id = c.id), 0)::BIGINT AS discount_vnd,
       COALESCE((SELECT SUM(adj.amount_vnd)
                 FROM charge_adjustments AS adj
                 WHERE adj.check_id = c.id
                   AND adj.scope = 'LIVE_CHECK'), 0)::BIGINT AS live_adjustment_vnd,
       COALESCE((SELECT SUM(p.applied_amount_vnd)
                 FROM payments AS p
                 WHERE p.check_id = c.id), 0)::BIGINT AS original_payment_vnd,
       COALESCE((SELECT SUM(pv.amount_vnd)
                 FROM payments AS p
                 JOIN payment_voids AS pv ON pv.payment_id = p.id
                 WHERE p.check_id = c.id), 0)::BIGINT AS voided_payment_vnd,
       COALESCE((SELECT count(*)
                 FROM payments AS p
                 JOIN payment_voids AS pv ON pv.payment_id = p.id
                 WHERE p.check_id = c.id
                   AND pv.amount_vnd <> p.applied_amount_vnd), 0)::BIGINT AS mismatched_voids,
       COALESCE((SELECT SUM(p.applied_amount_vnd)
                 FROM valid_payments AS p
                 WHERE p.check_id = c.id), 0)::BIGINT AS valid_payment_vnd,
       COALESCE((SELECT SUM(r.amount_vnd)
                 FROM completed_refunds AS r
                 WHERE r.check_id = c.id
                   AND r.completed_sale_id IS NULL), 0)::BIGINT AS completed_live_refund_vnd
FROM checks AS c;
```

- [ ] **Step 2: Write `apps/server/internal/platform/database/money_views_integration_test.go`**

Use the package's existing `testmain_integration_test.go` harness (`database_test` or `database`, matching `session_index_migration_integration_test.go` and `uuidv7_migration_integration_test.go`) to obtain an isolated per-test DB, seed minimal valid rows via SQL helpers (staff identity, access session, menu category/item, campaign/promotion, sales shift, service session, draft, check, committed items, charge allocations, order, order item, preparation units), and assert all five test functions:

1. `TestSharedMoneyViewsMigrationRerunnable`: reads `migrations/000036_create_shared_money_views.sql` from `migrationFS` (or disk) and executes it a second time against the migrated DB without error.
2. `TestValidPaymentsView`:
   - Inserts a standing `CASH` payment (`40_000`), a standing `MANUAL_QR` payment (`30_000`), a `CASH` payment (`50_000`) with a matching `payment_voids` row (`50_000`), and a completed live `CASH` refund (`10_000`) allocated against the standing `CASH` payment.
   - Asserts `SELECT id, applied_amount_vnd FROM valid_payments WHERE check_id = $1 ORDER BY id` returns exactly the two standing payments (`40_000` and `30_000`) — voided excluded, refunded standing payment still included.
3. `TestCompletedRefundsView`:
   - Inserts a completed live `CASH` refund (`10_000`), a completed live `MANUAL_QR` refund (`15_000`), a pending `MANUAL_QR` refund (`20_000`, no `refund_completions` row), and a completed post-sale `CASH` refund (`25_000`, with a `completed_sales` row and `completed_sale_id` set).
   - Asserts `completed_refunds` returns exactly the 3 completed refunds with non-null `completion_id` and `completed_at`, excludes the pending refund, and distinguishes live (`completed_sale_id IS NULL`) from post-sale (`completed_sale_id IS NOT NULL`).
4. `TestBillablePreparationUnitsView`:
   - On one `order_item` (with `committed_items.quantity = 6`): inserts 6 `STANDARD` units (`unit_number` 1..6) in states `QUEUED`, `IN_PREPARATION`, `READY`, `FULFILLED`, `WASTED` (with `preparation_wastes` + `COMP` `charge_adjustment`), and `CANCELLED` (with `preparation_cancellations` row), plus 2 `REMAKE` units (`unit_number` 7..8, `priority = 'REMAKE'`, linked to the `WASTED` unit: one `FULFILLED` and one `CANCELLED` with a `preparation_cancellations` row).
   - Asserts `SELECT id FROM billable_preparation_units WHERE order_item_id = $1` returns exactly the 5 non-cancelled `STANDARD` units (including the `WASTED` comped unit) and excludes both the `CANCELLED` `STANDARD` unit and both `REMAKE` units.
5. `TestCheckFinancialsView`:
   - Subtest `empty_check`: new `OPEN` check with no child rows → `stored_charge_vnd = 0`, `discounts_locked = false`, all 8 money/count columns equal `0` (verified scanning directly into `int64`, never `NULL`).
   - Subtest `full_lifecycle_live_and_post_sale`: check with 2 `charge_allocations` (base `2 * 30_000 + 1 * 40_000 = 100_000`), `ITEM` + `BILL` `check_discount_allocations` (`5_000 + 10_000 = 15_000`), `LIVE_CHECK` adjustments (`CANCELLATION` `25_000` + `COMP` `10_000` = `35_000`), a `POST_SALE` `COMP` adjustment (`15_000`, must be excluded from `live_adjustment_vnd`), standing payment (`60_000`), whole-voided payment (`50_000` / void `50_000`), completed live refund (`10_000`), pending `MANUAL_QR` live refund (`5_000`, excluded), and completed post-sale refund (`15_000`, excluded). Asserts:
     - `base_charge_vnd = 100_000`
     - `discount_vnd = 15_000`
     - `live_adjustment_vnd = 35_000`
     - `original_payment_vnd = 110_000`
     - `voided_payment_vnd = 50_000`
     - `mismatched_voids = 0`
     - `valid_payment_vnd = 60_000`
     - `completed_live_refund_vnd = 10_000`
   - Subtest `mismatched_partial_void`: inserts a `payments` row (`50_000`) and a direct `payment_voids` row (`30_000`, bypassing service guards) and asserts `original_payment_vnd = 50_000`, `voided_payment_vnd = 30_000`, `mismatched_voids = 1`, `valid_payment_vnd = 0`.

- [ ] **Step 3: Verify migration and tests**

Run from `apps/server`:
```powershell
$env:TEST_DATABASE_URL = 'postgres://cafe_pos:cafe_pos_dev@localhost:5432/cafe_pos_w68_test?sslmode=disable'
go test -count=1 -p 2 -tags=integration ./internal/platform/database/...
```
Also verify `TestLatestEmbeddedMigration_MatchesLastEmbeddedFile` passes.

- [ ] **Step 4: Commit Task 1**

```bash
git add apps/server/internal/platform/database/migrations/000036_create_shared_money_views.sql \
        apps/server/internal/platform/database/money_views_integration_test.go
git commit -m "feat(db): add shared money views migration and edge-case tests"
```

---

### Task 2: Adopt `check_financials` in `sql/queries/checkledger.sql`

**Files (modify):**
- `apps/server/sql/queries/checkledger.sql`
- `apps/server/internal/platform/database/sqlc/checkledger.sql.go` (generated by `sqlc generate`)

- [ ] **Step 1: Update `GetCheckLedger` in `apps/server/sql/queries/checkledger.sql`**

Replace the body of `GetCheckLedger` (`checkledger.sql:1-38`) with:

```sql
-- name: GetCheckLedger :one
-- Every term of one Check's money, read in one statement while the caller holds
-- the Check lock. It is evidence, never authority: internal/checkledger derives
-- the charge and the balance from it and compares the charge with charge_vnd.
-- mismatched_voids counts Voids that do not reverse their whole Payment, which
-- no command writes. Post-sale adjustments and Refunds are excluded.
SELECT cf.check_id AS id,
       cf.state,
       cf.stored_charge_vnd AS charge_vnd,
       cf.discounts_locked,
       cf.base_charge_vnd,
       cf.discount_vnd,
       cf.live_adjustment_vnd,
       cf.original_payment_vnd,
       cf.voided_payment_vnd,
       cf.mismatched_voids,
       cf.completed_live_refund_vnd AS completed_refund_vnd
FROM check_financials AS cf
WHERE cf.check_id = $1;
```

- [ ] **Step 2: Run `sqlc generate` and inspect the diff**

Run from `apps/server`:
```powershell
sqlc generate
git diff internal/platform/database/sqlc/checkledger.sql.go
```
Confirm `GetCheckLedgerRow` keeps exact field names and non-null Go types (`uuid.UUID`, `string`, `int64`, `bool`). If `sqlc` emits any `sql.Null*` field for a view column, add explicit casts (`cf.check_id::uuid AS id`, `cf.state::text AS state`, `cf.stored_charge_vnd::bigint AS charge_vnd`, etc.) and re-run `sqlc generate`.

- [ ] **Step 3: Run `internal/checkledger` unit and integration tests**

Run from `apps/server`:
```powershell
$env:TEST_DATABASE_URL = 'postgres://cafe_pos:cafe_pos_dev@localhost:5432/cafe_pos_w68_test?sslmode=disable'
go test -count=1 -p 2 -tags=integration ./internal/checkledger/...
```

- [ ] **Step 4: Commit Task 2**

```bash
git add apps/server/sql/queries/checkledger.sql \
        apps/server/internal/platform/database/sqlc/checkledger.sql.go
git commit -m "refactor(checkledger): read GetCheckLedger from check_financials"
```

---

### Task 3: Adopt shared views in `sql/queries/shift.sql`

**Files (modify):**
- `apps/server/sql/queries/shift.sql`
- `apps/server/internal/platform/database/sqlc/shift.sql.go` (generated by `sqlc generate`)

- [ ] **Step 1: Update `GetShiftReconciliationTotals` in `apps/server/sql/queries/shift.sql`**

Keep the gross `payments` and `payment_voids` subqueries unchanged (Shift snapshots freeze gross and void totals separately). Replace both `refunds JOIN refund_completions` subqueries (`cash_refund_vnd` and `manual_qr_refund_vnd`) with `completed_refunds`:

```sql
    (SELECT COALESCE(SUM(r.amount_vnd), 0)::BIGINT
     FROM completed_refunds AS r, shift
     WHERE r.sales_shift_id = shift.shift_id
       AND r.method = 'CASH') AS cash_refund_vnd,
```
and:
```sql
    (SELECT COALESCE(SUM(r.amount_vnd), 0)::BIGINT
     FROM completed_refunds AS r, shift
     WHERE r.sales_shift_id = shift.shift_id
       AND r.method = 'MANUAL_QR') AS manual_qr_refund_vnd;
```

- [ ] **Step 2: Update `GetGlobalShiftClosureBlockers` in `apps/server/sql/queries/shift.sql`**

1. Remove the `live_check_financials` CTE and join `live_check_obligations` directly to `check_financials`:
   ```sql
   ((SELECT COALESCE(SUM(GREATEST(cf.valid_payment_vnd
                                  - cf.completed_live_refund_vnd
                                  - (cf.base_charge_vnd - cf.discount_vnd
                                     - cf.live_adjustment_vnd),
                                  0)), 0)::BIGINT
     FROM live_check_obligations AS lc
     JOIN check_financials AS cf ON cf.check_id = lc.check_id)
    + (SELECT unresolved_post_sale_adjustment_vnd FROM post_sale))::BIGINT
       AS unresolved_correction_vnd,
   ```
2. In the `post_sale` CTE, replace `JOIN refunds AS r ON r.id = raa.refund_id JOIN refund_completions AS rc ON rc.refund_id = r.id` with `JOIN completed_refunds AS r ON r.id = raa.refund_id`.
3. In the `awaiting_submission_count` subquery, keep direct lookups on `ca.check_id` (do **not** join `check_financials`), switching to `valid_payments` and `completed_refunds`:
   ```sql
             AND COALESCE((SELECT SUM(p.applied_amount_vnd)
                           FROM valid_payments AS p
                           WHERE p.check_id = ca.check_id), 0)
               - COALESCE((SELECT SUM(r.amount_vnd)
                           FROM completed_refunds AS r
                           WHERE r.check_id = ca.check_id
                             AND r.completed_sale_id IS NULL), 0) > 0))::BIGINT
   ```
4. Leave `pending_refund_count` (`NOT EXISTS (SELECT 1 FROM refund_completions ...)`) unchanged.

- [ ] **Step 3: Regenerate sqlc and run `internal/shift` integration tests**

Run from `apps/server`:
```powershell
sqlc generate
git diff internal/platform/database/sqlc/shift.sql.go
$env:TEST_DATABASE_URL = 'postgres://cafe_pos:cafe_pos_dev@localhost:5432/cafe_pos_w68_test?sslmode=disable'
go test -count=1 -p 2 -tags=integration ./internal/shift/...
```

- [ ] **Step 4: Commit Task 3**

```bash
git add apps/server/sql/queries/shift.sql \
        apps/server/internal/platform/database/sqlc/shift.sql.go
git commit -m "refactor(shift): adopt shared money views in shift queries"
```

---

### Task 4: Adopt shared views in `sql/queries/sales.sql`

**Files (modify):**
- `apps/server/sql/queries/sales.sql`
- `apps/server/internal/platform/database/sqlc/sales.sql.go` (generated by `sqlc generate`)

- [ ] **Step 1: Update `CountValidPaymentsForChecks` (`sales.sql:682`)**

```sql
SELECT count(*)::BIGINT AS payment_count
FROM valid_payments AS p
WHERE p.check_id = ANY($1::uuid[]);
```

- [ ] **Step 2: Update `ListCompletedSaleSummaries` (`sales.sql:942`)**

1. In the `page` CTE's `method` filter, replace `FROM payments AS p JOIN checks AS c ... AND NOT EXISTS (payment_voids)` with:
   ```sql
      AND (sqlc.narg('method')::text IS NULL
           OR EXISTS (SELECT 1
                      FROM valid_payments AS p
                      JOIN checks AS c ON c.id = p.check_id
                      WHERE c.service_session_id = ss.id
                        AND p.method = sqlc.narg('method')::text))
   ```
2. Replace the `charge_vnd` and `paid_vnd` correlated subqueries with a single `CROSS JOIN LATERAL` over `check_financials` (scanning `checks` once per session instead of four times, reducing buffer hits by 15–23%):
   ```sql
   FROM page AS p
   JOIN staff_identities AS si ON si.id = p.completed_by_staff_identity_id
   CROSS JOIN LATERAL (
       SELECT COALESCE(SUM(cf.base_charge_vnd - cf.discount_vnd - cf.live_adjustment_vnd), 0)::BIGINT AS charge_vnd,
              COALESCE(SUM(cf.valid_payment_vnd), 0)::BIGINT AS paid_vnd
       FROM check_financials AS cf
       WHERE cf.service_session_id = p.service_session_id
   ) AS m
   ```
   Project `m.charge_vnd` and `m.paid_vnd` in the outer `SELECT`.
3. Update `refunded_vnd` to read `completed_refunds` (do **not** use `check_financials.completed_live_refund_vnd`, because `refunded_vnd` includes both live and post-sale completed Refunds):
   ```sql
       COALESCE((SELECT SUM(r.amount_vnd)
                 FROM completed_refunds AS r
                 JOIN checks AS c ON c.id = r.check_id
                 WHERE c.service_session_id = p.service_session_id), 0)::BIGINT
           AS refunded_vnd,
   ```
4. Update `methods` to read `valid_payments`:
   ```sql
       ARRAY(SELECT DISTINCT pay.method
             FROM valid_payments AS pay
             JOIN checks AS c ON c.id = pay.check_id
             WHERE c.service_session_id = p.service_session_id
             ORDER BY pay.method ASC)::text[] AS methods,
   ```
5. Leave `has_corrections` unchanged (`EXISTS ... JOIN payment_voids`, `EXISTS ... FROM refunds`, `EXISTS ... FROM charge_adjustments`).

- [ ] **Step 3: Update `GetSessionHeldMoney` (`sales.sql:1526`)**

Adopt `valid_payments` and `completed_refunds` directly (do **not** join `check_financials`):

```sql
SELECT
    COALESCE((SELECT SUM(p.applied_amount_vnd)
              FROM valid_payments AS p
              JOIN checks AS c ON c.id = p.check_id
              WHERE c.service_session_id = sqlc.arg(service_session_id)::uuid), 0)::BIGINT
        AS valid_payment_vnd,
    COALESCE((SELECT SUM(r.amount_vnd)
              FROM completed_refunds AS r
              JOIN checks AS c ON c.id = r.check_id
              WHERE c.service_session_id = sqlc.arg(service_session_id)::uuid
                AND r.completed_sale_id IS NULL), 0)::BIGINT
        AS completed_refund_vnd,
    (SELECT count(*)
     FROM refunds AS r
     JOIN checks AS c ON c.id = r.check_id
     WHERE c.service_session_id = sqlc.arg(service_session_id)::uuid
       AND NOT EXISTS (SELECT 1 FROM refund_completions AS rc
                       WHERE rc.refund_id = r.id))::BIGINT
        AS pending_refund_count;
```

- [ ] **Step 4: Regenerate sqlc and run `internal/sales` integration tests**

Run from `apps/server`:
```powershell
sqlc generate
git diff internal/platform/database/sqlc/sales.sql.go
$env:TEST_DATABASE_URL = 'postgres://cafe_pos:cafe_pos_dev@localhost:5432/cafe_pos_w68_test?sslmode=disable'
go test -count=1 -p 2 -tags=integration ./internal/sales/...
```
Verify `ListCompletedSaleSummariesRow.ChargeVnd` and `.PaidVnd` remain `int64` (non-nullable).

- [ ] **Step 5: Commit Task 4**

```bash
git add apps/server/sql/queries/sales.sql \
        apps/server/internal/platform/database/sqlc/sales.sql.go
git commit -m "refactor(sales): adopt shared money views in sales queries"
```

---

### Task 5: Adopt `valid_payments` and `completed_refunds` in `sql/queries/guestorder.sql`

**Files (modify):**
- `apps/server/sql/queries/guestorder.sql`
- `apps/server/internal/platform/database/sqlc/guestorder.sql.go` (generated by `sqlc generate`)

- [ ] **Step 1: Update `ListGuestSessionChecksSummary` (`guestorder.sql:216`)**

Keep `FROM checks c` directly (do **not** join `check_financials`, which adds a redundant `checks` PK lookup) and replace the two inline money predicates with `valid_payments` and `completed_refunds`:

```sql
SELECT c.id,
       c.service_session_id,
       c.state,
       c.transfer_reference,
       c.charge_vnd,
       (
           COALESCE((
               SELECT SUM(p.applied_amount_vnd)::bigint
               FROM valid_payments p
               WHERE p.check_id = c.id
           ), 0)::bigint
           -
           COALESCE((
               SELECT SUM(r.amount_vnd)::bigint
               FROM completed_refunds r
               WHERE r.check_id = c.id
                 AND r.completed_sale_id IS NULL
           ), 0)::bigint
       )::bigint AS effective_received_vnd
FROM checks c
JOIN service_sessions s ON s.id = c.service_session_id
WHERE c.service_session_id = ANY(sqlc.arg(session_ids)::uuid[])
  AND s.state = 'ACTIVE'
  AND c.state NOT IN ('MERGED', 'ABANDONED')
ORDER BY c.created_at ASC, c.id ASC;
```

- [ ] **Step 2: Regenerate sqlc and run `internal/guestorder` integration tests**

Run from `apps/server`:
```powershell
sqlc generate
git diff internal/platform/database/sqlc/guestorder.sql.go
$env:TEST_DATABASE_URL = 'postgres://cafe_pos:cafe_pos_dev@localhost:5432/cafe_pos_w68_test?sslmode=disable'
go test -count=1 -p 2 -tags=integration ./internal/guestorder/...
```

- [ ] **Step 3: Commit Task 5**

```bash
git add apps/server/sql/queries/guestorder.sql \
        apps/server/internal/platform/database/sqlc/guestorder.sql.go
git commit -m "refactor(guestorder): adopt valid_payments and completed_refunds"
```

---

### Task 6: Adopt shared views across all 12 affected queries in `sql/queries/reports.sql`

**Files (modify):**
- `apps/server/sql/queries/reports.sql`
- `apps/server/internal/platform/database/sqlc/reports.sql.go` (generated by `sqlc generate`)

- [ ] **Step 1: Update the 12 queries in `apps/server/sql/queries/reports.sql`**

Apply these exact substitutions across `reports.sql`:

1. **`ReportsGetOverviewTotals` (`:16`):**
   - In `sold_units`: replace `JOIN preparation_units AS pu ON pu.order_item_id = oi.id` and `AND pu.priority <> 'REMAKE' AND NOT EXISTS (preparation_cancellations)` with `JOIN billable_preparation_units AS pu ON pu.order_item_id = oi.id`.
   - Rename CTE `valid_payments` → `period_payments` reading `FROM valid_payments AS p WHERE p.received_at >= ... AND p.received_at < ...`.
   - Rename CTE `completed_refunds` → `period_refunds` reading `FROM completed_refunds AS r WHERE r.completed_at >= ... AND r.completed_at < ...`.
   - Update the final `SELECT` references from `valid_payments` / `completed_refunds` to `period_payments` / `period_refunds`.
2. **`ReportsGetLiveActiveSummary` (`:101`):**
   - Replace `FROM payments AS p ... AND NOT EXISTS (payment_voids)` with `FROM valid_payments AS p ...`.
   - Replace `FROM refunds AS r JOIN refund_completions AS rc ON rc.refund_id = r.id ...` with `FROM completed_refunds AS r ...`.
3. **`ReportsGetPaymentMethodTotals` (`:130`):**
   - Rename CTE `valid_payments` → `period_payments` reading `FROM valid_payments AS p WHERE p.received_at >= ... AND p.received_at < ... GROUP BY p.method`.
   - Rename CTE `completed_refunds` → `period_refunds` reading `FROM completed_refunds AS r WHERE r.completed_at >= ... AND r.completed_at < ... GROUP BY r.method`.
   - Update the `LEFT JOIN` targets in the final `SELECT` to `period_payments AS vp` and `period_refunds AS cr`.
4. **`ReportsGetServiceModeTotals` (`:171`):**
   - In `sold_mode_units`: replace `JOIN preparation_units AS pu ... WHERE pu.priority <> 'REMAKE' AND NOT EXISTS (preparation_cancellations)` with `JOIN billable_preparation_units AS pu ON pu.order_item_id = oi.id`.
5. **`ReportsGetOverviewDaily` (`:250`):**
   - In `sold_daily_units`: replace `preparation_units` + `WHERE pu.priority <> 'REMAKE' AND NOT EXISTS (preparation_cancellations)` with `JOIN billable_preparation_units AS pu ON pu.order_item_id = oi.id`.
   - In `daily_payments`: replace `FROM payments AS p ... AND NOT EXISTS (payment_voids)` with `FROM valid_payments AS p WHERE p.received_at >= ... AND p.received_at < ...`.
   - In `daily_refunds`: replace `FROM refunds AS r JOIN refund_completions AS rc ... WHERE rc.completed_at ...` with `FROM completed_refunds AS r WHERE r.completed_at ...` (and use `r.completed_at` in the `day` expression).
6. **`ReportsGetOverviewHourly` (`:365`):**
   - In `sold_hourly_units`: replace `preparation_units` + `WHERE pu.priority <> 'REMAKE' AND NOT EXISTS (preparation_cancellations)` with `JOIN billable_preparation_units AS pu ON pu.order_item_id = oi.id`.
7. **`ReportsGetProductUnitsBySize` (`:446`):**
   - In `sold_units`: replace `JOIN preparation_units AS pu ... AND pu.priority <> 'REMAKE' AND NOT EXISTS (preparation_cancellations)` with `JOIN billable_preparation_units AS pu ON pu.order_item_id = oi.id`.
8. **`ReportsGetModifierSales` (`:570`):**
   - In `billable_units`: replace `JOIN preparation_units AS pu ... AND pu.priority <> 'REMAKE' AND NOT EXISTS (preparation_cancellations)` with `JOIN billable_preparation_units AS pu ON pu.order_item_id = oi.id`.
9. **`ReportsGetShiftSalesSummary` (`:754`):**
   - In `sold_units`: replace `JOIN preparation_units AS pu ... AND pu.priority <> 'REMAKE' AND NOT EXISTS (preparation_cancellations)` with `JOIN billable_preparation_units AS pu ON pu.order_item_id = oi.id`.
   - In `refunded_vnd` subquery: replace `FROM refunds AS r JOIN refund_completions AS rc ON rc.refund_id = r.id WHERE r.sales_shift_id = ...` with `FROM completed_refunds AS r WHERE r.sales_shift_id = ...`.
10. **`ReportsGetLossesByKindAndReason` (`:867`):**
    - In the `'REFUND'` `UNION ALL` branch: replace `FROM refunds AS r JOIN refund_completions AS rc ON rc.refund_id = r.id WHERE rc.completed_at >= ... AND rc.completed_at < ...` with `FROM completed_refunds AS r WHERE r.completed_at >= ... AND r.completed_at < ...`.
11. **`ReportsListRecentIncidents` (`:933`):**
    - In the `'REFUND'` `UNION ALL` branch: replace `rc.completed_at` with `r.completed_at` (in both `SELECT` and `WHERE`) and `FROM refunds AS r JOIN refund_completions AS rc ON rc.refund_id = r.id` with `FROM completed_refunds AS r`.
12. **`ReportsGetStaffActivity` (`:1155`):**
    - In `payments_by_staff`: replace `FROM payments AS p ... AND NOT EXISTS (payment_voids)` with `FROM valid_payments AS p WHERE p.received_at >= ... AND p.received_at < ...`.
    - In `refunds_by_staff`: replace `FROM refunds AS r JOIN refund_completions AS rc ON rc.refund_id = r.id WHERE rc.completed_at >= ... AND rc.completed_at < ...` with `FROM completed_refunds AS r WHERE r.completed_at >= ... AND r.completed_at < ...`.

- [ ] **Step 2: Regenerate sqlc and run `internal/reports` integration tests**

Run from `apps/server`:
```powershell
sqlc generate
git diff internal/platform/database/sqlc/reports.sql.go
$env:TEST_DATABASE_URL = 'postgres://cafe_pos:cafe_pos_dev@localhost:5432/cafe_pos_w68_test?sslmode=disable'
go test -count=1 -p 2 -tags=integration ./internal/reports/...
```

- [ ] **Step 3: Commit Task 6**

```bash
git add apps/server/sql/queries/reports.sql \
        apps/server/internal/platform/database/sqlc/reports.sql.go
git commit -m "refactor(reports): adopt shared money views across report queries"
```

---

### Task 7: Record ADR-095 and add static SQL guard test

**Files (modify/create):**
- `spec/decisions.md`
- `apps/server/internal/platform/database/money_views_guard_test.go`

- [ ] **Step 1: Add ADR-095 to `spec/decisions.md` and update ADR-046 status**

1. In `spec/decisions.md`, update ADR-046's `Status:` line to:
   ```markdown
   * **Status:** Accepted, amended by issue #67 (the obligation fields are no longer Shift terms); clarified by ADR-095 (reading shared SQL views in `shift.sql` still satisfies it)
   ```
2. Insert the drafted `## ADR-095: Shared money facts are defined once as read-only PostgreSQL views` block from spec section 7 in numeric order between ADR-094 (if present) and ADR-096.

- [ ] **Step 2: Create `apps/server/internal/platform/database/money_views_guard_test.go`**

Write a fast unit test (no `//go:build integration` tag, matching `internal/checkledger/ownership_test.go`) that reads every `apps/server/sql/queries/*.sql` file (relative path `../../../sql/queries/*.sql` from `internal/platform/database`), strips `--` line comments, and asserts zero matches for:
- `(?is)\bNOT\s+EXISTS\s*\(\s*SELECT\s+1\s+FROM\s+payment_voids\b` → error: `"use valid_payments view instead of NOT EXISTS on payment_voids"`
- `(?is)(LEFT\s+(?:OUTER\s+)?)?JOIN\s+refund_completions\b` (Go RE2 has no lookbehind; fail whenever group 1 is empty!) → error: `"use completed_refunds view instead of inner JOIN refund_completions"`
- `(?is)\bNOT\s+EXISTS\s*\(\s*SELECT\s+1\s+FROM\s+preparation_cancellations\b` → error: `"use billable_preparation_units view instead of NOT EXISTS on preparation_cancellations"`
- `(?is)\bSUM\s*\(\s*\w+\.quantity(?:::BIGINT)?\s*\*\s*\w+\.unit_price_vnd\s*\)` → error: `"use check_financials view instead of summing charge_allocations * unit_price_vnd"`

- [ ] **Step 3: Run unit tests, `go vet`, and `golangci-lint` (if installed)**

Run from `apps/server`:
```powershell
go test -count=1 ./internal/platform/database/...
go vet ./...
```
Optionally re-run integration tests for the two most central packages together (`-p 2`):
```powershell
$env:TEST_DATABASE_URL = 'postgres://cafe_pos:cafe_pos_dev@localhost:5432/cafe_pos_w68_test?sslmode=disable'
go test -count=1 -p 2 -tags=integration ./internal/checkledger/... ./internal/shift/...
```

- [ ] **Step 4: Commit Task 7**

```bash
git add spec/decisions.md \
        apps/server/internal/platform/database/money_views_guard_test.go
git commit -m "docs(adr): record ADR-095 and guard against duplicated money predicates"
```
