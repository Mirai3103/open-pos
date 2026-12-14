-- 000028: Switch all table UUID primary-key defaults to PostgreSQL 18 native uuidv7().
--
-- Time-ordered UUIDv7 keys eliminate random B-tree page splits while remaining
-- standard RFC 9562 UUIDs stored in UUID columns. Non-UUID random generators
-- (generate_transfer_reference in 000021 and table_qr_tokens backfill in 000027)
-- intentionally keep gen_random_uuid() because they require uniform random bits
-- in bytes 0..5 rather than a timestamp prefix.

ALTER TABLE staff_identities ALTER COLUMN id SET DEFAULT uuidv7();
ALTER TABLE staff_access_sessions ALTER COLUMN id SET DEFAULT uuidv7();

ALTER TABLE menu_categories ALTER COLUMN id SET DEFAULT uuidv7();
ALTER TABLE menu_items ALTER COLUMN id SET DEFAULT uuidv7();
ALTER TABLE menu_item_sizes ALTER COLUMN id SET DEFAULT uuidv7();
ALTER TABLE modifier_groups ALTER COLUMN id SET DEFAULT uuidv7();
ALTER TABLE modifier_options ALTER COLUMN id SET DEFAULT uuidv7();
ALTER TABLE audit_events ALTER COLUMN id SET DEFAULT uuidv7();

ALTER TABLE tables ALTER COLUMN id SET DEFAULT uuidv7();
ALTER TABLE service_sessions ALTER COLUMN id SET DEFAULT uuidv7();
ALTER TABLE table_assignments ALTER COLUMN id SET DEFAULT uuidv7();

ALTER TABLE sales_shifts ALTER COLUMN id SET DEFAULT uuidv7();
ALTER TABLE cash_movements ALTER COLUMN id SET DEFAULT uuidv7();

ALTER TABLE order_drafts ALTER COLUMN id SET DEFAULT uuidv7();
ALTER TABLE order_draft_items ALTER COLUMN id SET DEFAULT uuidv7();

ALTER TABLE checks ALTER COLUMN id SET DEFAULT uuidv7();
ALTER TABLE committed_items ALTER COLUMN id SET DEFAULT uuidv7();
ALTER TABLE committed_item_modifier_options ALTER COLUMN id SET DEFAULT uuidv7();
ALTER TABLE charge_allocations ALTER COLUMN id SET DEFAULT uuidv7();

ALTER TABLE payments ALTER COLUMN id SET DEFAULT uuidv7();

ALTER TABLE orders ALTER COLUMN id SET DEFAULT uuidv7();
ALTER TABLE order_items ALTER COLUMN id SET DEFAULT uuidv7();
ALTER TABLE preparation_units ALTER COLUMN id SET DEFAULT uuidv7();
ALTER TABLE preparation_unit_transitions ALTER COLUMN id SET DEFAULT uuidv7();
ALTER TABLE completed_sales ALTER COLUMN id SET DEFAULT uuidv7();

ALTER TABLE preparation_alerts ALTER COLUMN id SET DEFAULT uuidv7();
ALTER TABLE preparation_wastes ALTER COLUMN id SET DEFAULT uuidv7();
ALTER TABLE preparation_remakes ALTER COLUMN id SET DEFAULT uuidv7();
ALTER TABLE preparation_state_corrections ALTER COLUMN id SET DEFAULT uuidv7();

ALTER TABLE charge_adjustments ALTER COLUMN id SET DEFAULT uuidv7();
ALTER TABLE preparation_cancellations ALTER COLUMN id SET DEFAULT uuidv7();
ALTER TABLE sales_comps ALTER COLUMN id SET DEFAULT uuidv7();
ALTER TABLE payment_voids ALTER COLUMN id SET DEFAULT uuidv7();
ALTER TABLE refunds ALTER COLUMN id SET DEFAULT uuidv7();
ALTER TABLE refund_payment_allocations ALTER COLUMN id SET DEFAULT uuidv7();
ALTER TABLE refund_adjustment_allocations ALTER COLUMN id SET DEFAULT uuidv7();
ALTER TABLE refund_completions ALTER COLUMN id SET DEFAULT uuidv7();

ALTER TABLE shift_reconciliations ALTER COLUMN id SET DEFAULT uuidv7();
ALTER TABLE shift_cash_counts ALTER COLUMN id SET DEFAULT uuidv7();
ALTER TABLE shift_qr_observations ALTER COLUMN id SET DEFAULT uuidv7();
ALTER TABLE shift_closures ALTER COLUMN id SET DEFAULT uuidv7();
ALTER TABLE shift_discrepancies ALTER COLUMN id SET DEFAULT uuidv7();

ALTER TABLE abandoned_checkouts ALTER COLUMN id SET DEFAULT uuidv7();
ALTER TABLE store_feature_changes ALTER COLUMN id SET DEFAULT uuidv7();

ALTER TABLE inventory_ingredients ALTER COLUMN id SET DEFAULT uuidv7();
ALTER TABLE inventory_ingredient_units ALTER COLUMN id SET DEFAULT uuidv7();
ALTER TABLE inventory_ingredient_costs ALTER COLUMN id SET DEFAULT uuidv7();
ALTER TABLE inventory_recipes ALTER COLUMN id SET DEFAULT uuidv7();
ALTER TABLE inventory_recipe_lines ALTER COLUMN id SET DEFAULT uuidv7();
ALTER TABLE inventory_consumptions ALTER COLUMN id SET DEFAULT uuidv7();
ALTER TABLE inventory_consumption_lines ALTER COLUMN id SET DEFAULT uuidv7();

ALTER TABLE inventory_stock_receipts ALTER COLUMN id SET DEFAULT uuidv7();
ALTER TABLE inventory_stock_receipt_lines ALTER COLUMN id SET DEFAULT uuidv7();
ALTER TABLE inventory_batch_productions ALTER COLUMN id SET DEFAULT uuidv7();
ALTER TABLE inventory_batch_production_lines ALTER COLUMN id SET DEFAULT uuidv7();
ALTER TABLE inventory_stock_adjustments ALTER COLUMN id SET DEFAULT uuidv7();

ALTER TABLE session_merges ALTER COLUMN id SET DEFAULT uuidv7();

ALTER TABLE guest_order_requests ALTER COLUMN id SET DEFAULT uuidv7();
ALTER TABLE guest_order_request_items ALTER COLUMN id SET DEFAULT uuidv7();
ALTER TABLE guest_bill_requests ALTER COLUMN id SET DEFAULT uuidv7();
