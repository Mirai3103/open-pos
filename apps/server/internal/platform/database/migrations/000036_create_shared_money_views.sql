-- 000036: Shared read-only SQL views for core money facts (issue #68, ADR-095).
--
-- Defines the four core money predicates once beside effective_check_discounts
-- and preparation_unit_discounts (000034):
--   valid_payments             standing (non-voided) Payments
--   completed_refunds          Refunds with a refund_completions row
--   billable_preparation_units STANDARD units without a Cancellation
--   check_financials           per-Check live financial breakdown
--
-- Every view uses an explicit column list and avoids outer GROUP BY, DISTINCT,
-- LIMIT, or window functions so PostgreSQL pulls it into the caller, pushes
-- filters onto base-table indexes, and prunes unreferenced scalar subqueries.
-- Every statement is rerunnable.

CREATE OR REPLACE VIEW valid_payments AS
SELECT p.id,
       p.check_id,
       p.sales_shift_id,
       p.actor_staff_identity_id,
       p.staff_access_session_id,
       p.applied_amount_vnd,
       p.method,
       p.cash_tendered_vnd,
       p.change_due_vnd,
       p.transaction_reference,
       p.received_at
FROM payments AS p
WHERE NOT EXISTS (
    SELECT 1
    FROM payment_voids AS pv
    WHERE pv.payment_id = p.id
);

CREATE OR REPLACE VIEW completed_refunds AS
SELECT r.id,
       r.check_id,
       r.completed_sale_id,
       r.sales_shift_id,
       r.method,
       r.amount_vnd,
       r.reason,
       r.note,
       r.actor_staff_identity_id,
       r.staff_access_session_id,
       r.approved_by_staff_identity_id,
       r.created_at,
       rc.id AS completion_id,
       rc.transaction_reference,
       rc.completed_by_staff_identity_id,
       rc.staff_access_session_id AS completed_staff_access_session_id,
       rc.completed_at
FROM refunds AS r
JOIN refund_completions AS rc ON rc.refund_id = r.id;

-- A WASTED STANDARD unit stays billable in gross sales: its Remake is excluded
-- by priority = 'STANDARD', and any Comp reduces net revenue via
-- charge_adjustments. preparation_unit_discounts(UUID[]) deliberately reads
-- preparation_units directly because it also needs cancelled units to compute
-- discount_releases.
CREATE OR REPLACE VIEW billable_preparation_units AS
SELECT pu.id,
       pu.order_item_id,
       pu.unit_number,
       pu.state,
       pu.service_number,
       pu.category_name,
       pu.item_name,
       pu.size_name,
       pu.modifiers,
       pu.preparation_note,
       pu.queued_at,
       pu.in_preparation_at,
       pu.priority,
       pu.remake_of_preparation_unit_id,
       pu.station_name,
       pu.skip_kitchen_ticket,
       pu.print_label
FROM preparation_units AS pu
WHERE pu.priority = 'STANDARD'
  AND NOT EXISTS (
      SELECT 1
      FROM preparation_cancellations AS pc
      WHERE pc.preparation_unit_id = pu.id
  );

-- Per-Check live financial breakdown (ADR-095).
-- Composes valid_payments and completed_refunds. Callers that only select a
-- subset of columns pay only for those correlated subqueries because
-- PostgreSQL prunes unreferenced targetlist subqueries after view pull-up.
-- completed_live_refund_vnd excludes post-sale Refunds (completed_sale_id IS
-- NULL); callers that want all completed Refunds read completed_refunds
-- directly.
CREATE OR REPLACE VIEW check_financials AS
SELECT c.id AS check_id,
       c.service_session_id,
       c.state,
       c.charge_vnd AS stored_charge_vnd,
       (c.discounts_locked_at IS NOT NULL)::BOOLEAN AS discounts_locked,
       COALESCE((SELECT SUM(ca.quantity::BIGINT * ci.unit_price_vnd)
                 FROM charge_allocations AS ca
                 JOIN committed_items AS ci ON ci.id = ca.committed_item_id
                 WHERE ca.check_id = c.id), 0)::BIGINT AS base_charge_vnd,
       COALESCE((SELECT SUM(cda.amount_vnd)
                 FROM check_discounts AS cd
                 JOIN check_discount_allocations AS cda
                   ON cda.check_discount_id = cd.id
                 WHERE cd.check_id = c.id), 0)::BIGINT AS discount_vnd,
       COALESCE((SELECT SUM(adj.amount_vnd)
                 FROM charge_adjustments AS adj
                 WHERE adj.check_id = c.id
                   AND adj.scope = 'LIVE_CHECK'), 0)::BIGINT AS live_adjustment_vnd,
       COALESCE((SELECT SUM(p.applied_amount_vnd)
                 FROM payments AS p
                 WHERE p.check_id = c.id), 0)::BIGINT AS original_payment_vnd,
       COALESCE((SELECT SUM(pv.amount_vnd)
                 FROM payments AS p
                 JOIN payment_voids AS pv ON pv.payment_id = p.id
                 WHERE p.check_id = c.id), 0)::BIGINT AS voided_payment_vnd,
       COALESCE((SELECT count(*)
                 FROM payments AS p
                 JOIN payment_voids AS pv ON pv.payment_id = p.id
                 WHERE p.check_id = c.id
                   AND pv.amount_vnd <> p.applied_amount_vnd), 0)::BIGINT AS mismatched_voids,
       COALESCE((SELECT SUM(p.applied_amount_vnd)
                 FROM valid_payments AS p
                 WHERE p.check_id = c.id), 0)::BIGINT AS valid_payment_vnd,
       COALESCE((SELECT SUM(r.amount_vnd)
                 FROM completed_refunds AS r
                 WHERE r.check_id = c.id
                   AND r.completed_sale_id IS NULL), 0)::BIGINT AS completed_live_refund_vnd
FROM checks AS c;
