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
