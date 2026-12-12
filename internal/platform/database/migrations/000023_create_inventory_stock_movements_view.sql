-- 000023: The Stock Ledger as one view (architecture deepening, goal 5).
-- One row per stock movement, from the six sources InventoryStockAsOf,
-- InventoryListStockEntries, InventoryListDailyConsumption and
-- InventoryLastMovementAt used to spell out one by one. Adding a movement kind
-- means adding one branch here.
--
--   ingredient_id  the Ingredient whose stock moves
--   at             Receipt: occurred_at; everything else: recorded_at
--   kind           RECEIPT, PRODUCTION_OUT, PRODUCTION_IN, ADJUSTMENT_DELTA,
--                  ADJUSTMENT_SET, SALE
--   ref_id         the Receipt, Production, Adjustment or Consumption Record id
--   quantity       signed stock change (+ adds, - removes); for ADJUSTMENT_SET the
--                  target quantity, not a change
--   voided         true for a voided Receipt or Production and a non-ACTIVE
--                  Consumption Record; Adjustments are never voided
--   manual         false only for SALE: a sale never starts a stock baseline
--   detail         display text, never NULL; '' for SALE
--   actor_id       the recording staff member; NULL for SALE
--
-- Every branch is a plain join with no aggregate, so Postgres flattens the
-- UNION ALL and pushes ingredient_id and time filters into each branch, where the
-- per-table indexes apply.

CREATE OR REPLACE VIEW inventory_stock_movements AS
SELECT l.ingredient_id,
       r.occurred_at AS at,
       'RECEIPT'::text AS kind,
       r.id AS ref_id,
       l.stock_quantity::numeric AS quantity,
       (r.voided_at IS NOT NULL)::boolean AS voided,
       true::boolean AS manual,
       coalesce(r.void_reason, r.note, '')::text AS detail,
       r.actor_staff_identity_id AS actor_id
  FROM inventory_stock_receipt_lines l
  JOIN inventory_stock_receipts r ON r.id = l.receipt_id
UNION ALL
SELECT pl.ingredient_id,
       p.recorded_at,
       'PRODUCTION_OUT'::text,
       p.id,
       (-pl.stock_quantity)::numeric,
       (p.voided_at IS NOT NULL)::boolean,
       true::boolean,
       coalesce(p.void_reason, pi.name, '')::text,
       p.actor_staff_identity_id
  FROM inventory_batch_production_lines pl
  JOIN inventory_batch_productions p ON p.id = pl.production_id
  JOIN inventory_ingredients pi ON pi.id = p.ingredient_id
UNION ALL
SELECT p.ingredient_id,
       p.recorded_at,
       'PRODUCTION_IN'::text,
       p.id,
       p.yield_stock_quantity::numeric,
       (p.voided_at IS NOT NULL)::boolean,
       true::boolean,
       coalesce(p.void_reason, p.batches::text, '')::text,
       p.actor_staff_identity_id
  FROM inventory_batch_productions p
UNION ALL
SELECT a.ingredient_id,
       a.recorded_at,
       'ADJUSTMENT_DELTA'::text,
       a.id,
       a.stock_delta::numeric,
       false::boolean,
       true::boolean,
       (a.reason || coalesce(': ' || btrim(a.note), ''))::text,
       a.actor_staff_identity_id
  FROM inventory_stock_adjustments a
 WHERE a.mode = 'DELTA'
UNION ALL
SELECT a.ingredient_id,
       a.recorded_at,
       'ADJUSTMENT_SET'::text,
       a.id,
       a.target_stock_quantity::numeric,
       false::boolean,
       true::boolean,
       (a.reason || coalesce(': ' || btrim(a.note), ''))::text,
       a.actor_staff_identity_id
  FROM inventory_stock_adjustments a
 WHERE a.mode = 'SET'
UNION ALL
SELECT cl.ingredient_id,
       c.recorded_at,
       'SALE'::text,
       c.id,
       (-cl.quantity)::numeric,
       (c.status <> 'ACTIVE')::boolean,
       false::boolean,
       ''::text,
       NULL::uuid
  FROM inventory_consumption_lines cl
  JOIN inventory_consumptions c ON c.id = cl.consumption_id;
