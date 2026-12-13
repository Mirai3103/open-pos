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

-- name: HasOpenSalesShift :one
SELECT EXISTS (
    SELECT 1 FROM sales_shifts WHERE state = 'OPEN'
)::boolean;
