-- Queries of internal/promotions. Every write runs under the Campaign row lock,
-- which keeps Promotion dates inside their Campaign's. Targets and windows are
-- read with the queries in discount.sql.

-- name: ListPromotionCampaigns :many
SELECT * FROM promotion_campaigns
WHERE sqlc.arg(include_archived)::boolean OR archived_at IS NULL
ORDER BY created_at DESC, id DESC;

-- name: GetPromotionCampaign :one
SELECT * FROM promotion_campaigns WHERE id = $1;

-- name: LockPromotionCampaign :one
SELECT * FROM promotion_campaigns WHERE id = $1 FOR UPDATE;

-- name: InsertPromotionCampaign :one
INSERT INTO promotion_campaigns (name, starts_on, ends_on, enabled)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: UpdatePromotionCampaign :one
UPDATE promotion_campaigns
SET name = $2, starts_on = $3, ends_on = $4, enabled = $5, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: SetPromotionCampaignEnabled :one
UPDATE promotion_campaigns SET enabled = $2, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: ArchivePromotionCampaign :one
UPDATE promotion_campaigns SET archived_at = now(), updated_at = now()
WHERE id = $1
RETURNING *;

-- name: ListCampaignPromotions :many
SELECT * FROM promotions
WHERE campaign_id = ANY(sqlc.arg(campaign_ids)::uuid[])
ORDER BY created_at, id;

-- name: GetPromotion :one
SELECT * FROM promotions WHERE id = $1;

-- name: InsertPromotion :one
INSERT INTO promotions (
    campaign_id, name, enabled, scope, kind, value, max_discount_vnd,
    whole_menu, min_bill_vnd, max_bill_vnd, starts_on, ends_on
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
RETURNING *;

-- name: UpdatePromotion :exec
UPDATE promotions
SET name = $2, enabled = $3, scope = $4, kind = $5, value = $6,
    max_discount_vnd = $7, whole_menu = $8, min_bill_vnd = $9,
    max_bill_vnd = $10, starts_on = $11, ends_on = $12, updated_at = now()
WHERE id = $1;

-- name: SetPromotionEnabled :exec
UPDATE promotions SET enabled = $2, updated_at = now() WHERE id = $1;

-- name: ArchivePromotion :exec
UPDATE promotions SET archived_at = now(), updated_at = now() WHERE id = $1;

-- name: CountMenuCategories :one
SELECT count(*) FROM menu_categories WHERE id = ANY(sqlc.arg(ids)::uuid[]);

-- name: CountMenuItems :one
SELECT count(*) FROM menu_items WHERE id = ANY(sqlc.arg(ids)::uuid[]);

-- name: DeletePromotionTargetCategories :exec
DELETE FROM promotion_target_categories WHERE promotion_id = $1;

-- name: DeletePromotionTargetItems :exec
DELETE FROM promotion_target_items WHERE promotion_id = $1;

-- name: DeletePromotionWindows :exec
DELETE FROM promotion_windows WHERE promotion_id = $1;

-- name: InsertPromotionTargetCategories :exec
INSERT INTO promotion_target_categories (promotion_id, category_id)
SELECT sqlc.arg(promotion_id)::uuid, unnest(sqlc.arg(category_ids)::uuid[]);

-- name: InsertPromotionTargetItems :exec
INSERT INTO promotion_target_items (promotion_id, item_id)
SELECT sqlc.arg(promotion_id)::uuid, unnest(sqlc.arg(item_ids)::uuid[]);

-- name: InsertPromotionWindow :exec
INSERT INTO promotion_windows (promotion_id, weekday, start_minute, end_minute)
VALUES ($1, $2, $3, $4);
