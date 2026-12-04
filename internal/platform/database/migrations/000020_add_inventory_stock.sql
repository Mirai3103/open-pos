-- 000020: Inventory Extension stock ledger (INV-2). Stock Receipts, Batch
-- Productions and Stock Adjustments. Quantities are NUMERIC(14,3) in Stock Units.
-- Current Stock is derived by query (InventoryStockAsOf); nothing here stores it.
-- CHECKs that need a column to be present say IS NOT NULL explicitly: a bare
-- comparison against NULL is unknown, and a CHECK passes on unknown.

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
