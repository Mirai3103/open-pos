# Stock Snapshots: bounded cost for Current Stock (issue #60)

Status: design, prototyped and measured. Plan: `docs/superpowers/plans/2026-12-27-stock-snapshots.md`.

## 1. Problem

`InventoryStockAsOf` (`sql/queries/inventory.sql`) recomputes Current Stock from the `inventory_stock_movements` view (migration 000023), reading every movement before `until`. `InventoryLastMovementAt` also reads the whole ledger, and `GET /inventory/stock` calls both.

Callers of `LoadStock` (`internal/inventory/stockload.go`):

| Caller | Ingredients | `until` |
|---|---|---|
| `Reads.Stock` | all | now + 1 s |
| `loadStockMovement` (also used by the export) | all, twice | `from`, `to` |
| `Reads.StockCard` | one, twice | `from`, `to` |
| `Reads.BatchOptions` (missing from the issue) | prepared | now + 1 s |
| `Commands.RecordAdjustment` | one, once (DELTA) or twice (SET) | its own instant, and 1 µs later |

Existing indexes cover each source by time: receipts `occurred_at`; productions, adjustments and ACTIVE consumptions `recorded_at`; and lines by parent id. `inventory_consumption_lines` has no time column, only `consumption_id` and `ingredient_id` indexes.

**Goal:** `/inventory/stock` and a 1-day stock movement report, for any day, cost about the same on 3 months and 1 year of data, with results equal to the current query.

## 2. Options

| Option | Verdict |
|---|---|
| Sum only after the latest `SET` (issue option 1) | Rejected: never-counted Ingredients still read everything, so the cost is not bounded. |
| Keep only the latest snapshot | Rejected: a 1-day report on an older day would read everything before it. |
| Per-day movement totals, or a stored running balance | Rejected: every sale would update shared rows, so sales would block each other. |
| Snapshot only days older than a margin, without invalidation | Rejected: voiding a receipt or production has no age limit. |
| Snapshots per Ingredient, invalidated per Ingredient | Rejected: a new Ingredient has no snapshot, which removes the common time bound from the read. More bookkeeping for no needed gain. |
| Triggers that invalidate | Rejected: seven Go call sites are visible and tested; the triggers would run per statement on five tables. |
| **Daily snapshots of all Ingredients; any change to the past deletes every later snapshot** | **Chosen.** One table, one SQL function, one helper, one background loop. |

## 3. Design

### 3.1 Schema (migration `000035_create_inventory_stock_snapshots.sql`)

`inventory_stock_snapshots(as_of, ingredient_id, base_at, base_is_set, base_quantity, moved, last_moved_at)`, primary key `(as_of, ingredient_id)`. A row is the state from all non-voided movements with `at < as_of`.

- Rows of one `as_of` are written and deleted together, one per Ingredient that has a non-voided movement before it. If `as_of` has rows, an Ingredient without one had no movement.
- Sales-only Ingredients have a row with `base_at` NULL, so their history is not read again.
- `as_of` falls on local midnight, fixed UTC+7 (as in ADR-092). This affects speed only.
- About 30,000 rows and 4-7 MB a year for 83 Ingredients. No pruning.

### 3.2 Read: `inventory_stock_as_of(ids, until)`

1. `start` = the latest `as_of <= until`, or `-infinity`.
2. Read non-voided movements in `[start, until)`.
3. Baseline: the latest `SET` in the window (ties: highest `ref_id`, as today); else the snapshot's baseline; else the first manual entry in the window.
4. `moved`: after a new `SET`, only moves strictly after it. Otherwise the snapshot's `moved` plus the window. A move at a `SET`'s instant is absorbed; one at the first entry's instant counts.
5. `last_moved_at` = the later of the snapshot's and the window's.

This is the original computation split at `start`. Every movement before `start` is in the snapshot and every later one is in the window, so the result is equal.

The function is `plpgsql STABLE` with `plan_cache_mode = force_custom_plan`. Both matter:

- **Plan.** As plain SQL the first runs were fast, but the generic plan, which PostgreSQL may switch to for pgx's prepared statements, scanned all 350,400 sale lines through the Ingredient index (44 ms, growing with history). Planning with the real `start` avoids this.
- **Consistency.** A `STABLE` function uses the calling statement's snapshot for both of its statements, so an invalidation cannot fall between them, even in a READ COMMITTED command.

`StockLevel` gains `LastMovedAt`, and `InventoryLastMovementAt` is removed. One difference: the last movement is now bounded by `until`, like the stock beside it. It matters only for a movement stamped in the future, after the computer's clock was set back.

### 3.3 Who writes snapshots, and when

`StartStockSnapshots`, started in `cmd/api/main.go` beside `StartRequestCleanup` (ADR-082), runs one minute after startup and then every 10 minutes. A pass writes each missing midnight up to now, oldest first, one short transaction each, computed from the previous snapshot with the same SQL function.

- **Switched off overnight or for days:** the first pass catches up. Until then reads stay cheap, because no movements were recorded while it was off.
- **No snapshot (upgrade, restore):** reads use the full history: correct, as slow as today. The first pass backfills everything (365 days took 1.5 s in total, about 4 ms each).
- **Lagging:** reads sum from the older snapshot. Correct, slower in proportion to the gap.
- **No movement at all:** nothing is written.

### 3.4 Invalidation

`InvalidateStockSnapshots(ctx, q, changedAt)` takes the shared lock, then deletes all rows with `as_of > changedAt`. Every movement write calls it in its own transaction:

| Write | `changedAt` |
|---|---|
| `RecordReceipt` (backdated up to 7 days) | `occurred_at` |
| `VoidReceipt` (any age) | its `occurred_at` |
| `RecordProduction`, `VoidProduction` (any age) | `recorded_at` |
| `RecordAdjustment`, DELTA and SET | `recorded_at` |
| `recordConsumptions` (Submit, guest round, Remake) | event time |
| `voidConsumptions` (Cancellation) | earliest `recorded_at` of the voided records |

Adjustments and counts cannot be backdated in the API today. They still call the helper, because the clock can be set back and a transaction can start before midnight and commit after it. Normally the delete finds nothing. Changing an Ingredient Unit, recipe or cost does not change a movement, since lines store Stock Units. Any future movement write must call the helper; raw SQL fixes must delete the later snapshots.

Deletes always remove a suffix, so stored days have no hole, and the latest `as_of` says where to continue. After an old void, reads are slower until the next pass (at most about 10 minutes).

### 3.5 Races and lock order

Invariant: in every committed state, each snapshot equals the full-history result at its `as_of`.

- Movement writers hold `pg_advisory_xact_lock_shared(739202)` until their transaction ends. The snapshot writer uses `pg_try_advisory_xact_lock` on the same key, then reads in a **separate** statement under READ COMMITTED.
- Lock granted to the snapshot writer: no invalidating transaction is open, and everything committed is visible. A writer that inserted its movement but has not reached the helper waits, then deletes the snapshot that missed it. This is why lock and delete are separate statements.
- Lock refused: the pass stops and retries in 10 s. It never queues, so it never makes sales line up behind it. A sale waits at most for one step.
- **Lock order:** the snapshot writer never waits while holding the lock, except for its foreign-key check on `inventory_ingredients` (`FOR KEY SHARE`), which does not conflict with `InventoryLockIngredient` (`FOR NO KEY UPDATE`). Movement writers call the helper last, after their business and Ingredient locks. Two deletes lock rows in `(as_of, ingredient_id)` order, so they cannot deadlock.
- Reads run in REPEATABLE READ and see a movement and its invalidation together.

### 3.6 Rounding

`moved` and `base_quantity` are unconstrained `NUMERIC`, so sums of 3-decimal quantities stay exact. Rounding (`Round3`, `cleanZero`) still happens once, in `LoadStock`.

## 4. Tests

The original SQL is kept in a test file as the oracle.

1. **Randomized equivalence:** 5 seeds of 250 steps in random time order: receipts, productions, DELTA, SET, sales, voids; counted, never-counted, sales-only and untouched Ingredients; instants on and 1 µs around midnight, and equal instants. Snapshots refresh at random points. Reads are compared at random instants, then at every stored boundary.
2. **Every real write path:** snapshots are written for future midnights, so each real command must delete them; results are then compared with the oracle.
3. **Races:** an open movement writer makes the pass step aside; a waiting writer deletes a snapshot that missed it; four concurrent writers against a busy pass.

All passed on the prototype, as did the rest of the `internal/inventory` integration suite. Three deliberate defects were each caught: no invalidation after voiding a production, none after a cancellation, and no shared lock.

## 5. Benchmark

Prototype, PostgreSQL 18 in Docker, development machine, 83 Ingredients (8 never counted), 365 days, 367,752 movements, SQL only:

| Read, all Ingredients | Before | After |
|---|---|---|
| now | about 294 ms | about 3 ms |
| end of a day (largest normal window) | not measured | about 4 ms |
| snapshots 7 days behind | - | about 20 ms |
| snapshots 30 days behind | - | about 33 ms |
| no snapshots | 309 ms | 476 ms |

Results matched the original query at four instants. With no snapshots the new query is slower than the old one; this lasts only until the first pass.

90 against 365 days, median of 7, same machine while other work was running (so differences of a few ms are noise):

| Query | 90 days (90,732 movements) | 365 days (367,752 movements) |
|---|---|---|
| Original stock query, now | 64 ms | 322 ms |
| `inventory_stock_as_of`, now | 2.9 ms | 8.5 ms (about 3 ms in earlier quieter runs) |
| `inventory_stock_as_of`, end of a day | 10.0 ms | 4.4 ms |
| 1-day sales movements of the report | 4.2 ms | 2.9 ms |
| `InventoryListCurrentCosts` (both endpoints) | 0.7 ms | 7.5 ms |

The stock query no longer grows with history. `InventoryListCurrentCosts` still does: it sorts every cost row. The plan therefore also rewrites it to one indexed lookup per Ingredient (`inventory_cost_current_index`); that rewrite is **not prototyped**. The `InventoryReport*` queries are bounded by the period, but a generic plan could still scan all sale lines; the benchmark must check this.

**Measured results** (PostgreSQL 18 in Docker, AMD Ryzen 7 7700, 83 Ingredients, 8 never counted; 10 warmup + 30 timed requests, median):

`BenchmarkStockHistory` (`go test -count=1 -tags=integration -run '^$' -bench BenchmarkStockHistory -benchtime 30x ./internal/inventory/`):

| Sub-benchmark | 90 days | 365 days | Ratio (365d / 90d) |
|---|---:|---:|---:|
| `before/stock` (full-history oracle) | 109.9 ms | 340.6 ms | 3.10x |
| `after/stock` (`LoadStock`) | 3.504 ms | 3.500 ms | 1.00x |
| `after/endpoint-stock` (`Reads.Stock`) | 7.509 ms | 7.894 ms | 1.05x |
| `after/endpoint-movement-1day-yesterday` (`Reads.StockMovement`) | 10.73 ms | 12.54 ms | 1.17x |
| `after/endpoint-movement-1day-60d-ago` (`Reads.StockMovement`) | 10.56 ms | 12.62 ms | 1.20x |

Whole-endpoint HTTP benchmark (`origin/master` binary vs this branch, `cafe_pos_w60_bench_test`, exact JSON payload match verified):

| Endpoint | 90d before | 90d after | 365d before | 365d after | After 365d / 90d |
|---|---:|---:|---:|---:|---:|
| `GET /api/v1/inventory/stock` | 106.19 ms | 10.00 ms | 447.51 ms | 10.00 ms | 1.00x |
| `GET /api/v1/inventory/reports/stock-movement` (yesterday, 1d) | 147.14 ms | 13.07 ms | 575.37 ms | 14.51 ms | 1.11x |
| `GET /api/v1/inventory/reports/stock-movement` (60d ago, 1d) | 63.00 ms | 13.04 ms | 485.49 ms | 14.00 ms | 1.07x |

All endpoints meet the acceptance criterion (365-day median ≤ 1.5× 90-day median).

Reproducible method: a Go benchmark in the integration package, on the test harness's own temporary database, seeded by `internal/inventory/testdata/stock_history.sql` with 90 and 365 days (240 units a day, 4 lines each; daily receipts, some backdated or voided; 8 productions a day; counts every 14 days), comparing the oracle, `LoadStock`, `Reads.Stock` and a 1-day `Reads.StockMovement`. Accept when each endpoint's 365-day median is at most 1.5 times its 90-day median.

## 6. Draft ADR-094

> ## ADR-094: Current Stock is read from daily Stock Snapshots, which are a disposable cache
>
> * **Decision Date:** 2026-12-27
> * **Status:** Accepted
> * **Context:** Current Stock is derived from the movement ledger and never stored, so every stock read summed the whole sales history: about 0.3 s after one year on a development machine, and growing.
> * **Decision:**
> * `inventory_stock_snapshots` stores each Ingredient's stock state at every local midnight (UTC+7). A read takes the latest snapshot at or before its instant and adds the movements since. The ledger stays the only authority: deleting snapshots changes the speed, never a result.
> * The server writes missing snapshots one minute after it starts and then every 10 minutes, one short transaction per day.
> * Every transaction that adds or voids a movement calls `InvalidateStockSnapshots`, which deletes all snapshots after that movement. It holds a shared advisory lock until it ends; the snapshot writer only tries for the exclusive lock, so it never queues in front of a sale.
> * The read is a `STABLE` plpgsql function planned with its actual arguments, because a cached generic plan reads the whole history again.
> * **Rejected:** summing only after the latest count (never-counted Ingredients stay unbounded); a stored running balance or daily totals (sales would block each other); only the latest snapshot (reports on older days stay slow); correcting snapshots in place (baseline rules make it easy to get wrong).
> * **Consequences:** New code that writes a stock movement must call `InvalidateStockSnapshots`, and a manual SQL fix must delete later snapshots. After an old receipt or production is voided, stock reads are slower for up to about 10 minutes.

Glossary entry for `CONTEXT.md`:

> **Stock Snapshot**: Current Stock of every Ingredient as stored at one local midnight, kept only to make stock reads fast. It is never an authority and may be deleted at any time. _Avoid_: Stock count, closing stock

## 7. Risks

- A future movement write that forgets the helper would give wrong stock. Mitigations: the ADR, the helper's comment, and the write-path test.
- Each sale gains two small statements.
- A pass can be refused repeatedly while the shop is busy. Reads stay correct, and it retries every 10 s.

No open business questions.
