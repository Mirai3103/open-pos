-- name: GetTableByQRToken :one
SELECT t.id, t.name, t.available, q.token, q.rotated_at
FROM table_qr_tokens q
JOIN tables t ON t.id = q.table_id
WHERE q.token = $1;

-- name: GetTableQRToken :one
SELECT t.id AS table_id, t.name AS table_name, t.available, q.token, q.rotated_at
FROM tables t
LEFT JOIN table_qr_tokens q ON q.table_id = t.id
WHERE t.id = $1;

-- name: ListAllTableQRTokens :many
SELECT t.id AS table_id, t.name AS table_name, t.available, q.token, q.rotated_at
FROM tables t
LEFT JOIN table_qr_tokens q ON q.table_id = t.id
ORDER BY t.name ASC;

-- name: UpsertTableQRToken :one
INSERT INTO table_qr_tokens (table_id, token, rotated_at, rotated_by_staff_id)
VALUES ($1, $2, now(), $3)
ON CONFLICT (table_id) DO UPDATE
SET token = EXCLUDED.token,
    rotated_at = now(),
    rotated_by_staff_id = EXCLUDED.rotated_by_staff_id
RETURNING table_id, token, created_at, rotated_at, rotated_by_staff_id;

-- name: EnsureTableQRToken :one
INSERT INTO table_qr_tokens (table_id, token)
VALUES ($1, $2)
ON CONFLICT (table_id) DO NOTHING
RETURNING table_id, token, created_at, rotated_at;

-- name: CountPendingGuestOrderRequestsForTable :one
SELECT count(*)::bigint
FROM guest_order_requests
WHERE table_id = $1 AND state = 'PENDING';

-- name: GetGuestOrderRequestByClientRequestID :one
SELECT *
FROM guest_order_requests
WHERE table_id = $1 AND client_request_id = $2;

-- name: GetGuestOrderRequestForUpdate :one
SELECT *
FROM guest_order_requests
WHERE id = $1
FOR UPDATE;

-- name: InsertGuestOrderRequest :one
INSERT INTO guest_order_requests (
    id, table_id, client_request_id, state, estimated_total_vnd
)
VALUES ($1, $2, $3, 'PENDING', $4)
RETURNING *;

-- name: InsertGuestOrderRequestItem :one
INSERT INTO guest_order_request_items (
    id, guest_order_request_id, position, menu_item_id, item_name_snapshot,
    size_id, size_name_snapshot, modifier_option_ids, modifier_summary_snapshot,
    quantity, unit_price_vnd, line_total_vnd, preparation_note
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
RETURNING *;

-- name: ListGuestOrderRequestItems :many
SELECT *
FROM guest_order_request_items
WHERE guest_order_request_id = $1
ORDER BY position ASC;

-- name: ListGuestOrderRequestItemsByRequestIDs :many
SELECT *
FROM guest_order_request_items
WHERE guest_order_request_id = ANY($1::uuid[])
ORDER BY guest_order_request_id, position ASC;

-- name: ListPendingGuestOrderRequestsForTable :many
SELECT *
FROM guest_order_requests
WHERE table_id = $1 AND state = 'PENDING'
ORDER BY created_at ASC;

-- name: ListRecentRejectedGuestOrderRequestsForTable :many
SELECT *
FROM guest_order_requests
WHERE table_id = $1
  AND state = 'REJECTED'
  AND resolved_at >= $2
ORDER BY resolved_at DESC
LIMIT 10;

-- name: ListAllPendingGuestOrderRequests :many
SELECT r.*, t.name AS table_name
FROM guest_order_requests r
JOIN tables t ON t.id = r.table_id
WHERE r.state = 'PENDING'
ORDER BY r.created_at ASC;

-- name: MarkGuestOrderRequestConfirmed :one
UPDATE guest_order_requests
SET state = 'CONFIRMED',
    resolved_at = now(),
    resolved_by_staff_id = $2,
    service_session_id = $3,
    order_id = $4
WHERE id = $1
RETURNING *;

-- name: MarkGuestOrderRequestRejected :one
UPDATE guest_order_requests
SET state = 'REJECTED',
    resolved_at = now(),
    resolved_by_staff_id = $2,
    rejection_reason_code = $3,
    rejection_note = $4
WHERE id = $1
RETURNING *;

-- name: GetOpenGuestBillRequestForTable :one
SELECT *
FROM guest_bill_requests
WHERE table_id = $1 AND state = 'OPEN';

-- name: InsertOpenGuestBillRequest :one
INSERT INTO guest_bill_requests (id, table_id, state)
VALUES ($1, $2, 'OPEN')
ON CONFLICT (table_id) WHERE state = 'OPEN' DO NOTHING
RETURNING *;

-- name: ListAllOpenGuestBillRequests :many
SELECT b.*, t.name AS table_name
FROM guest_bill_requests b
JOIN tables t ON t.id = b.table_id
WHERE b.state = 'OPEN'
ORDER BY b.created_at ASC;

-- name: GetGuestBillRequestForUpdate :one
SELECT *
FROM guest_bill_requests
WHERE id = $1
FOR UPDATE;

-- name: AcknowledgeGuestBillRequest :one
UPDATE guest_bill_requests
SET state = 'ACKNOWLEDGED',
    acknowledged_at = now(),
    acknowledged_by_staff_id = $2
WHERE id = $1
RETURNING *;

-- name: AcknowledgeOpenBillRequestsForTable :exec
UPDATE guest_bill_requests
SET state = 'ACKNOWLEDGED',
    acknowledged_at = now(),
    acknowledged_by_staff_id = NULL
WHERE table_id = $1 AND state = 'OPEN';

-- name: ListOpenServiceSessionIDsForTable :many
SELECT s.id, s.service_number, s.created_at
FROM service_sessions s
JOIN table_assignments ta ON ta.service_session_id = s.id
WHERE ta.table_id = $1
  AND ta.released_at IS NULL
  AND s.state = 'ACTIVE'
ORDER BY s.created_at ASC;

-- Batched form of ListOpenServiceSessionIDsForTable for the staff inbox, with
-- the same order within each table.
-- name: ListOpenServiceSessionIDsForTables :many
SELECT ta.table_id, s.id, s.service_number, s.created_at
FROM service_sessions s
JOIN table_assignments ta ON ta.service_session_id = s.id
WHERE ta.table_id = ANY(sqlc.arg(table_ids)::uuid[])
  AND ta.released_at IS NULL
  AND s.state = 'ACTIVE'
ORDER BY ta.table_id, s.created_at ASC;

-- name: HasOpenSalesShift :one
SELECT EXISTS (
    SELECT 1 FROM sales_shifts WHERE state = 'OPEN'
)::boolean;

-- name: ListGuestModifierOptionsByIDs :many
SELECT o.id, o.modifier_group_id, o.name, o.surcharge_vnd, o.available,
       (o.retired_at IS NOT NULL)::boolean AS option_retired,
       (g.retired_at IS NOT NULL)::boolean AS group_retired
FROM modifier_options o
JOIN modifier_groups g ON g.id = o.modifier_group_id
WHERE o.id = ANY(sqlc.arg(option_ids)::uuid[])
ORDER BY g.normalized_name ASC, o.normalized_name ASC, o.id ASC;

-- name: ListGuestSessionOrderItems :many
SELECT o.id AS order_id, o.service_session_id, o.submitted_at,
       oi.id AS order_item_id, ci.id AS committed_item_id,
       ci.item_name, ci.size_name, ci.quantity,
       ci.unit_price_vnd, ci.total_vnd, ci.preparation_note
FROM orders o
JOIN service_sessions s ON s.id = o.service_session_id
JOIN order_items oi ON oi.order_id = o.id
JOIN committed_items ci ON ci.id = oi.committed_item_id
WHERE o.service_session_id = ANY(sqlc.arg(session_ids)::uuid[])
  AND s.state = 'ACTIVE'
ORDER BY o.submitted_at ASC, o.id ASC, ci.committed_at ASC, oi.id ASC;

-- name: ListGuestSessionPreparationUnits :many
SELECT pu.id, pu.order_item_id, pu.unit_number, pu.state
FROM preparation_units pu
JOIN order_items oi ON oi.id = pu.order_item_id
JOIN orders o ON o.id = oi.order_id
JOIN service_sessions s ON s.id = o.service_session_id
WHERE o.service_session_id = ANY(sqlc.arg(session_ids)::uuid[])
  AND s.state = 'ACTIVE'
ORDER BY pu.order_item_id ASC, pu.unit_number ASC, pu.queued_at ASC, pu.id ASC;

-- name: ListGuestSessionChecksSummary :many
SELECT c.id,
       c.service_session_id,
       c.state,
       c.transfer_reference,
       c.charge_vnd,
       (
           COALESCE((
               SELECT SUM(p.applied_amount_vnd)::bigint
               FROM payments p
               WHERE p.check_id = c.id
                 AND NOT EXISTS (
                     SELECT 1 FROM payment_voids pv WHERE pv.payment_id = p.id
                 )
           ), 0)::bigint
           -
           COALESCE((
               SELECT SUM(r.amount_vnd)::bigint
               FROM refunds r
               JOIN refund_completions rc ON rc.refund_id = r.id
               WHERE r.check_id = c.id
                 AND r.completed_sale_id IS NULL
           ), 0)::bigint
       )::bigint AS effective_received_vnd
FROM checks c
JOIN service_sessions s ON s.id = c.service_session_id
WHERE c.service_session_id = ANY(sqlc.arg(session_ids)::uuid[])
  AND s.state = 'ACTIVE'
  AND c.state NOT IN ('MERGED', 'ABANDONED')
ORDER BY c.created_at ASC, c.id ASC;

-- What each Promotion takes off the live Checks of each Session, item discounts
-- first. Units cancelled or withdrawn have given their share back.
-- name: ListGuestSessionDiscounts :many
SELECT c.service_session_id, d.promotion_name, SUM(e.amount_vnd)::bigint AS amount_vnd
FROM effective_check_discounts e
JOIN check_discounts d ON d.id = e.check_discount_id
JOIN checks c ON c.id = e.check_id
JOIN service_sessions s ON s.id = c.service_session_id
WHERE c.service_session_id = ANY(sqlc.arg(session_ids)::uuid[])
  AND s.state = 'ACTIVE'
  AND c.state NOT IN ('MERGED', 'ABANDONED')
GROUP BY c.service_session_id, d.scope, d.promotion_id, d.promotion_name
HAVING SUM(e.amount_vnd) > 0
ORDER BY c.service_session_id, d.scope DESC, d.promotion_name, d.promotion_id;
