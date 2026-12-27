# Shared Money Facts in SQL — Design

Issue: #68. Date: 2026-12-27. Record: ADR-095 (draft in section 7), clarifying ADR-046.
Baseline: `origin/master` (`a4db8f2`, which includes #67) combined with PR #77 (`origin/Mirai3103/issue-64`, `11138ca`, adding `internal/checkledger` and `sql/queries/checkledger.sql`). Migration number `000035` is reserved by PR #76 (`origin/Mirai3103/issue-60`, `a3b5a9d`), so this work takes `000036`.

Paths are relative to `apps/server` unless they start with `spec/` or `docs/`.

---

## 1. Problem and goal

Core money predicates are copied by hand across `sql/queries/*.sql`. Today all copies agree on the business rules, so the risk is drift whenever a new correction kind or reversal rule is added.

After this change:

- Four shared, read-only SQL views live beside the existing `effective_check_discounts` view and `preparation_unit_discounts(UUID[])` function from migration `000034`:
  1. `valid_payments` — standing (non-voided) Payments.
  2. `completed_refunds` — Refunds that have a completion record.
  3. `billable_preparation_units` — `STANDARD` (non-`REMAKE`) Preparation Units without a Cancellation.
  4. `check_financials` — per-Check live financial breakdown (base charge, discounts, live adjustments, payments/voids, and completed live Refunds), built on top of `valid_payments` and `completed_refunds`.
- Every query whose measured plan stays at parity adopts the views. Queries where adopting a view adds redundant work or would obscure distinct semantics (e.g., `LEFT JOIN` presentation queries, gross-vs-void Shift snapshots, or single-fact live received sums) keep their explicit SQL and are documented here.
- Void, Refund, Cancellation, Waste, Comp, and Remake edge cases are tested once per fact directly against the views, and a static SQL lint test guards against re-introducing raw duplicated predicates.
- Every query returns identical rows and values; no HTTP API, Swagger, web client, table schema, or lock order changes.

### Non-goals

- Changing `preparation_unit_discounts(UUID[])` or `effective_check_discounts` (both already have one definition in `000034`).
- Rewriting `GetGlobalShiftClosureBlockers`'s `live_check_obligations` scope (scanning only Checks that ever had a `LIVE_CHECK` adjustment); changing which Checks are scanned is a semantic change outside this refactor.
- Removing the unused `SumCheckPayments` query in `sql/queries/sales.sql:644` (it sums all payments without void filtering and has no callers).
- Fixing the pre-existing generic-plan regression inside `preparation_unit_discounts(UUID[])` observed during benchmarking (section 4.5).

---

## 2. Current inventory (after #67 and #64)

Issue #68 counted copies at commit `a58cb9f`. Since then, #67 removed the three obligation subqueries from `GetShiftReconciliationTotals`, and #64 replaced `preparation.sql:GetPreparationCheckFinancials` and `sales.sql:SumCheckAllocatedCharge` with `checkledger.sql:GetCheckLedger`.

### 2.1 Non-voided Payment (`NOT EXISTS` form: 13 copies across 10 queries)

Evolution: 15 copies across 12 queries at `a58cb9f` → 14 across 11 after #67 → **13 across 10** after #64.

| # | File & line | Query | Copies | How it is used |
|---|---|---|---|---|
| 1 | `sql/queries/guestorder.sql:216` | `ListGuestSessionChecksSummary` | 1 | `SUM(applied_amount_vnd)` for `check_id = c.id` |
| 2 | `sql/queries/reports.sql:16` | `ReportsGetOverviewTotals` | 1 | `SUM(applied_amount_vnd)` in `received_at ∈ [from, to)` |
| 3 | `sql/queries/reports.sql:101` | `ReportsGetLiveActiveSummary` | 1 | `SUM(applied_amount_vnd)` for `ACTIVE` Service Sessions |
| 4 | `sql/queries/reports.sql:130` | `ReportsGetPaymentMethodTotals` | 1 | `COUNT`, `SUM(applied_amount_vnd)` grouped by `method` in `[from, to)` |
| 5 | `sql/queries/reports.sql:250` | `ReportsGetOverviewDaily` | 1 | Daily `SUM(applied_amount_vnd)` by `method` in `[from, to)` |
| 6 | `sql/queries/reports.sql:1155` | `ReportsGetStaffActivity` | 1 | Per-staff `COUNT`, `SUM(applied_amount_vnd)` in `[from, to)` |
| 7 | `sql/queries/sales.sql:682` | `CountValidPaymentsForChecks` | 1 | `COUNT(*)` for `check_id = ANY($1)` (Session Merge guard) |
| 8 | `sql/queries/sales.sql:942` | `ListCompletedSaleSummaries` | 3 | (a) `EXISTS` method filter in `page`; (b) `paid_vnd`; (c) distinct `methods` array |
| 9 | `sql/queries/sales.sql:1526` | `GetSessionHeldMoney` | 1 | `SUM(applied_amount_vnd)` across a Session's Checks |
| 10 | `sql/queries/shift.sql:167` | `GetGlobalShiftClosureBlockers` | 2 | (a) `live_check_financials` CTE; (b) `awaiting_submission_count` |

**Queries that touch `payments` / `payment_voids` differently (not copies of this predicate):**

- `checkledger.sql:1` `GetCheckLedger`: reads `original_payment_vnd` (`SUM(p.applied_amount_vnd)`), `voided_payment_vnd` (`SUM(pv.amount_vnd)` — note `pv.amount_vnd`, not `p.applied_amount_vnd`), and `mismatched_voids` (`COUNT(*) WHERE pv.amount_vnd <> p.applied_amount_vnd`) separately so `checkledger.Open` fails with `ErrInvariant` (500) if a corrupt partial Void exists.
- `shift.sql:69` `GetShiftReconciliationTotals`: reads gross `cash_payment_vnd` / `manual_qr_payment_vnd` and `cash_payment_void_vnd` / `manual_qr_payment_void_vnd` (`SUM(p.applied_amount_vnd)` joined to `payment_voids`) separately because `shift_reconciliations` and `shift_closures` freeze gross and void totals as distinct columns.
- `sales.sql:529` `ListCheckPayments` and `sales.sql:549` `ListCheckPaymentsByCheckIDs`: `LEFT JOIN payment_voids` so voided Payments remain visible in projections with their void metadata.
- `sales.sql:677` `CountPaymentsForChecks`: intentionally counts *all* Payments (including voided) to block Split/Merge on any Check that ever received a Payment.
- `sales.sql:942` `ListCompletedSaleSummaries` (`has_corrections`): checks `EXISTS (... JOIN payment_voids)` to flag whether a sale had any void.
- `reports.sql:867`, `reports.sql:933`, `reports.sql:1155` (`voids_by_staff`): read `payment_voids` directly as loss/incident/activity events.

### 2.2 Completed Refund (`JOIN refund_completions` form: 17 copies across 14 queries)

| # | File & line | Query | Copies | Scope filter |
|---|---|---|---|---|
| 1 | `sql/queries/checkledger.sql:1` | `GetCheckLedger` | 1 | Live only (`r.completed_sale_id IS NULL`) |
| 2 | `sql/queries/guestorder.sql:216` | `ListGuestSessionChecksSummary` | 1 | Live only (`r.completed_sale_id IS NULL`) |
| 3 | `sql/queries/reports.sql:16` | `ReportsGetOverviewTotals` | 1 | All (`rc.completed_at ∈ [from, to)`) |
| 4 | `sql/queries/reports.sql:101` | `ReportsGetLiveActiveSummary` | 1 | Active sessions (live by state invariant; no `completed_sale_id` predicate) |
| 5 | `sql/queries/reports.sql:130` | `ReportsGetPaymentMethodTotals` | 1 | All (`rc.completed_at ∈ [from, to)`) |
| 6 | `sql/queries/reports.sql:250` | `ReportsGetOverviewDaily` | 1 | All (`rc.completed_at ∈ [from, to)`) |
| 7 | `sql/queries/reports.sql:754` | `ReportsGetShiftSalesSummary` | 1 | All in Shift (`r.sales_shift_id = $1`) |
| 8 | `sql/queries/reports.sql:867` | `ReportsGetLossesByKindAndReason` | 1 | All (`rc.completed_at ∈ [from, to)`) |
| 9 | `sql/queries/reports.sql:933` | `ReportsListRecentIncidents` | 1 | All (`rc.completed_at ∈ [from, to)`) |
| 10 | `sql/queries/reports.sql:1155` | `ReportsGetStaffActivity` | 1 | All (`rc.completed_at ∈ [from, to)`) |
| 11 | `sql/queries/sales.sql:942` | `ListCompletedSaleSummaries` | 1 | All on Session's Checks (live + post-sale) |
| 12 | `sql/queries/sales.sql:1526` | `GetSessionHeldMoney` | 1 | Live only (`r.completed_sale_id IS NULL`) |
| 13 | `sql/queries/shift.sql:69` | `GetShiftReconciliationTotals` | 2 | All in Shift (`CASH` and `MANUAL_QR`) |
| 14 | `sql/queries/shift.sql:167` | `GetGlobalShiftClosureBlockers` | 3 | (a) `live_check_financials` (live only); (b) `post_sale` via `refund_adjustment_allocations`; (c) `awaiting_submission_count` (live only) |

**Notable difference across copies:** live Check queries (`GetCheckLedger`, `ListGuestSessionChecksSummary`, `GetSessionHeldMoney`, and the live branches of `GetGlobalShiftClosureBlockers`) filter `completed_sale_id IS NULL` so post-sale Refunds never reduce a closed sale's Check receipt; cashflow, Shift, and Completed Sale summary queries intentionally sum both live and post-sale completed Refunds. Therefore `completed_refunds` exposes `completed_sale_id` and does **not** filter it; `check_financials.completed_live_refund_vnd` applies `completed_sale_id IS NULL`.

**Queries that read pending Refunds (must not use `completed_refunds`):**

- `LEFT JOIN refund_completions` (6): `sales.sql:1254` `LockRefundForConfirmation`, `:1284` `ListCheckRefunds`, `:1302` `ListCheckRefundsByCheckIDs`, `:1352` `ListPaymentRefundAllocations`, `:1369` `ListAdjustmentRefundAllocations`, `:1384` `ListCompletedSalePostSaleCorrections`.
- `NOT EXISTS (SELECT 1 FROM refund_completions ...)` (2): `sales.sql:1526` `GetSessionHeldMoney` (`pending_refund_count`), `shift.sql:167` `GetGlobalShiftClosureBlockers` (`pending_refund_count`).

### 2.3 Billable Preparation Unit (7 copies, all in `reports.sql`)

| # | File & line | Query | Predicate |
|---|---|---|---|
| 1 | `sql/queries/reports.sql:16` | `ReportsGetOverviewTotals` | `pu.priority <> 'REMAKE' AND NOT EXISTS (preparation_cancellations)` |
| 2 | `sql/queries/reports.sql:171` | `ReportsGetServiceModeTotals` | Same |
| 3 | `sql/queries/reports.sql:250` | `ReportsGetOverviewDaily` | Same |
| 4 | `sql/queries/reports.sql:365` | `ReportsGetOverviewHourly` | Same |
| 5 | `sql/queries/reports.sql:446` | `ReportsGetProductUnitsBySize` | Same |
| 6 | `sql/queries/reports.sql:570` | `ReportsGetModifierSales` | Same |
| 7 | `sql/queries/reports.sql:754` | `ReportsGetShiftSalesSummary` | Same |

**Notes and related non-copies:**

- Migration `000013` enforces `CHECK (priority IN ('STANDARD', 'REMAKE'))`, so `pu.priority = 'STANDARD'` and `pu.priority <> 'REMAKE'` filter the exact same rows (231 `REMAKE` rows excluded at 90 days; 933 at 365 days) with identical query plans (no index exists on `priority`). Using `pu.priority = 'STANDARD'` matches `preparation_unit_discounts` in `000034` and stays safe if a future non-billable priority is ever added.
- A `WASTED` `STANDARD` unit (whether remade or comped) **remains billable** in gross sales: its Remake is excluded (`priority = 'REMAKE'`), and any Comp reduces net revenue via `charge_adjustments`.
- `preparation_unit_discounts(UUID[])` (`000034_add_promotion_campaigns.sql:188`) filters `pu.priority = 'STANDARD'` *without* excluding cancelled units, because it must include cancelled units in `units` to compute `discount_releases` and the remaining unadjusted units on an allocation. It must not switch to `billable_preparation_units`.
- `preparation.sql:356` `ResolveCancellationUnits` and `sales.sql:1107` `ResolveCompSource` check `priority = 'STANDARD'` to map a unit being cancelled or comped onto its `charge_allocation`. They operate on the unit before/during correction and are not copies of the billable-unit read predicate.

### 2.4 Per-Check financial breakdown (3 full copies + 2 partial received-money copies)

Evolution: 3 full per-Check copies at `a58cb9f` (`preparation.sql:GetPreparationCheckFinancials`, `shift.sql:GetShiftReconciliationTotals`, `shift.sql:GetGlobalShiftClosureBlockers`, plus `sales.sql:ListCompletedSaleSummaries` at Session grain) → 2 per-Check + 1 Session-grain after #67 → **3 full copies** after #64:

| # | File & line | Query | Terms read | Differences |
|---|---|---|---|---|
| 1 | `sql/queries/checkledger.sql:1` | `GetCheckLedger` (1 Check) | `base_charge`, `discount`, `live_adjustment`, `original_payment`, `voided_payment` (`pv.amount_vnd`), `mismatched_voids`, `completed_live_refund` | Reads original/voided/mismatched separately for Go invariant verification; passes stored `charge_vnd` and `discounts_locked` |
| 2 | `sql/queries/shift.sql:167` | `GetGlobalShiftClosureBlockers` (all Checks w/ `LIVE_CHECK` adjustment) | `base_charge`, `discount`, `live_adjustment`, `valid_payment`, `completed_live_refund` | Sums `GREATEST(valid_payment - completed_live_refund - (base - discount - live_adj), 0)` |
| 3 | `sql/queries/sales.sql:942` | `ListCompletedSaleSummaries` (page of 20 Sessions) | `base_charge`, `discount`, `live_adjustment`, `valid_payment`, plus **all** `completed_refunds` (live + post-sale) | Sums across all Checks of `p.service_session_id`; `refunded_vnd` intentionally includes post-sale Refunds |

Partial received-money copies (do not compute `base_charge`, `discount`, or `live_adjustment`):
- `guestorder.sql:216` `ListGuestSessionChecksSummary`: reads stored `checks.charge_vnd` and `checks.transfer_reference`, computing only `valid_payment_vnd - completed_live_refund_vnd`.
- `sales.sql:1526` `GetSessionHeldMoney`: reads Session-wide `valid_payment_vnd`, live `completed_refund_vnd`, and `pending_refund_count`.
- `shift.sql:167` `GetGlobalShiftClosureBlockers` (`awaiting_submission_count`): tests `valid_payment_vnd - completed_live_refund_vnd > 0` for `ca.check_id`.

---

## 3. Chosen SQL definitions (`000036_create_shared_money_views.sql`)

All four facts are expressed as plain, rerunnable `CREATE OR REPLACE VIEW` definitions with explicit column lists (never `SELECT *`, so future `ALTER TABLE` additions cannot change view column shapes unexpectedly and `sqlc` types remain explicit and non-null). None uses `GROUP BY`, `DISTINCT`, `LIMIT`, or window functions at the view level, so PostgreSQL pulls every view directly into the calling query tree, pushes predicates down onto base-table indexes, and prunes unused correlated subqueries.

### 3.1 `valid_payments` (VIEW)

```sql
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
```

### 3.2 `completed_refunds` (VIEW)

```sql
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
```

### 3.3 `billable_preparation_units` (VIEW)

```sql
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
```

*Why a 1-table view instead of joining `order_items`, `orders`, and `committed_items`:* both shapes produced identical plans and buffers (`60,047` buffers on `ReportsGetOverviewTotals`), so joining four tables buys zero speed while shadowing `category_name`/`item_name`/`size_name` between `preparation_units` and `committed_items` and forcing callers that only need `order_item_id` to pay for `committed_items`. Keeping the view at `preparation_units` grain mirrors `valid_payments`.

### 3.4 `check_financials` (VIEW — correlated scalar subqueries, matching `effective_check_discounts`)

```sql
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

**Key properties verified with `EXPLAIN (ANALYZE, BUFFERS)`:**

1. **Composition without duplication:** `valid_payment_vnd` reads `valid_payments`, and `completed_live_refund_vnd` reads `completed_refunds`, so the non-voided and completed-refund rules exist once in the schema.
2. **Unused subquery pruning:** PostgreSQL pulls `check_financials` up into the caller and drops unreferenced targetlist subqueries completely:
   - `GetCheckLedger` selects `original_payment_vnd`, `voided_payment_vnd`, `mismatched_voids` (for `checkledger.Open`'s partial-void invariant check) and never evaluates `valid_payment_vnd` (7 SubPlans, exact match to before).
   - `GetGlobalShiftClosureBlockers` selects `base_charge_vnd`, `discount_vnd`, `live_adjustment_vnd`, `valid_payment_vnd`, `completed_live_refund_vnd` and never evaluates `original_payment_vnd`, `voided_payment_vnd`, or `mismatched_voids` (5 SubPlans, exact match to before).
   - `ListCompletedSaleSummaries` selects `base_charge_vnd`, `discount_vnd`, `live_adjustment_vnd`, `valid_payment_vnd` inside `CROSS JOIN LATERAL` (aggregate with no `GROUP BY` always yields exactly 1 row, so it is semantically identical to `LEFT JOIN LATERAL ... ON true` while preserving non-null `int64` types in `sqlc`) and never evaluates `original_payment_vnd`, `voided_payment_vnd`, `mismatched_voids`, or `completed_live_refund_vnd` (scanning `checks` once per session instead of four times).
3. **Why alternatives were rejected:**
   - **Grouped-join view (`LEFT JOIN (SELECT check_id, SUM(...) GROUP BY check_id)`):** PostgreSQL cannot push correlated join keys into grouped subqueries, so `ListCompletedSaleSummaries` falls back to full-table sequential scans of `charge_allocations`, `committed_items`, `check_discounts`, and `payments`: **75.9× slower at 90 days (`77.98 ms` vs `1.03 ms`) and 370.5× slower at 365 days (`356.00 ms` vs `0.96 ms`)**.
   - **Set-returning function `check_financials(check_ids UUID[])`:** faster on `GetGlobalShiftClosureBlockers` (`32.02 ms` custom / `26.88 ms` generic vs `81.04 ms` before at 365 days), **but 2.8× slower on `ListCompletedSaleSummaries` (`2.72 ms` vs `0.96 ms` with method filter; `2.31 ms` vs `0.83 ms` without)** because a multi-CTE SQL function cannot prune unused CTEs and incurs per-call planning overhead in custom mode. Because each fact gets one definition and `ListCompletedSaleSummaries` is a hot interactive read whereas `GetGlobalShiftClosureBlockers` runs at Shift close (~2×/day), the correlated view is the single definition that adopts all three full per-Check breakdown sites with zero regression.

---

## 4. Measured query plans (before vs after)

### 4.1 Benchmark setup

Measured on local PostgreSQL 18.7 (`cafe_pos_w68_bench_test`, dropped after benchmarking) with full migrations through `000034_add_promotion_campaigns.sql`, `ANALYZE` after seed, `DISCARD PLANS` before each variant (preventing cross-variant plan-cache contamination), 1 warm-up + 3–5 measured runs per mode (`force_custom_plan` and `force_generic_plan`), and byte-for-byte row equality verified between BEFORE and AFTER on every single query.

Realistic cafe dataset (~100 completed sales/day, ~2.1–2.4 standard units/sale, matching `stock_history.sql`'s scale, plus 5 `ACTIVE` sessions with open checks, voided payment, live refund, pending QR refund, and an awaiting-submission paid draft):

| Table | 90 days (3 months) | 365 days (1 year) |
|---|---|---|
| `sales_shifts` | 181 | 731 |
| `service_sessions` | 9,005 | 36,505 |
| `completed_sales` | 9,000 | 36,500 |
| `checks` (~5% split) | 9,433 | 38,346 |
| `committed_items` / `charge_allocations` | 14,405 | 58,405 |
| `preparation_units` | 19,431 | 78,800 |
| `preparation_cancellations` (~3%) | 589 | 2,409 |
| `preparation_wastes` (~2%) | 390 | 1,565 |
| `preparation_remakes` (60% of wastes) | 231 | 933 |
| `charge_adjustments` (cancel + live/post-sale comp) | 748 | 3,041 |
| `check_discounts` (~25% of checks) / `discount_releases` | 2,314 / 107 | 9,040 / 370 |
| `payments` / `payment_voids` (~2.5%) | 9,481 / 213 | 38,457 / 876 |
| `refunds` / `refund_completions` (incl. 1 pending QR) | 725 / 724 | 2,961 / 2,960 |

### 4.2 Summary table: all 19 adopted queries (365-day dataset, warm cache)

Report window queries use a 30-day window (`[now-30d, now)`) unless noted. `eq` = exact result equality (`OK` for all 19). `buf` = shared buffer hits (all reads 0 on warm cache).

| Query | Views adopted | BEFORE custom (ms / buf) | AFTER custom (ms / buf) | Ratio | BEFORE generic (ms / buf) | AFTER generic (ms / buf) |
|---|---|---:|---:|---:|---:|---:|
| `ReportsGetOverviewTotals[30d]` | `bpu`, `vp`, `cr` | 64.17 / 63,918 | 61.66 / 63,918 | 0.96× | 262.50 / 115,946 | 246.22 / 115,946 |
| `ReportsGetOverviewTotals[365d, no-pud]` | `bpu`, `vp`, `cr` | 121.33 / 5,190 | 121.78 / 5,190 | 1.00× | — | — |
| `ReportsGetLiveActiveSummary` | `vp`, `cr` | 0.30 / 102 | 0.27 / 102 | 0.89× | — | — |
| `ReportsGetPaymentMethodTotals[30d]` | `vp`, `cr` | 1.43 / 364 | 1.46 / 364 | 1.02× | 1.44 / 364 | 1.37 / 364 |
| `ReportsGetServiceModeTotals[30d]` | `bpu` | 60.17 / 59,071 | 60.82 / 59,071 | 1.01× | 244.51 / 111,099 | 238.60 / 111,099 |
| `ReportsGetOverviewDaily[30d]` | `bpu`, `vp`, `cr` | 56.50 / 58,873 | 56.19 / 58,873 | 0.99× | 239.01 / 110,901 | 241.61 / 110,901 |
| `ReportsGetOverviewHourly[30d]` | `bpu` | 55.92 / 58,509 | 52.71 / 58,509 | 0.94× | 234.48 / 110,537 | 248.58 / 110,377 |
| `ReportsGetProductUnitsBySize[30d]` | `bpu` | 53.00 / 58,384 | 52.87 / 58,384 | 1.00× | 236.97 / 110,287 | 236.20 / 110,287 |
| `ReportsGetModifierSales[30d]` | `bpu` | 14.45 / 24,630 | 14.09 / 24,630 | 0.98× | 14.22 / 24,630 | 14.04 / 24,630 |
| `ReportsGetShiftSalesSummary` | `bpu`, `cr` | 3.00 / 2,671 | 2.58 / 2,671 | 0.86× | 1.98 / 2,625 | 1.72 / 2,625 |
| `ReportsGetLossesByKindAndReason[30d]` | `cr` | 0.32 / 108 | 0.33 / 108 | 1.03× | 0.40 / 108 | 0.32 / 108 |
| `ReportsListRecentIncidents[refund,30d]` | `cr` | 0.27 / 553 | 0.34 / 553 | 1.26× (gen 0.91×) | 0.32 / 553 | 0.29 / 553 |
| `ReportsGetStaffActivity[30d]` | `vp`, `cr` | 1.23 / 365 | 1.30 / 365 | 1.06× | 1.20 / 365 | 1.23 / 365 |
| `GetShiftReconciliationTotals` | `cr` | 4.19 / 1,658 | 4.09 / 1,658 | 0.98× | 4.33 / 1,658 | 4.44 / 1,658 |
| `GetGlobalShiftClosureBlockers` | `cf`, `cr`, `vp` | 81.04 / 70,691 | 78.34 / 70,993 | 0.97× | — | — |
| `GetCheckLedger` | `cf` | 0.30 / 42 | 0.29 / 42 | 0.97× | 0.37 / 42 | 0.35 / 42 |
| `ListCompletedSaleSummaries[CASH]` | `cf` (LATERAL), `vp`, `cr` | 0.96 / 1,236 | 1.00 / 1,053 | 1.04× (-15% buf) | 0.92 / 1,236 | 1.13 / 1,053 |
| `ListCompletedSaleSummaries[no-method]` | `cf` (LATERAL), `vp`, `cr` | 0.83 / 809 | 0.57 / 623 | 0.69× (-23% buf) | — | — |
| `CountValidPaymentsForChecks` | `vp` | 0.10 / 21 | 0.09 / 21 | 0.88× | 0.09 / 21 | 0.09 / 21 |
| `GetSessionHeldMoney` | `vp`, `cr` | 0.13 / 18 | 0.17 / 18 | 1.27× (gen 1.08×) | 0.13 / 18 | 0.14 / 18 |
| `ListGuestSessionChecksSummary` | `vp`, `cr` | 0.16 / 51 | 0.16 / 51 | 1.01× | 0.15 / 51 | 0.16 / 51 |

*(Abbreviations: `vp` = `valid_payments`, `cr` = `completed_refunds`, `bpu` = `billable_preparation_units`, `cf` = `check_financials`.)*

### 4.3 90-day dataset highlights (same pattern, exact buffer parity)

At 90 days every `vp`, `cr`, and `bpu` adoption produced **identical buffer counts** to BEFORE (`ReportsGetOverviewTotals[30d]` 49.33 ms → 49.77 ms / 7,398 buf; `ReportsGetModifierSales[30d]` 9.19 ms → 9.37 ms / 903 buf; `GetShiftReconciliationTotals` 1.37 ms → 1.26 ms / 524 buf; `GetCheckLedger` 0.34 ms → 0.31 ms / 47 buf; `CountValidPaymentsForChecks` 0.05 ms → 0.05 ms / 8 buf; `GetSessionHeldMoney` 0.14 ms → 0.14 ms / 17 buf; `ListGuestSessionChecksSummary` 0.22 ms → 0.21 ms / 63 buf). `ListCompletedSaleSummaries[CASH]` dropped from 1,149 buf to 1,045 buf with `check_financials` `LATERAL` (1.03 ms → 1.17 ms), while `GetGlobalShiftClosureBlockers` stayed at parity (20.41 ms / 20,233 buf → 22.23 ms / 20,311 buf).

### 4.4 `check_financials` candidate comparison (365 days)

| Query | BEFORE | Correlated VIEW (`check_financials`) — **ADOPTED** | Grouped VIEW (`check_financials_grouped`) — **REJECTED** | SQL Function (`check_financials_fn(UUID[])`) — **REJECTED** |
|---|---:|---:|---:|---:|
| `GetCheckLedger` (1 Check) | 0.30 ms / 42 buf | **0.29 ms / 42 buf** (0.97×) | 0.23 ms / 34 buf | 0.27 ms / 34 buf (0.89×) |
| `ListCompletedSaleSummaries[CASH]` | 0.96 ms / 1,236 buf | **1.00 ms / 1,053 buf** (1.04×) | **356.00 ms / 3,786 buf (370.5×)** | **2.72 ms** custom / 1.17 ms gen (**2.83×**) |
| `ListCompletedSaleSummaries[no-method]` | 0.83 ms / 809 buf | **0.57 ms / 623 buf** (0.69×) | — | **2.31 ms** custom / 0.86 ms gen (**2.78×**) |
| `GetGlobalShiftClosureBlockers` (2,772 Checks) | 81.04 ms / 70,691 buf | **78.34 ms / 70,993 buf** (0.97×) | 74.89 ms / 4,916 buf (full scans) | 32.02 ms / 6,356 buf (0.40×) |

### 4.5 Queries explicitly NOT adopting a view (and why)

1. **`guestorder.sql:ListGuestSessionChecksSummary` — adopts `valid_payments` and `completed_refunds`, NOT `check_financials`:** the query already scans `checks` to project `transfer_reference`, `created_at`, and stored `charge_vnd`. Joining `check_financials` added a redundant PK lookup on `checks` (`67` vs `51` buffers at 365 days; `74` vs `63` at 90 days). Using `valid_payments` and `completed_refunds` directly eliminates both predicates with exact buffer parity (`51` / `51`).
2. **`sales.sql:GetSessionHeldMoney` — adopts `valid_payments` and `completed_refunds`, NOT `check_financials`:** it reads only held payments, live completed refunds, and pending refund count, never the Check charge equation. Direct views keep exact `17` / `17` (90d) and `18` / `18` (365d) buffer parity.
3. **`shift.sql:GetGlobalShiftClosureBlockers` (`awaiting_submission_count` subquery) — adopts `valid_payments` and `completed_refunds`, NOT `check_financials`:** the `EXISTS` check already holds `ca.check_id` from `charge_allocations` and only compares `valid_payment - completed_live_refund > 0`; joining `check_financials` adds an unnecessary `checks` lookup. (The `live_check_financials` part of the same query *does* adopt `check_financials`.)
4. **`sales.sql:ListCompletedSaleSummaries` (`refunded_vnd` column) — adopts `completed_refunds`, NOT `check_financials.completed_live_refund_vnd`:** `refunded_vnd` must include both live and post-sale completed Refunds.
5. **`shift.sql:GetShiftReconciliationTotals` (payment and void columns) — adopts `completed_refunds` only, NOT `valid_payments`:** reconciliation snapshots freeze gross payments and payment voids separately.
6. **`reports.sql` CTE name shadowing fix:** `ReportsGetOverviewTotals` and `ReportsGetPaymentMethodTotals` currently define CTEs named `valid_payments` and `completed_refunds`. Those CTEs are renamed to `period_payments` and `period_refunds` so they never shadow the schema views.
7. **Out-of-scope observation (`preparation_unit_discounts` generic plan):** on both BEFORE and AFTER, the five 30-day reports calling `preparation_unit_discounts(UUID[])` jump from ~55 ms (custom plan) to ~240 ms (generic plan) after 5 executions on a pooled connection. Buffer counts are identical before and after our views (`63,918` custom / `115,946` generic). Fixing that belongs in a separate performance issue (mirroring ADR-094's `force_custom_plan` fix for `inventory_stock_as_of`).

---

## 5. Migration

File: `apps/server/internal/platform/database/migrations/000036_create_shared_money_views.sql`

- Number `000036`: `000034` is `000034_add_promotion_campaigns.sql` on `master`, `000035` is taken by `000035_create_inventory_stock_snapshots.sql` on PR #76 (#60), and PR #77 (#64) adds no migration.
- Contains only the four `CREATE OR REPLACE VIEW` statements (`valid_payments`, `completed_refunds`, `billable_preparation_units`, `check_financials`), ordered by dependency (`valid_payments` and `completed_refunds` before `check_financials`).
- Completely rerunnable (idempotent), matching `000023` and `000034`.
- No table, constraint, or index changes; no Swagger or web client changes. Only `sqlc generate` is required.
- Note on `sqlc` column nullability: because every expression in `check_financials` is cast (`::BOOLEAN`, `::BIGINT`) or comes from a `NOT NULL` column on `checks`, and `ListCompletedSaleSummaries` uses `CROSS JOIN LATERAL` (guaranteed 1 row from aggregate without `GROUP BY`) with `COALESCE(..., 0)::BIGINT`, every generated Go struct keeps its exact existing non-nullable types (`int64`, `bool`, `string`, `uuid.UUID`).

---

## 6. Testing strategy (once per fact + regression guard)

### 6.1 Edge-case integration tests once per fact

New file: `apps/server/internal/platform/database/money_views_integration_test.go` (`//go:build integration`), exercising the migrated views directly against real PostgreSQL rows so every fact's edge cases live in one place:

1. `TestSharedMoneyViewsMigrationRerunnable` — re-runs `000036_create_shared_money_views.sql` as raw SQL against an already-migrated DB and verifies no error.
2. `TestValidPaymentsView`:
   - Standing `CASH` and `MANUAL_QR` Payments appear.
   - Voided Payment (`payment_voids` row) is excluded.
   - Replacement Payment on the same Check appears.
   - Standing Payment with a completed Refund (partial or full) **still appears** (Refund does not void a Payment).
3. `TestCompletedRefundsView`:
   - Completed `CASH` Refund appears with `completed_at` and `completion_id`.
   - Completed `MANUAL_QR` Refund appears.
   - Pending `MANUAL_QR` Refund (no `refund_completions` row) is excluded.
   - Live (`completed_sale_id IS NULL`) and post-sale (`completed_sale_id IS NOT NULL`) completed Refunds both appear with `completed_sale_id` preserved.
4. `TestBillablePreparationUnitsView`:
   - `STANDARD` units in `QUEUED`, `IN_PREPARATION`, `READY`, and `FULFILLED` appear.
   - `STANDARD` `WASTED` unit (including one with a `COMP` `charge_adjustment` and one with a linked `REMAKE`) **still appears** (gross billable unit; Comp reduces net separately).
   - `STANDARD` `CANCELLED` unit (with `preparation_cancellations` row) is excluded.
   - `REMAKE` unit (`priority = 'REMAKE'`, whether `FULFILLED`, `WASTED`, or `CANCELLED`) is excluded.
5. `TestCheckFinancialsView`:
   - Empty Check (no allocations, discounts, adjustments, payments, or refunds) returns `0` (not `NULL`) for all money columns and `discounts_locked = false`.
   - Multi-allocation Check with `ITEM` + `BILL` discounts sums `base_charge_vnd` and `discount_vnd` accurately.
   - `LIVE_CHECK` `CANCELLATION`, `COMP`, and `WITHDRAWAL` adjustments sum into `live_adjustment_vnd`; `POST_SALE` `COMP` adjustments are excluded.
   - Standing + whole-voided Payment yields exact `original_payment_vnd`, `voided_payment_vnd`, `mismatched_voids = 0`, and `valid_payment_vnd`.
   - Corrupted partial Void (`pv.amount_vnd <> p.applied_amount_vnd`, inserted directly in SQL) sets `mismatched_voids = 1`, proving `GetCheckLedger`'s invariant check still fires.
   - Completed live Refund counts in `completed_live_refund_vnd`; pending `MANUAL_QR` Refund and completed post-sale Refund are both excluded.

### 6.2 Static SQL guard test (no DB required)

New file: `apps/server/internal/platform/database/money_views_guard_test.go` (matching `internal/checkledger/ownership_test.go`):
- Scans `apps/server/sql/queries/*.sql` (after stripping `--` line comments) and fails if any query introduces:
  - `NOT EXISTS (... FROM payment_voids ...)` (must use `valid_payments`),
  - an inner `JOIN refund_completions` (outside `LEFT JOIN refund_completions`, must use `completed_refunds`),
  - `NOT EXISTS (... FROM preparation_cancellations ...)` (must use `billable_preparation_units`), or
  - `SUM(<alias>.quantity * <alias>.unit_price_vnd)` (must use `check_financials`).

### 6.3 Existing slice integration tests

Running the existing integration suites for `checkledger`, `shift`, `sales`, `guestorder`, and `reports` after each respective commit verifies identical end-to-end behavior.

---

## 7. ADR-046 analysis and draft ADR-095

### Does `internal/shift` reading shared views still satisfy ADR-046?

**Yes.** ADR-046 decided that *"Cash Payment Voids remove their source term, pending Refunds do not move money, and `internal/shift` derives all terms through its own SQL"*, with the consequence that *"`internal/shift` derives every term with its own sqlc queries and imports no Sales or Preparation package."*

After adopting `completed_refunds`, `valid_payments`, and `check_financials` in `sql/queries/shift.sql`:
- `internal/shift` still imports neither `internal/sales`, `internal/preparation`, nor `internal/checkledger`.
- `internal/shift` still derives every reconciliation term (`GetShiftReconciliationTotals`) and every closure blocker (`GetGlobalShiftClosureBlockers`) inside its own `shift.sql` queries.
- Reading shared read-only SQL views over `payments`, `payment_voids`, `refunds`, `refund_completions`, `checks`, `charge_allocations`, `check_discounts`, and `charge_adjustments` has the exact same slice boundary as reading those Sales-owned tables directly, which `shift.sql` already does.
- `GetShiftReconciliationTotals` continues to derive gross payments and payment voids as distinct terms in `shift.sql`, matching the immutable columns of `shift_reconciliations` and `shift_closures`.

### Draft text for `spec/decisions.md`

```markdown
## ADR-095: Shared money facts are defined once as read-only PostgreSQL views

* **Decision Date:** 2026-12-27
* **Status:** Accepted. Clarifies ADR-046.
* **Context:** Four core money predicates were copied across `sql/queries/*.sql`: non-voided Payments (`NOT EXISTS` over `payment_voids`, 13 copies across 10 queries after #64 and #67), completed Refunds (`JOIN refund_completions`, 17 copies across 14 queries), billable Preparation Units (`priority <> 'REMAKE'` without `preparation_cancellations`, 7 copies in `reports.sql`), and the per-Check financial breakdown (3 full copies across `checkledger.sql`, `shift.sql`, and `sales.sql`). All copies agreed, but any future correction rule risked silent drift between slices. Issue #68 required measuring `EXPLAIN (ANALYZE, BUFFERS)` query plans on realistic 3-month and 1-year histories before adopting any view, because grouped or materialized views can block early filter pushdown.
* **Decision:**
* Migration `000036_create_shared_money_views.sql` defines four read-only views with explicit column lists beside `effective_check_discounts` and `preparation_unit_discounts` (`000034`): `valid_payments`, `completed_refunds`, `billable_preparation_units`, and `check_financials`.
* `check_financials` uses correlated scalar subqueries per `checks` row (delegating to `valid_payments` and `completed_refunds`) rather than `GROUP BY` subqueries or a set-returning function. PostgreSQL pulls the view up into the caller, pushes `check_id` and `service_session_id` filters onto `checks`, and prunes unreferenced subqueries (so `GetCheckLedger` never evaluates `valid_payment_vnd`, and `GetGlobalShiftClosureBlockers` / `ListCompletedSaleSummaries` never evaluate `mismatched_voids`).
* All 19 affected queries across `checkledger.sql`, `shift.sql`, `sales.sql`, `guestorder.sql`, and `reports.sql` adopt the applicable views where plans stay at parity. Partial received-money queries (`ListGuestSessionChecksSummary`, `GetSessionHeldMoney`, and `GetGlobalShiftClosureBlockers`'s `awaiting_submission_count`) adopt `valid_payments` and `completed_refunds` directly rather than `check_financials` to avoid redundant `checks` lookups; `GetShiftReconciliationTotals` keeps separate gross-payment and void sums for immutable Shift snapshots; `LEFT JOIN` presentation queries and pending-Refund checks stay on base tables.
* **Clarification of ADR-046:** `internal/shift` reading `valid_payments`, `completed_refunds`, and `check_financials` from its own `shift.sql` queries still satisfies ADR-046. The slice imports no Sales, Preparation, or Check Ledger Go package and still derives every reconciliation term and closure blocker in its own SQL; reading shared schema views crosses no slice boundary beyond the Sales-owned tables `shift.sql` already reads.
* **Rejected:**
  * *Grouped-join `check_financials` view (`LEFT JOIN (SELECT check_id, SUM(...) GROUP BY check_id)`):* PostgreSQL cannot push correlated join keys into grouped subqueries; on `ListCompletedSaleSummaries` (page of 20) it fell back to full-table sequential scans and ran **75.9× slower at 90 days** (`77.98 ms` vs `1.03 ms`) and **370.5× slower at 365 days** (`356.00 ms` vs `0.96 ms`).
  * *Set-returning SQL function `check_financials(check_ids UUID[])`:* faster on `GetGlobalShiftClosureBlockers` at 365 days (`32.02 ms` vs `81.04 ms`), but **2.8× slower on `ListCompletedSaleSummaries`** (`2.72 ms` vs `0.96 ms` with method filter; `2.31 ms` vs `0.83 ms` without) because a multi-CTE function cannot prune unused CTEs and adds per-call custom planning overhead. Adopting one definition across all three full per-Check sites favors the correlated view so no hot read regresses.
  * *4-table `billable_preparation_units` view joining `orders`, `order_items`, and `committed_items`:* identical query plans and buffers to the 1-table view, while shadowing snapshot column names and forcing extra joins on narrower callers.
* **Consequences:** At 365 days (36,500 sales, 38,346 checks, 78,800 units, 38,457 payments), every `valid_payments`, `completed_refunds`, and `billable_preparation_units` adoption produces identical query plans and buffer counts; `GetCheckLedger` stays at `0.29 ms` / `42` buffers (`0.97×`); `GetGlobalShiftClosureBlockers` stays at `78.34 ms` vs `81.04 ms` (`0.97×`); and `ListCompletedSaleSummaries` drops buffers by 15–23% (`0.57 ms` vs `0.83 ms` unfiltered; `1.00 ms` vs `0.96 ms` with method filter). Edge cases for Void, Refund, Cancellation, Waste, Comp, and Remake are pinned once per view in `internal/platform/database/money_views_integration_test.go`, and a static test in `money_views_guard_test.go` blocks re-introducing raw copies in `sql/queries/*.sql`.
```

Also update ADR-046's `Status:` line in `spec/decisions.md` to append `; clarified by ADR-095 (reading shared SQL views in shift.sql still satisfies it)`.
