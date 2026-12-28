-- Queries of internal/discount. Definitions are read without locks; every
-- write runs under the caller's Check lock.

-- name: ListEffectivePromotions :many
-- One statement, so a definition edit can never pair old values with new
-- targets or windows.
SELECT p.id, p.campaign_id, c.name AS campaign_name, p.name, p.scope, p.kind,
       p.value, p.max_discount_vnd, p.min_bill_vnd, p.max_bill_vnd, p.whole_menu,
       c.starts_on AS campaign_starts_on, c.ends_on AS campaign_ends_on,
       p.starts_on, p.ends_on, p.created_at,
       ARRAY(SELECT t.category_id FROM promotion_target_categories AS t
             WHERE t.promotion_id = p.id)::uuid[] AS category_ids,
       ARRAY(SELECT t.item_id FROM promotion_target_items AS t
             WHERE t.promotion_id = p.id)::uuid[] AS item_ids,
       COALESCE((SELECT json_agg(json_build_object(
                            'weekday', w.weekday,
                            'start_minute', w.start_minute,
                            'end_minute', w.end_minute)
                        ORDER BY w.weekday, w.start_minute)
                 FROM promotion_windows AS w
                 WHERE w.promotion_id = p.id), '[]')::json AS windows
FROM promotions AS p
JOIN promotion_campaigns AS c ON c.id = p.campaign_id
WHERE p.enabled AND p.archived_at IS NULL
  AND c.enabled AND c.archived_at IS NULL
ORDER BY p.created_at, p.id;

-- name: ListPromotionTargetCategories :many
SELECT promotion_id, category_id FROM promotion_target_categories
WHERE promotion_id = ANY(sqlc.arg(promotion_ids)::uuid[]);

-- name: ListPromotionTargetItems :many
SELECT promotion_id, item_id FROM promotion_target_items
WHERE promotion_id = ANY(sqlc.arg(promotion_ids)::uuid[]);

-- name: ListPromotionWindows :many
SELECT promotion_id, weekday, start_minute, end_minute FROM promotion_windows
WHERE promotion_id = ANY(sqlc.arg(promotion_ids)::uuid[])
ORDER BY promotion_id, weekday, start_minute;

-- name: ListDiscountLines :many
SELECT ca.id AS allocation_id, ci.menu_item_id, ci.menu_category_id,
       ci.unit_price_vnd, ca.quantity, ci.promotion_eligible_at,
       (SELECT count(*) FROM charge_adjustments AS adj
        WHERE adj.charge_allocation_id = ca.id
          AND adj.kind IN ('CANCELLATION', 'COMP'))::INT AS corrected_units,
       (SELECT count(*) FROM charge_adjustments AS adj
        WHERE adj.charge_allocation_id = ca.id AND adj.kind = 'COMP')::INT AS comped_units,
       EXISTS (SELECT 1 FROM charge_adjustments AS adj
               WHERE adj.charge_allocation_id = ca.id
                 AND adj.kind = 'WITHDRAWAL') AS withdrawn,
       md.kind AS manual_kind,
       md.value AS manual_value,
       md.reason AS manual_reason,
       md.staff_identity_id AS manual_staff_identity_id,
       md.created_at AS manual_created_at
FROM charge_allocations AS ca
JOIN committed_items AS ci ON ci.id = ca.committed_item_id
LEFT JOIN manual_discounts AS md ON md.committed_item_id = ci.id
WHERE ca.check_id = $1
ORDER BY ca.created_at, ca.id;

-- name: ListCheckManualDiscounts :many
SELECT kind, value, reason, staff_identity_id, created_at
FROM manual_discounts
WHERE check_id = sqlc.arg(check_id)::uuid
ORDER BY created_at, id;

-- name: GetCorrectionAllocation :one
SELECT ca.check_id, ca.quantity, ci.unit_price_vnd,
       (c.discounts_locked_at IS NOT NULL)::BOOLEAN AS locked,
       (SELECT count(*) FROM charge_adjustments AS adj
        WHERE adj.charge_allocation_id = ca.id
          AND adj.kind IN ('CANCELLATION', 'COMP'))::INT AS corrected_units,
       EXISTS (SELECT 1 FROM charge_adjustments AS adj
               WHERE adj.charge_allocation_id = ca.id
                 AND adj.kind = 'WITHDRAWAL') AS withdrawn
FROM charge_allocations AS ca
JOIN committed_items AS ci ON ci.id = ca.committed_item_id
JOIN checks AS c ON c.id = ca.check_id
WHERE ca.id = $1;

-- name: ListRemainingAllocationDiscounts :many
SELECT a.id,
       (a.amount_vnd - COALESCE((
            SELECT sum(r.amount_vnd) FROM discount_releases AS r
            WHERE r.check_discount_allocation_id = a.id), 0))::BIGINT AS remaining_vnd
FROM check_discount_allocations AS a
WHERE a.charge_allocation_id = $1
ORDER BY a.id;

-- name: GetCheckDiscountState :one
SELECT discount_evaluated_at, discounts_locked_at FROM checks WHERE id = $1;
