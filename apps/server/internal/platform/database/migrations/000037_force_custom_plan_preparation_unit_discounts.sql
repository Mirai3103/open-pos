-- 000037: Plan preparation_unit_discounts(UUID[]) with its actual arguments (ADR-100).
--
-- PostgreSQL 18 caches plans inside LANGUAGE sql functions. After five
-- executions on one connection it switches to a generic plan, estimates
-- committed_item_id = ANY($1) as 10 rows instead of the caller's thousands,
-- and joins check_discount_allocations against the ranges CTE with a nested
-- loop (6-13x slower on 30-day reports). Keeping LANGUAGE sql and setting
-- plan_cache_mode = force_custom_plan on the function matches ADR-094's fix
-- without duplicating the body or rewriting it to plpgsql.
--
-- Note: CREATE OR REPLACE FUNCTION replaces proconfig, so any future migration
-- replacing preparation_unit_discounts must repeat SET plan_cache_mode = force_custom_plan.
-- This statement is rerunnable.

ALTER FUNCTION preparation_unit_discounts(UUID[])
    SET plan_cache_mode = force_custom_plan;
