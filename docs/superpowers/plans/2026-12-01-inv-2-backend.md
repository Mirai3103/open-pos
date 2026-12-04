# INV-2 Backend Implementation Plan: Stock Ledger

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Ship the backend of INV-2: Stock Receipts (with cost), Batch Productions (Barista-recordable), Stock Adjustments (`DELTA` / `SET` checkpoint), Current Stock computed on read, a per-Ingredient stock card, and the list reads, all behind the existing `/inventory` feature gate.

**Architecture:** Three new append-only record kinds in `internal/inventory` (receipts, productions, adjustments). Current Stock is one SQL query that takes each Ingredient's Stock Baseline (latest `SET`, else first entry) and sums the signed entries after it, including active Consumption Records, as of an `until` instant. Nothing in `sales`, `preparation`, `hooks` or any Core package changes. Commands go through `internal/platform/command` as in INV-1.

**Tech Stack:** Go 1.27, Echo v4, PostgreSQL via pgx stdlib, sqlc (`database/sql`, `numeric` → `float64`), swag, testify; integration tests under `-tags=integration` with `internal/testdb`.

**Spec:** `docs/superpowers/specs/2026-12-01-inv-2-stock-ledger-design.md` (builds on `2026-11-25-inv-1-ingredients-recipes-costing-design.md`).

**Scope note:** Plan 1 of 2. The web (spec §7: Kho tab, Nhập hàng, Điều chỉnh, Thẻ kho, KDS "Nấu mẻ", cost-history marking) is Plan 2, written after this lands because it depends on the orval names from Task 7's swagger regeneration.

## Global Constraints

- No file under `internal/sales`, `internal/preparation`, `internal/platform`, `internal/catalog`, `internal/tables`, `internal/shift` changes. `internal/auth/domain.go` changes only to add one capability.
- No stock check, lock or write is added to Submit, Remake or Cancel. Stock may be negative (spec §1 anti-goals, §11.5).
- A Barista (`inventory.record_batches` only) never receives an amount or cost field from any route (spec §5).
- Entries are append-only. Receipts and productions are voided (once, with a reason of 1 to 200 characters), never deleted or edited. Adjustments are never voided (spec §3.2–§3.4).
- Effective instant `at`: receipts `occurred_at`; productions, adjustments, Consumption Records `recorded_at` (spec §3.1).
- Baseline: latest `SET` by `(recorded_at, id)`; entries count when `at > baseline.at`. Without a `SET`: earliest non-voided receipt line, production (output or input) or `DELTA` adjustment, `base = 0`, entries count when `at >= baseline.at`. No baseline → no stock (`nil`), not zero. Voided entries never count and never form a baseline (spec §3.1).
- Receipt: 1 to 50 lines, RAW non-retired Ingredients, each at most once; amount whole VND > 0; note ≤ 200 characters; `occurred_at` optional, defaulting to the command's `now`, within `[now − 7 days, now]` (spec §3.2).
- Each receipt line appends one `inventory_ingredient_costs` row linked by `receipt_line_id`. A voided receipt's cost rows are excluded from the current cost and flagged in cost history (spec §3.2, §4).
- Production: PREPARED, non-retired, with a Batch Recipe; `batches` > 0, ≤ 100, rounded to 3 decimals; yield and input lines snapshotted at recording (spec §3.3).
- Adjustment reasons: `OPENING`, `DAMAGED`, `EXPIRED`, `CORRECTION`, `OTHER`; note required (1 to 200 characters) for `CORRECTION` and `OTHER`. A zero-change `SET` is allowed (spec §3.4).
- Capability `inventory.record_batches` goes to `RoleBarista` and `RoleManager`. All other new mutations and reads need `inventory.administer`; amounts and stock value need `inventory.view_costs` as well.
- Migration: `000020_add_inventory_stock.sql`. Every new sqlc query name starts with `Inventory`. A query uses `$n` or `sqlc.arg`, never both.
- Quantities round with `Round3`, costs per Stock Unit with `Round4`, before every write.
- Every command takes one `now := time.Now()` in its body, right after it takes its Ingredient lock(s), and writes it explicitly to `recorded_at`; it does not rely on `DEFAULT now()`, so `occurred_at <= recorded_at` holds. Taking it after the locks makes timestamp order match lock order, so an entry waiting on a lock cannot be stamped before a `SET` that committed first.
- Run integration tests with `TEST_DATABASE_URL` set as in the Makefile (`make docker-up` first).
- Commit after every task. Commit messages carry no `Co-Authored-By` trailer.

## Review Focus

1. **A receipt entered late, dated before the latest `SET`.** It must not change Current Stock, yet its cost must become the current cost. Pinned in Task 5 `TestLateReceiptBeforeSetKeepsStock`.
2. **An Ingredient that only has INV-1-era Consumption Records.** It must show no stock (`nil`), not a large negative number. Pinned in Task 5 `TestConsumptionBeforeFirstEntryIgnored`.
3. **A Barista calls a Manager route or reads batch options.** They get `403` on every route except the two they hold, and the batch-options JSON carries no `cost`/`amount` key. Pinned in Task 7 `TestBaristaSurface`.
4. **A voided receipt was the newest cost.** The current cost falls back to the previous non-voided entry, and a Consumption Record written in between keeps its cost. Pinned in Task 3 `TestVoidReceiptFallsBackCost`.
5. **A second void of the same receipt or production** (double tap, retry with a new request id). It answers `409 ALREADY_VOIDED` and changes nothing. Pinned in Tasks 3 and 4.

## File Map

| File | Responsibility | Task |
|---|---|---|
| `internal/platform/database/migrations/000020_add_inventory_stock.sql` | Tables, `receipt_line_id`, indexes | 1 |
| `sql/queries/inventory.sql` | New queries; current-cost, cost-history and unit-in-use changes | 1 |
| `internal/inventory/schema_integration_test.go` | Constraint tests | 1 |
| `internal/inventory/domain.go`, `errors.go` | Constants, sentinels | 2 |
| `internal/inventory/stock.go` | Pure validation and stock-card balance | 2 |
| `internal/inventory/stock_test.go` | Unit tests | 2 |
| `internal/inventory/receipts.go`, `dto.go` | Receipt record and void | 3 |
| `internal/inventory/reads.go` | Cost history `receipt_id`/`voided` | 3 |
| `internal/auth/domain.go`, `domain_test.go` | `inventory.record_batches` | 4 |
| `internal/inventory/executor.go` | `executeMutationWith` | 4 |
| `internal/inventory/productions.go` | Production record and void | 4 |
| `internal/inventory/adjustments.go`, `stockload.go` | Adjustments, `LoadStock` | 5 |
| `internal/inventory/stock_integration_test.go` | Formula scenarios | 5 |
| `internal/inventory/stockreads.go` | Stock, stock card, lists, batch options | 6 |
| `internal/inventory/http_stock.go`, `routes.go`, `errors.go` | Handlers, routes, HTTP mapping | 7 |
| `api/openapi/*` | Swagger regeneration | 7 |
| `CONTEXT.md`, `ROADMAP.md` | Terms, status | 8 |

---

### Task 1: Schema and queries

**Files:**
- Create: `internal/platform/database/migrations/000020_add_inventory_stock.sql`
- Modify: `sql/queries/inventory.sql`
- Modify: `internal/inventory/schema_integration_test.go`
- Generated: `internal/platform/database/sqlc/*` (`make sqlc`)

**Interfaces:**
- Produces (sqlc, in `sql/queries/inventory.sql`):
  - `InventoryInsertReceipt :one` (note, occurred_at, actor, recorded_at) → row
  - `InventoryInsertReceiptLine :one` (receipt_id, ingredient_id, quantity, unit_code, ingredient_unit_id, stock_quantity, amount_vnd, position) → row
  - `InventoryInsertIngredientCost` gains `receipt_line_id` (nullable) and an explicit `recorded_at`
  - `InventoryLockReceipt :one` (`FOR UPDATE`), `InventoryVoidReceipt :one` (id, voided_at, voided_by, void_reason)
  - `InventoryListReceipts :many` (from, to by `occurred_at`), `InventoryListReceiptLines :many` (receipt_ids) with ingredient name, stock unit, unit name
  - `InventoryInsertProduction :one`, `InventoryInsertProductionLine :exec`, `InventoryLockProduction :one`, `InventoryVoidProduction :one`
  - `InventoryListProductions :many` (from, to by `recorded_at`) with ingredient name and actor display name, `InventoryListProductionLines :many` (production_ids)
  - `InventoryInsertAdjustment :one`
  - `InventoryStockAsOf :many` (ingredient_ids `uuid[]`, until `timestamptz`) → `ingredient_id, base_at NULL, base_is_set bool, base_quantity NULL, moved NUMERIC`
  - `InventoryListStockEntries :many` (ingredient_id, from, to) → `at, kind, ref_id, quantity, voided bool, detail` for the stock card, with kinds `RECEIPT`, `PRODUCTION_OUT`, `PRODUCTION_IN`, `ADJUSTMENT_DELTA`, `ADJUSTMENT_SET`
  - `InventoryListDailyConsumption :many` (ingredient_id, from, to, tz_offset_minutes) → `day date, quantity`
  - `InventoryLastMovementAt :many` (ingredient_ids) → `ingredient_id, at`
- Changed semantics:
  - `InventoryListCurrentCosts` excludes rows whose receipt is voided.
  - `InventoryListIngredientCosts` returns `receipt_id NULL` and `voided bool` per row.
  - `InventoryIngredientUnitInUse` also checks receipt lines and adjustments.

- [ ] **Step 1: Write the migration** exactly as spec §4, including the `inventory_receipt_occurred_not_after_recorded` check, the production void check, the `SET`/`DELTA` mode check, and the `inventory_consumption_line_ingredient_index`.

- [ ] **Step 2: Write `InventoryStockAsOf`.** This is the one algorithm the spec fixes:

```sql
-- name: InventoryStockAsOf :many
WITH ids AS (SELECT unnest(sqlc.arg(ingredient_ids)::uuid[]) AS ingredient_id),
moves AS (
  SELECT l.ingredient_id, r.occurred_at AS at, l.stock_quantity AS qty, true AS manual
    FROM inventory_stock_receipt_lines l JOIN inventory_stock_receipts r ON r.id = l.receipt_id
   WHERE r.voided_at IS NULL
  UNION ALL
  SELECT p.ingredient_id, p.recorded_at, p.yield_stock_quantity, true
    FROM inventory_batch_productions p WHERE p.voided_at IS NULL
  UNION ALL
  SELECT pl.ingredient_id, p.recorded_at, -pl.stock_quantity, true
    FROM inventory_batch_production_lines pl JOIN inventory_batch_productions p ON p.id = pl.production_id
   WHERE p.voided_at IS NULL
  UNION ALL
  SELECT a.ingredient_id, a.recorded_at, a.stock_delta, true
    FROM inventory_stock_adjustments a WHERE a.mode = 'DELTA'
  UNION ALL
  SELECT cl.ingredient_id, c.recorded_at, -cl.quantity, false
    FROM inventory_consumption_lines cl JOIN inventory_consumptions c ON c.id = cl.consumption_id
   WHERE c.status = 'ACTIVE'
),
sets AS (
  SELECT DISTINCT ON (a.ingredient_id) a.ingredient_id, a.recorded_at AS at, a.target_stock_quantity
    FROM inventory_stock_adjustments a
   WHERE a.mode = 'SET' AND a.recorded_at < sqlc.arg(until)::timestamptz
   ORDER BY a.ingredient_id, a.recorded_at DESC, a.id DESC
),
firsts AS (
  SELECT ingredient_id, min(at) AS at FROM moves
   WHERE manual AND at < sqlc.arg(until)::timestamptz GROUP BY ingredient_id
)
SELECT ids.ingredient_id,
       coalesce(s.at, f.at)::timestamptz AS base_at,  -- NULL: no stock
       (s.at IS NOT NULL)::boolean AS base_is_set,
       s.target_stock_quantity AS base_quantity,
       coalesce(sum(m.qty) FILTER (WHERE
           m.at < sqlc.arg(until)::timestamptz AND
           ((s.at IS NOT NULL AND m.at > s.at) OR (s.at IS NULL AND f.at IS NOT NULL AND m.at >= f.at))), 0)::numeric AS moved
FROM ids
LEFT JOIN sets s ON s.ingredient_id = ids.ingredient_id
LEFT JOIN firsts f ON f.ingredient_id = ids.ingredient_id
LEFT JOIN moves m ON m.ingredient_id = ids.ingredient_id
GROUP BY ids.ingredient_id, s.at, s.target_stock_quantity, f.at;
```

  Write the other queries listed under Interfaces. Run `make sqlc`.

- [ ] **Step 3: Write failing schema tests** in `schema_integration_test.go`:
  - `TestReceiptOccurredNotAfterRecorded`: insert with `occurred_at = recorded_at + 1s` → check violation `inventory_receipt_occurred_not_after_recorded`.
  - `TestAdjustmentModeCheck`: `SET` without `target_stock_quantity` and `DELTA` with `stock_delta = 0` are both rejected by `inventory_adjustment_mode_valid`.
  - `TestAdjustmentNoteRequired`: `OTHER` with a NULL note is rejected by `inventory_adjustment_note_required`.
  - `TestVoidCheck`: setting `voided_at` without `void_reason` on a receipt is rejected by `inventory_receipt_void_valid`.

- [ ] **Step 4: Run** `make migrate`-equivalent through the test DB: `TEST_DATABASE_URL=... go test -tags=integration -count=1 -run 'TestReceiptOccurred|TestAdjustment|TestVoidCheck' ./internal/inventory/`. Expected: PASS (the migration is the implementation; on first run before Step 1 they fail on missing tables).

- [ ] **Step 5: Run the existing inventory suite** `go test -tags=integration -count=1 ./internal/inventory/`. Expected: PASS. `InventoryInsertIngredientCost` callers in `ingredients.go` pass `RecordedAt: time.Now()` and a NULL `ReceiptLineID`.

- [ ] **Step 6: Commit** `feat(inventory): add stock ledger schema and queries`

---

### Task 2: Pure domain: constants, validation, stock-card balance

**Files:**
- Modify: `internal/inventory/domain.go`, `internal/inventory/errors.go` (sentinels only; HTTP mapping is Task 7)
- Create: `internal/inventory/stock.go`, `internal/inventory/stock_test.go`

**Interfaces:**
- Produces in `domain.go`:
  - `CapRecordBatches = "inventory.record_batches"`
  - Ops: `OpRecordReceipt = "inventory.record_receipt"`, `OpVoidReceipt = "inventory.void_receipt"`, `OpRecordProduction = "inventory.record_production"`, `OpVoidProduction = "inventory.void_production"`, `OpRecordAdjustment = "inventory.record_adjustment"`
  - Events: `EventReceiptRecorded = "INVENTORY_RECEIPT_RECORDED"`, `EventReceiptVoided = "INVENTORY_RECEIPT_VOIDED"`, `EventBatchProduced = "INVENTORY_BATCH_PRODUCED"`, `EventBatchProductionVoided = "INVENTORY_BATCH_PRODUCTION_VOIDED"`, `EventStockAdjusted = "INVENTORY_STOCK_ADJUSTED"`
  - `ModeDelta = "DELTA"`, `ModeSet = "SET"`; `ReasonOpening`, `ReasonDamaged`, `ReasonExpired`, `ReasonCorrection`, `ReasonOther` with the spec's codes
  - Limits: `MaxReceiptLines = 50`, `MaxNoteLength = 200`, `MaxBatches = 100.0`, `MaxReceiptBackdate = 7 * 24 * time.Hour`
- Produces in `errors.go`: `ErrNoBatchRecipe`, `ErrInvalidBatches`, `ErrDuplicateReceiptIngredient`, `ErrTooManyReceiptLines`, `ErrInvalidAdjustment`, `ErrInvalidOccurredAt`, `ErrAlreadyVoided`, `ErrReceiptNotFound`, `ErrProductionNotFound`, `ErrInvalidNote`
- Produces in `stock.go`:
  - `func ValidateOccurredAt(occurred *time.Time, now time.Time) (time.Time, error)`: nil → `now`; outside `[now − MaxReceiptBackdate, now]` → `ErrInvalidOccurredAt`
  - `func ValidateBatches(b float64) (float64, error)`: returns `Round3(b)`; `<= 0` or `> MaxBatches` → `ErrInvalidBatches`
  - `func NormalizeNote(s *string, required bool) (*string, error)`: trims and collapses whitespace like `NormalizeName`; empty → nil; required and nil → `ErrInvalidNote`; > `MaxNoteLength` runes → `ErrInvalidNote`
  - `func ValidateAdjustmentInput(mode, reason string, quantity float64) error`: unknown mode or reason → `ErrInvalidAdjustment`; `DELTA` with `Round3(q) == 0`, or `SET` with `q < 0` → `ErrInvalidQuantity`; `|q| > MaxStockQuantity` → `ErrInvalidQuantity`
  - `func NoteRequired(reason string) bool`: true for `CORRECTION`, `OTHER`
  - `type StockEntry struct { At time.Time; Kind string; RefID uuid.UUID; Quantity float64; Voided bool; IsSet bool }` (for `SET`, `Quantity` is the target)
  - `func RunningBalance(opening *float64, entries []StockEntry) (balances []*float64, closing *float64)`: entries in time order; a voided entry gets its predecessor's balance and does not change it; a `SET` resets the balance to its target; any other entry adds `Quantity` to the balance, treating a nil balance as 0 (it starts the count, spec §3.1). Results rounded with `Round3`.

- [ ] **Step 1: Write failing tests** in `stock_test.go`:
  - `TestValidateOccurredAt`: nil → now; now − 7d → ok; now − 7d − 1s → `ErrInvalidOccurredAt`; now + 1s → `ErrInvalidOccurredAt`.
  - `TestValidateBatches`: `1.5` → `1.5`; `0.0004` → error (rounds to 0); `100` ok; `100.001` error; `-1` error.
  - `TestNormalizeNote`: `"  chợ   Bà Chiểu "` → `"chợ Bà Chiểu"`; `"   "` with required → `ErrInvalidNote`; 201 runes → `ErrInvalidNote`.
  - `TestValidateAdjustmentInput`: `DELTA 0` → `ErrInvalidQuantity`; `SET 0` ok; `SET -1` error; mode `"ADD"` → `ErrInvalidAdjustment`; reason `"LOST"` → `ErrInvalidAdjustment`.
  - `TestRunningBalance`: opening nil, entries receipt +1000, consumption −40, voided receipt +500, `SET` 800, consumption −40 → balances `[1000, 960, 960, 800, 760]`, closing `760`.
  - `TestRunningBalanceEmpty`: opening `ptr(5)`, no entries → closing `5`; opening nil → closing nil.

- [ ] **Step 2: Run** `go test ./internal/inventory/ -run 'TestValidate|TestNormalizeNote|TestRunningBalance'`. Expected: FAIL, undefined.

- [ ] **Step 3: Implement** the constants, sentinels and the `stock.go` functions above.

- [ ] **Step 4: Run** the same command. Expected: PASS. Also run `go test ./internal/inventory/`: PASS.

- [ ] **Step 5: Commit** `feat(inventory): stock ledger domain rules`

---

### Task 3: Stock Receipts and cost from receipts

**Files:**
- Create: `internal/inventory/receipts.go`, `internal/inventory/receipts_integration_test.go`
- Modify: `internal/inventory/dto.go`, `internal/inventory/reads.go` (`GetIngredient` cost history), `internal/inventory/ingredients.go` (`toCostEntry`)

**Interfaces:**
- Consumes: Task 1 queries, Task 2 validation, `resolveFactor`, `lockIngredient`, `nullString`, `nullUUID`, `executeMutation`.
- Produces in `dto.go`:
  - `ReceiptLineInput { IngredientID uuid.UUID "ingredient_id"; Quantity float64 "quantity"; Unit UnitRef "unit"; AmountVND int64 "amount_vnd" }`
  - `RecordReceiptCommand { RequestID "request_id"; OccurredAt *time.Time "occurred_at"; Note *string "note"; Lines []ReceiptLineInput "lines" }`
  - `VoidCommand { RequestID "request_id"; ID uuid.UUID "-"; Reason string "reason" }` (shared by receipts and productions)
  - `ReceiptLineResponse { ID, IngredientID, IngredientName, StockUnit, Quantity, UnitCode *string, IngredientUnitID *uuid.UUID, IngredientUnitName *string, StockQuantity float64, AmountVND *int64 "amount_vnd" }`
  - `ReceiptResponse { ID, Note *string, OccurredAt, RecordedAt time.Time, ActorName string, Voided bool, VoidedAt *time.Time, VoidReason *string, TotalVND *int64, Lines []ReceiptLineResponse }`
  - `CostEntryResponse` gains `ReceiptID *uuid.UUID "receipt_id"` and `Voided bool "voided"`.
- Produces in `receipts.go`:
  - `func (c *Commands) RecordReceipt(ctx, actor, RecordReceiptCommand) (int, ReceiptResponse, error)` → `201`
  - `func (c *Commands) VoidReceipt(ctx, actor, VoidCommand) (int, ReceiptResponse, error)` → `200`
  - `func loadReceipts(ctx, q, rows []sqlc.InventoryStockReceipt, withAmounts bool) ([]ReceiptResponse, error)` (Task 6 reuses it)

- [ ] **Step 1: Write failing integration tests** in `receipts_integration_test.go` (Manager actor, fresh ingredients via `createIngredient`):
  - `TestRecordReceiptAddsCost`: one line `Sữa đặc` 2 × `hộp` (380 g) for `50000` → response `201`, line `StockQuantity == 760`; `GetIngredient` current cost `Round4(50000/760) == 65.7895`; cost history first row has `ReceiptID == res.ID`, `Voided == false`.
  - `TestRecordReceiptRejects`: prepared Ingredient → `ErrCostOnPrepared`; retired → `ErrIngredientRetired`; same Ingredient twice → `ErrDuplicateReceiptIngredient`; 51 lines → `ErrTooManyReceiptLines`; zero lines → `ErrTooManyReceiptLines`; `amount_vnd 0` → `ErrInvalidAmount`; `occurred_at` 8 days back → `ErrInvalidOccurredAt`.
  - `TestVoidReceiptFallsBackCost`: manual cost 60000/kg, receipt 70000/kg, sell one unit via `newInvEnv` recipe that uses it (Consumption cost uses 70 VND/g), void receipt with reason `"Nhập nhầm"` → current cost back to 60; the earlier consumption line's `cost_per_stock_unit` still `70`; cost history row for the receipt has `Voided == true`.
  - `TestVoidReceiptTwice`: second void with a new request id → `ErrAlreadyVoided`; empty reason → `ErrInvalidNote`.
  - `TestRecordReceiptIdempotent`: same request id twice → one receipt, one cost row per line.
  - `TestReceiptUnitInUse`: a receipt line in `hộp`; `SetIngredientUnits` removing `hộp` → `ErrIngredientUnitInUse`.

- [ ] **Step 2: Run** `go test -tags=integration -count=1 -run 'TestRecordReceipt|TestVoidReceipt|TestReceiptUnitInUse' ./internal/inventory/`. Expected: FAIL, undefined.

- [ ] **Step 3: Implement `RecordReceipt`.** Validate before the mutation (line count 1–50, duplicate ids, amounts > 0, quantities via `Round3` in `(0, MaxStockQuantity]`, `UnitRef.Validate`, `NormalizeNote(note, false)`). `now := time.Now()`; `ValidateOccurredAt` inside the body against `now`. Fingerprint: occurred_at (or nil), note, lines. In the body, per line in request order: `lockIngredient`, RAW and non-retired checks, `resolveFactor`, `stockQty := Round3(qty*factor)`, cost per Stock Unit exactly as `RecordCost` computes it, insert line then cost row with `ReceiptLineID` and `RecordedAt: now`. Audit `EventReceiptRecorded` with `receipt_id`, `line_count`, `total_vnd`. Extract the per-Stock-Unit computation shared with `RecordCost` into `costPerStockUnit(amount int64, stockQty float64) (float64, error)` in `ingredients.go`.

- [ ] **Step 4: Implement `VoidReceipt`.** `NormalizeNote(&reason, true)` before the mutation; `InventoryLockReceipt` (`ErrReceiptNotFound` on no rows); already voided → `ErrAlreadyVoided`; `InventoryVoidReceipt` with `now`. Audit `EventReceiptVoided` with `receipt_id`, `reason`.

- [ ] **Step 5: Update `GetIngredient` and `toCostEntry`** to fill `ReceiptID` and `Voided` from the changed `InventoryListIngredientCosts`.

- [ ] **Step 6: Run** the Step 2 command, then the whole package with `-tags=integration`. Expected: PASS.

- [ ] **Step 7: Commit** `feat(inventory): stock receipts set ingredient cost`

---

### Task 4: Batch Productions and the Barista capability

**Files:**
- Modify: `internal/auth/domain.go`, `internal/auth/domain_test.go`
- Modify: `internal/inventory/executor.go`, `internal/inventory/dto.go`
- Create: `internal/inventory/productions.go`, `internal/inventory/productions_integration_test.go`

**Interfaces:**
- Consumes: `LoadBook` (`Book.Batches[id]` gives Stock-Unit lines and yield), Task 2 `ValidateBatches`, `NormalizeNote`, `VoidCommand`.
- Produces:
  - `auth.RoleCapabilities`: `"inventory.record_batches"` added to `RoleBarista` and `RoleManager`.
  - `func executeMutationWith[T any](ctx, r *Runner, actor Actor, requestID uuid.UUID, required, op string, fingerprint any, fn func(MutationContext) (int, T, AuditRecord, error)) (int, T, error)`; `executeMutation` becomes a call to it with `CapAdminister`.
  - `RecordProductionCommand { RequestID "request_id"; IngredientID uuid.UUID "ingredient_id"; Batches float64 "batches" }`
  - `ProductionLineResponse { IngredientID, IngredientName string, StockUnit string, StockQuantity float64 }`
  - `ProductionResponse { ID, IngredientID, IngredientName, StockUnit, Batches, YieldStockQuantity float64, RecordedAt, ActorName string, Voided bool, VoidedAt *time.Time, VoidReason *string, Lines []ProductionLineResponse }` (no cost field)
  - `func (c *Commands) RecordProduction(ctx, actor, RecordProductionCommand) (int, ProductionResponse, error)` → `201`, requires `CapRecordBatches`
  - `func (c *Commands) VoidProduction(ctx, actor, VoidCommand) (int, ProductionResponse, error)` → `200`, requires `CapAdminister`

- [ ] **Step 1: Write failing tests.**
  - `domain_test.go`: Barista caps contain `"inventory.record_batches"` and not `"inventory.administer"`; Manager caps contain `"inventory.record_batches"`.
  - `productions_integration_test.go`:
    - `TestRecordProductionSnapshots`: Base has Batch Recipe 250 g Powder → 1000 ml; Barista records `1.5` → yield `1500`, one line Powder `375`; then the Manager changes the Batch Recipe to 300 g; the production's lines read back unchanged (`375`).
    - `TestRecordProductionRejects`: RAW → `ErrBatchRecipeOnRaw`; PREPARED without Batch Recipe → `ErrNoBatchRecipe`; retired → `ErrIngredientRetired`; batches `0` / `101` → `ErrInvalidBatches`.
    - `TestRecordProductionRetiredInputStillDeducts`: retire Powder, record 1 batch → one line Powder `250`.
    - `TestCashierCannotRecordProduction`: Cashier → `ErrForbidden`.
    - `TestVoidProduction`: Barista void → `ErrForbidden`; Manager void with reason → `Voided`; second void → `ErrAlreadyVoided`.

- [ ] **Step 2: Run** `go test ./internal/auth/ -run TestDeriveCapabilities` and `go test -tags=integration -count=1 -run 'Production' ./internal/inventory/`. Expected: FAIL.

- [ ] **Step 3: Implement.** Add the capability; add `executeMutationWith`. `RecordProduction`: validate batches before the mutation; fingerprint `{ingredient_id, batches}`; body: `now`, `lockIngredient`, kind / retired checks, `LoadBook`, missing `Book.Batches[id]` → `ErrNoBatchRecipe`, `yield := Round3(batch.Yield*batches)`, insert production, then one line per Batch Recipe line with `Round3(line.StockQty*batches)` and the raw Ingredient's current name. Audit `EventBatchProduced` (`production_id`, `ingredient_id`, `batches`, `yield_stock_quantity`). `VoidProduction` mirrors `VoidReceipt`.

- [ ] **Step 4: Run** the Step 2 commands. Expected: PASS.

- [ ] **Step 5: Commit** `feat(inventory): batch productions recordable by baristas`

---

### Task 5: Stock Adjustments and Current Stock

**Files:**
- Create: `internal/inventory/stockload.go`, `internal/inventory/adjustments.go`
- Create: `internal/inventory/stock_integration_test.go`
- Modify: `internal/inventory/dto.go`

**Interfaces:**
- Consumes: `InventoryStockAsOf`, Task 2 validation, `resolveFactor`, `invEnv` helpers (`Submit`, `Cancel`, `WasteAndRemake`, `SetFeature`).
- Produces:
  - `type StockLevel struct { IngredientID uuid.UUID; BaseAt *time.Time; BaseIsSet bool; Quantity *float64 }` (`Quantity` nil = no stock)
  - `func LoadStock(ctx context.Context, q *sqlc.Queries, ids []uuid.UUID, until time.Time) (map[uuid.UUID]StockLevel, error)`: `Quantity = Round3(base_quantity_or_0 + moved)` when `base_at` is set, else nil.
  - `RecordAdjustmentCommand { RequestID "request_id"; IngredientID uuid.UUID "-"; Mode string "mode"; Quantity float64 "quantity"; Unit UnitRef "unit"; Reason string "reason"; Note *string "note" }`
  - `AdjustmentResponse { ID, IngredientID, Mode, Quantity, UnitCode *string, IngredientUnitID *uuid.UUID, StockDelta *float64, TargetStockQuantity *float64, StockBefore *float64, StockAfter *float64, Reason, Note *string, RecordedAt }`
  - `func (c *Commands) RecordAdjustment(ctx, actor, RecordAdjustmentCommand) (int, AdjustmentResponse, error)` → `201`

- [ ] **Step 1: Write failing integration tests** in `stock_integration_test.go`. Each uses `newInvEnv`, turns the feature on, and asserts `LoadStock(..., time.Now().Add(time.Second))`:
  - `TestStockFormula`: Condensed: receipt 2 hộp (760 g) → `760`; sell one coffee (30 g) → `730`; cancel a second sold coffee → still `730` after the cancel; waste-and-remake a third → `670` (two records active); `DELTA −10` `DAMAGED` → `660`; void the receipt → `−10` (the voided receipt no longer forms the baseline, so the baseline moves to the `DELTA` and the earlier sales fall before it, spec §3.1).
  - `TestProductionMovesBothSides`: `SET` Powder 1000 g and Base 0 ml; record 2 batches → Powder `500`, Base `2000`; sell one coffee (40 ml Base) → Base `1960`, Powder unchanged.
  - `TestSetIsCheckpoint`: receipt 1000 g; `SET` 900 (`stock_before 1000`, `stock_delta −100`); void the receipt → still `900`.
  - `TestLateReceiptBeforeSetKeepsStock`: `SET` Pearls 500 g; receipt dated yesterday 1 kg at 80000 → stock `500`; `GetIngredient` current cost `80`.
  - `TestConsumptionBeforeFirstEntryIgnored`: sell a coffee before any stock entry → `LoadStock` Quantity `nil`; receipt 760 g → `760` (the earlier 30 g not deducted).
  - `TestZeroChangeSetAccepted`: receipt 760, `SET` 760 → `201`, `StockDelta == 0`.
  - `TestSetWithoutPriorStock`: `SET` 300 on an Ingredient with no entries → `StockBefore` nil, `StockDelta` nil, stock `300`.
  - `TestAdjustmentRejects`: `OTHER` with no note → `ErrInvalidNote`; `DELTA 0` → `ErrInvalidQuantity`; unconvertible unit → `ErrUnitNotConvertible`.
  - `TestRetiredIngredientAdjustable`: retire after a receipt; `SET 0` → accepted.

- [ ] **Step 2: Run** `go test -tags=integration -count=1 -run 'TestStock|TestProductionMoves|TestSet|TestLateReceipt|TestConsumptionBefore|TestZeroChange|TestAdjustment|TestRetiredIngredientAdjustable' ./internal/inventory/`. Expected: FAIL.

- [ ] **Step 3: Implement `LoadStock`** over `InventoryStockAsOf`.

- [ ] **Step 4: Implement `RecordAdjustment`.** Validate input and `NormalizeNote(note, NoteRequired(reason))` before the mutation. Body: `now`, `lockIngredient` (retired allowed), `resolveFactor`, `stockQty := Round3(q*factor)`. `DELTA`: `stock_delta = stockQty`, which must be non-zero after conversion. `SET`: `LoadStock(..., []{id}, now)`; `target = stockQty`; `stock_before` and `stock_delta = Round3(target − before)` only when `before` is non-nil. Insert with `RecordedAt: now`. The response's `StockAfter` comes from `LoadStock` again with `now + 1µs`. Audit `EventStockAdjusted` (`ingredient_id`, `mode`, `reason`, `stock_delta`, `target_stock_quantity`).

- [ ] **Step 5: Run** the Step 2 command, then the whole package with `-tags=integration`. Expected: PASS.

- [ ] **Step 6: Commit** `feat(inventory): stock adjustments and current stock`

---

### Task 6: Stock reads

**Files:**
- Create: `internal/inventory/stockreads.go`, `internal/inventory/stockreads_integration_test.go`
- Modify: `internal/inventory/dto.go`

**Interfaces:**
- Consumes: `LoadStock`, `LoadBook` (costs), `features.OffIntervals`, `RunningBalance`, `loadReceipts`, Task 1 list queries, `executeRead`.
- Produces in `dto.go` and `stockreads.go`:
  - `StockRow { IngredientID, Name, Kind, StockUnit, Retired bool, Quantity *float64, Negative bool, LastMovementAt *time.Time, FeatureGap bool, Units []IngredientUnitResponse, ValueVND *float64 "value_vnd" }`
  - `StockResponse { Rows []StockRow; TotalValueVND *float64 "total_value_vnd" }`
  - `func (r *Reads) Stock(ctx, actor) (StockResponse, error)` (`CapAdminister`): every Ingredient, active first. `FeatureGap` is true when `OffIntervals(FeatureKey, BaseAt, now)` is non-empty. `ValueVND = Round2(qty × unit cost)` only with `CapViewCosts`, only for a positive quantity with a cost. The total sums those.
  - `StockCardQuery { From, To time.Time; TZOffsetMinutes int }`, validated with the INV-1 `ErrInvalidPeriod` rules (from < to, at most 366 days).
  - `StockCardEntry { At, Kind, RefID, Quantity float64, Voided bool, Balance *float64, Note *string, ActorName *string }`, with kinds as Task 1 plus `SALES_DAY` (one per local day; `At` is local midnight as an instant; `Quantity` is negative)
  - `StockCardResponse { IngredientID, Name, StockUnit, Units []IngredientUnitResponse, Opening *float64, Closing *float64, Entries []StockCardEntry }`
  - `func (r *Reads) StockCard(ctx, actor, id uuid.UUID, q StockCardQuery) (StockCardResponse, error)` (`CapAdminister`): `Opening = LoadStock(until=From)`; entries from `InventoryListStockEntries` merged with `InventoryListDailyConsumption` and sorted by `At`. Balances come from `RunningBalance`. A sales day counts only when it is after the baseline in effect. `Closing = LoadStock(until=To)` is authoritative. When it differs from the running result, because a sales day straddles a `SET` or the baseline start, the response keeps `Closing` from `LoadStock`.
  - `ListQuery { From, To time.Time }`
  - `func (r *Reads) ListReceipts(ctx, actor, ListQuery) ([]ReceiptResponse, error)` (`CapAdminister`; amounts only with `CapViewCosts`)
  - `func (r *Reads) ListProductions(ctx, actor, ListQuery) ([]ProductionResponse, error)` (`CapAdminister`)
  - `BatchOption { IngredientID, Name, StockUnit, Units []IngredientUnitResponse, YieldStockQuantity float64, Lines []ProductionLineResponse, Stock *float64 }`
  - `func (r *Reads) BatchOptions(ctx, actor) ([]BatchOption, error)` (`CapRecordBatches`): non-retired PREPARED with a Batch Recipe, sorted by name

- [ ] **Step 1: Write failing tests** in `stockreads_integration_test.go`:
  - `TestStockReadValueAndNegative`: Condensed `SET` 380 with cost 25000/380 g; Pearls stock `−50` via `DELTA` after a `SET 0` → Condensed `ValueVND == 25000`; Pearls `Negative == true`, `ValueVND == nil`; total `25000`. A Manager-only actor without `view_costs` is not possible (Manager holds both), so assert the projection function `stockRows(…, withCosts=false)` directly in the same file for `ValueVND == nil`.
  - `TestStockFeatureGap`: `SET` Sugar, turn the feature off then on (`env.SetFeature`) → `FeatureGap == true`; a new `SET` → `false`.
  - `TestStockCard`: from yesterday 00:00 to tomorrow 00:00 (UTC+7): receipt, two coffees sold today, `DELTA −10` → entries `RECEIPT`, `ADJUSTMENT_DELTA`, `SALES_DAY (−60)` in time order; `Closing` equals `LoadStock`.
  - `TestListReceiptsAndProductions`: a voided receipt and a production appear with `Voided` flags; production `ActorName` is the Barista's display name.
  - `TestBatchOptionsHaveNoCosts`: marshal `BatchOptions` to JSON and assert the bytes contain no `"cost` and no `"amount`.

- [ ] **Step 2: Run** `go test -tags=integration -count=1 -run 'TestStockRead|TestStockFeatureGap|TestStockCard|TestList|TestBatchOptions' ./internal/inventory/`. Expected: FAIL.

- [ ] **Step 3: Implement** the reads above.

- [ ] **Step 4: Run** the Step 2 command. Expected: PASS.

- [ ] **Step 5: Commit** `feat(inventory): stock, stock card and ledger reads`

---

### Task 7: HTTP routes, error mapping, swagger

**Files:**
- Create: `internal/inventory/http_stock.go`, `internal/inventory/http_stock_integration_test.go`
- Modify: `internal/inventory/routes.go`, `internal/inventory/errors.go` (mapping)
- Generated: `api/openapi/*` (`make swagger`)

**Interfaces:**
- Consumes: Tasks 3–6 commands and reads; `httpx.Actor`, `sendError`, `response.OK`, `response.Created` (whatever INV-1 handlers use).
- Produces routes (all behind `authn.RequireAuth()`, the feature gate, then the capability):

  | Method and path | Handler | Capability |
  |---|---|---|
  | `POST /inventory/receipts` | `handleRecordReceipt` | administer |
  | `POST /inventory/receipts/:receipt_id/void` | `handleVoidReceipt` | administer |
  | `GET /inventory/receipts?from=&to=` | `handleListReceipts` | administer |
  | `POST /inventory/batch-productions` | `handleRecordProduction` | record_batches |
  | `POST /inventory/batch-productions/:production_id/void` | `handleVoidProduction` | administer |
  | `GET /inventory/batch-productions?from=&to=` | `handleListProductions` | administer |
  | `GET /inventory/batch-options` | `handleBatchOptions` | record_batches |
  | `POST /inventory/ingredients/:ingredient_id/adjustments` | `handleRecordAdjustment` | administer |
  | `GET /inventory/stock` | `handleStock` | administer |
  | `GET /inventory/ingredients/:ingredient_id/stock-card?from=&to=&tz_offset_minutes=` | `handleStockCard` | administer |

- HTTP mapping per spec §8: `ErrNoBatchRecipe` 409 `NO_BATCH_RECIPE`; `ErrInvalidBatches` 400 `INVALID_BATCHES`; `ErrDuplicateReceiptIngredient` 400 `DUPLICATE_RECEIPT_INGREDIENT`; `ErrTooManyReceiptLines` 400 `TOO_MANY_RECEIPT_LINES`; `ErrInvalidAdjustment` 400 `INVALID_ADJUSTMENT`; `ErrInvalidOccurredAt` 400 `INVALID_OCCURRED_AT`; `ErrInvalidNote` 400 `INVALID_NOTE`; `ErrAlreadyVoided` 409 `ALREADY_VOIDED`; `ErrReceiptNotFound` 404 `RECEIPT_NOT_FOUND`; `ErrProductionNotFound` 404 `PRODUCTION_NOT_FOUND`.

- [ ] **Step 1: Write failing HTTP tests** in `http_stock_integration_test.go`, in the style of `http_integration_test.go`:
  - `TestBaristaSurface`: as a Barista with the feature on, `GET /inventory/batch-options` → 200, body contains no `"cost` or `"amount`; `POST /inventory/batch-productions` → 201; each of `GET /inventory/stock`, `POST /inventory/receipts`, `POST .../adjustments`, `POST .../void`, `GET /inventory/receipts`, `GET .../stock-card` → 403.
  - `TestStockRoutesFeatureDisabled`: feature off → every route in the table answers 403 `FEATURE_DISABLED`.
  - `TestStockErrorCodes`: a second void → 409 `ALREADY_VOIDED`; a production on a RAW Ingredient → 400 `BATCH_RECIPE_ON_RAW`; `occurred_at` in the future → 400 `INVALID_OCCURRED_AT`.
  - `TestReceiptRoundTrip`: POST a receipt as JSON, then `GET /inventory/stock` shows the quantity.

- [ ] **Step 2: Run** `go test -tags=integration -count=1 -run 'TestBaristaSurface|TestStockRoutes|TestStockErrorCodes|TestReceiptRoundTrip' ./internal/inventory/`. Expected: FAIL (404 routes).

- [ ] **Step 3: Implement** handlers with swag annotations (tag `inventory`, as INV-1), routes, and the error mapping. Parse `from`/`to` as RFC 3339 with the INV-1 report helper.

- [ ] **Step 4: Run** the Step 2 command. Expected: PASS. Then `make swagger` and confirm `git diff --stat api/` lists the new paths.

- [ ] **Step 5: Commit** `feat(inventory): stock ledger HTTP routes`

---

### Task 8: Glossary, roadmap, full verification

**Files:**
- Modify: `CONTEXT.md` (Inventory Extension section), `ROADMAP.md`, `docs/superpowers/specs/2026-12-01-inv-2-stock-ledger-design.md` (status line)

- [ ] **Step 1: Add the five spec §2 terms** (Stock Receipt, Batch Production, Stock Adjustment, Current Stock, Stock Baseline) to `CONTEXT.md` under **Inventory Extension**, worded as in the spec.

- [ ] **Step 2: Update `ROADMAP.md`.** Add an "Inventory Extension" block to Delivered with INV-1 and its spec. Add INV-2 (in progress, linking spec and this plan), INV-3 and INV-4 to Remaining.

- [ ] **Step 3: Verify the Core is untouched.** Run `git diff --stat origin/master -- internal/sales internal/preparation internal/platform internal/catalog internal/tables internal/shift`. Expected: no output. Run `go test -run TestCoreDoesNotImportInventory ./internal/inventory/`. Expected: PASS.

- [ ] **Step 4: Full verification.** Run `make fmt vet lint test test-integration`. Expected: all pass. Then `make vuln`. Expected: no new findings.

- [ ] **Step 5: Commit** `docs(inv-2): glossary terms and roadmap`
