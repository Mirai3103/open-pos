-- Inventory Extension queries. Every name starts with Inventory.

-- name: InventoryCreateIngredient :one
INSERT INTO inventory_ingredients (name, kind, stock_unit_code)
VALUES ($1, $2, $3)
RETURNING *;

-- name: InventoryGetIngredient :one
SELECT * FROM inventory_ingredients WHERE id = $1;

-- name: InventoryLockIngredient :one
-- FOR NO KEY UPDATE, not FOR UPDATE: a sale inserts consumption lines that
-- reference the Ingredient (FK check = FOR KEY SHARE), which FOR UPDATE would
-- block (and could deadlock). Inventory commands still serialize with each other.
SELECT * FROM inventory_ingredients WHERE id = $1 FOR NO KEY UPDATE;

-- name: InventoryRenameIngredient :one
UPDATE inventory_ingredients SET name = $2 WHERE id = $1 RETURNING *;

-- name: InventoryRetireIngredient :one
UPDATE inventory_ingredients SET retired_at = now() WHERE id = $1 RETURNING *;

-- name: InventoryListIngredients :many
SELECT * FROM inventory_ingredients
ORDER BY (retired_at IS NOT NULL), lower(name);

-- name: InventoryListIngredientUnits :many
SELECT * FROM inventory_ingredient_units
WHERE ingredient_id = ANY(sqlc.arg(ingredient_ids)::uuid[])
ORDER BY ingredient_id, lower(name);

-- name: InventoryGetIngredientUnit :one
SELECT * FROM inventory_ingredient_units WHERE id = $1 AND ingredient_id = $2;

-- name: InventoryInsertIngredientUnit :one
INSERT INTO inventory_ingredient_units (ingredient_id, name, stock_quantity)
VALUES ($1, $2, $3)
RETURNING *;

-- name: InventoryUpdateIngredientUnit :one
UPDATE inventory_ingredient_units SET name = $3, stock_quantity = $4
WHERE id = $1 AND ingredient_id = $2
RETURNING *;

-- name: InventoryDeleteIngredientUnit :exec
DELETE FROM inventory_ingredient_units WHERE id = $1 AND ingredient_id = $2;

-- name: InventoryIngredientUnitInUse :one
SELECT (EXISTS (SELECT 1 FROM inventory_recipe_lines WHERE ingredient_unit_id = sqlc.arg(id)::uuid)
     OR EXISTS (SELECT 1 FROM inventory_ingredient_costs WHERE ingredient_unit_id = sqlc.arg(id)::uuid)
     OR EXISTS (SELECT 1 FROM inventory_stock_receipt_lines WHERE ingredient_unit_id = sqlc.arg(id)::uuid)
     OR EXISTS (SELECT 1 FROM inventory_stock_adjustments WHERE ingredient_unit_id = sqlc.arg(id)::uuid))::boolean AS in_use;

-- name: InventoryInsertIngredientCost :one
-- receipt_line_id is NULL for a standalone price entry (INV-1) and set when the
-- row is written by a Stock Receipt line. recorded_at is explicit so a Receipt's
-- cost rows share its timestamp.
INSERT INTO inventory_ingredient_costs (ingredient_id, amount_vnd, quantity, unit_code,
                                        ingredient_unit_id, cost_per_stock_unit,
                                        actor_staff_identity_id, receipt_line_id, recorded_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING *;

-- name: InventoryListIngredientCosts :many
-- Cost history. receipt_id is NULL for a standalone entry; voided is true when
-- the row came from a voided Receipt (shown struck through, not used for costing).
SELECT c.*, l.receipt_id, (r.voided_at IS NOT NULL)::boolean AS voided
FROM inventory_ingredient_costs c
LEFT JOIN inventory_stock_receipt_lines l ON l.id = c.receipt_line_id
LEFT JOIN inventory_stock_receipts r ON r.id = l.receipt_id
WHERE c.ingredient_id = $1
ORDER BY c.recorded_at DESC, c.id DESC;

-- name: InventoryListCurrentCosts :many
-- Latest cost per Ingredient, ignoring rows whose Receipt is voided.
SELECT DISTINCT ON (c.ingredient_id) c.ingredient_id, c.cost_per_stock_unit
FROM inventory_ingredient_costs c
LEFT JOIN inventory_stock_receipt_lines l ON l.id = c.receipt_line_id
LEFT JOIN inventory_stock_receipts r ON r.id = l.receipt_id
WHERE r.voided_at IS NULL
ORDER BY c.ingredient_id, c.recorded_at DESC, c.id DESC;

-- name: InventoryFindRecipe :one
SELECT id FROM inventory_recipes
WHERE owner_kind = sqlc.arg(owner_kind)::text
  AND (menu_item_id = sqlc.arg(owner_id)::uuid OR size_id = sqlc.arg(owner_id)::uuid
       OR modifier_option_id = sqlc.arg(owner_id)::uuid OR ingredient_id = sqlc.arg(owner_id)::uuid)
FOR UPDATE;

-- name: InventoryGetRecipe :one
SELECT id, yield_quantity FROM inventory_recipes
WHERE owner_kind = sqlc.arg(owner_kind)::text
  AND (menu_item_id = sqlc.arg(owner_id)::uuid OR size_id = sqlc.arg(owner_id)::uuid
       OR modifier_option_id = sqlc.arg(owner_id)::uuid OR ingredient_id = sqlc.arg(owner_id)::uuid);

-- name: InventoryInsertRecipe :one
INSERT INTO inventory_recipes (owner_kind, menu_item_id, size_id, modifier_option_id,
                               ingredient_id, yield_quantity)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id;

-- name: InventoryUpdateRecipeYield :exec
UPDATE inventory_recipes SET yield_quantity = $2, updated_at = now() WHERE id = $1;

-- name: InventoryDeleteRecipe :exec
DELETE FROM inventory_recipes WHERE id = $1;

-- name: InventoryDeleteRecipeLines :exec
DELETE FROM inventory_recipe_lines WHERE recipe_id = $1;

-- name: InventoryInsertRecipeLine :exec
INSERT INTO inventory_recipe_lines (recipe_id, ingredient_id, quantity, unit_code,
                                    ingredient_unit_id, position)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: InventoryListRecipeLines :many
SELECT l.ingredient_id, l.quantity, l.unit_code, l.ingredient_unit_id, l.position,
       i.name AS ingredient_name, i.kind AS ingredient_kind, i.stock_unit_code,
       iu.name AS ingredient_unit_name
FROM inventory_recipe_lines l
JOIN inventory_ingredients i ON i.id = l.ingredient_id
LEFT JOIN inventory_ingredient_units iu ON iu.id = l.ingredient_unit_id
WHERE l.recipe_id = $1
ORDER BY l.position;

-- name: InventoryListBookLines :many
-- Every recipe line with what it needs to be normalized to Stock Units in Go:
-- a system unit's factor or an Ingredient Unit's stock quantity.
SELECT r.owner_kind, r.menu_item_id, r.size_id, r.modifier_option_id,
       r.ingredient_id AS owner_ingredient_id, r.yield_quantity,
       l.ingredient_id, l.quantity, u.factor_to_base, iu.stock_quantity
FROM inventory_recipes r
JOIN inventory_recipe_lines l ON l.recipe_id = r.id
LEFT JOIN inventory_units u ON u.code = l.unit_code
LEFT JOIN inventory_ingredient_units iu ON iu.id = l.ingredient_unit_id
ORDER BY r.id, l.position;

-- name: InventoryGetMenuItemForRecipe :one
SELECT mi.id, mi.retired_at,
       EXISTS (SELECT 1 FROM menu_item_sizes s
               WHERE s.menu_item_id = mi.id AND s.retired_at IS NULL)::boolean AS has_sizes
FROM menu_items mi WHERE mi.id = $1;

-- name: InventoryGetSizeForRecipe :one
SELECT id, menu_item_id, retired_at FROM menu_item_sizes WHERE id = $1;

-- name: InventoryGetOptionForRecipe :one
SELECT id, retired_at FROM modifier_options WHERE id = $1;

-- name: InventoryInsertConsumption :one
INSERT INTO inventory_consumptions (preparation_unit_id, menu_item_id, size_id,
                                    modifier_option_ids, cost_status, cost_total_vnd,
                                    recorded_at)
VALUES (sqlc.arg(preparation_unit_id), sqlc.arg(menu_item_id), sqlc.narg(size_id),
        sqlc.arg(modifier_option_ids)::uuid[], sqlc.arg(cost_status),
        sqlc.arg(cost_total_vnd), sqlc.arg(recorded_at))
ON CONFLICT (preparation_unit_id) DO NOTHING
RETURNING id;

-- name: InventoryInsertConsumptionLine :exec
INSERT INTO inventory_consumption_lines (consumption_id, ingredient_id, ingredient_name,
                                         ingredient_kind, stock_unit_code, quantity,
                                         cost_per_stock_unit, line_cost_vnd)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: InventoryVoidConsumptions :exec
UPDATE inventory_consumptions
SET status = 'VOIDED', voided_at = sqlc.arg(voided_at)::timestamptz
WHERE preparation_unit_id = ANY(sqlc.arg(preparation_unit_ids)::uuid[])
  AND status = 'ACTIVE';

-- name: InventoryListMenuForCosting :many
-- Read-only join into catalog tables (spec §7.1 read-model exception).
SELECT mi.id AS menu_item_id, mi.name AS item_name, mc.id AS category_id,
       mc.name AS category_name, mi.price_vnd,
       s.id AS size_id, s.name AS size_name, s.price_vnd AS size_price_vnd
FROM menu_items mi
JOIN menu_categories mc ON mc.id = mi.category_id
LEFT JOIN menu_item_sizes s ON s.menu_item_id = mi.id AND s.retired_at IS NULL
WHERE mi.retired_at IS NULL AND mc.retired_at IS NULL
ORDER BY mc.name, mi.name, s.price_vnd;

-- name: InventoryListOptionsForCosting :many
SELECT o.id AS modifier_option_id, o.name AS option_name, g.id AS group_id,
       g.name AS group_name, o.surcharge_vnd
FROM modifier_options o
JOIN modifier_groups g ON g.id = o.modifier_group_id
WHERE o.retired_at IS NULL AND g.retired_at IS NULL
ORDER BY g.name, o.name;

-- name: InventoryListGrossProfitUnits :many
-- Read-only join into Core tables (spec §7.2 read-model exception).
SELECT c.preparation_unit_id, c.menu_item_id, c.recorded_at, c.cost_status,
       c.cost_total_vnd, pu.item_name, pu.size_name, pu.priority, pu.state,
       ci.unit_price_vnd
FROM inventory_consumptions c
JOIN preparation_units pu ON pu.id = c.preparation_unit_id
JOIN order_items oi ON oi.id = pu.order_item_id
JOIN committed_items ci ON ci.id = oi.committed_item_id
WHERE c.status = 'ACTIVE'
  AND c.recorded_at >= sqlc.arg(from_at)::timestamptz
  AND c.recorded_at < sqlc.arg(to_at)::timestamptz
ORDER BY c.recorded_at;

-- name: InventoryListUnitComps :many
SELECT preparation_unit_id, amount_vnd FROM charge_adjustments
WHERE kind = 'COMP' AND preparation_unit_id = ANY(sqlc.arg(preparation_unit_ids)::uuid[]);

-- Stock ledger (INV-2). Quantities are Stock Units.

-- name: InventoryInsertReceipt :one
INSERT INTO inventory_stock_receipts (note, occurred_at, actor_staff_identity_id, recorded_at)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: InventoryInsertReceiptLine :one
INSERT INTO inventory_stock_receipt_lines (receipt_id, ingredient_id, quantity, unit_code,
                                           ingredient_unit_id, stock_quantity, amount_vnd, position)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: InventoryLockReceipt :one
SELECT * FROM inventory_stock_receipts WHERE id = $1 FOR UPDATE;

-- name: InventoryVoidReceipt :one
UPDATE inventory_stock_receipts
SET voided_at = $2, voided_by_staff_identity_id = $3, void_reason = $4
WHERE id = $1 AND voided_at IS NULL
RETURNING *;

-- name: InventoryListReceipts :many
SELECT * FROM inventory_stock_receipts
WHERE occurred_at >= sqlc.arg(from_at)::timestamptz
  AND occurred_at < sqlc.arg(to_at)::timestamptz
ORDER BY occurred_at DESC, id DESC;

-- name: InventoryListReceiptLines :many
SELECT l.*, i.name AS ingredient_name, i.stock_unit_code, iu.name AS ingredient_unit_name
FROM inventory_stock_receipt_lines l
JOIN inventory_ingredients i ON i.id = l.ingredient_id
LEFT JOIN inventory_ingredient_units iu ON iu.id = l.ingredient_unit_id
WHERE l.receipt_id = ANY(sqlc.arg(receipt_ids)::uuid[])
ORDER BY l.receipt_id, l.position;

-- name: InventoryListStaffNames :many
SELECT id, display_name FROM staff_identities WHERE id = ANY(sqlc.arg(ids)::uuid[]);

-- name: InventoryInsertProduction :one
INSERT INTO inventory_batch_productions (ingredient_id, batches, yield_stock_quantity,
                                         actor_staff_identity_id, recorded_at)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: InventoryInsertProductionLine :exec
INSERT INTO inventory_batch_production_lines (production_id, ingredient_id, ingredient_name,
                                              stock_quantity)
VALUES ($1, $2, $3, $4);

-- name: InventoryLockProduction :one
SELECT * FROM inventory_batch_productions WHERE id = $1 FOR UPDATE;

-- name: InventoryVoidProduction :one
UPDATE inventory_batch_productions
SET voided_at = $2, voided_by_staff_identity_id = $3, void_reason = $4
WHERE id = $1 AND voided_at IS NULL
RETURNING *;

-- name: InventoryListProductions :many
SELECT p.*, i.name AS ingredient_name, s.display_name AS actor_name
FROM inventory_batch_productions p
JOIN inventory_ingredients i ON i.id = p.ingredient_id
JOIN staff_identities s ON s.id = p.actor_staff_identity_id
WHERE p.recorded_at >= sqlc.arg(from_at)::timestamptz
  AND p.recorded_at < sqlc.arg(to_at)::timestamptz
ORDER BY p.recorded_at DESC, p.id DESC;

-- name: InventoryListProductionLines :many
SELECT * FROM inventory_batch_production_lines
WHERE production_id = ANY(sqlc.arg(production_ids)::uuid[])
ORDER BY production_id, ingredient_name, id;

-- name: InventoryInsertAdjustment :one
-- recorded_at is explicit: for a SET it is the new baseline instant, and the
-- command reads Current Stock at that same instant.
INSERT INTO inventory_stock_adjustments (ingredient_id, mode, quantity, unit_code,
                                         ingredient_unit_id, stock_delta, target_stock_quantity,
                                         stock_before, reason, note, actor_staff_identity_id,
                                         recorded_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
RETURNING *;

-- name: InventoryStockAsOf :many
-- Current Stock at `until` for each Ingredient: base (latest SET before `until`,
-- else the earliest manual entry before it) plus the signed moves after it.
-- base_at is NULL when the Ingredient has no stock history before `until`.
-- Sales (manual = false) never start a baseline; they only count once one exists.
WITH ids AS (SELECT unnest(sqlc.arg(ingredient_ids)::uuid[]) AS ingredient_id),
moves AS (
  SELECT l.ingredient_id, r.occurred_at AS at, l.stock_quantity AS qty, true AS manual
    FROM inventory_stock_receipt_lines l JOIN inventory_stock_receipts r ON r.id = l.receipt_id
   WHERE r.voided_at IS NULL
     AND l.ingredient_id = ANY(sqlc.arg(ingredient_ids)::uuid[])
     AND r.occurred_at < sqlc.arg(until)::timestamptz
  UNION ALL
  SELECT p.ingredient_id, p.recorded_at, p.yield_stock_quantity, true
    FROM inventory_batch_productions p
   WHERE p.voided_at IS NULL
     AND p.ingredient_id = ANY(sqlc.arg(ingredient_ids)::uuid[])
     AND p.recorded_at < sqlc.arg(until)::timestamptz
  UNION ALL
  SELECT pl.ingredient_id, p.recorded_at, -pl.stock_quantity, true
    FROM inventory_batch_production_lines pl JOIN inventory_batch_productions p ON p.id = pl.production_id
   WHERE p.voided_at IS NULL
     AND pl.ingredient_id = ANY(sqlc.arg(ingredient_ids)::uuid[])
     AND p.recorded_at < sqlc.arg(until)::timestamptz
  UNION ALL
  SELECT a.ingredient_id, a.recorded_at, a.stock_delta, true
    FROM inventory_stock_adjustments a
   WHERE a.mode = 'DELTA'
     AND a.ingredient_id = ANY(sqlc.arg(ingredient_ids)::uuid[])
     AND a.recorded_at < sqlc.arg(until)::timestamptz
  UNION ALL
  SELECT cl.ingredient_id, c.recorded_at, -cl.quantity, false
    FROM inventory_consumption_lines cl JOIN inventory_consumptions c ON c.id = cl.consumption_id
   WHERE c.status = 'ACTIVE'
     AND cl.ingredient_id = ANY(sqlc.arg(ingredient_ids)::uuid[])
     AND c.recorded_at < sqlc.arg(until)::timestamptz
),
sets AS (
  SELECT DISTINCT ON (a.ingredient_id) a.ingredient_id, a.recorded_at AS at, a.target_stock_quantity
    FROM inventory_stock_adjustments a
   WHERE a.mode = 'SET' AND a.recorded_at < sqlc.arg(until)::timestamptz
   ORDER BY a.ingredient_id, a.recorded_at DESC, a.id DESC
),
firsts AS (
  SELECT ingredient_id, min(at)::timestamptz AS at FROM moves
   WHERE manual AND at < sqlc.arg(until)::timestamptz GROUP BY ingredient_id
),
-- The baseline instant. Its own CTE so sqlc types base_at as nullable.
bases AS (
  SELECT ids.ingredient_id, coalesce(s.at, f.at)::timestamptz AS at
    FROM ids
    LEFT JOIN sets s ON s.ingredient_id = ids.ingredient_id
    LEFT JOIN firsts f ON f.ingredient_id = ids.ingredient_id
)
SELECT ids.ingredient_id::uuid AS ingredient_id,
       b.at AS base_at,  -- NULL: no stock
       (s.at IS NOT NULL)::boolean AS base_is_set,
       s.target_stock_quantity AS base_quantity,
       coalesce(sum(m.qty) FILTER (WHERE
           m.at < sqlc.arg(until)::timestamptz AND
           ((s.at IS NOT NULL AND m.at > s.at) OR (s.at IS NULL AND f.at IS NOT NULL AND m.at >= f.at))), 0)::numeric AS moved
FROM ids
LEFT JOIN sets s ON s.ingredient_id = ids.ingredient_id
LEFT JOIN firsts f ON f.ingredient_id = ids.ingredient_id
LEFT JOIN bases b ON b.ingredient_id = ids.ingredient_id
LEFT JOIN moves m ON m.ingredient_id = ids.ingredient_id
GROUP BY ids.ingredient_id, s.at, s.target_stock_quantity, f.at, b.at;

-- name: InventoryListStockEntries :many
-- Stock card entries for one Ingredient with at in [from_at, to_at), oldest first.
-- quantity is signed: + adds stock, - removes it (PRODUCTION_OUT, a negative
-- ADJUSTMENT_DELTA); for ADJUSTMENT_SET it is the target quantity, not a change.
-- Voided Receipts and Productions are included with voided = true; callers
-- list them struck through and do not count them.
-- detail is display text, never NULL: the void reason when voided, else
--   RECEIPT: the receipt note; PRODUCTION_OUT: the produced Ingredient's name;
--   PRODUCTION_IN: the batch count; ADJUSTMENT_*: "REASON" or "REASON: note".
-- actor_name is the recording staff member's display name.
-- Sales are not entries here; see InventoryListDailyConsumption.
SELECT e.at, e.kind, e.ref_id, e.quantity, e.voided, e.detail, s.display_name AS actor_name
FROM (
  SELECT r.occurred_at AS at, 'RECEIPT'::text AS kind, r.id AS ref_id,
         l.stock_quantity AS quantity, (r.voided_at IS NOT NULL)::boolean AS voided,
         coalesce(r.void_reason, r.note, '')::text AS detail,
         r.actor_staff_identity_id AS actor_id
    FROM inventory_stock_receipt_lines l JOIN inventory_stock_receipts r ON r.id = l.receipt_id
   WHERE l.ingredient_id = sqlc.arg(ingredient_id)
  UNION ALL
  SELECT p.recorded_at, 'PRODUCTION_OUT'::text, p.id,
         -pl.stock_quantity, (p.voided_at IS NOT NULL)::boolean,
         coalesce(p.void_reason, pi.name, '')::text,
         p.actor_staff_identity_id
    FROM inventory_batch_production_lines pl
    JOIN inventory_batch_productions p ON p.id = pl.production_id
    JOIN inventory_ingredients pi ON pi.id = p.ingredient_id
   WHERE pl.ingredient_id = sqlc.arg(ingredient_id)
  UNION ALL
  SELECT p.recorded_at, 'PRODUCTION_IN'::text, p.id,
         p.yield_stock_quantity, (p.voided_at IS NOT NULL)::boolean,
         coalesce(p.void_reason, p.batches::text, '')::text,
         p.actor_staff_identity_id
    FROM inventory_batch_productions p
   WHERE p.ingredient_id = sqlc.arg(ingredient_id)
  UNION ALL
  SELECT a.recorded_at, 'ADJUSTMENT_DELTA'::text, a.id,
         a.stock_delta, false,
         (a.reason || coalesce(': ' || btrim(a.note), ''))::text,
         a.actor_staff_identity_id
    FROM inventory_stock_adjustments a
   WHERE a.mode = 'DELTA' AND a.ingredient_id = sqlc.arg(ingredient_id)
  UNION ALL
  SELECT a.recorded_at, 'ADJUSTMENT_SET'::text, a.id,
         a.target_stock_quantity, false,
         (a.reason || coalesce(': ' || btrim(a.note), ''))::text,
         a.actor_staff_identity_id
    FROM inventory_stock_adjustments a
   WHERE a.mode = 'SET' AND a.ingredient_id = sqlc.arg(ingredient_id)
) e
JOIN staff_identities s ON s.id = e.actor_id
WHERE e.at >= sqlc.arg(from_at)::timestamptz AND e.at < sqlc.arg(to_at)::timestamptz
-- At one instant a SET sorts after the other kinds: they are absorbed by it
-- (entries count only when at > SET.at, spec §3.1).
ORDER BY e.at, (e.kind = 'ADJUSTMENT_SET'), e.kind, e.ref_id;

-- name: InventoryListDailyConsumption :many
-- ACTIVE sales consumption of one Ingredient per local day and per segment of
-- the period. The local day is the UTC date of (recorded_at + tz_offset_minutes),
-- so +420 gives Vietnam time. Consumption is taken within [from_at, to_at).
-- The segments are cut at the Stock Baselines inside the period (spec §3.1):
-- segment = the number of cuts a sale is past. A sale at exactly a SET instant
-- is before it (entries count only when at > SET.at), so a SET cut is passed
-- when b < at; a sale at exactly the first-entry baseline is after it
-- (at >= first.at), so that cut is passed when at >= first_boundary.
-- Callers pass the first-entry cut ordered before a SET cut at the same instant.
WITH sales AS (
  SELECT ((c.recorded_at AT TIME ZONE 'UTC') + make_interval(mins => sqlc.arg(tz_offset_minutes)::int))::date AS day,
         ((SELECT count(*) FROM unnest(sqlc.arg(set_boundaries)::timestamptz[]) AS b(at) WHERE b.at < c.recorded_at)
          + CASE WHEN sqlc.narg(first_boundary)::timestamptz IS NOT NULL
                  AND c.recorded_at >= sqlc.narg(first_boundary)::timestamptz THEN 1 ELSE 0 END)::int AS segment,
         cl.quantity AS quantity
    FROM inventory_consumption_lines cl
    JOIN inventory_consumptions c ON c.id = cl.consumption_id
   WHERE cl.ingredient_id = sqlc.arg(ingredient_id)
     AND c.status = 'ACTIVE'
     AND c.recorded_at >= sqlc.arg(from_at)::timestamptz
     AND c.recorded_at < sqlc.arg(to_at)::timestamptz
)
SELECT day, segment, coalesce(sum(quantity), 0)::numeric AS quantity
FROM sales
GROUP BY day, segment
ORDER BY day, segment;

-- name: InventoryLastMovementAt :many
-- Latest ledger movement per Ingredient, over the same sources as
-- InventoryStockAsOf plus SET adjustments. Ingredients with none are omitted.
WITH moves AS (
  SELECT l.ingredient_id, r.occurred_at AS at
    FROM inventory_stock_receipt_lines l JOIN inventory_stock_receipts r ON r.id = l.receipt_id
   WHERE r.voided_at IS NULL
  UNION ALL
  SELECT p.ingredient_id, p.recorded_at FROM inventory_batch_productions p WHERE p.voided_at IS NULL
  UNION ALL
  SELECT pl.ingredient_id, p.recorded_at
    FROM inventory_batch_production_lines pl JOIN inventory_batch_productions p ON p.id = pl.production_id
   WHERE p.voided_at IS NULL
  UNION ALL
  SELECT a.ingredient_id, a.recorded_at FROM inventory_stock_adjustments a
  UNION ALL
  SELECT cl.ingredient_id, c.recorded_at
    FROM inventory_consumption_lines cl JOIN inventory_consumptions c ON c.id = cl.consumption_id
   WHERE c.status = 'ACTIVE'
)
SELECT m.ingredient_id, max(m.at)::timestamptz AS at
FROM moves m
WHERE m.ingredient_id = ANY(sqlc.arg(ingredient_ids)::uuid[])
GROUP BY m.ingredient_id;
