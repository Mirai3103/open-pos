# Design Specification: Stock Ledger (`internal/inventory`, INV-2)

**Status:** approved (2026-12-01); backend implemented
**Builds on:** [INV-1, Ingredients, Recipes and Costing](2026-11-25-inv-1-ingredients-recipes-costing-design.md)
**Package:** `internal/inventory` (extension), `web/src/features/inventory`, `web/src/features/kds`

---

## 1. Purpose

The cafe is a single family-run shop with one store and one storeroom, staffed
by hired cashiers and baristas. The owner is not at the counter all day. INV-2
gives them two answers without standing there:

1. **What is running low**, so they buy in time.
2. **The number the stock should be at**, so that INV-3 (stock counts) can
   compare it with what is really on the shelf and show unusual loss.

More accurate gross profit, through costs taken from real purchases, is a side
benefit, not the goal.

INV-2 adds a **stock ledger** to the Inventory Extension: Stock Receipts
(purchases), Batch Productions (making a prepared Ingredient), and Stock
Adjustments (opening balance, breakage, expiry). Current Stock is computed from
those entries minus the Consumption Records INV-1 already writes for every
Preparation Unit.

### Goals

1. A Manager records a **Stock Receipt**: one shopping trip, one or more raw
   Ingredients, each with a quantity in a familiar unit and the amount paid.
   Each line also becomes that Ingredient's newest Ingredient Cost.
2. A Barista (or Manager) records a **Batch Production** from the preparation
   screen in a few taps: which prepared Ingredient, how many batches. It
   deducts the raw Ingredients of the Batch Recipe and adds the yield.
3. A Manager records a **Stock Adjustment** with a reason, either as a change
   ("−2 lon, đổ vỡ") or as the correct amount ("tồn đúng là 3 kg"). The first
   one per Ingredient is the opening balance.
4. Everyone with access sees **Current Stock** per Ingredient, in a readable
   unit, with negative stock highlighted.
5. A Manager sees a per-Ingredient **stock card** ("thẻ kho"): every entry that
   moved it, with sales summed per day.
6. Sales deduct stock automatically, with **no new write on the sale path**.

### Non-Goals

- Count sheets and variance against counted stock (INV-3).
- Minimum levels, low-stock alerts, automatic Availability changes (INV-4).
- Suppliers, purchase orders, payables, invoices.
- Weighted-average or FIFO costing. The newest cost wins, as in INV-1.
- Multiple storerooms or branches.
- Recording the actual yield of a batch when it differs from the Batch Recipe.
  The difference shows up at the INV-3 count.
- Stock for Outage Recovery Entries (Phase 10 is not built; see INV-1 §1).

### Anti-goals

These would make INV-2 a failure even if it worked:

- **A sale is slowed or blocked by stock.** Stock may go negative. No stock
  check, lock or write is added to Submit, Remake or Cancel.
- **A Barista sees a cost or a price paid.** Batch screens carry quantities
  only.
- **History is edited.** Entries are append-only. Mistakes are corrected by a
  void or by another entry.
- **Two places state the same fact.** Sales deductions live only in
  Consumption Records, never copied into the ledger (§11.1).

---

## 2. Terminology

Added to `CONTEXT.md` under **Inventory Extension**.

**Stock Receipt** (*Phiếu nhập*):
One purchase of raw Ingredients, recorded by a Manager, listing for each
Ingredient the quantity received and the amount paid; each line also sets that
Ingredient's newest Ingredient Cost. It is voided, not deleted, when entered by
mistake.
_Avoid_: Purchase order, invoice, delivery

**Batch Production** (*Mẻ nấu*):
The making of a number of batches of a prepared Ingredient, which takes the raw
Ingredients of its Batch Recipe out of stock and puts the yield in, as the
Batch Recipe stood at that moment.
_Avoid_: Batch Recipe, production order

**Stock Adjustment** (*Điều chỉnh tồn*):
A Manager's correction of one Ingredient's stock, with a reason, for things no
other record explains: the opening balance, breakage, expiry, a mistake.
_Avoid_: Stock count, variance, waste

**Current Stock** (*Tồn kho sổ sách*):
The quantity of an Ingredient the records say is on hand: the latest confirmed
amount ("tồn đúng là"), plus Stock Receipts and Batch Production yields, minus
Batch Production inputs and active Consumption Records since then, plus any
Stock Adjustments since then. It may be negative.
_Avoid_: Counted stock, actual stock

**Stock Baseline** (*Mốc chốt tồn*):
The point from which an Ingredient's Current Stock is counted: its latest
Stock Adjustment that states the correct amount, or, before any such
adjustment, its first stock entry of any kind.
_Avoid_: Stock count, opening stock

The existing **Waste** term is unchanged. A wasted Preparation Unit keeps its
Consumption Record, so its Ingredients leave stock. A Stock Adjustment with
reason *Hư hỏng* is for Ingredients lost outside a Preparation Unit.

---

## 3. Domain Rules

### 3.1 Current Stock

Every stock entry has an effective instant `at`: `occurred_at` for receipts
(§3.2), `recorded_at` for productions, adjustments and Consumption Records.

For Ingredient *i*, in its Stock Unit, with baseline *B* (§2):

- If *i* has a `SET` adjustment, *B* is the latest one by `at` (ties by id),
  and `base = B.target_stock_quantity`. Entries count when `at > B.at`.
- Otherwise *B* is *i*'s earliest receipt line, production (as output or input)
  or `DELTA` adjustment, `base = 0`, and entries count when `at ≥ B.at`.
- If *i* has no stock entry at all, it has **no stock** (shown "Chưa có số dư
  đầu kỳ"), not zero.

```text
stock(i) = base
           + Σ receipt line stock_quantity      (receipt not voided)
           + Σ production yield_stock_quantity  (production not voided, i is the prepared Ingredient)
           − Σ production line stock_quantity   (production not voided, i is a raw input)
           + Σ DELTA adjustment stock_delta
           − Σ consumption line quantity        (consumption ACTIVE)
           -- each Σ only over entries counted after B as above
```

- A `SET` is a checkpoint: it states the whole truth at its instant. An entry
  dated before it, including one entered late (§3.2) or voided later (§3.2,
  §3.3), does not move Current Stock, because the counted amount already
  reflected the shelf. This keeps a Manager's confirmed figure stable.
- Consumption Records written before an Ingredient's first stock entry (the
  INV-1 period) do not count: there was no known stock to deduct from.
- Consumption lines already hold Stock Unit quantities, and a prepared
  Ingredient is recorded as itself (INV-1 §4.5). So a sale deducts the prepared
  Ingredient, and only Batch Production deducts its raw inputs.
- Cancellation voids the Consumption Record (INV-1 §4.1), which puts the
  Ingredients back. Cancellation is only possible while a unit is `QUEUED`,
  before anything is made (`preparation.cancelUnit`), so this is correct.
- Waste keeps the record `ACTIVE`, so the Ingredients stay out.
- Retired Ingredients keep their stock. They are hidden from the default list,
  not zeroed.
- Stock is computed on read (§11.1). No balance is stored.

### 3.2 Stock Receipt

- One to 50 lines, each a **raw**, non-retired Ingredient, at most once per
  receipt (`ErrCostOnPrepared`, `ErrIngredientRetired`,
  `ErrDuplicateReceiptIngredient`).
- Each line: a positive quantity in a convertible unit (INV-1 §3.1), and a
  positive whole-VND amount paid for that quantity.
- An optional note per receipt (supplier, "chợ Bà Chiểu"), up to 200
  characters.
- **Date bought** (`occurred_at`): defaults to now; may be set back up to 7 days
  for a trip entered the next morning; never in the future
  (`ErrInvalidOccurredAt`). It orders the receipt in stock and on the stock
  card. If it falls before an Ingredient's latest `SET`, that line does not
  change Current Stock (§3.1); the form says so per line. The cost row still
  becomes the newest cost, by `recorded_at`, because it is the latest price
  learned.
- **Cost:** each line appends one `inventory_ingredient_costs` row with the
  same amount, quantity and unit, linked to the line. That row is the
  Ingredient's newest cost, exactly as if entered by hand (INV-1 §3.2). The
  manual cost entry stays available for a price check without a purchase.
- **Void:** a Manager voids a whole receipt with a required reason. Its lines
  stop counting in stock, and its cost rows stop counting as the current cost
  and are shown struck through in the cost history. The current cost falls back
  to the newest non-voided entry. Consumption Records already written at that
  cost are not changed: they are history. A receipt voids once
  (`ErrAlreadyVoided`).

### 3.3 Batch Production

- The Ingredient must be **prepared**, non-retired, and have a Batch Recipe
  (`ErrBatchRecipeOnRaw`, `ErrIngredientRetired`, `ErrNoBatchRecipe`).
- `batches` is positive, at most 3 decimals, at most 100
  (`ErrInvalidBatches`). The web offers steps of 0.5.
- At recording, the Batch Recipe is normalized to Stock Units and multiplied by
  `batches`. The yield and every input line are **snapshotted** on the
  production, with the input Ingredient's name. Later Batch Recipe edits do not
  change past productions.
- Retired raw inputs still deduct: the recipe still uses them (INV-1 §3.4).
- **Void:** a Manager voids a production with a required reason (a Barista
  tapped by mistake). Its yield and inputs stop counting. Once only.
- Batch Production does not change any cost. A prepared Ingredient's cost stays
  derived from its Batch Recipe and current raw costs (INV-1 §3.2).

### 3.4 Stock Adjustment

- Any Ingredient, raw or prepared. A retired one may be adjusted, so a Manager
  can bring it to zero.
- Entered in one of two modes:
  - `DELTA`: a non-zero signed quantity in a convertible unit, stored as a
    signed `stock_delta` in Stock Units.
  - `SET`: the correct quantity (≥ 0) in a convertible unit, stored as
    `target_stock_quantity`. It becomes the new Stock Baseline (§3.1). The
    server also stores the Current Stock it saw inside the transaction
    (`stock_before`) and `stock_delta = target − stock_before`, for display.
    A `SET` with zero change is allowed: it confirms the book.
- Reason, one of:

  | Code | Label | Note |
  |---|---|---|
  | `OPENING` | Số dư đầu kỳ | optional |
  | `DAMAGED` | Hư hỏng / đổ vỡ | optional |
  | `EXPIRED` | Hết hạn | optional |
  | `CORRECTION` | Sửa sai sót | required |
  | `OTHER` | Khác | required |

- Adjustments are not voided. A wrong one is corrected by another adjustment.
- A `SET` that races a concurrent sale may be off by that sale's quantity. It
  is accepted: a sale never waits on an adjustment, and the next `SET` or
  INV-3 count settles any residue.
- Voiding a receipt or production dated before a later `SET` of an affected
  Ingredient is allowed and leaves that Ingredient's Current Stock unchanged
  (§3.1). The void dialog names those Ingredients: "Đã chốt tồn sau phiếu
  này; tồn hiện tại của … không đổi."

### 3.5 Store Feature

Unchanged from INV-1 §4.6. All new routes sit under `/inventory` and return
`FEATURE_DISABLED` when it is off. While it is off, sales write no Consumption
Record, so Current Stock stays higher than the shelf. An Ingredient carries
`feature_gap` when the feature was off at any time after its Stock Baseline
(from `store_feature_changes`). A new `SET` moves the baseline past the gap and
clears the flag. The stock screen shows a banner when any row has it (§7.1).

---

## 4. Database

`000020_add_inventory_stock.sql`. Quantities `NUMERIC(14,3)` in Stock Units,
as in INV-1.

A `CHECK` that evaluates to `NULL` passes, so every check below that needs a
column present says `IS NOT NULL` explicitly.

```sql
CREATE TABLE IF NOT EXISTS inventory_stock_receipts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    note TEXT,
    occurred_at TIMESTAMPTZ NOT NULL,            -- date bought (§3.2)
    actor_staff_identity_id UUID NOT NULL REFERENCES staff_identities(id) ON DELETE RESTRICT,
    recorded_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    voided_at TIMESTAMPTZ,
    voided_by_staff_identity_id UUID REFERENCES staff_identities(id) ON DELETE RESTRICT,
    void_reason TEXT,
    CONSTRAINT inventory_receipt_occurred_not_after_recorded CHECK (occurred_at <= recorded_at),
    CONSTRAINT inventory_receipt_note_valid CHECK (note IS NULL OR length(btrim(note)) BETWEEN 1 AND 200),
    CONSTRAINT inventory_receipt_void_valid CHECK (
        (voided_at IS NULL AND voided_by_staff_identity_id IS NULL AND void_reason IS NULL) OR
        (voided_at IS NOT NULL AND voided_by_staff_identity_id IS NOT NULL
         AND void_reason IS NOT NULL AND length(btrim(void_reason)) BETWEEN 1 AND 200))
);
CREATE INDEX IF NOT EXISTS inventory_receipt_occurred_index ON inventory_stock_receipts (occurred_at DESC);

CREATE TABLE IF NOT EXISTS inventory_stock_receipt_lines (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    receipt_id UUID NOT NULL REFERENCES inventory_stock_receipts(id) ON DELETE RESTRICT,
    ingredient_id UUID NOT NULL REFERENCES inventory_ingredients(id) ON DELETE RESTRICT,
    quantity NUMERIC(14,3) NOT NULL,             -- as entered
    unit_code TEXT REFERENCES inventory_units(code),
    ingredient_unit_id UUID REFERENCES inventory_ingredient_units(id) ON DELETE RESTRICT,
    stock_quantity NUMERIC(14,3) NOT NULL,       -- normalized at entry
    amount_vnd BIGINT NOT NULL,
    position INTEGER NOT NULL,
    CONSTRAINT inventory_receipt_line_quantity_positive CHECK (quantity > 0 AND stock_quantity > 0),
    CONSTRAINT inventory_receipt_line_amount_positive CHECK (amount_vnd > 0),
    CONSTRAINT inventory_receipt_line_one_unit CHECK ((unit_code IS NULL) <> (ingredient_unit_id IS NULL)),
    CONSTRAINT inventory_receipt_line_ingredient_unique UNIQUE (receipt_id, ingredient_id)
);
CREATE INDEX IF NOT EXISTS inventory_receipt_line_ingredient_index ON inventory_stock_receipt_lines (ingredient_id);

ALTER TABLE inventory_ingredient_costs
    ADD COLUMN IF NOT EXISTS receipt_line_id UUID UNIQUE
        REFERENCES inventory_stock_receipt_lines(id) ON DELETE RESTRICT;

CREATE TABLE IF NOT EXISTS inventory_batch_productions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ingredient_id UUID NOT NULL REFERENCES inventory_ingredients(id) ON DELETE RESTRICT,  -- PREPARED
    batches NUMERIC(14,3) NOT NULL,
    yield_stock_quantity NUMERIC(14,3) NOT NULL, -- recipe yield × batches
    actor_staff_identity_id UUID NOT NULL REFERENCES staff_identities(id) ON DELETE RESTRICT,
    recorded_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    voided_at TIMESTAMPTZ,
    voided_by_staff_identity_id UUID REFERENCES staff_identities(id) ON DELETE RESTRICT,
    void_reason TEXT,
    CONSTRAINT inventory_production_batches_valid CHECK (batches > 0 AND batches <= 100),
    CONSTRAINT inventory_production_yield_positive CHECK (yield_stock_quantity > 0),
    CONSTRAINT inventory_production_void_valid CHECK (
        (voided_at IS NULL AND voided_by_staff_identity_id IS NULL AND void_reason IS NULL) OR
        (voided_at IS NOT NULL AND voided_by_staff_identity_id IS NOT NULL
         AND void_reason IS NOT NULL AND length(btrim(void_reason)) BETWEEN 1 AND 200))
);
CREATE INDEX IF NOT EXISTS inventory_production_ingredient_index ON inventory_batch_productions (ingredient_id);
CREATE INDEX IF NOT EXISTS inventory_production_recorded_index ON inventory_batch_productions (recorded_at DESC);

CREATE TABLE IF NOT EXISTS inventory_batch_production_lines (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    production_id UUID NOT NULL REFERENCES inventory_batch_productions(id) ON DELETE RESTRICT,
    ingredient_id UUID NOT NULL REFERENCES inventory_ingredients(id) ON DELETE RESTRICT,  -- RAW
    ingredient_name TEXT NOT NULL,
    stock_quantity NUMERIC(14,3) NOT NULL,       -- recipe line × batches
    CONSTRAINT inventory_production_line_positive CHECK (stock_quantity > 0)
);
CREATE INDEX IF NOT EXISTS inventory_production_line_ingredient_index ON inventory_batch_production_lines (ingredient_id);

CREATE TABLE IF NOT EXISTS inventory_stock_adjustments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ingredient_id UUID NOT NULL REFERENCES inventory_ingredients(id) ON DELETE RESTRICT,
    mode TEXT NOT NULL,                          -- DELTA, SET
    quantity NUMERIC(14,3) NOT NULL,             -- as entered (signed for DELTA, target for SET)
    unit_code TEXT REFERENCES inventory_units(code),
    ingredient_unit_id UUID REFERENCES inventory_ingredient_units(id) ON DELETE RESTRICT,
    stock_delta NUMERIC(14,3),                   -- DELTA: the change; SET: target − stock_before (NULL if no stock before)
    target_stock_quantity NUMERIC(14,3),         -- SET only: the new baseline
    stock_before NUMERIC(14,3),                  -- SET only: Current Stock seen; NULL when the Ingredient had none
    reason TEXT NOT NULL,
    note TEXT,
    actor_staff_identity_id UUID NOT NULL REFERENCES staff_identities(id) ON DELETE RESTRICT,
    recorded_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT inventory_adjustment_mode_valid CHECK (
        (mode = 'DELTA' AND quantity <> 0 AND stock_delta IS NOT NULL AND stock_delta <> 0
                        AND target_stock_quantity IS NULL AND stock_before IS NULL) OR
        (mode = 'SET' AND quantity >= 0 AND target_stock_quantity IS NOT NULL AND target_stock_quantity >= 0)),
    CONSTRAINT inventory_adjustment_one_unit CHECK ((unit_code IS NULL) <> (ingredient_unit_id IS NULL)),
    CONSTRAINT inventory_adjustment_reason_valid CHECK (reason IN ('OPENING','DAMAGED','EXPIRED','CORRECTION','OTHER')),
    CONSTRAINT inventory_adjustment_note_required CHECK (
        reason NOT IN ('CORRECTION','OTHER') OR (note IS NOT NULL AND length(btrim(note)) BETWEEN 1 AND 200))
);
CREATE INDEX IF NOT EXISTS inventory_adjustment_ingredient_index ON inventory_stock_adjustments (ingredient_id, recorded_at DESC);

CREATE INDEX IF NOT EXISTS inventory_consumption_line_ingredient_index
    ON inventory_consumption_lines (ingredient_id);
```

- `InventoryListCurrentCosts` and the cost history read exclude, or mark, cost
  rows whose receipt is voided (`LEFT JOIN` lines and receipts,
  `voided_at IS NULL`). `LoadBook` therefore costs future Consumption Records
  at the fallback cost after a void.
- `inventory_ingredient_units` rows referenced by receipt lines or adjustments
  count as "in use" for INV-1's `PUT .../units` removal check.
- An Ingredient referenced by any new table counts as referenced for INV-1's
  Stock Unit lock (§3.1 of INV-1).
- Current Stock is one query: each Ingredient's baseline (latest `SET`, else
  earliest entry), then a `UNION ALL` of the signed sources after it, grouped by
  `ingredient_id`. A single cafe writes a few hundred consumption lines a day,
  and every `SET` shortens the sum, so it stays cheap with the new indexes.
  INV-3 counts will become baselines the same way.
- `inventory_consumption_lines` gains no time column; the query joins
  `inventory_consumptions.recorded_at`.

---

## 5. Capabilities

| Capability | Roles | Grants |
|---|---|---|
| `inventory.record_batches` *(new)* | BARISTA, MANAGER | `POST /inventory/batch-productions`, `GET /inventory/batch-options` |
| `inventory.administer` | MANAGER | Receipts, adjustments, voids, stock reads, stock card, production list |
| `inventory.view_costs` | MANAGER | Amounts on receipts, stock value |

A Barista holding only `inventory.record_batches` never receives a cost or an
amount from any route.

---

## 6. Commands and Reads

All mutations go through `internal/platform/command` (request-id idempotency,
audit in the same transaction), as INV-1 does.

### 6.1 Mutations

| Route | Capability | Effect | Audit event |
|---|---|---|---|
| `POST /inventory/receipts` | `administer` | Record a receipt and its cost rows | `INVENTORY_RECEIPT_RECORDED` |
| `POST /inventory/receipts/:id/void` | `administer` | Void, with reason | `INVENTORY_RECEIPT_VOIDED` |
| `POST /inventory/batch-productions` | `record_batches` | Record a production | `INVENTORY_BATCH_PRODUCED` |
| `POST /inventory/batch-productions/:id/void` | `administer` | Void, with reason | `INVENTORY_BATCH_PRODUCTION_VOIDED` |
| `POST /inventory/ingredients/:id/adjustments` | `administer` | Record an adjustment | `INVENTORY_STOCK_ADJUSTED` |

### 6.2 Reads

| Route | Capability | Returns |
|---|---|---|
| `GET /inventory/stock` | `administer` | Per Ingredient: Current Stock, display quantity (§7.3), negative flag, last movement time, `feature_gap` flag (§3.5); stock value per row and total with `view_costs` |
| `GET /inventory/ingredients/:id/stock-card?from=&to=&tz_offset_minutes=` | `administer` | Stock at `from`, entries in `[from, to)` by effective instant (receipts, productions as output or input, adjustments; voided ones listed struck through and not counted), sales summed per local day, a running balance computed with the §3.1 rules (a `SET` resets it), stock at `to` |
| `GET /inventory/receipts?from=&to=` | `administer` | Receipts by `occurred_at`, with lines; amounts only with `view_costs` |
| `GET /inventory/batch-productions?from=&to=` | `administer` | Productions with lines and actor names |
| `GET /inventory/batch-options` | `record_batches` | Non-retired prepared Ingredients with a Batch Recipe: name, yield in Stock Unit and display unit, input lines (name, quantity), Current Stock. No costs |

Periods are `[from, to)` RFC 3339 instants as in INV-1 §6.3.

Stock card entry kinds read from the storeroom's side: `RECEIPT` (+),
`PRODUCTION_IN` (+, the yield of the prepared Ingredient),
`PRODUCTION_OUT` (−, a raw input taken by a production), `ADJUSTMENT_DELTA`
(signed), `ADJUSTMENT_SET` (quantity is the target), and `SALES_DAY` (−, the
sales of one local day). Each entry carries the recording actor's name.

A day's sales are split at the baselines that fall inside it (each `SET`, and
the first entry when the period opens with no stock), so the running balance
follows §3.1 exactly: one `SALES_DAY` per local day and segment, placed just
before the end of its segment (the next baseline, local midnight or `to`). A
segment before the first entry is listed but not counted. The last running
balance therefore equals the stock at `to`.

---

## 7. Web

### 7.1 Quản lý → **Kho** tab (`manage/stock.tsx`)

Shown when the feature is on and `inventory.administer` is held. Three
segments:

```text
┌ Kho ─────────────────────────────────────────────────────────────┐
│ [Tồn kho] [Phiếu nhập] [Mẻ nấu]          [+ Nhập hàng] [Điều chỉnh]│
│ 🔍 Tìm nguyên liệu…      Loại: Tất cả ▾   ☐ Hiện NL đã ngưng        │
│──────────────────────────────────────────────────────────────────│
│ Sữa đặc          Thô     1 520 g  ≈ 4 lon       hôm nay 09:12    │
│ Trân châu đen    BTP     −300 g                 hôm qua 21:40  ⚠ │
│ Cốt cà phê phin  BTP     1.2 l                  hôm nay 07:05    │
│──────────────────────────────────────────────────────────────────│
│ Giá trị tồn kho: 2 345 000 ₫ (chỉ tính NL có giá)                 │
└──────────────────────────────────────────────────────────────────┘
```

- **Tồn kho:** the list above. Negative rows are red. A banner appears when
  any row has `feature_gap`: "Kho từng bị tắt; tồn kho có thể cao hơn thực
  tế." Clicking a row opens the **Thẻ kho** sheet: date range, opening and
  closing stock, entries, daily sales lines, and an "Điều chỉnh" action.
- Rows with no stock show "Chưa có số dư đầu kỳ" and a "Nhập số dư" action
  that opens Điều chỉnh in "Tồn đúng là" mode with reason Số dư đầu kỳ.
- **Nhập hàng** (dialog): date bought (Hôm nay / Hôm qua / pick, last 7 days),
  optional note, then rows of ingredient picker (raw, non-retired), quantity,
  unit picker (convertible units), amount paid; a running total; save. Same
  picker as INV-1's recipe editor.
- **Điều chỉnh** (dialog): ingredient, mode toggle "Tồn đúng là" (default) vs
  "Thêm/bớt", quantity and unit, reason, note (required for Sửa sai sót and
  Khác). In "Tồn đúng là" mode it shows the current stock and the resulting
  change.
- **Phiếu nhập:** list by date, expandable lines, "Hủy phiếu" with reason.
- **Mẻ nấu:** list by date with who made it, "Hủy" with reason.

### 7.2 KDS → **Nấu mẻ** button (`features/kds`)

Shown in the KDS header when the feature is on and
`inventory.record_batches` is held.

```text
┌ Nấu mẻ ───────────────────────────────┐
│ [Trân châu đen] [Cốt cà phê] [Syrup]  │   large touch buttons
│                                        │
│ Số mẻ:   [ − ]  1.5  [ + ]             │   step 0.5
│ Được:    1.5 kg Trân châu đen          │
│ Dùng:    300 g bột năng, 150 g đường   │
│ Tồn hiện tại: −300 g → 1 200 g         │
│                       [Hủy] [Xác nhận] │
└────────────────────────────────────────┘
```

No costs appear. After saving, a toast "Đã ghi 1.5 mẻ Trân châu đen".

### 7.3 Display quantity

A Stock Unit quantity is shown as:

- `g` ≥ 1000 → `kg`, `ml` ≥ 1000 → `l`, with up to 2 decimals; otherwise the
  base unit with no decimals; `piece` → "cái".
- Followed by "≈ N <unit>" in the Ingredient's most common Ingredient Unit
  (INV-1 §8.2) when it has one, one decimal.

This lives in `features/inventory/lib/` as a pure function.

### 7.4 Ingredient sheet (Nguyên liệu tab)

The cost history marks entries from a voided receipt as struck through and
labels receipt-sourced entries "Từ phiếu nhập …". The manual cost entry stays.

---

## 8. Errors

New sentinels, mapped in `errors.go`:

| Sentinel | HTTP | Code |
|---|---|---|
| `ErrNoBatchRecipe` | 409 | `NO_BATCH_RECIPE` |
| `ErrInvalidBatches` | 400 | `INVALID_BATCHES` |
| `ErrDuplicateReceiptIngredient` | 400 | `DUPLICATE_RECEIPT_INGREDIENT` |
| `ErrTooManyReceiptLines` | 400 | `TOO_MANY_RECEIPT_LINES` |
| `ErrInvalidAdjustment` (mode, reason) | 400 | `INVALID_ADJUSTMENT` |
| `ErrInvalidNote` (receipt note, void reason, adjustment note) | 400 | `INVALID_NOTE` |
| `ErrInvalidOccurredAt` | 400 | `INVALID_OCCURRED_AT` |
| `ErrAlreadyVoided` | 409 | `ALREADY_VOIDED` |
| `ErrReceiptNotFound`, `ErrProductionNotFound` | 404 | `RECEIPT_NOT_FOUND`, `PRODUCTION_NOT_FOUND` |

Reused: `ErrCostOnPrepared`, `ErrBatchRecipeOnRaw`, `ErrIngredientRetired`,
`ErrUnitNotConvertible`, `ErrInvalidQuantity`, `ErrInvalidAmount`. The web maps
each code to Vietnamese text in `features/inventory/lib/errors.ts`.

---

## 9. Testing

Follow INV-1's split: pure unit tests, PostgreSQL template integration tests.

- **Stock formula:** one Ingredient through receipt, production (as input and as
  output), both adjustment modes, sale, cancellation, waste, remake, receipt
  void, production void; Current Stock matches by hand at each step.
- **No sale-path change:** Submit, Remake and Cancel issue the same statements
  as before INV-2 (the existing decoupling test is extended).
- **Cost from receipt:** a receipt sets the current cost; voiding it falls back
  to the previous entry; a Consumption Record written in between keeps its cost.
- **Batch snapshot:** editing the Batch Recipe after a production leaves that
  production's lines unchanged.
- **Baseline:** a `SET` fixes Current Stock at its target; a receipt dated
  before it, entered after it, does not change stock; voiding a production
  dated before it does not change stock; a zero-change `SET` is accepted.
- **No baseline:** an Ingredient with only INV-1-era Consumption Records has
  no stock; its first receipt starts the count and earlier consumption is
  ignored.
- **Late receipt:** `occurred_at` 8 days back or in the future is rejected;
  the cost row is still the newest cost.
- **Feature gap:** set for an off interval after the baseline; cleared by a
  later `SET`.
- **Capabilities:** a Barista can record a production and read batch options,
  and gets `403` on every other new route; no Barista response contains an
  amount or cost field.
- **Feature off:** every new route returns `FEATURE_DISABLED`; `feature_gap`
  is set for an Ingredient with entries before an off interval.
- **Idempotency:** a replayed receipt request creates one receipt and one cost
  row per line.
- **Web:** display-quantity function, receipt and adjustment form drafts,
  batch dialog preview math, component tests in the INV-1 style.

---

## 10. Approaches Considered

Chosen with the owner on 2026-12-01.

1. **Ledger for manual entries; sales read from Consumption Records**
   *(chosen)*. Receipts, productions and adjustments are stored; Current Stock
   subtracts active consumption lines on read. Sales write nothing new, so a
   sale can never be slowed or blocked by stock, cancellations restore stock
   through the existing void, and off-periods line up with the records that
   exist. Cost: stock is a sum on read; fine at one cafe's volume.
2. **Every movement in one ledger, including each sale.** The subscribers
   would also write ledger rows on create and void. A per-Ingredient stock card
   would be one table, but every sale would be stated twice (Consumption Record
   and ledger) and the two must be kept in step forever. Rejected.
3. **A stored running balance per Ingredient**, updated on every sale. Rejected
   without detailed design: concurrent orders would contend on the same hot rows
   (milk, sugar) during the rush, against the "never slow a sale" anti-goal.

---

## 11. Decisions

1. **Sales deductions are read, not copied** (§10). The Consumption Record is
   the only statement of what a sale used.
2. **Newest cost wins.** A receipt line is a cost entry. Weighted average was
   rejected for a small shop with stable prices: harder to explain, little
   difference in margin.
3. **Batches are recorded by Baristas at the preparation screen**, chosen with
   the owner: the person who cooks the pearls records them, or the prepared
   stock drifts. A new capability keeps them away from costs and the rest of
   the ledger.
4. **Only Managers void or adjust.** A Barista's mistaken batch is voided by a
   Manager. Self-undo was rejected to keep the Barista surface to one command.
5. **Negative stock is allowed and shown.** Blocking a sale on stock is an
   anti-goal; negative stock is a prompt to record a receipt or a batch.
6. **Batch yield is the recipe's yield.** Recording actual yield is left to
   INV-3's count.
7. **Opening balance is an adjustment with reason `OPENING`**, usually in
   `SET` mode, not a separate concept.
8. **"Tồn đúng là" is a checkpoint, not a stored delta.** Storing only
   `target − current` would let a later void or a late-entered receipt move
   stock away from a figure the Manager just confirmed on the shelf. As a
   checkpoint, anything dated before it is already reflected. INV-3 counts will
   use the same rule.
9. **Receipts carry the date bought**, up to 7 days back, because a small shop
   often enters yesterday's market trip in the morning. Productions and
   adjustments are recorded as they happen and need none.
10. **Stock starts at the first stock entry.** Consumption from the INV-1
    period, before any receipt or count, is not deducted, so the stock screen
    does not open with large meaningless negatives.

---

## 12. Left to the builder

- sqlc query shapes, the stock `UNION ALL` query, and Go type names.
- Whether stock reads reuse `LoadBook` or a dedicated loader.
- Component structure in `features/inventory` and `features/kds`, following
  INV-1's patterns, and the exact Vietnamese microcopy beyond the labels above.
- Swagger annotations and orval regeneration.

## 13. Delivery

One branch, each step green:

1. Migration `000020`, sqlc queries, current-cost and units-in-use changes.
2. Domain: stock formula, receipt, production and adjustment validation, with
   unit tests.
3. Commands, reads, `inventory.record_batches`, errors, swagger; integration
   tests.
4. `CONTEXT.md` terms (§2) and `ROADMAP.md` (INV-1 delivered, INV-2 in
   progress).
5. Web: orval, Kho tab (Tồn kho, Nhập hàng, Điều chỉnh, Thẻ kho, lists), KDS
   Nấu mẻ dialog, ingredient sheet cost-history change.
