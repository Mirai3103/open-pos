-- 000030: Add reporting window indexes for core POS operational tables.
--
-- Supports Manager report window scans on payments, shift closures,
-- preparation lifecycle, wastes, cash movements, and charge adjustments.
-- (refund_completions.completed_at, preparation_cancellations.occurred_at, and
-- sales_comps.occurred_at already have leading timestamp indexes from 000014.)

CREATE INDEX IF NOT EXISTS idx_payments_received_at
    ON payments (received_at);

CREATE INDEX IF NOT EXISTS idx_shift_closures_closed_at
    ON shift_closures (closed_at);

CREATE INDEX IF NOT EXISTS idx_preparation_units_queued_at
    ON preparation_units (queued_at);

CREATE INDEX IF NOT EXISTS idx_preparation_wastes_occurred_at
    ON preparation_wastes (occurred_at);

CREATE INDEX IF NOT EXISTS idx_cash_movements_occurred_at
    ON cash_movements (occurred_at);

CREATE INDEX IF NOT EXISTS idx_charge_adjustments_created_at
    ON charge_adjustments (created_at);
