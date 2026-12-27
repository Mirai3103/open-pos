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
                 AND adj.kind = 'WITHDRAWAL') AS withdrawn
FROM charge_allocations AS ca
JOIN committed_items AS ci ON ci.id = ca.committed_item_id
WHERE ca.check_id = $1
ORDER BY ca.created_at, ca.id;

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

-- name: LockCheckDiscounts :exec
UPDATE checks SET discounts_locked_at = sqlc.arg(locked_at)::timestamptz
WHERE id = sqlc.arg(id) AND discounts_locked_at IS NULL;

-- name: DeleteCheckDiscounts :exec
DELETE FROM check_discounts WHERE check_id = $1;

-- name: InsertCheckDiscount :one
INSERT INTO check_discounts (
    check_id, promotion_id, campaign_id, campaign_name, promotion_name,
    scope, kind, value, max_discount_vnd
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING id;

-- name: InsertCheckDiscountAllocations :exec
INSERT INTO check_discount_allocations (check_discount_id, charge_allocation_id, amount_vnd)
SELECT sqlc.arg(check_discount_id)::uuid, c.charge_allocation_id, a.amount_vnd
FROM unnest(sqlc.arg(charge_allocation_ids)::uuid[]) WITH ORDINALITY
     AS c(charge_allocation_id, ord)
JOIN unnest(sqlc.arg(amounts)::bigint[]) WITH ORDINALITY AS a(amount_vnd, ord)
  ON a.ord = c.ord;

-- name: SumCheckDiscounts :one
SELECT COALESCE(SUM(a.amount_vnd), 0)::BIGINT AS discount_vnd
FROM check_discount_allocations AS a
JOIN check_discounts AS d ON d.id = a.check_discount_id
WHERE d.check_id = $1;

-- name: SumCheckLiveAdjustments :one
SELECT COALESCE(SUM(amount_vnd), 0)::BIGINT AS adjustment_vnd
FROM charge_adjustments
WHERE check_id = $1 AND scope = 'LIVE_CHECK';

-- name: InsertDiscountRelease :exec
INSERT INTO discount_releases (charge_adjustment_id, check_discount_allocation_id, amount_vnd)
VALUES ($1, $2, $3);

-- name: MoveCheckDiscounts :exec
UPDATE check_discounts SET check_id = sqlc.arg(to_check_id)
WHERE check_id = sqlc.arg(from_check_id);
