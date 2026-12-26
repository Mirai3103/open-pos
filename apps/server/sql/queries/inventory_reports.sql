-- Inventory Reports queries (Wave 2). Every name starts with InventoryReport.

-- name: InventoryReportReceiptMovements :many
SELECT l.ingredient_id,
       coalesce(sum(l.stock_quantity), 0)::numeric AS stock_qty,
       coalesce(sum(l.amount_vnd), 0)::bigint AS amount_vnd
FROM inventory_stock_receipt_lines l
JOIN inventory_stock_receipts r ON r.id = l.receipt_id
WHERE r.voided_at IS NULL
  AND r.occurred_at >= sqlc.arg(from_at)::timestamptz
  AND r.occurred_at < sqlc.arg(to_at)::timestamptz
GROUP BY l.ingredient_id;

-- name: InventoryReportProductionInMovements :many
SELECT p.ingredient_id,
       coalesce(sum(p.yield_stock_quantity), 0)::numeric AS stock_qty
FROM inventory_batch_productions p
WHERE p.voided_at IS NULL
  AND p.recorded_at >= sqlc.arg(from_at)::timestamptz
  AND p.recorded_at < sqlc.arg(to_at)::timestamptz
GROUP BY p.ingredient_id;

-- name: InventoryReportProductionOutMovements :many
SELECT pl.ingredient_id,
       coalesce(sum(pl.stock_quantity), 0)::numeric AS stock_qty
FROM inventory_batch_production_lines pl
JOIN inventory_batch_productions p ON p.id = pl.production_id
WHERE p.voided_at IS NULL
  AND p.recorded_at >= sqlc.arg(from_at)::timestamptz
  AND p.recorded_at < sqlc.arg(to_at)::timestamptz
GROUP BY pl.ingredient_id;

-- name: InventoryReportSaleMovements :many
SELECT cl.ingredient_id,
       coalesce(sum(cl.quantity), 0)::numeric AS stock_qty,
       coalesce(sum(coalesce(cl.line_cost_vnd, 0)), 0)::numeric AS cost_vnd,
       count(*) FILTER (WHERE cl.line_cost_vnd IS NULL)::bigint AS uncosted_lines
FROM inventory_consumption_lines cl
JOIN inventory_consumptions c ON c.id = cl.consumption_id
WHERE c.status = 'ACTIVE'
  AND c.recorded_at >= sqlc.arg(from_at)::timestamptz
  AND c.recorded_at < sqlc.arg(to_at)::timestamptz
GROUP BY cl.ingredient_id;

-- name: InventoryReportAdjustmentMovements :many
SELECT a.ingredient_id,
       coalesce(sum(CASE
           WHEN a.mode = 'DELTA' THEN a.stock_delta
           ELSE coalesce(a.stock_delta, a.target_stock_quantity)
       END), 0)::numeric AS net_qty,
       count(*) FILTER (WHERE a.mode = 'SET')::bigint AS set_count
FROM inventory_stock_adjustments a
WHERE a.recorded_at >= sqlc.arg(from_at)::timestamptz
  AND a.recorded_at < sqlc.arg(to_at)::timestamptz
GROUP BY a.ingredient_id;

-- name: InventoryReportPurchasingSummary :one
SELECT count(DISTINCT r.id)::bigint AS receipt_count,
       count(l.id)::bigint AS line_count,
       count(DISTINCT l.ingredient_id)::bigint AS unique_ingredients,
       coalesce(sum(l.amount_vnd), 0)::bigint AS total_spend_vnd
FROM inventory_stock_receipts r
JOIN inventory_stock_receipt_lines l ON l.receipt_id = r.id
WHERE r.voided_at IS NULL
  AND r.occurred_at >= sqlc.arg(from_at)::timestamptz
  AND r.occurred_at < sqlc.arg(to_at)::timestamptz;

-- name: InventoryReportPurchasingVoided :one
SELECT count(DISTINCT r.id)::bigint AS voided_receipt_count,
       coalesce(sum(l.amount_vnd), 0)::bigint AS voided_amount_vnd
FROM inventory_stock_receipts r
JOIN inventory_stock_receipt_lines l ON l.receipt_id = r.id
WHERE r.voided_at IS NOT NULL
  AND r.occurred_at >= sqlc.arg(from_at)::timestamptz
  AND r.occurred_at < sqlc.arg(to_at)::timestamptz;

-- name: InventoryReportPurchasingDaily :many
SELECT ((r.occurred_at AT TIME ZONE 'UTC') + make_interval(mins => sqlc.arg(tz_offset_minutes)::int))::date AS day,
       count(DISTINCT r.id)::bigint AS receipt_count,
       coalesce(sum(l.amount_vnd), 0)::bigint AS spend_vnd
FROM inventory_stock_receipts r
JOIN inventory_stock_receipt_lines l ON l.receipt_id = r.id
WHERE r.voided_at IS NULL
  AND r.occurred_at >= sqlc.arg(from_at)::timestamptz
  AND r.occurred_at < sqlc.arg(to_at)::timestamptz
GROUP BY day
ORDER BY day ASC;

-- name: InventoryReportPurchasingByIngredient :many
WITH latest AS (
    SELECT DISTINCT ON (l.ingredient_id)
           l.ingredient_id,
           (l.amount_vnd::numeric / l.stock_quantity)::numeric AS latest_unit_cost
    FROM inventory_stock_receipt_lines l
    JOIN inventory_stock_receipts r ON r.id = l.receipt_id
    WHERE r.voided_at IS NULL
      AND r.occurred_at >= sqlc.arg(from_at)::timestamptz
      AND r.occurred_at < sqlc.arg(to_at)::timestamptz
    ORDER BY l.ingredient_id, r.occurred_at DESC, r.id DESC, l.position DESC
)
SELECT l.ingredient_id,
       i.name AS ingredient_name,
       i.stock_unit_code,
       (i.retired_at IS NOT NULL)::boolean AS retired,
       count(DISTINCT r.id)::bigint AS receipt_count,
       coalesce(sum(l.stock_quantity), 0)::numeric AS total_stock_qty,
       coalesce(sum(l.amount_vnd), 0)::bigint AS total_spend_vnd,
       min(l.amount_vnd::numeric / l.stock_quantity)::numeric AS min_unit_cost,
       max(l.amount_vnd::numeric / l.stock_quantity)::numeric AS max_unit_cost,
       lat.latest_unit_cost::numeric AS latest_unit_cost
FROM inventory_stock_receipt_lines l
JOIN inventory_stock_receipts r ON r.id = l.receipt_id
JOIN inventory_ingredients i ON i.id = l.ingredient_id
JOIN latest lat ON lat.ingredient_id = l.ingredient_id
WHERE r.voided_at IS NULL
  AND r.occurred_at >= sqlc.arg(from_at)::timestamptz
  AND r.occurred_at < sqlc.arg(to_at)::timestamptz
GROUP BY l.ingredient_id, i.name, i.stock_unit_code, i.retired_at, lat.latest_unit_cost
ORDER BY total_spend_vnd DESC, lower(i.name) ASC;

-- name: InventoryReportPurchasingPriorCosts :many
SELECT DISTINCT ON (l.ingredient_id)
       l.ingredient_id,
       (l.amount_vnd::numeric / l.stock_quantity)::numeric AS prior_unit_cost
FROM inventory_stock_receipt_lines l
JOIN inventory_stock_receipts r ON r.id = l.receipt_id
WHERE r.voided_at IS NULL
  AND r.occurred_at < sqlc.arg(before_at)::timestamptz
  AND l.ingredient_id = ANY(sqlc.arg(ingredient_ids)::uuid[])
ORDER BY l.ingredient_id, r.occurred_at DESC, r.id DESC, l.position DESC;

-- name: InventoryReportBrewWasteSummary :one
SELECT count(DISTINCT c.preparation_unit_id)::bigint AS wasted_unit_count
FROM inventory_consumptions c
JOIN preparation_units pu ON pu.id = c.preparation_unit_id
WHERE c.status = 'ACTIVE'
  AND pu.state = 'WASTED'
  AND c.recorded_at >= sqlc.arg(from_at)::timestamptz
  AND c.recorded_at < sqlc.arg(to_at)::timestamptz;

-- name: InventoryReportBrewWasteByIngredient :many
SELECT cl.ingredient_id,
       i.name AS ingredient_name,
       i.stock_unit_code,
       (i.retired_at IS NOT NULL)::boolean AS retired,
       coalesce(sum(cl.quantity), 0)::numeric AS wasted_qty,
       coalesce(sum(coalesce(cl.line_cost_vnd, 0)), 0)::numeric AS waste_cost_vnd,
       count(*) FILTER (WHERE cl.line_cost_vnd IS NULL)::bigint AS uncosted_lines
FROM inventory_consumption_lines cl
JOIN inventory_consumptions c ON c.id = cl.consumption_id
JOIN preparation_units pu ON pu.id = c.preparation_unit_id
JOIN inventory_ingredients i ON i.id = cl.ingredient_id
WHERE c.status = 'ACTIVE'
  AND pu.state = 'WASTED'
  AND c.recorded_at >= sqlc.arg(from_at)::timestamptz
  AND c.recorded_at < sqlc.arg(to_at)::timestamptz
GROUP BY cl.ingredient_id, i.name, i.stock_unit_code, i.retired_at
ORDER BY waste_cost_vnd DESC, lower(i.name) ASC;

-- name: InventoryReportShrinkageAdjustments :many
SELECT a.id,
       a.recorded_at,
       a.ingredient_id,
       i.name AS ingredient_name,
       i.stock_unit_code,
       (i.retired_at IS NOT NULL)::boolean AS retired,
       a.mode,
       a.reason,
       a.note,
       a.stock_delta::numeric AS stock_delta,
       s.display_name AS actor_name
FROM inventory_stock_adjustments a
JOIN inventory_ingredients i ON i.id = a.ingredient_id
JOIN staff_identities s ON s.id = a.actor_staff_identity_id
WHERE a.recorded_at >= sqlc.arg(from_at)::timestamptz
  AND a.recorded_at < sqlc.arg(to_at)::timestamptz
  AND a.reason <> 'OPENING'
  AND a.stock_delta IS NOT NULL
  AND a.stock_delta <> 0
ORDER BY a.recorded_at DESC, a.id DESC;

-- name: InventoryReportGetStoreName :one
SELECT coalesce(
    (SELECT store_name FROM store_profile LIMIT 1),
    'Cửa hàng'
)::text AS store_name;
