-- Store Profile (BA-2). One row, id = 1, seeded by migration 000021.

-- name: GetStoreProfile :one
SELECT * FROM store_profile WHERE id = 1;

-- name: GetStoreName :one
SELECT store_name FROM store_profile WHERE id = 1;

-- name: LockStoreProfile :one
SELECT * FROM store_profile WHERE id = 1 FOR UPDATE;

-- name: UpdateStoreProfile :one
UPDATE store_profile
SET store_name = sqlc.arg(store_name),
    address = sqlc.arg(address),
    hotline = sqlc.arg(hotline),
    transfer_prefix = sqlc.arg(transfer_prefix),
    vietqr_bank_bin = sqlc.narg(vietqr_bank_bin),
    vietqr_account_number = sqlc.narg(vietqr_account_number),
    vietqr_account_name = sqlc.narg(vietqr_account_name),
    wifi_info = sqlc.arg(wifi_info),
    receipt_footer = sqlc.arg(receipt_footer),
    updated_at = now(),
    updated_by_staff_identity_id = sqlc.arg(actor_id)::uuid
WHERE id = 1
RETURNING *;
