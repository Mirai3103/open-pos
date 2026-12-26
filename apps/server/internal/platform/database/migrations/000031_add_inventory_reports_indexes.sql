-- 000031: Period-scan and join indexes for Inventory Reports (Wave 2).

CREATE INDEX IF NOT EXISTS inventory_adjustment_recorded_index
    ON inventory_stock_adjustments (recorded_at DESC);

CREATE INDEX IF NOT EXISTS inventory_production_line_production_index
    ON inventory_batch_production_lines (production_id);
