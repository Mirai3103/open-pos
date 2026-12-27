-- name: GetCheckLedger :one
-- Every term of one Check's money, read in one statement while the caller holds
-- the Check lock. It is evidence, never authority: internal/checkledger derives
-- the charge and the balance from it and compares the charge with charge_vnd.
-- mismatched_voids counts Voids that do not reverse their whole Payment, which
-- no command writes. Post-sale adjustments and Refunds are excluded.
SELECT c.id, c.state, c.charge_vnd,
       (c.discounts_locked_at IS NOT NULL)::BOOLEAN AS discounts_locked,
       COALESCE((SELECT SUM(ca.quantity::BIGINT * ci.unit_price_vnd)
                 FROM charge_allocations AS ca
                 JOIN committed_items AS ci ON ci.id = ca.committed_item_id
                 WHERE ca.check_id = c.id), 0)::BIGINT AS base_charge_vnd,
       COALESCE((SELECT SUM(cda.amount_vnd)
                 FROM check_discounts AS cd
                 JOIN check_discount_allocations AS cda ON cda.check_discount_id = cd.id
                 WHERE cd.check_id = c.id), 0)::BIGINT AS discount_vnd,
       COALESCE((SELECT SUM(adj.amount_vnd)
                 FROM charge_adjustments AS adj
                 WHERE adj.check_id = c.id AND adj.scope = 'LIVE_CHECK'), 0)::BIGINT
           AS live_adjustment_vnd,
       COALESCE((SELECT SUM(p.applied_amount_vnd)
                 FROM payments AS p WHERE p.check_id = c.id), 0)::BIGINT AS original_payment_vnd,
       COALESCE((SELECT SUM(pv.amount_vnd)
                 FROM payments AS p
                 JOIN payment_voids AS pv ON pv.payment_id = p.id
                 WHERE p.check_id = c.id), 0)::BIGINT AS voided_payment_vnd,
       (SELECT count(*)
        FROM payments AS p
        JOIN payment_voids AS pv ON pv.payment_id = p.id
        WHERE p.check_id = c.id AND pv.amount_vnd <> p.applied_amount_vnd)::BIGINT
           AS mismatched_voids,
       COALESCE((SELECT SUM(r.amount_vnd)
                 FROM refunds AS r
                 JOIN refund_completions AS rc ON rc.refund_id = r.id
                 WHERE r.check_id = c.id AND r.completed_sale_id IS NULL), 0)::BIGINT
           AS completed_refund_vnd
FROM checks AS c
WHERE c.id = $1;

-- name: SettleCheck :exec
-- Writes all four evidence columns together, because the composite constraint
-- check_settlement_evidence_valid rejects any partial set. Settlement also
-- fixes the Check's discounts, so no settlement path can forget to.
UPDATE checks
SET state = 'SETTLED',
    discounts_locked_at = COALESCE(discounts_locked_at, $2),
    settled_at = $2,
    settled_by_staff_identity_id = $3,
    settled_during_sales_shift_id = $4,
    settled_staff_access_session_id = $5
WHERE id = $1;

-- name: SetCheckCharge :exec
UPDATE checks SET charge_vnd = $2 WHERE id = $1;

-- name: ReopenCheckAfterPaymentVoid :exec
-- The settlement consequence of a whole Payment Void that leaves a positive
-- balance: the Check moves back from SETTLED to OPEN. All four
-- settlement-evidence columns are cleared in the same statement because
-- check_settlement_evidence_valid rejects OPEN with any evidence set. The
-- caller has already recomputed the positive balance under the Check lock.
UPDATE checks
SET state = 'OPEN',
    settled_at = NULL,
    settled_by_staff_identity_id = NULL,
    settled_during_sales_shift_id = NULL,
    settled_staff_access_session_id = NULL
WHERE id = $1 AND state = 'SETTLED';

-- name: InsertChargeAdjustment :one
INSERT INTO charge_adjustments (
    kind, scope, preparation_unit_id, preparation_waste_id,
    charge_allocation_id, check_id, completed_sale_id, sales_shift_id,
    amount_vnd, created_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING id, kind, scope, preparation_unit_id, preparation_waste_id,
          charge_allocation_id, check_id, completed_sale_id, sales_shift_id,
          amount_vnd, created_at;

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

-- name: InsertDiscountRelease :exec
INSERT INTO discount_releases (charge_adjustment_id, check_discount_allocation_id, amount_vnd)
VALUES ($1, $2, $3);

-- name: MoveCheckDiscounts :exec
UPDATE check_discounts SET check_id = sqlc.arg(to_check_id)
WHERE check_id = sqlc.arg(from_check_id);
