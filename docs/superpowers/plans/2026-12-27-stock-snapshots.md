# Stock Snapshots: implementation plan (issue #60)

**Goal:** bound the cost of Current Stock with daily snapshots, as designed in `docs/superpowers/specs/2026-12-27-stock-snapshots-design.md`. Read the spec first.

**Prototype:** `2026-12-27-stock-snapshots.patch` (this folder) holds the complete code of Tasks 1-4: compiled, and passing the whole `internal/inventory` integration suite. It leaves out the generated sqlc files. Tasks 5-7 are not prototyped.

## Rules

- Commit per task; every commit is green. No `Co-Authored-By` or AI attribution. One PR at the end.
- Do not touch HTTP handlers (#66 changes them).
- Use migration number 000035, or the next free one. If it changes, rename the file and update its header and the query comments that name it.
- Generate, never hand-edit, `internal/platform/database/sqlc`.
- All commands run in `apps/server`. Test command, called **TEST** below:

```sh
TEST_DATABASE_URL='postgres://cafe_pos:cafe_pos_dev@localhost:5432/cafe_pos_w60_test?sslmode=disable' \
  go test -count=1 -p 2 -tags=integration ./internal/inventory/...
```

To take files from the patch, run this from the repository root:

```sh
git apply --ignore-whitespace --include='<path>' docs/superpowers/plans/2026-12-27-stock-snapshots.patch
```

Where a file is split between tasks, copy only the named part from the patch.

## Task 1: Keep the original computation as a test oracle

- [ ] Add `internal/inventory/stock_oracle_integration_test.go` from the patch, without the `LastMovedAt` parts (`fullHistoryLastMovedSQL`, its query, its comparison).
- [ ] Add a test to it, `TestLoadStockMatchesOracle`: with `newInvEnv` and the `pin*` helpers, write a receipt, a SET, a sale at the SET's instant and a later DELTA, then call `requireStockMatchesFullHistory` before, at and after the SET.
- [ ] Run TEST; expect PASS.
- [ ] Commit: `test(inventory): pin current stock against the full-history query`

## Task 2: Snapshot table and SQL function

Files: `internal/platform/database/migrations/000035_create_inventory_stock_snapshots.sql`, `sql/queries/inventory.sql`, `internal/inventory/stockload.go`, `stockreads.go`, `ledger_pin_integration_test.go`, `schema_integration_test.go`, the oracle file.

- [ ] Add the migration from the patch.
- [ ] In `inventory.sql`, replace `InventoryStockAsOf` and remove `InventoryLastMovementAt`, as in the patch. Leave `InventoryVoidConsumptions` and the snapshot queries for later tasks.
- [ ] Run `sqlc generate`. `InventoryStockAsOfRow` must have `HasBase bool` and `LastMovedAt time.Time`.
- [ ] Apply the patch to `stockload.go`, `stockreads.go` and the two adapted tests, and complete the oracle file.
- [ ] Run `go build ./... && go vet -tags=integration ./internal/inventory/`, then TEST. The table is empty, so this proves the function equals the old query over full history.
- [ ] Commit: `feat(inventory): compute current stock from the latest snapshot`

Reads are correct but not yet faster here, and with no snapshots a little slower.

## Task 3: Snapshot writer and invalidation helper, not yet started by the server

Files: `sql/queries/inventory.sql`, `internal/inventory/stocksnapshots.go`, `stocksnapshots_integration_test.go`.

- [ ] Add the "Stock Snapshots (ADR-094)" queries at the end of `inventory.sql`; run `sqlc generate`.
- [ ] Add `stocksnapshots_integration_test.go` from the patch without `TestEveryStockWriteInvalidatesSnapshots`. It must fail to compile.
- [ ] Add `stocksnapshots.go` from the patch.
- [ ] Run TEST; expect PASS, including `TestSnapshotsMatchFullHistory` and the three race tests.
- [ ] Commit: `feat(inventory): write and invalidate daily stock snapshots`

## Task 4: Every movement write invalidates, then the server starts the writer

Files: `sql/queries/inventory.sql`, `internal/inventory/{adjustments,consumption,productions,receipts}.go`, `stocksnapshots_integration_test.go`, `cmd/api/main.go`.

- [ ] Add `TestEveryStockWriteInvalidatesSnapshots` from the patch. Run it; it must fail.
- [ ] Change `InventoryVoidConsumptions` to `:many ... RETURNING recorded_at`; run `sqlc generate`.
- [ ] Apply the patch to the four Go files. In `RecordAdjustment` the call must come before the second `LoadStock`.
- [ ] Run TEST; expect PASS. Then run the packages that publish sales hooks: the same command with `./internal/sales/... ./internal/preparation/... ./internal/guestorder/...`.
- [ ] In `cmd/api/main.go`, after `defer stopRequestCleanup()`, add:

```go
	stopStockSnapshots := inventory.StartStockSnapshots(db)
	defer stopStockSnapshots()
```

  Deferred calls run in reverse order, so the writer stops before the database closes.
- [ ] Run `go build ./... && go test ./cmd/api/...`.
- [ ] Commit: `feat(inventory): keep stock snapshots current in the background`

Never start the writer in a commit where a movement write does not invalidate.

## Task 5: Bound the current-cost lookup (not prototyped)

`InventoryListCurrentCosts` sorts every cost row (0.7 ms at 90 days, 7.5 ms at 365).

- [ ] Add a test comparing the query with its present SQL, kept as a constant: several costs per Ingredient, a voided receipt holding the latest cost, equal `recorded_at` values, and an Ingredient with no cost.
- [ ] Replace the query and run `sqlc generate`. The row type should not change; if it does, adapt `loadbook.go`.

```sql
-- name: InventoryListCurrentCosts :many
-- Latest cost per Ingredient, ignoring rows whose Receipt is voided. One index
-- lookup per Ingredient, so it does not grow with the purchase history.
SELECT i.id AS ingredient_id, latest.cost_per_stock_unit
FROM inventory_ingredients i
CROSS JOIN LATERAL (
    SELECT c.cost_per_stock_unit
    FROM inventory_ingredient_costs c
    LEFT JOIN inventory_stock_receipt_lines l ON l.id = c.receipt_line_id
    LEFT JOIN inventory_stock_receipts r ON r.id = l.receipt_id
    WHERE c.ingredient_id = i.id AND r.voided_at IS NULL
    ORDER BY c.recorded_at DESC, c.id DESC
    LIMIT 1
) latest;
```

- [ ] Run TEST; expect PASS.
- [ ] Commit: `perf(inventory): look up current costs by index`

## Task 6: Benchmark (not prototyped)

Files: `internal/inventory/testdata/stock_history.sql`, `internal/inventory/stock_bench_integration_test.go`.

- [ ] Move `docs/superpowers/plans/2026-12-27-stock-snapshots-seed.sql` to `testdata/stock_history.sql`. It **truncates the inventory tables**: run it only on `invTestDB`, the harness's temporary clone, and replace `:days` with the day count. It disables foreign keys for its transaction, so it needs the superuser role the test containers use.
- [ ] Write `BenchmarkStockHistory` (tag `integration`) with sub-benchmarks `days=90` and `days=365`. For each: seed; run `VACUUM ANALYZE` as its own statement; create the Manager with `fixtures.Actor` (its helper may need `testing.TB`); call `RefreshStockSnapshots(ctx, invTestDB, time.Now())`; `ANALYZE inventory_stock_snapshots`; then time:
  - `before/stock`: `fullHistoryStock` at now
  - `after/stock`: `LoadStock` at now
  - `after/endpoint-stock`: `Reads.Stock`
  - `after/endpoint-movement-1day`: `Reads.StockMovement` for yesterday, and again for a day 60 days ago
- [ ] Report the median with `b.ReportMetric(..., "ms/median")`. Warm up with at least 10 calls first, so cached generic plans are included.
- [ ] Check with `requireStockMatchesFullHistory`, outside the timed part, at now and at three past instants.
- [ ] Run it alone:

```sh
TEST_DATABASE_URL='postgres://cafe_pos:cafe_pos_dev@localhost:5432/cafe_pos_w60_test?sslmode=disable' \
  go test -count=1 -tags=integration -run '^$' -bench BenchmarkStockHistory -benchtime 30x ./internal/inventory/
```

- [ ] **Accept** when each endpoint's 365-day median is at most 1.5 times its 90-day median. If one fails, find the growing query with `EXPLAIN (ANALYZE)` under `SET plan_cache_mode = force_generic_plan`. First suspects: `InventoryReportSaleMovements` and `InventoryReportProductionOutMovements`.
- [ ] Put the results in section 5 of the spec and remove its TODO.
- [ ] Commit: `test(inventory): benchmark stock reads on 3 months and 1 year of data`

## Task 7: Documentation

- [ ] Add ADR-094 to `spec/decisions.md` from section 6 of the spec, updating its numbers from Task 6.
- [ ] Add **Stock Snapshot** to `CONTEXT.md` after **Stock Baseline**.
- [ ] Delete `2026-12-27-stock-snapshots.patch`; it is now in the code.
- [ ] Run `gofmt -l .`, `golangci-lint run ./internal/inventory/... ./cmd/api/...`, then TEST once more.
- [ ] Commit: `docs(inventory): record ADR-094 stock snapshots`

## Notes for the implementer

- Tests that insert movements with raw SQL do not invalidate. Any test that writes snapshots must call `clearSnapshots`.
- `TestEveryStockWriteInvalidatesSnapshots` took about 20 s, because older test data makes it backfill many days. If that is too slow, compare only the last 10 boundaries.
- The patch has not been run through `golangci-lint` or the race detector.
