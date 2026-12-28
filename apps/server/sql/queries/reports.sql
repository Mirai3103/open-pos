-- Core POS Business Reports queries (spec §5). Every name starts with Reports.
-- All time filters use half-open intervals [from_at, to_at).
-- Accounting invariants:
--   net_revenue_vnd = gross_sales_vnd - discount_vnd - comp_vnd
--   (never subtract refunded_vnd)
--   net_collected_vnd = valid_payments - completed_refunds
-- gross_sales_vnd is at menu price. discount_vnd is what
-- preparation_unit_discounts() gives each billable unit, so summed over completed
-- Sales net_revenue_vnd equals their Check charges. A Comp is worth its Charge
-- Adjustment (net of discount once the Check is locked). Cancelled and wasted
-- loss figures stay at menu price: never read them from a Cancellation
-- adjustment's amount, which is net after the first Payment.

--

-- name: ReportsGetOverviewTotals :one
-- Summarizes finalized sales revenue and actual cashflow totals for [from_at, to_at).
-- Used for both the active period and its equal-length previous period.
WITH sold_units AS (
    SELECT ci.unit_price_vnd,
           ci.id AS committed_item_id,
           pu.id AS preparation_unit_id
    FROM completed_sales AS cs
    JOIN orders AS o ON o.service_session_id = cs.service_session_id
    JOIN order_items AS oi ON oi.order_id = o.id
    JOIN committed_items AS ci ON ci.id = oi.committed_item_id
    JOIN billable_preparation_units AS pu ON pu.order_item_id = oi.id
    WHERE cs.completed_at >= sqlc.arg(from_at)::timestamptz
      AND cs.completed_at < sqlc.arg(to_at)::timestamptz
),
billable_units AS (
    SELECT u.unit_price_vnd,
           COALESCE(pud.amount_vnd, 0)::bigint AS discount_vnd
    FROM sold_units AS u
    LEFT JOIN preparation_unit_discounts(
        ARRAY(SELECT committed_item_id FROM sold_units)) AS pud
      ON pud.preparation_unit_id = u.preparation_unit_id
),
live_comps AS (
    SELECT COALESCE(SUM(ca.amount_vnd), 0)::bigint AS amount_vnd
    FROM charge_adjustments AS ca
    JOIN checks AS c ON c.id = ca.check_id
    JOIN completed_sales AS cs ON cs.service_session_id = c.service_session_id
    WHERE ca.kind = 'COMP'
      AND ca.scope = 'LIVE_CHECK'
      AND cs.completed_at >= sqlc.arg(from_at)::timestamptz
      AND cs.completed_at < sqlc.arg(to_at)::timestamptz
),
post_sale_comps AS (
    SELECT COALESCE(SUM(ca.amount_vnd), 0)::bigint AS amount_vnd
    FROM charge_adjustments AS ca
    WHERE ca.kind = 'COMP'
      AND ca.scope = 'POST_SALE'
      AND ca.created_at >= sqlc.arg(from_at)::timestamptz
      AND ca.created_at < sqlc.arg(to_at)::timestamptz
),
period_payments AS (
    SELECT COALESCE(SUM(p.applied_amount_vnd), 0)::bigint AS amount_vnd
    FROM valid_payments AS p
    WHERE p.received_at >= sqlc.arg(from_at)::timestamptz
      AND p.received_at < sqlc.arg(to_at)::timestamptz
),
period_refunds AS (
    SELECT COALESCE(SUM(r.amount_vnd), 0)::bigint AS amount_vnd
    FROM completed_refunds AS r
    WHERE r.completed_at >= sqlc.arg(from_at)::timestamptz
      AND r.completed_at < sqlc.arg(to_at)::timestamptz
)
SELECT
    (SELECT COUNT(*)::bigint
     FROM completed_sales AS cs
     WHERE cs.completed_at >= sqlc.arg(from_at)::timestamptz
       AND cs.completed_at < sqlc.arg(to_at)::timestamptz)::bigint AS completed_sales_count,
    (SELECT COUNT(*)::bigint FROM billable_units)::bigint AS units_sold,
    (SELECT COALESCE(SUM(unit_price_vnd), 0)::bigint FROM billable_units)::bigint AS gross_sales_vnd,
    (SELECT COALESCE(SUM(discount_vnd), 0)::bigint FROM billable_units)::bigint AS discount_vnd,
    ((SELECT amount_vnd FROM live_comps) + (SELECT amount_vnd FROM post_sale_comps))::bigint AS comp_vnd,
    (SELECT COALESCE(SUM(ci.unit_price_vnd), 0)::bigint
     FROM charge_adjustments AS ca
     JOIN preparation_units AS pu ON pu.id = ca.preparation_unit_id
     JOIN order_items AS oi ON oi.id = pu.order_item_id
     JOIN committed_items AS ci ON ci.id = oi.committed_item_id
     WHERE ca.kind = 'CANCELLATION'
       AND ca.created_at >= sqlc.arg(from_at)::timestamptz
       AND ca.created_at < sqlc.arg(to_at)::timestamptz)::bigint AS cancelled_vnd,
    (SELECT amount_vnd FROM period_refunds)::bigint AS refunded_vnd,
    ((SELECT amount_vnd FROM period_payments) - (SELECT amount_vnd FROM period_refunds))::bigint AS total_net_collected_vnd;

-- name: ReportsGetLiveActiveSummary :one
-- Informational live indicator for ACTIVE service sessions. Never added to revenue.
SELECT
    (SELECT COUNT(*)::bigint
     FROM service_sessions
     WHERE state = 'ACTIVE')::bigint AS active_sessions_count,
    (SELECT COALESCE(SUM(c.charge_vnd), 0)::bigint
     FROM checks AS c
     JOIN service_sessions AS ss ON ss.id = c.service_session_id
     WHERE ss.state = 'ACTIVE'
       AND c.state IN ('OPEN', 'SETTLED'))::bigint AS open_checks_charge_vnd,
    ((SELECT COALESCE(SUM(p.applied_amount_vnd), 0)::bigint
      FROM valid_payments AS p
      JOIN checks AS c ON c.id = p.check_id
      JOIN service_sessions AS ss ON ss.id = c.service_session_id
      WHERE ss.state = 'ACTIVE')
     -
     (SELECT COALESCE(SUM(r.amount_vnd), 0)::bigint
      FROM completed_refunds AS r
      JOIN checks AS c ON c.id = r.check_id
      JOIN service_sessions AS ss ON ss.id = c.service_session_id
      WHERE ss.state = 'ACTIVE'))::bigint AS payments_received_vnd;

-- name: ReportsGetPaymentMethodTotals :many
-- Actual cashflow grouped by payment method (always emits CASH and MANUAL_QR).
WITH methods(method) AS (
    VALUES ('CASH'::text), ('MANUAL_QR'::text)
),
period_payments AS (
    SELECT p.method,
           COUNT(*)::bigint AS received_count,
           COALESCE(SUM(p.applied_amount_vnd), 0)::bigint AS received_vnd
    FROM valid_payments AS p
    WHERE p.received_at >= sqlc.arg(from_at)::timestamptz
      AND p.received_at < sqlc.arg(to_at)::timestamptz
    GROUP BY p.method
),
period_refunds AS (
    SELECT r.method,
           COUNT(*)::bigint AS refunded_count,
           COALESCE(SUM(r.amount_vnd), 0)::bigint AS refunded_vnd
    FROM completed_refunds AS r
    WHERE r.completed_at >= sqlc.arg(from_at)::timestamptz
      AND r.completed_at < sqlc.arg(to_at)::timestamptz
    GROUP BY r.method
)
SELECT
    m.method::text AS method,
    COALESCE(vp.received_vnd, 0)::bigint AS received_vnd,
    COALESCE(vp.received_count, 0)::bigint AS received_count,
    COALESCE(cr.refunded_vnd, 0)::bigint AS refunded_vnd,
    COALESCE(cr.refunded_count, 0)::bigint AS refunded_count,
    (COALESCE(vp.received_vnd, 0) - COALESCE(cr.refunded_vnd, 0))::bigint AS net_collected_vnd
FROM methods AS m
LEFT JOIN period_payments AS vp ON vp.method = m.method
LEFT JOIN period_refunds AS cr ON cr.method = m.method
ORDER BY m.method ASC;

-- name: ReportsGetServiceModeTotals :many
-- Completed sales grouped by service mode (always emits DINE_IN and TAKEAWAY).
WITH modes(service_mode) AS (
    VALUES ('DINE_IN'::text), ('TAKEAWAY'::text)
),
sales_in_period AS (
    SELECT cs.service_session_id, ss.service_mode
    FROM completed_sales AS cs
    JOIN service_sessions AS ss ON ss.id = cs.service_session_id
    WHERE cs.completed_at >= sqlc.arg(from_at)::timestamptz
      AND cs.completed_at < sqlc.arg(to_at)::timestamptz
),
mode_sales AS (
    SELECT service_mode, COUNT(*)::bigint AS sales_count
    FROM sales_in_period
    GROUP BY service_mode
),
sold_mode_units AS (
    SELECT sp.service_mode,
           ci.id AS committed_item_id,
           pu.id AS preparation_unit_id,
           ci.unit_price_vnd
    FROM sales_in_period AS sp
    JOIN orders AS o ON o.service_session_id = sp.service_session_id
    JOIN order_items AS oi ON oi.order_id = o.id
    JOIN committed_items AS ci ON ci.id = oi.committed_item_id
    JOIN billable_preparation_units AS pu ON pu.order_item_id = oi.id
),
mode_units AS (
    SELECT u.service_mode,
           COUNT(*)::bigint AS units_sold,
           COALESCE(SUM(u.unit_price_vnd), 0)::bigint AS gross_sales_vnd,
           COALESCE(SUM(pud.amount_vnd), 0)::bigint AS discount_vnd
    FROM sold_mode_units AS u
    LEFT JOIN preparation_unit_discounts(
        ARRAY(SELECT committed_item_id FROM sold_mode_units)) AS pud
      ON pud.preparation_unit_id = u.preparation_unit_id
    GROUP BY u.service_mode
),
mode_comps AS (
    SELECT service_mode, COALESCE(SUM(amount_vnd), 0)::bigint AS comp_vnd
    FROM (
        SELECT sp.service_mode, ca.amount_vnd
        FROM sales_in_period AS sp
        JOIN checks AS c ON c.service_session_id = sp.service_session_id
        JOIN charge_adjustments AS ca ON ca.check_id = c.id
        WHERE ca.kind = 'COMP'
          AND ca.scope = 'LIVE_CHECK'
        UNION ALL
        SELECT ss.service_mode, ca.amount_vnd
        FROM charge_adjustments AS ca
        JOIN checks AS c ON c.id = ca.check_id
        JOIN service_sessions AS ss ON ss.id = c.service_session_id
        WHERE ca.kind = 'COMP'
          AND ca.scope = 'POST_SALE'
          AND ca.created_at >= sqlc.arg(from_at)::timestamptz
          AND ca.created_at < sqlc.arg(to_at)::timestamptz
    ) AS all_comps
    GROUP BY service_mode
)
SELECT
    m.service_mode::text AS service_mode,
    COALESCE(ms.sales_count, 0)::bigint AS sales_count,
    COALESCE(mu.units_sold, 0)::bigint AS units_sold,
    COALESCE(mu.gross_sales_vnd, 0)::bigint AS gross_sales_vnd,
    COALESCE(mu.discount_vnd, 0)::bigint AS discount_vnd,
    COALESCE(mc.comp_vnd, 0)::bigint AS comp_vnd
FROM modes AS m
LEFT JOIN mode_sales AS ms ON ms.service_mode = m.service_mode
LEFT JOIN mode_units AS mu ON mu.service_mode = m.service_mode
LEFT JOIN mode_comps AS mc ON mc.service_mode = m.service_mode
ORDER BY m.service_mode ASC;

-- name: ReportsGetOverviewDaily :many
-- Active local calendar days in [from_at, to_at). Callers zero-fill missing days
-- via PeriodQuery.DayKeys() so API JSON, XLSX export, and UI stay contiguous.
WITH sales_in_period AS (
    SELECT cs.service_session_id,
           ((cs.completed_at AT TIME ZONE 'UTC') + make_interval(mins => sqlc.arg(tz_offset_minutes)::int))::date AS day
    FROM completed_sales AS cs
    WHERE cs.completed_at >= sqlc.arg(from_at)::timestamptz
      AND cs.completed_at < sqlc.arg(to_at)::timestamptz
),
daily_sales AS (
    SELECT day, COUNT(*)::bigint AS sales_count
    FROM sales_in_period
    GROUP BY day
),
sold_daily_units AS (
    SELECT sp.day,
           ci.id AS committed_item_id,
           pu.id AS preparation_unit_id,
           ci.unit_price_vnd
    FROM sales_in_period AS sp
    JOIN orders AS o ON o.service_session_id = sp.service_session_id
    JOIN order_items AS oi ON oi.order_id = o.id
    JOIN committed_items AS ci ON ci.id = oi.committed_item_id
    JOIN billable_preparation_units AS pu ON pu.order_item_id = oi.id
),
daily_units AS (
    SELECT u.day,
           COUNT(*)::bigint AS units_sold,
           COALESCE(SUM(u.unit_price_vnd), 0)::bigint AS gross_sales_vnd,
           COALESCE(SUM(pud.amount_vnd), 0)::bigint AS discount_vnd
    FROM sold_daily_units AS u
    LEFT JOIN preparation_unit_discounts(
        ARRAY(SELECT committed_item_id FROM sold_daily_units)) AS pud
      ON pud.preparation_unit_id = u.preparation_unit_id
    GROUP BY u.day
),
daily_comps AS (
    SELECT day, COALESCE(SUM(amount_vnd), 0)::bigint AS comp_vnd
    FROM (
        SELECT sp.day, ca.amount_vnd
        FROM sales_in_period AS sp
        JOIN checks AS c ON c.service_session_id = sp.service_session_id
        JOIN charge_adjustments AS ca ON ca.check_id = c.id
        WHERE ca.kind = 'COMP'
          AND ca.scope = 'LIVE_CHECK'
        UNION ALL
        SELECT ((ca.created_at AT TIME ZONE 'UTC') + make_interval(mins => sqlc.arg(tz_offset_minutes)::int))::date AS day,
               ca.amount_vnd
        FROM charge_adjustments AS ca
        WHERE ca.kind = 'COMP'
          AND ca.scope = 'POST_SALE'
          AND ca.created_at >= sqlc.arg(from_at)::timestamptz
          AND ca.created_at < sqlc.arg(to_at)::timestamptz
    ) AS all_comps
    GROUP BY day
),
daily_payments AS (
    SELECT ((p.received_at AT TIME ZONE 'UTC') + make_interval(mins => sqlc.arg(tz_offset_minutes)::int))::date AS day,
           COALESCE(SUM(p.applied_amount_vnd) FILTER (WHERE p.method = 'CASH'), 0)::bigint AS cash_received_vnd,
           COALESCE(SUM(p.applied_amount_vnd) FILTER (WHERE p.method = 'MANUAL_QR'), 0)::bigint AS manual_qr_received_vnd
    FROM valid_payments AS p
    WHERE p.received_at >= sqlc.arg(from_at)::timestamptz
      AND p.received_at < sqlc.arg(to_at)::timestamptz
    GROUP BY day
),
daily_refunds AS (
    SELECT ((r.completed_at AT TIME ZONE 'UTC') + make_interval(mins => sqlc.arg(tz_offset_minutes)::int))::date AS day,
           COALESCE(SUM(r.amount_vnd) FILTER (WHERE r.method = 'CASH'), 0)::bigint AS cash_refunded_vnd,
           COALESCE(SUM(r.amount_vnd) FILTER (WHERE r.method = 'MANUAL_QR'), 0)::bigint AS manual_qr_refunded_vnd,
           COALESCE(SUM(r.amount_vnd), 0)::bigint AS refunded_vnd
    FROM completed_refunds AS r
    WHERE r.completed_at >= sqlc.arg(from_at)::timestamptz
      AND r.completed_at < sqlc.arg(to_at)::timestamptz
    GROUP BY day
),
all_days AS (
    SELECT day FROM daily_sales
    UNION
    SELECT day FROM daily_comps
    UNION
    SELECT day FROM daily_payments
    UNION
    SELECT day FROM daily_refunds
)
SELECT
    d.day::date AS day,
    COALESCE(ds.sales_count, 0)::bigint AS sales_count,
    COALESCE(du.units_sold, 0)::bigint AS units_sold,
    COALESCE(du.gross_sales_vnd, 0)::bigint AS gross_sales_vnd,
    COALESCE(du.discount_vnd, 0)::bigint AS discount_vnd,
    COALESCE(dc.comp_vnd, 0)::bigint AS comp_vnd,
    (COALESCE(dp.cash_received_vnd, 0) - COALESCE(dr.cash_refunded_vnd, 0))::bigint AS cash_net_vnd,
    (COALESCE(dp.manual_qr_received_vnd, 0) - COALESCE(dr.manual_qr_refunded_vnd, 0))::bigint AS manual_qr_net_vnd,
    COALESCE(dr.refunded_vnd, 0)::bigint AS refunded_vnd
FROM all_days AS d
LEFT JOIN daily_sales AS ds ON ds.day = d.day
LEFT JOIN daily_units AS du ON du.day = d.day
LEFT JOIN daily_comps AS dc ON dc.day = d.day
LEFT JOIN daily_payments AS dp ON dp.day = d.day
LEFT JOIN daily_refunds AS dr ON dr.day = d.day
ORDER BY d.day ASC;

-- name: ReportsGetOverviewHourly :many
-- Active local hours (0..23) aggregated by completed_sales.completed_at.
-- Subtracts LIVE_CHECK comps tied to those completed sales; callers zero-fill 0..23.
WITH sales_in_period AS (
    SELECT cs.service_session_id,
           EXTRACT(HOUR FROM ((cs.completed_at AT TIME ZONE 'UTC') + make_interval(mins => sqlc.arg(tz_offset_minutes)::int)))::int AS hour
    FROM completed_sales AS cs
    WHERE cs.completed_at >= sqlc.arg(from_at)::timestamptz
      AND cs.completed_at < sqlc.arg(to_at)::timestamptz
),
hourly_sales AS (
    SELECT hour, COUNT(*)::bigint AS sales_count
    FROM sales_in_period
    GROUP BY hour
),
sold_hourly_units AS (
    SELECT sp.hour,
           ci.id AS committed_item_id,
           pu.id AS preparation_unit_id,
           ci.unit_price_vnd
    FROM sales_in_period AS sp
    JOIN orders AS o ON o.service_session_id = sp.service_session_id
    JOIN order_items AS oi ON oi.order_id = o.id
    JOIN committed_items AS ci ON ci.id = oi.committed_item_id
    JOIN billable_preparation_units AS pu ON pu.order_item_id = oi.id
),
hourly_units AS (
    SELECT u.hour,
           COUNT(*)::bigint AS units_sold,
           COALESCE(SUM(u.unit_price_vnd), 0)::bigint AS gross_sales_vnd,
           COALESCE(SUM(pud.amount_vnd), 0)::bigint AS discount_vnd
    FROM sold_hourly_units AS u
    LEFT JOIN preparation_unit_discounts(
        ARRAY(SELECT committed_item_id FROM sold_hourly_units)) AS pud
      ON pud.preparation_unit_id = u.preparation_unit_id
    GROUP BY u.hour
),
hourly_comps AS (
    SELECT hour, COALESCE(SUM(amount_vnd), 0)::bigint AS comp_vnd
    FROM (
        SELECT sp.hour, ca.amount_vnd
        FROM sales_in_period AS sp
        JOIN checks AS c ON c.service_session_id = sp.service_session_id
        JOIN charge_adjustments AS ca ON ca.check_id = c.id
        WHERE ca.kind = 'COMP'
          AND ca.scope = 'LIVE_CHECK'
        UNION ALL
        SELECT EXTRACT(HOUR FROM ((ca.created_at AT TIME ZONE 'UTC') + make_interval(mins => sqlc.arg(tz_offset_minutes)::int)))::int AS hour,
               ca.amount_vnd
        FROM charge_adjustments AS ca
        WHERE ca.kind = 'COMP'
          AND ca.scope = 'POST_SALE'
          AND ca.created_at >= sqlc.arg(from_at)::timestamptz
          AND ca.created_at < sqlc.arg(to_at)::timestamptz
    ) AS all_comps
    GROUP BY hour
),
all_hours AS (
    SELECT hour FROM hourly_sales
    UNION
    SELECT hour FROM hourly_comps
)
SELECT
    ah.hour::int AS hour,
    COALESCE(hs.sales_count, 0)::bigint AS sales_count,
    COALESCE(hu.units_sold, 0)::bigint AS units_sold,
    COALESCE(hu.gross_sales_vnd, 0)::bigint AS gross_sales_vnd,
    COALESCE(hu.discount_vnd, 0)::bigint AS discount_vnd,
    COALESCE(hc.comp_vnd, 0)::bigint AS comp_vnd
FROM all_hours AS ah
LEFT JOIN hourly_sales AS hs ON hs.hour = ah.hour
LEFT JOIN hourly_units AS hu ON hu.hour = ah.hour
LEFT JOIN hourly_comps AS hc ON hc.hour = ah.hour
ORDER BY ah.hour ASC;

-- name: ReportsGetProductUnitsBySize :many
-- Billable units sold in [from_at, to_at) aggregated by item snapshot and size,
-- attributing LIVE_CHECK comps to the sale period and POST_SALE comps to their
-- own created_at period so closed periods stay immutable and match Overview.
WITH sold_units AS (
    SELECT pu.id AS preparation_unit_id,
           ci.menu_item_id,
           ci.category_name,
           ci.item_name,
           ci.size_name,
           ci.unit_price_vnd,
           ci.id AS committed_item_id
    FROM completed_sales AS cs
    JOIN orders AS o ON o.service_session_id = cs.service_session_id
    JOIN order_items AS oi ON oi.order_id = o.id
    JOIN committed_items AS ci ON ci.id = oi.committed_item_id
    JOIN billable_preparation_units AS pu ON pu.order_item_id = oi.id
    WHERE cs.completed_at >= sqlc.arg(from_at)::timestamptz
      AND cs.completed_at < sqlc.arg(to_at)::timestamptz
),
billable_units AS (
    SELECT u.preparation_unit_id,
           u.menu_item_id,
           u.category_name,
           u.item_name,
           u.size_name,
           u.unit_price_vnd,
           COALESCE(pud.amount_vnd, 0)::bigint AS discount_vnd
    FROM sold_units AS u
    LEFT JOIN preparation_unit_discounts(
        ARRAY(SELECT committed_item_id FROM sold_units)) AS pud
      ON pud.preparation_unit_id = u.preparation_unit_id
),
sales_by_size AS (
    SELECT bu.menu_item_id,
           bu.category_name,
           bu.item_name,
           bu.size_name,
           COUNT(*)::bigint AS units_sold,
           COALESCE(SUM(bu.unit_price_vnd), 0)::bigint AS gross_revenue_vnd,
           COALESCE(SUM(bu.discount_vnd), 0)::bigint AS discount_vnd
    FROM billable_units AS bu
    GROUP BY bu.menu_item_id, bu.category_name, bu.item_name, bu.size_name
),
comps_by_size AS (
    SELECT menu_item_id,
           category_name,
           item_name,
           size_name,
           COALESCE(SUM(amount_vnd), 0)::bigint AS comp_vnd
    FROM (
        SELECT bu.menu_item_id,
               bu.category_name,
               bu.item_name,
               bu.size_name,
               ca.amount_vnd
        FROM charge_adjustments AS ca
        JOIN billable_units AS bu ON bu.preparation_unit_id = ca.preparation_unit_id
        WHERE ca.kind = 'COMP'
          AND ca.scope = 'LIVE_CHECK'
        UNION ALL
        SELECT ci.menu_item_id,
               ci.category_name,
               ci.item_name,
               ci.size_name,
               ca.amount_vnd
        FROM charge_adjustments AS ca
        JOIN preparation_units AS pu ON pu.id = ca.preparation_unit_id
        JOIN order_items AS oi ON oi.id = pu.order_item_id
        JOIN committed_items AS ci ON ci.id = oi.committed_item_id
        WHERE ca.kind = 'COMP'
          AND ca.scope = 'POST_SALE'
          AND ca.created_at >= sqlc.arg(from_at)::timestamptz
          AND ca.created_at < sqlc.arg(to_at)::timestamptz
    ) AS all_comps
    GROUP BY menu_item_id, category_name, item_name, size_name
),
all_keys AS (
    SELECT menu_item_id, category_name, item_name, size_name FROM sales_by_size
    UNION
    SELECT menu_item_id, category_name, item_name, size_name FROM comps_by_size
)
SELECT
    k.menu_item_id,
    k.category_name,
    k.item_name,
    k.size_name,
    COALESCE(s.units_sold, 0)::bigint AS units_sold,
    COALESCE(s.gross_revenue_vnd, 0)::bigint AS gross_revenue_vnd,
    COALESCE(s.discount_vnd, 0)::bigint AS discount_vnd,
    COALESCE(c.comp_vnd, 0)::bigint AS comp_vnd,
    (COALESCE(s.gross_revenue_vnd, 0) - COALESCE(s.discount_vnd, 0)
     - COALESCE(c.comp_vnd, 0))::bigint AS net_revenue_vnd
FROM all_keys AS k
LEFT JOIN sales_by_size AS s
  ON s.menu_item_id = k.menu_item_id
 AND s.category_name = k.category_name
 AND s.item_name = k.item_name
 AND s.size_name IS NOT DISTINCT FROM k.size_name
LEFT JOIN comps_by_size AS c
  ON c.menu_item_id = k.menu_item_id
 AND c.category_name = k.category_name
 AND c.item_name = k.item_name
 AND c.size_name IS NOT DISTINCT FROM k.size_name
ORDER BY net_revenue_vnd DESC, units_sold DESC, k.item_name ASC;

-- name: ReportsListActiveMenuItems :many
-- Active, non-retired menu items so products report can append zero-movers.
SELECT
    mi.id AS menu_item_id,
    mi.name AS item_name,
    mc.name AS category_name
FROM menu_items AS mi
JOIN menu_categories AS mc ON mc.id = mi.category_id
WHERE mi.retired_at IS NULL
  AND mc.retired_at IS NULL
ORDER BY mc.display_order ASC, mc.name ASC, mi.name ASC;

-- name: ReportsGetModifierSales :many
-- Modifier option selections counted once per billable unit in [from_at, to_at).
WITH billable_units AS (
    SELECT ci.id AS committed_item_id
    FROM completed_sales AS cs
    JOIN orders AS o ON o.service_session_id = cs.service_session_id
    JOIN order_items AS oi ON oi.order_id = o.id
    JOIN committed_items AS ci ON ci.id = oi.committed_item_id
    JOIN billable_preparation_units AS pu ON pu.order_item_id = oi.id
    WHERE cs.completed_at >= sqlc.arg(from_at)::timestamptz
      AND cs.completed_at < sqlc.arg(to_at)::timestamptz
)
SELECT
    cimo.modifier_group_name AS group_name,
    cimo.modifier_option_name AS option_name,
    COUNT(*)::bigint AS selection_count,
    COALESCE(SUM(cimo.surcharge_vnd), 0)::bigint AS surcharge_total_vnd
FROM billable_units AS bu
JOIN committed_item_modifier_options AS cimo ON cimo.committed_item_id = bu.committed_item_id
GROUP BY cimo.modifier_group_name, cimo.modifier_option_name
ORDER BY selection_count DESC, surcharge_total_vnd DESC, group_name ASC, option_name ASC;

-- name: ReportsListClosedShifts :many
-- Immutable shift closures with closed_at in [from_at, to_at) plus sales counts.
WITH shift_sales AS (
    SELECT ss.sales_shift_id,
           COUNT(cs.id)::bigint AS completed_sales_count
    FROM completed_sales AS cs
    JOIN service_sessions AS ss ON ss.id = cs.service_session_id
    WHERE ss.sales_shift_id IN (
        SELECT sc.sales_shift_id
        FROM shift_closures AS sc
        WHERE sc.closed_at >= sqlc.arg(from_at)::timestamptz
          AND sc.closed_at < sqlc.arg(to_at)::timestamptz
    )
    GROUP BY ss.sales_shift_id
)
SELECT
    c.sales_shift_id,
    c.id AS closure_id,
    c.opened_at,
    c.closed_at,
    opener.id AS opener_id,
    opener.display_name AS opener_display_name,
    opener.login_code AS opener_login_code,
    closer.id AS closer_id,
    closer.display_name AS closer_display_name,
    closer.login_code AS closer_login_code,
    COALESCE(ss.completed_sales_count, 0)::bigint AS completed_sales_count,
    c.opening_float_vnd,
    c.pay_in_vnd,
    c.pay_out_vnd,
    c.cash_payment_vnd,
    c.cash_payment_void_vnd,
    c.cash_refund_vnd,
    c.expected_cash_vnd,
    c.observed_cash_vnd,
    c.cash_difference_vnd,
    c.manual_qr_payment_vnd,
    c.manual_qr_payment_void_vnd,
    c.expected_manual_qr_received_vnd,
    c.observed_manual_qr_received_vnd,
    c.manual_qr_received_difference_vnd,
    c.manual_qr_refund_vnd,
    c.observed_manual_qr_refunded_vnd,
    c.manual_qr_refunded_difference_vnd,
    (c.cash_difference_vnd <> 0
     OR c.manual_qr_received_difference_vnd <> 0
     OR c.manual_qr_refunded_difference_vnd <> 0)::boolean AS has_discrepancy
FROM shift_closures AS c
JOIN staff_identities AS opener ON opener.id = c.opener_staff_identity_id
JOIN staff_identities AS closer ON closer.id = c.closer_staff_identity_id
LEFT JOIN shift_sales AS ss ON ss.sales_shift_id = c.sales_shift_id
WHERE c.closed_at >= sqlc.arg(from_at)::timestamptz
  AND c.closed_at < sqlc.arg(to_at)::timestamptz
ORDER BY c.closed_at DESC, c.id DESC;

-- name: ReportsGetActiveShift :one
-- Currently OPEN or CLOSING shift for the banner on the shifts report.
SELECT
    sh.id,
    sh.state,
    sh.opened_at,
    sh.opening_float_vnd,
    i.id AS opener_id,
    i.display_name AS opener_display_name,
    i.login_code AS opener_login_code
FROM sales_shifts AS sh
JOIN staff_identities AS i ON i.id = sh.opened_by_staff_identity_id
WHERE sh.state IN ('OPEN', 'CLOSING')
ORDER BY sh.opened_at DESC
LIMIT 1;

-- name: ReportsGetStoreProfileForHandover :one
-- Store identity header printed on shift handover slips and exported workbooks.
SELECT store_name, address, hotline
FROM store_profile
WHERE id = 1;

-- name: ReportsGetShiftForHandover :one
-- Loads one shift with optional reconciliation and closure records for dual-path
-- handover authorization and slip rendering (CLOSING or CLOSED).
SELECT
    sh.id,
    sh.state,
    sh.opened_at,
    sh.opened_by_staff_identity_id,
    opener.display_name AS opener_display_name,
    opener.login_code AS opener_login_code,
    sh.opening_float_vnd,
    r.id AS reconciliation_id,
    r.started_by_staff_identity_id,
    r.pay_in_vnd AS rec_pay_in_vnd,
    r.pay_out_vnd AS rec_pay_out_vnd,
    r.cash_payment_vnd AS rec_cash_payment_vnd,
    r.cash_payment_void_vnd AS rec_cash_payment_void_vnd,
    r.cash_refund_vnd AS rec_cash_refund_vnd,
    r.expected_cash_vnd AS rec_expected_cash_vnd,
    r.manual_qr_payment_vnd AS rec_manual_qr_payment_vnd,
    r.manual_qr_payment_void_vnd AS rec_manual_qr_payment_void_vnd,
    r.expected_manual_qr_received_vnd AS rec_expected_manual_qr_received_vnd,
    r.manual_qr_refund_vnd AS rec_manual_qr_refund_vnd,
    c.id AS closure_id,
    c.closed_at,
    c.closer_staff_identity_id,
    closer.display_name AS closer_display_name,
    closer.login_code AS closer_login_code,
    c.approved_by_staff_identity_id,
    approver.display_name AS approver_display_name,
    approver.login_code AS approver_login_code,
    c.pay_in_vnd AS close_pay_in_vnd,
    c.pay_out_vnd AS close_pay_out_vnd,
    c.cash_payment_vnd AS close_cash_payment_vnd,
    c.cash_payment_void_vnd AS close_cash_payment_void_vnd,
    c.cash_refund_vnd AS close_cash_refund_vnd,
    c.expected_cash_vnd AS close_expected_cash_vnd,
    c.observed_cash_vnd AS close_observed_cash_vnd,
    c.cash_difference_vnd AS close_cash_difference_vnd,
    c.manual_qr_payment_vnd AS close_manual_qr_payment_vnd,
    c.manual_qr_payment_void_vnd AS close_manual_qr_payment_void_vnd,
    c.expected_manual_qr_received_vnd AS close_expected_manual_qr_received_vnd,
    c.observed_manual_qr_received_vnd AS close_observed_manual_qr_received_vnd,
    c.manual_qr_received_difference_vnd AS close_manual_qr_received_difference_vnd,
    c.manual_qr_refund_vnd AS close_manual_qr_refund_vnd,
    c.observed_manual_qr_refunded_vnd AS close_observed_manual_qr_refunded_vnd,
    c.manual_qr_refunded_difference_vnd AS close_manual_qr_refunded_difference_vnd
FROM sales_shifts AS sh
JOIN staff_identities AS opener ON opener.id = sh.opened_by_staff_identity_id
LEFT JOIN shift_reconciliations AS r ON r.sales_shift_id = sh.id
LEFT JOIN shift_closures AS c ON c.sales_shift_id = sh.id
LEFT JOIN staff_identities AS closer ON closer.id = c.closer_staff_identity_id
LEFT JOIN staff_identities AS approver ON approver.id = c.approved_by_staff_identity_id
WHERE sh.id = sqlc.arg(shift_id)::uuid;

-- name: ReportsGetLatestShiftEvidence :one
-- Latest cash count and QR observation for a CLOSING shift reconciliation.
WITH latest_cash AS (
    SELECT counted_cash_vnd
    FROM shift_cash_counts
    WHERE reconciliation_id = sqlc.arg(reconciliation_id)::uuid
    ORDER BY sequence DESC, id DESC
    LIMIT 1
),
latest_qr AS (
    SELECT observed_received_vnd, observed_refunded_vnd
    FROM shift_qr_observations
    WHERE reconciliation_id = sqlc.arg(reconciliation_id)::uuid
    ORDER BY sequence DESC, id DESC
    LIMIT 1
)
SELECT
    lc.counted_cash_vnd,
    lq.observed_received_vnd,
    lq.observed_refunded_vnd
FROM (SELECT 1) AS anchor
LEFT JOIN latest_cash AS lc ON true
LEFT JOIN latest_qr AS lq ON true;

-- name: ReportsGetShiftSalesSummary :one
-- Sales, adjustment, and preparation exception summary for one shift handover slip.
WITH sold_units AS (
    SELECT ci.unit_price_vnd,
           ci.id AS committed_item_id,
           pu.id AS preparation_unit_id
    FROM completed_sales AS cs
    JOIN service_sessions AS ss ON ss.id = cs.service_session_id
    JOIN orders AS o ON o.service_session_id = ss.id
    JOIN order_items AS oi ON oi.order_id = o.id
    JOIN committed_items AS ci ON ci.id = oi.committed_item_id
    JOIN billable_preparation_units AS pu ON pu.order_item_id = oi.id
    WHERE ss.sales_shift_id = sqlc.arg(sales_shift_id)::uuid
),
billable_units AS (
    SELECT u.unit_price_vnd,
           COALESCE(pud.amount_vnd, 0)::bigint AS discount_vnd
    FROM sold_units AS u
    LEFT JOIN preparation_unit_discounts(
        ARRAY(SELECT committed_item_id FROM sold_units)) AS pud
      ON pud.preparation_unit_id = u.preparation_unit_id
),
shift_units AS (
    SELECT pu.id
    FROM preparation_units AS pu
    JOIN order_items AS oi ON oi.id = pu.order_item_id
    JOIN orders AS o ON o.id = oi.order_id
    JOIN service_sessions AS ss ON ss.id = o.service_session_id
    WHERE ss.sales_shift_id = sqlc.arg(sales_shift_id)::uuid
)
SELECT
    (SELECT COUNT(*)::bigint
     FROM completed_sales AS cs
     JOIN service_sessions AS ss ON ss.id = cs.service_session_id
     WHERE ss.sales_shift_id = sqlc.arg(sales_shift_id)::uuid)::bigint AS completed_sales_count,
    (SELECT COUNT(*)::bigint FROM billable_units)::bigint AS units_sold,
    (SELECT COALESCE(SUM(unit_price_vnd), 0)::bigint FROM billable_units)::bigint AS gross_sales_vnd,
    (SELECT COALESCE(SUM(discount_vnd), 0)::bigint FROM billable_units)::bigint AS discount_vnd,
    (SELECT COALESCE(SUM(ca.amount_vnd), 0)::bigint
     FROM charge_adjustments AS ca
     JOIN checks AS c ON c.id = ca.check_id
     JOIN service_sessions AS ss ON ss.id = c.service_session_id
     JOIN completed_sales AS cs ON cs.service_session_id = ss.id
     WHERE ca.kind = 'COMP'
       AND ca.sales_shift_id = sqlc.arg(sales_shift_id)::uuid
       AND ss.sales_shift_id = sqlc.arg(sales_shift_id)::uuid)::bigint AS comp_vnd,
    (SELECT COALESCE(SUM(ca.amount_vnd), 0)::bigint
     FROM charge_adjustments AS ca
     JOIN checks AS c ON c.id = ca.check_id
     JOIN service_sessions AS ss ON ss.id = c.service_session_id
     WHERE ca.kind = 'COMP'
       AND ca.sales_shift_id = sqlc.arg(sales_shift_id)::uuid
       AND ss.sales_shift_id <> sqlc.arg(sales_shift_id)::uuid)::bigint AS prior_shift_comp_vnd,
    (SELECT COALESCE(SUM(ci.unit_price_vnd), 0)::bigint
     FROM charge_adjustments AS ca
     JOIN preparation_units AS pu ON pu.id = ca.preparation_unit_id
     JOIN order_items AS oi ON oi.id = pu.order_item_id
     JOIN committed_items AS ci ON ci.id = oi.committed_item_id
     WHERE ca.kind = 'CANCELLATION'
       AND ca.sales_shift_id = sqlc.arg(sales_shift_id)::uuid)::bigint AS cancelled_vnd,
    (SELECT COALESCE(SUM(r.amount_vnd), 0)::bigint
     FROM completed_refunds AS r
     WHERE r.sales_shift_id = sqlc.arg(sales_shift_id)::uuid)::bigint AS refunded_vnd,
    (SELECT COUNT(*)::bigint
     FROM preparation_cancellations AS pc
     JOIN shift_units AS su ON su.id = pc.preparation_unit_id)::bigint AS cancelled_units,
    (SELECT COUNT(*)::bigint
     FROM preparation_wastes AS pw
     JOIN shift_units AS su ON su.id = pw.preparation_unit_id)::bigint AS wasted_units,
    (SELECT COUNT(*)::bigint
     FROM preparation_remakes AS pr
     JOIN shift_units AS su ON su.id = pr.preparation_unit_id)::bigint AS remake_units;

-- name: ReportsListShiftCashMovements :many
-- All cash movements belonging to one shift, oldest first.
SELECT
    cm.id,
    cm.occurred_at,
    cm.method,
    cm.amount_vnd,
    cm.reason,
    cm.note,
    initiator.id AS initiator_id,
    initiator.display_name AS initiator_display_name,
    initiator.login_code AS initiator_login_code,
    approver.id AS approver_id,
    approver.display_name AS approver_display_name,
    approver.login_code AS approver_login_code
FROM cash_movements AS cm
JOIN staff_identities AS initiator ON initiator.id = cm.initiated_by_staff_identity_id
JOIN staff_identities AS approver ON approver.id = cm.approved_by_staff_identity_id
WHERE cm.sales_shift_id = sqlc.arg(sales_shift_id)::uuid
ORDER BY cm.occurred_at ASC, cm.id ASC;

-- name: ReportsListShiftDiscrepancies :many
-- Nonzero discrepancy rows for a closed shift.
SELECT
    dimension,
    expected_vnd,
    observed_vnd,
    difference_vnd,
    reason,
    note
FROM shift_discrepancies
WHERE shift_closure_id = sqlc.arg(shift_closure_id)::uuid
ORDER BY dimension ASC;

-- name: ReportsGetLossesByKindAndReason :many
-- Loss and adjustment counts and VND sums grouped by (kind, reason) for [from_at, to_at).
WITH events AS (
    SELECT 'CANCELLATION'::text AS kind,
           pc.reason::text AS reason,
           (CASE WHEN pc.charge_adjustment_id IS NULL THEN 0 ELSE ci.unit_price_vnd END)::bigint AS amount_vnd
    FROM preparation_cancellations AS pc
    JOIN preparation_units AS pu ON pu.id = pc.preparation_unit_id
    JOIN order_items AS oi ON oi.id = pu.order_item_id
    JOIN committed_items AS ci ON ci.id = oi.committed_item_id
    WHERE pc.occurred_at >= sqlc.arg(from_at)::timestamptz
      AND pc.occurred_at < sqlc.arg(to_at)::timestamptz
    UNION ALL
    SELECT 'WASTE'::text AS kind,
           pw.reason::text AS reason,
           ci.unit_price_vnd::bigint AS amount_vnd
    FROM preparation_wastes AS pw
    JOIN preparation_units AS pu ON pu.id = pw.preparation_unit_id
    JOIN order_items AS oi ON oi.id = pu.order_item_id
    JOIN committed_items AS ci ON ci.id = oi.committed_item_id
    WHERE pw.occurred_at >= sqlc.arg(from_at)::timestamptz
      AND pw.occurred_at < sqlc.arg(to_at)::timestamptz
    UNION ALL
    SELECT 'REMAKE'::text AS kind,
           pr.reason::text AS reason,
           ci.unit_price_vnd::bigint AS amount_vnd
    FROM preparation_remakes AS pr
    JOIN preparation_units AS pu ON pu.id = pr.preparation_unit_id
    JOIN order_items AS oi ON oi.id = pu.order_item_id
    JOIN committed_items AS ci ON ci.id = oi.committed_item_id
    WHERE pr.created_at >= sqlc.arg(from_at)::timestamptz
      AND pr.created_at < sqlc.arg(to_at)::timestamptz
    UNION ALL
    SELECT 'COMP'::text AS kind,
           sc.reason::text AS reason,
           ca.amount_vnd::bigint AS amount_vnd
    FROM sales_comps AS sc
    JOIN charge_adjustments AS ca ON ca.id = sc.charge_adjustment_id
    WHERE sc.occurred_at >= sqlc.arg(from_at)::timestamptz
      AND sc.occurred_at < sqlc.arg(to_at)::timestamptz
    UNION ALL
    SELECT 'REFUND'::text AS kind,
           r.reason::text AS reason,
           r.amount_vnd::bigint AS amount_vnd
    FROM completed_refunds AS r
    WHERE r.completed_at >= sqlc.arg(from_at)::timestamptz
      AND r.completed_at < sqlc.arg(to_at)::timestamptz
    UNION ALL
    SELECT 'PAYMENT_VOID'::text AS kind,
           pv.reason::text AS reason,
           p.applied_amount_vnd::bigint AS amount_vnd
    FROM payment_voids AS pv
    JOIN payments AS p ON p.id = pv.payment_id
    WHERE pv.occurred_at >= sqlc.arg(from_at)::timestamptz
      AND pv.occurred_at < sqlc.arg(to_at)::timestamptz
)
SELECT
    kind::text AS kind,
    reason::text AS reason,
    COUNT(*)::bigint AS count,
    COALESCE(SUM(amount_vnd), 0)::bigint AS amount_vnd
FROM events
GROUP BY kind, reason
ORDER BY count DESC, amount_vnd DESC, kind ASC, reason ASC;

-- name: ReportsListRecentIncidents :many
-- Newest loss and adjustment incidents across all six operational tables.
WITH incidents AS (
    SELECT pc.occurred_at AS occurred_at,
           'CANCELLATION'::text AS kind,
           pu.item_name::text AS item_or_label,
           (CASE WHEN pc.charge_adjustment_id IS NULL THEN 0 ELSE ci.unit_price_vnd END)::bigint AS amount_vnd,
           pc.reason::text AS reason,
           pc.note AS note,
           actor.display_name::text AS actor_name,
           NULL::text AS approver_name,
           o.service_session_id AS service_session_id
    FROM preparation_cancellations AS pc
    JOIN preparation_units AS pu ON pu.id = pc.preparation_unit_id
    JOIN order_items AS oi ON oi.id = pu.order_item_id
    JOIN committed_items AS ci ON ci.id = oi.committed_item_id
    JOIN orders AS o ON o.id = oi.order_id
    JOIN staff_identities AS actor ON actor.id = pc.actor_staff_identity_id
    WHERE pc.occurred_at >= sqlc.arg(from_at)::timestamptz
      AND pc.occurred_at < sqlc.arg(to_at)::timestamptz
    UNION ALL
    SELECT pw.occurred_at AS occurred_at,
           'WASTE'::text AS kind,
           pu.item_name::text AS item_or_label,
           ci.unit_price_vnd::bigint AS amount_vnd,
           pw.reason::text AS reason,
           pw.note AS note,
           actor.display_name::text AS actor_name,
           NULL::text AS approver_name,
           o.service_session_id AS service_session_id
    FROM preparation_wastes AS pw
    JOIN preparation_units AS pu ON pu.id = pw.preparation_unit_id
    JOIN order_items AS oi ON oi.id = pu.order_item_id
    JOIN committed_items AS ci ON ci.id = oi.committed_item_id
    JOIN orders AS o ON o.id = oi.order_id
    JOIN staff_identities AS actor ON actor.id = pw.actor_staff_identity_id
    WHERE pw.occurred_at >= sqlc.arg(from_at)::timestamptz
      AND pw.occurred_at < sqlc.arg(to_at)::timestamptz
    UNION ALL
    SELECT pr.created_at AS occurred_at,
           'REMAKE'::text AS kind,
           pu.item_name::text AS item_or_label,
           ci.unit_price_vnd::bigint AS amount_vnd,
           pr.reason::text AS reason,
           pr.note AS note,
           actor.display_name::text AS actor_name,
           NULL::text AS approver_name,
           o.service_session_id AS service_session_id
    FROM preparation_remakes AS pr
    JOIN preparation_units AS pu ON pu.id = pr.preparation_unit_id
    JOIN order_items AS oi ON oi.id = pu.order_item_id
    JOIN committed_items AS ci ON ci.id = oi.committed_item_id
    JOIN orders AS o ON o.id = oi.order_id
    JOIN staff_identities AS actor ON actor.id = pr.actor_staff_identity_id
    WHERE pr.created_at >= sqlc.arg(from_at)::timestamptz
      AND pr.created_at < sqlc.arg(to_at)::timestamptz
    UNION ALL
    SELECT sc.occurred_at AS occurred_at,
           'COMP'::text AS kind,
           pu.item_name::text AS item_or_label,
           ca.amount_vnd::bigint AS amount_vnd,
           sc.reason::text AS reason,
           sc.note AS note,
           actor.display_name::text AS actor_name,
           approver.display_name::text AS approver_name,
           o.service_session_id AS service_session_id
    FROM sales_comps AS sc
    JOIN charge_adjustments AS ca ON ca.id = sc.charge_adjustment_id
    JOIN preparation_units AS pu ON pu.id = ca.preparation_unit_id
    JOIN order_items AS oi ON oi.id = pu.order_item_id
    JOIN orders AS o ON o.id = oi.order_id
    JOIN staff_identities AS actor ON actor.id = sc.actor_staff_identity_id
    JOIN staff_identities AS approver ON approver.id = sc.approved_by_staff_identity_id
    WHERE sc.occurred_at >= sqlc.arg(from_at)::timestamptz
      AND sc.occurred_at < sqlc.arg(to_at)::timestamptz
    UNION ALL
    SELECT r.completed_at AS occurred_at,
           'REFUND'::text AS kind,
           (ss.service_number || ' - ' || r.method)::text AS item_or_label,
           r.amount_vnd::bigint AS amount_vnd,
           r.reason::text AS reason,
           r.note AS note,
           actor.display_name::text AS actor_name,
           approver.display_name::text AS approver_name,
           c.service_session_id AS service_session_id
    FROM completed_refunds AS r
    JOIN checks AS c ON c.id = r.check_id
    JOIN service_sessions AS ss ON ss.id = c.service_session_id
    JOIN staff_identities AS actor ON actor.id = r.actor_staff_identity_id
    JOIN staff_identities AS approver ON approver.id = r.approved_by_staff_identity_id
    WHERE r.completed_at >= sqlc.arg(from_at)::timestamptz
      AND r.completed_at < sqlc.arg(to_at)::timestamptz
    UNION ALL
    SELECT pv.occurred_at AS occurred_at,
           'PAYMENT_VOID'::text AS kind,
           (ss.service_number || ' - ' || p.method)::text AS item_or_label,
           p.applied_amount_vnd::bigint AS amount_vnd,
           pv.reason::text AS reason,
           pv.note AS note,
           actor.display_name::text AS actor_name,
           approver.display_name::text AS approver_name,
           c.service_session_id AS service_session_id
    FROM payment_voids AS pv
    JOIN payments AS p ON p.id = pv.payment_id
    JOIN checks AS c ON c.id = p.check_id
    JOIN service_sessions AS ss ON ss.id = c.service_session_id
    JOIN staff_identities AS actor ON actor.id = pv.actor_staff_identity_id
    JOIN staff_identities AS approver ON approver.id = pv.approved_by_staff_identity_id
    WHERE pv.occurred_at >= sqlc.arg(from_at)::timestamptz
      AND pv.occurred_at < sqlc.arg(to_at)::timestamptz
)
SELECT
    occurred_at,
    kind,
    item_or_label,
    amount_vnd,
    reason,
    note,
    actor_name,
    approver_name,
    service_session_id
FROM incidents
ORDER BY occurred_at DESC, kind ASC, item_or_label ASC
LIMIT sqlc.arg(row_limit)::int;

-- name: ReportsGetKDSSpeed :one
-- Preparation throughput and stage duration metrics for units queued in [from_at, to_at).
WITH units AS (
    SELECT pu.id,
           pu.state,
           pu.priority,
           pu.queued_at,
           pu.in_preparation_at
    FROM preparation_units AS pu
    WHERE pu.queued_at >= sqlc.arg(from_at)::timestamptz
      AND pu.queued_at < sqlc.arg(to_at)::timestamptz
),
first_ready AS (
    SELECT t.preparation_unit_id,
           MIN(t.occurred_at) AS ready_at
    FROM preparation_unit_transitions AS t
    JOIN units AS u ON u.id = t.preparation_unit_id
    WHERE t.resulting_state = 'READY'
    GROUP BY t.preparation_unit_id
),
first_fulfilled AS (
    SELECT t.preparation_unit_id,
           MIN(t.occurred_at) AS fulfilled_at
    FROM preparation_unit_transitions AS t
    JOIN units AS u ON u.id = t.preparation_unit_id
    WHERE t.resulting_state = 'FULFILLED'
    GROUP BY t.preparation_unit_id
),
timed AS (
    SELECT u.state,
           u.priority,
           u.queued_at,
           u.in_preparation_at,
           fr.ready_at,
           ff.fulfilled_at
    FROM units AS u
    LEFT JOIN first_ready AS fr ON fr.preparation_unit_id = u.id
    LEFT JOIN first_fulfilled AS ff ON ff.preparation_unit_id = u.id
),
counts AS (
    SELECT
        COUNT(*)::bigint AS total_units,
        COUNT(*) FILTER (WHERE state = 'FULFILLED')::bigint AS fulfilled_units,
        COUNT(*) FILTER (WHERE state = 'CANCELLED')::bigint AS cancelled_units,
        COUNT(*) FILTER (WHERE state = 'WASTED')::bigint AS wasted_units,
        COUNT(*) FILTER (WHERE priority = 'REMAKE')::bigint AS remake_units
    FROM timed
),
wait_stats AS (
    SELECT AVG(EXTRACT(EPOCH FROM (in_preparation_at - queued_at)))::float8 AS avg_wait_seconds
    FROM timed
    WHERE in_preparation_at IS NOT NULL
      AND in_preparation_at >= queued_at
    HAVING COUNT(*) > 0
),
prep_stats AS (
    SELECT AVG(EXTRACT(EPOCH FROM (ready_at - in_preparation_at)))::float8 AS avg_prep_seconds
    FROM timed
    WHERE in_preparation_at IS NOT NULL
      AND ready_at IS NOT NULL
      AND ready_at >= in_preparation_at
    HAVING COUNT(*) > 0
),
total_stats AS (
    SELECT AVG(EXTRACT(EPOCH FROM (COALESCE(ready_at, fulfilled_at) - queued_at)))::float8 AS avg_total_seconds,
           (PERCENTILE_CONT(0.9) WITHIN GROUP (ORDER BY EXTRACT(EPOCH FROM (COALESCE(ready_at, fulfilled_at) - queued_at))))::float8 AS p90_total_seconds
    FROM timed
    WHERE COALESCE(ready_at, fulfilled_at) IS NOT NULL
      AND COALESCE(ready_at, fulfilled_at) >= queued_at
    HAVING COUNT(*) > 0
),
handoff_stats AS (
    SELECT AVG(EXTRACT(EPOCH FROM (fulfilled_at - ready_at)))::float8 AS avg_handoff_seconds
    FROM timed
    WHERE ready_at IS NOT NULL
      AND fulfilled_at IS NOT NULL
      AND fulfilled_at >= ready_at
    HAVING COUNT(*) > 0
)
SELECT
    c.total_units,
    c.fulfilled_units,
    c.cancelled_units,
    c.wasted_units,
    c.remake_units,
    ws.avg_wait_seconds,
    ps.avg_prep_seconds,
    ts.avg_total_seconds,
    ts.p90_total_seconds,
    hs.avg_handoff_seconds
FROM counts AS c
LEFT JOIN wait_stats AS ws ON true
LEFT JOIN prep_stats AS ps ON true
LEFT JOIN total_stats AS ts ON true
LEFT JOIN handoff_stats AS hs ON true;

-- name: ReportsGetStaffActivity :many
-- Operational activity per staff identity having any activity in [from_at, to_at).
WITH sales_by_staff AS (
    SELECT completed_by_staff_identity_id AS staff_id,
           COUNT(*)::bigint AS completed_sales_count
    FROM completed_sales
    WHERE completed_at >= sqlc.arg(from_at)::timestamptz
      AND completed_at < sqlc.arg(to_at)::timestamptz
    GROUP BY completed_by_staff_identity_id
),
payments_by_staff AS (
    SELECT p.actor_staff_identity_id AS staff_id,
           COALESCE(SUM(p.applied_amount_vnd), 0)::bigint AS payments_collected_vnd,
           COUNT(*)::bigint AS payments_count
    FROM valid_payments AS p
    WHERE p.received_at >= sqlc.arg(from_at)::timestamptz
      AND p.received_at < sqlc.arg(to_at)::timestamptz
    GROUP BY p.actor_staff_identity_id
),
prepared_by_staff AS (
    SELECT actor_staff_identity_id AS staff_id,
           COUNT(DISTINCT preparation_unit_id)::bigint AS units_prepared_count
    FROM preparation_unit_transitions
    WHERE (
        (prior_state = 'IN_PREPARATION' AND resulting_state = 'READY')
        OR (prior_state IN ('QUEUED', 'IN_PREPARATION') AND resulting_state = 'FULFILLED')
    )
      AND occurred_at >= sqlc.arg(from_at)::timestamptz
      AND occurred_at < sqlc.arg(to_at)::timestamptz
    GROUP BY actor_staff_identity_id
),
cancellations_by_staff AS (
    SELECT actor_staff_identity_id AS staff_id,
           COUNT(*)::bigint AS cancellations_count
    FROM preparation_cancellations
    WHERE occurred_at >= sqlc.arg(from_at)::timestamptz
      AND occurred_at < sqlc.arg(to_at)::timestamptz
    GROUP BY actor_staff_identity_id
),
wastes_by_staff AS (
    SELECT actor_staff_identity_id AS staff_id,
           COUNT(*)::bigint AS wastes_count
    FROM preparation_wastes
    WHERE occurred_at >= sqlc.arg(from_at)::timestamptz
      AND occurred_at < sqlc.arg(to_at)::timestamptz
    GROUP BY actor_staff_identity_id
),
refunds_by_staff AS (
    SELECT r.actor_staff_identity_id AS staff_id,
           COUNT(*)::bigint AS refunds_count
    FROM completed_refunds AS r
    WHERE r.completed_at >= sqlc.arg(from_at)::timestamptz
      AND r.completed_at < sqlc.arg(to_at)::timestamptz
    GROUP BY r.actor_staff_identity_id
),
voids_by_staff AS (
    SELECT actor_staff_identity_id AS staff_id,
           COUNT(*)::bigint AS payment_voids_count
    FROM payment_voids
    WHERE occurred_at >= sqlc.arg(from_at)::timestamptz
      AND occurred_at < sqlc.arg(to_at)::timestamptz
    GROUP BY actor_staff_identity_id
),
active_staff AS (
    SELECT staff_id FROM sales_by_staff
    UNION
    SELECT staff_id FROM payments_by_staff
    UNION
    SELECT staff_id FROM prepared_by_staff
    UNION
    SELECT staff_id FROM cancellations_by_staff
    UNION
    SELECT staff_id FROM wastes_by_staff
    UNION
    SELECT staff_id FROM refunds_by_staff
    UNION
    SELECT staff_id FROM voids_by_staff
)
SELECT
    si.id AS staff_id,
    si.display_name,
    si.login_code,
    COALESCE(
        (SELECT array_agg(sor.role ORDER BY sor.role)
         FROM staff_operational_roles AS sor
         WHERE sor.staff_identity_id = si.id),
        '{}'::text[]
    )::text[] AS roles,
    COALESCE(sb.completed_sales_count, 0)::bigint AS completed_sales_count,
    COALESCE(pb.payments_collected_vnd, 0)::bigint AS payments_collected_vnd,
    COALESCE(pb.payments_count, 0)::bigint AS payments_count,
    COALESCE(pr.units_prepared_count, 0)::bigint AS units_prepared_count,
    COALESCE(cb.cancellations_count, 0)::bigint AS cancellations_count,
    COALESCE(wb.wastes_count, 0)::bigint AS wastes_count,
    COALESCE(rb.refunds_count, 0)::bigint AS refunds_count,
    COALESCE(vb.payment_voids_count, 0)::bigint AS payment_voids_count
FROM active_staff AS a
JOIN staff_identities AS si ON si.id = a.staff_id
LEFT JOIN sales_by_staff AS sb ON sb.staff_id = a.staff_id
LEFT JOIN payments_by_staff AS pb ON pb.staff_id = a.staff_id
LEFT JOIN prepared_by_staff AS pr ON pr.staff_id = a.staff_id
LEFT JOIN cancellations_by_staff AS cb ON cb.staff_id = a.staff_id
LEFT JOIN wastes_by_staff AS wb ON wb.staff_id = a.staff_id
LEFT JOIN refunds_by_staff AS rb ON rb.staff_id = a.staff_id
LEFT JOIN voids_by_staff AS vb ON vb.staff_id = a.staff_id
ORDER BY payments_collected_vnd DESC, completed_sales_count DESC, units_prepared_count DESC, si.display_name ASC;

-- name: ReportsGetPromotionPeriodTotals :one
-- Automatic promotion discounts left on the Sales completed in [from_at, to_at),
-- and how many Checks carry one. The Campaign and Promotion queries below share
-- that filter.
SELECT COUNT(DISTINCT e.check_id)::bigint AS bill_count,
       COALESCE(SUM(e.amount_vnd), 0)::bigint AS discount_vnd
FROM effective_check_discounts AS e
JOIN check_discounts AS d ON d.id = e.check_discount_id
JOIN checks AS c ON c.id = e.check_id
JOIN completed_sales AS cs ON cs.service_session_id = c.service_session_id
WHERE e.amount_vnd > 0
  AND d.source = 'PROMOTION'
  AND cs.completed_at >= sqlc.arg(from_at)::timestamptz
  AND cs.completed_at < sqlc.arg(to_at)::timestamptz
;

-- name: ReportsGetCampaignDiscountTotals :many
-- Per Campaign, largest first; a Check counts once however many of its
-- Promotions it used. The name is the current one.
SELECT pc.id AS campaign_id, pc.name AS campaign_name,
       COUNT(DISTINCT e.check_id)::bigint AS bill_count,
       SUM(e.amount_vnd)::bigint AS discount_vnd
FROM effective_check_discounts AS e
JOIN check_discounts AS d ON d.id = e.check_discount_id
JOIN checks AS c ON c.id = e.check_id
JOIN completed_sales AS cs ON cs.service_session_id = c.service_session_id
JOIN promotion_campaigns AS pc ON pc.id = d.campaign_id
WHERE e.amount_vnd > 0
  AND d.source = 'PROMOTION'
  AND cs.completed_at >= sqlc.arg(from_at)::timestamptz
  AND cs.completed_at < sqlc.arg(to_at)::timestamptz
GROUP BY pc.id, pc.name
ORDER BY discount_vnd DESC, pc.name ASC, pc.id ASC;

-- name: ReportsGetPromotionDiscountTotals :many
-- Per Promotion, largest first. The name is the current one.
SELECT p.campaign_id, p.id AS promotion_id, p.name AS promotion_name,
       COUNT(DISTINCT e.check_id)::bigint AS bill_count,
       SUM(e.amount_vnd)::bigint AS discount_vnd
FROM effective_check_discounts AS e
JOIN check_discounts AS d ON d.id = e.check_discount_id
JOIN checks AS c ON c.id = e.check_id
JOIN completed_sales AS cs ON cs.service_session_id = c.service_session_id
JOIN promotions AS p ON p.id = d.promotion_id
WHERE e.amount_vnd > 0
  AND d.source = 'PROMOTION'
  AND cs.completed_at >= sqlc.arg(from_at)::timestamptz
  AND cs.completed_at < sqlc.arg(to_at)::timestamptz
GROUP BY p.campaign_id, p.id, p.name
ORDER BY discount_vnd DESC, p.name ASC, p.id ASC;

-- name: ReportsGetManualDiscountTotals :many
-- Per staff member who entered a manual discount on completed sales in
-- [from_at, to_at), largest first. Net of cancelled units via
-- effective_check_discounts; zero-VND fully cancelled discounts are excluded.
SELECT si.id AS staff_identity_id,
       si.display_name,
       COUNT(DISTINCT e.check_id)::bigint AS bill_count,
       SUM(e.amount_vnd)::bigint AS discount_vnd
FROM effective_check_discounts AS e
JOIN check_discounts AS d ON d.id = e.check_discount_id
JOIN checks AS c ON c.id = e.check_id
JOIN completed_sales AS cs ON cs.service_session_id = c.service_session_id
JOIN staff_identities AS si ON si.id = d.staff_identity_id
WHERE e.amount_vnd > 0
  AND d.source = 'MANUAL'
  AND cs.completed_at >= sqlc.arg(from_at)::timestamptz
  AND cs.completed_at < sqlc.arg(to_at)::timestamptz
GROUP BY si.id, si.display_name
ORDER BY discount_vnd DESC, si.display_name ASC, si.id ASC;

-- name: ReportsGetShiftLiveDrawerTotals :one
-- Live cash and manual QR drawer totals for one shift, matching
-- shift.sql GetShiftReconciliationTotals and SumCashMovements.
WITH shift AS (
    SELECT sqlc.arg(sales_shift_id)::uuid AS shift_id
)
SELECT
    (SELECT COALESCE(SUM(p.applied_amount_vnd), 0)::bigint
     FROM payments AS p, shift
     WHERE p.sales_shift_id = shift.shift_id
       AND p.method = 'CASH')::bigint AS cash_payment_vnd,
    (SELECT COALESCE(SUM(p.applied_amount_vnd), 0)::bigint
     FROM payments AS p
     JOIN payment_voids AS pv ON pv.payment_id = p.id, shift
     WHERE p.sales_shift_id = shift.shift_id
       AND p.method = 'CASH')::bigint AS cash_payment_void_vnd,
    (SELECT COALESCE(SUM(r.amount_vnd), 0)::bigint
     FROM completed_refunds AS r, shift
     WHERE r.sales_shift_id = shift.shift_id
       AND r.method = 'CASH')::bigint AS cash_refund_vnd,
    (SELECT COALESCE(SUM(p.applied_amount_vnd), 0)::bigint
     FROM payments AS p, shift
     WHERE p.sales_shift_id = shift.shift_id
       AND p.method = 'MANUAL_QR')::bigint AS manual_qr_payment_vnd,
    (SELECT COALESCE(SUM(p.applied_amount_vnd), 0)::bigint
     FROM payments AS p
     JOIN payment_voids AS pv ON pv.payment_id = p.id, shift
     WHERE p.sales_shift_id = shift.shift_id
       AND p.method = 'MANUAL_QR')::bigint AS manual_qr_payment_void_vnd,
    (SELECT COALESCE(SUM(r.amount_vnd), 0)::bigint
     FROM completed_refunds AS r, shift
     WHERE r.sales_shift_id = shift.shift_id
       AND r.method = 'MANUAL_QR')::bigint AS manual_qr_refund_vnd,
    (SELECT COALESCE(SUM(cm.amount_vnd) FILTER (WHERE cm.method = 'PAY_IN'), 0)::bigint
     FROM cash_movements AS cm, shift
     WHERE cm.sales_shift_id = shift.shift_id)::bigint AS pay_in_vnd,
    (SELECT COALESCE(SUM(cm.amount_vnd) FILTER (WHERE cm.method = 'PAY_OUT'), 0)::bigint
     FROM cash_movements AS cm, shift
     WHERE cm.sales_shift_id = shift.shift_id)::bigint AS pay_out_vnd;

-- name: ReportsGetShiftPaymentMethods :many
-- Actual cashflow grouped by payment method for one shift (always emits CASH and MANUAL_QR).
WITH methods(method) AS (
    VALUES ('CASH'::text), ('MANUAL_QR'::text)
),
shift_payments AS (
    SELECT p.method,
           COUNT(*)::bigint AS received_count,
           COALESCE(SUM(p.applied_amount_vnd), 0)::bigint AS received_vnd
    FROM valid_payments AS p
    WHERE p.sales_shift_id = sqlc.arg(sales_shift_id)::uuid
    GROUP BY p.method
),
shift_refunds AS (
    SELECT r.method,
           COUNT(*)::bigint AS refunded_count,
           COALESCE(SUM(r.amount_vnd), 0)::bigint AS refunded_vnd
    FROM completed_refunds AS r
    WHERE r.sales_shift_id = sqlc.arg(sales_shift_id)::uuid
    GROUP BY r.method
)
SELECT
    m.method::text AS method,
    COALESCE(vp.received_vnd, 0)::bigint AS received_vnd,
    COALESCE(vp.received_count, 0)::bigint AS received_count,
    COALESCE(cr.refunded_vnd, 0)::bigint AS refunded_vnd,
    COALESCE(cr.refunded_count, 0)::bigint AS refunded_count,
    (COALESCE(vp.received_vnd, 0) - COALESCE(cr.refunded_vnd, 0))::bigint AS net_collected_vnd
FROM methods AS m
LEFT JOIN shift_payments AS vp ON vp.method = m.method
LEFT JOIN shift_refunds AS cr ON cr.method = m.method
ORDER BY m.method ASC;

-- name: ReportsGetShiftServiceModes :many
-- Completed sales grouped by service mode for one shift (always emits DINE_IN and TAKEAWAY).
WITH modes(service_mode) AS (
    VALUES ('DINE_IN'::text), ('TAKEAWAY'::text)
),
sales_in_shift AS (
    SELECT cs.service_session_id, ss.service_mode
    FROM completed_sales AS cs
    JOIN service_sessions AS ss ON ss.id = cs.service_session_id
    WHERE ss.sales_shift_id = sqlc.arg(sales_shift_id)::uuid
),
mode_sales AS (
    SELECT service_mode, COUNT(*)::bigint AS sales_count
    FROM sales_in_shift
    GROUP BY service_mode
),
sold_mode_units AS (
    SELECT sp.service_mode,
           ci.id AS committed_item_id,
           pu.id AS preparation_unit_id,
           ci.unit_price_vnd
    FROM sales_in_shift AS sp
    JOIN orders AS o ON o.service_session_id = sp.service_session_id
    JOIN order_items AS oi ON oi.order_id = o.id
    JOIN committed_items AS ci ON ci.id = oi.committed_item_id
    JOIN billable_preparation_units AS pu ON pu.order_item_id = oi.id
),
mode_units AS (
    SELECT u.service_mode,
           COUNT(*)::bigint AS units_sold,
           COALESCE(SUM(u.unit_price_vnd), 0)::bigint AS gross_sales_vnd,
           COALESCE(SUM(pud.amount_vnd), 0)::bigint AS discount_vnd
    FROM sold_mode_units AS u
    LEFT JOIN preparation_unit_discounts(
        ARRAY(SELECT committed_item_id FROM sold_mode_units)) AS pud
      ON pud.preparation_unit_id = u.preparation_unit_id
    GROUP BY u.service_mode
),
mode_comps AS (
    SELECT sp.service_mode,
           COALESCE(SUM(ca.amount_vnd), 0)::bigint AS comp_vnd
    FROM sales_in_shift AS sp
    JOIN checks AS c ON c.service_session_id = sp.service_session_id
    JOIN charge_adjustments AS ca ON ca.check_id = c.id
    WHERE ca.kind = 'COMP'
      AND ca.sales_shift_id = sqlc.arg(sales_shift_id)::uuid
    GROUP BY sp.service_mode
)
SELECT
    m.service_mode::text AS service_mode,
    COALESCE(ms.sales_count, 0)::bigint AS sales_count,
    COALESCE(mu.units_sold, 0)::bigint AS units_sold,
    COALESCE(mu.gross_sales_vnd, 0)::bigint AS gross_sales_vnd,
    COALESCE(mu.discount_vnd, 0)::bigint AS discount_vnd,
    COALESCE(mc.comp_vnd, 0)::bigint AS comp_vnd
FROM modes AS m
LEFT JOIN mode_sales AS ms ON ms.service_mode = m.service_mode
LEFT JOIN mode_units AS mu ON mu.service_mode = m.service_mode
LEFT JOIN mode_comps AS mc ON mc.service_mode = m.service_mode
ORDER BY m.service_mode ASC;

-- name: ReportsGetShiftCategoryItems :many
-- Completed billable units and same-shift comps for one shift, grouped by
-- category and item snapshot names.
WITH sold_units AS (
    SELECT pu.id AS preparation_unit_id,
           pu.category_name,
           pu.item_name,
           ci.id AS committed_item_id,
           ci.unit_price_vnd
    FROM completed_sales AS cs
    JOIN service_sessions AS ss ON ss.id = cs.service_session_id
    JOIN orders AS o ON o.service_session_id = ss.id
    JOIN order_items AS oi ON oi.order_id = o.id
    JOIN committed_items AS ci ON ci.id = oi.committed_item_id
    JOIN billable_preparation_units AS pu ON pu.order_item_id = oi.id
    WHERE ss.sales_shift_id = sqlc.arg(sales_shift_id)::uuid
),
billable_units AS (
    SELECT u.preparation_unit_id,
           u.category_name,
           u.item_name,
           u.unit_price_vnd,
           COALESCE(pud.amount_vnd, 0)::bigint AS discount_vnd
    FROM sold_units AS u
    LEFT JOIN preparation_unit_discounts(
        ARRAY(SELECT committed_item_id FROM sold_units)) AS pud
      ON pud.preparation_unit_id = u.preparation_unit_id
),
unit_comps AS (
    SELECT ca.preparation_unit_id,
           COALESCE(SUM(ca.amount_vnd), 0)::bigint AS comp_vnd
    FROM charge_adjustments AS ca
    JOIN billable_units AS bu ON bu.preparation_unit_id = ca.preparation_unit_id
    WHERE ca.kind = 'COMP'
      AND ca.sales_shift_id = sqlc.arg(sales_shift_id)::uuid
    GROUP BY ca.preparation_unit_id
)
SELECT
    u.category_name,
    u.item_name,
    COUNT(*)::bigint AS units_sold,
    COALESCE(SUM(u.unit_price_vnd), 0)::bigint AS gross_revenue_vnd,
    COALESCE(SUM(u.discount_vnd), 0)::bigint AS discount_vnd,
    COALESCE(SUM(uc.comp_vnd), 0)::bigint AS comp_vnd
FROM billable_units AS u
LEFT JOIN unit_comps AS uc ON uc.preparation_unit_id = u.preparation_unit_id
GROUP BY u.category_name, u.item_name
ORDER BY u.category_name ASC, u.item_name ASC;

-- name: ReportsGetShiftPromotions :many
-- Per-promotion discount totals for completed sales in one shift, largest first.
SELECT p.id AS promotion_id,
       p.name AS promotion_name,
       COUNT(DISTINCT e.check_id)::bigint AS bill_count,
       SUM(e.amount_vnd)::bigint AS discount_vnd
FROM effective_check_discounts AS e
JOIN check_discounts AS d ON d.id = e.check_discount_id
JOIN checks AS c ON c.id = e.check_id
JOIN completed_sales AS cs ON cs.service_session_id = c.service_session_id
JOIN service_sessions AS ss ON ss.id = cs.service_session_id
JOIN promotions AS p ON p.id = d.promotion_id
WHERE e.amount_vnd > 0
  AND d.source = 'PROMOTION'
  AND ss.sales_shift_id = sqlc.arg(sales_shift_id)::uuid
GROUP BY p.id, p.name
ORDER BY discount_vnd DESC, p.name ASC, p.id ASC;

-- name: ReportsGetShiftManualDiscounts :many
-- Per staff member who entered a manual discount on completed sales in one
-- shift, largest first. Net of cancelled units via effective_check_discounts;
-- zero-VND fully cancelled discounts are excluded.
SELECT si.id AS staff_identity_id,
       si.display_name,
       COUNT(DISTINCT e.check_id)::bigint AS bill_count,
       SUM(e.amount_vnd)::bigint AS discount_vnd
FROM effective_check_discounts AS e
JOIN check_discounts AS d ON d.id = e.check_discount_id
JOIN checks AS c ON c.id = e.check_id
JOIN completed_sales AS cs ON cs.service_session_id = c.service_session_id
JOIN service_sessions AS ss ON ss.id = cs.service_session_id
JOIN staff_identities AS si ON si.id = d.staff_identity_id
WHERE e.amount_vnd > 0
  AND d.source = 'MANUAL'
  AND ss.sales_shift_id = sqlc.arg(sales_shift_id)::uuid
GROUP BY si.id, si.display_name
ORDER BY discount_vnd DESC, si.display_name ASC, si.id ASC;

-- name: ReportsGetShiftNoPromotionSummary :one
-- Completed sales in one shift that carry no effective automatic promotion discount.
-- Sales with only manual discounts remain in this summary.
WITH no_promo_sales AS (
    SELECT cs.service_session_id
    FROM completed_sales AS cs
    JOIN service_sessions AS ss ON ss.id = cs.service_session_id
    WHERE ss.sales_shift_id = sqlc.arg(sales_shift_id)::uuid
      AND NOT EXISTS (
          SELECT 1
          FROM effective_check_discounts AS e
          JOIN check_discounts AS d ON d.id = e.check_discount_id
          JOIN checks AS c ON c.id = e.check_id
          WHERE c.service_session_id = ss.id
            AND d.source = 'PROMOTION'
            AND e.amount_vnd > 0
      )
),
sold_units AS (
    SELECT ci.id AS committed_item_id,
           pu.id AS preparation_unit_id,
           ci.unit_price_vnd
    FROM no_promo_sales AS np
    JOIN orders AS o ON o.service_session_id = np.service_session_id
    JOIN order_items AS oi ON oi.order_id = o.id
    JOIN committed_items AS ci ON ci.id = oi.committed_item_id
    JOIN billable_preparation_units AS pu ON pu.order_item_id = oi.id
),
billable_units AS (
    SELECT u.unit_price_vnd,
           COALESCE(pud.amount_vnd, 0)::bigint AS discount_vnd
    FROM sold_units AS u
    LEFT JOIN preparation_unit_discounts(
        ARRAY(SELECT committed_item_id FROM sold_units)) AS pud
      ON pud.preparation_unit_id = u.preparation_unit_id
),
no_promo_comps AS (
    SELECT COALESCE(SUM(ca.amount_vnd), 0)::bigint AS comp_vnd
    FROM no_promo_sales AS np
    JOIN checks AS c ON c.service_session_id = np.service_session_id
    JOIN charge_adjustments AS ca ON ca.check_id = c.id
    WHERE ca.kind = 'COMP'
      AND ca.sales_shift_id = sqlc.arg(sales_shift_id)::uuid
)
SELECT
    (SELECT COUNT(*)::bigint FROM no_promo_sales)::bigint AS sales_count,
    ((SELECT COALESCE(SUM(unit_price_vnd), 0)::bigint FROM billable_units)
     - (SELECT COALESCE(SUM(discount_vnd), 0)::bigint FROM billable_units)
     - (SELECT comp_vnd FROM no_promo_comps))::bigint AS net_revenue_vnd;

-- name: ReportsListShiftOrders :many
-- Completed sales belonging to one shift, newest first. net_total_vnd carries
-- the settled Check billed total; post_sale_comp_vnd carries same-shift
-- POST_SALE COMP adjustments separately so SUM(net_total_vnd - post_sale_comp_vnd)
-- equals sales_summary.net_revenue_vnd.
SELECT
    cs.id AS completed_sale_id,
    ss.id AS service_session_id,
    ss.service_number,
    ss.service_mode,
    ARRAY(SELECT t.name
          FROM table_assignments AS a
          JOIN tables AS t ON t.id = a.table_id
          WHERE a.service_session_id = ss.id
          ORDER BY a.sequence ASC, a.id ASC)::text[] AS table_names,
    COALESCE((SELECT SUM(cf.base_charge_vnd - cf.discount_vnd - cf.live_adjustment_vnd)
              FROM check_financials AS cf
              WHERE cf.service_session_id = ss.id
                AND cf.state = 'SETTLED'), 0)::bigint AS net_total_vnd,
    COALESCE((SELECT SUM(ca.amount_vnd)
              FROM charge_adjustments AS ca
              JOIN checks AS c ON c.id = ca.check_id
              WHERE c.service_session_id = ss.id
                AND ca.kind = 'COMP'
                AND ca.scope = 'POST_SALE'
                AND ca.sales_shift_id = sqlc.arg(sales_shift_id)::uuid), 0)::bigint AS post_sale_comp_vnd,
    ARRAY(SELECT DISTINCT pay.method
          FROM valid_payments AS pay
          JOIN checks AS c ON c.id = pay.check_id
          WHERE c.service_session_id = ss.id
          ORDER BY pay.method ASC)::text[] AS payment_methods,
    cs.completed_at
FROM completed_sales AS cs
JOIN service_sessions AS ss ON ss.id = cs.service_session_id
WHERE ss.sales_shift_id = sqlc.arg(sales_shift_id)::uuid
ORDER BY cs.completed_at DESC, cs.id DESC;

-- name: ReportsListShiftUnpaidSessions :many
-- Active service sessions with OPEN checks and their current unpaid balance.
SELECT
    ss.id AS service_session_id,
    ss.service_number,
    ss.service_mode,
    ARRAY(SELECT t.name
          FROM table_assignments AS a
          JOIN tables AS t ON t.id = a.table_id
          WHERE a.service_session_id = ss.id
            AND a.released_at IS NULL
          ORDER BY a.sequence ASC, a.id ASC)::text[] AS table_names,
    ss.created_at AS opened_at,
    COALESCE(SUM(GREATEST(
        cf.base_charge_vnd - cf.discount_vnd - cf.live_adjustment_vnd
        - cf.valid_payment_vnd + cf.completed_live_refund_vnd,
        0
    )), 0)::bigint AS unpaid_total_vnd
FROM service_sessions AS ss
JOIN check_financials AS cf
  ON cf.service_session_id = ss.id
 AND cf.state = 'OPEN'
WHERE ss.state = 'ACTIVE'
GROUP BY ss.id, ss.service_number, ss.service_mode, ss.created_at
ORDER BY ss.created_at ASC, ss.id ASC;

-- name: ReportsListShiftUnpaidItems :many
-- Committed billable items allocated to OPEN checks of ACTIVE service sessions.
-- Allocation ranges are computed across all checks for each committed item so
-- split checks (one settled, one open) map billable preparation units accurately
-- without double-counting, unsubmitted drafts keep their allocated quantity,
-- and cancelled (withdrawn) drafts are excluded.
WITH active_committed_items AS (
    SELECT DISTINCT ca.committed_item_id
    FROM service_sessions AS ss
    JOIN checks AS c ON c.service_session_id = ss.id AND c.state = 'OPEN'
    JOIN charge_allocations AS ca ON ca.check_id = c.id
    JOIN committed_items AS ci ON ci.id = ca.committed_item_id
    JOIN order_drafts AS od ON od.id = ci.order_draft_id AND od.state <> 'CANCELLED'
    WHERE ss.state = 'ACTIVE'
),
alloc_ranges AS (
    SELECT ca.id AS charge_allocation_id,
           ca.committed_item_id,
           ca.check_id,
           ca.quantity AS allocated_qty,
           COALESCE(SUM(ca.quantity) OVER (
               PARTITION BY ca.committed_item_id
               ORDER BY ca.created_at, ca.id
               ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING), 0)::bigint AS range_start,
           COALESCE(SUM(ca.quantity) OVER (
               PARTITION BY ca.committed_item_id
               ORDER BY ca.created_at, ca.id
               ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW), 0)::bigint AS range_end
    FROM charge_allocations AS ca
    JOIN active_committed_items AS aci ON aci.committed_item_id = ca.committed_item_id
),
alloc_billable AS (
    SELECT c.service_session_id,
           ci.item_name,
           ci.size_name,
           ci.unit_price_vnd,
           CASE
               WHEN oi.id IS NULL THEN ar.allocated_qty::bigint
               ELSE (
                   SELECT COUNT(*)::bigint
                   FROM billable_preparation_units AS bpu
                   WHERE bpu.order_item_id = oi.id
                     AND bpu.unit_number > ar.range_start
                     AND bpu.unit_number <= ar.range_end
               )
           END AS billable_qty
    FROM alloc_ranges AS ar
    JOIN checks AS c ON c.id = ar.check_id AND c.state = 'OPEN'
    JOIN service_sessions AS ss ON ss.id = c.service_session_id AND ss.state = 'ACTIVE'
    JOIN committed_items AS ci ON ci.id = ar.committed_item_id
    JOIN order_drafts AS od ON od.id = ci.order_draft_id AND od.state <> 'CANCELLED'
    LEFT JOIN order_items AS oi ON oi.committed_item_id = ar.committed_item_id
)
SELECT
    ab.service_session_id,
    ab.item_name,
    ab.size_name,
    SUM(ab.billable_qty)::bigint AS quantity,
    SUM(ab.billable_qty * ab.unit_price_vnd)::bigint AS line_total_vnd
FROM alloc_billable AS ab
WHERE ab.billable_qty > 0
GROUP BY ab.service_session_id, ab.item_name, ab.size_name
ORDER BY ab.service_session_id ASC, ab.item_name ASC, ab.size_name ASC NULLS FIRST;
