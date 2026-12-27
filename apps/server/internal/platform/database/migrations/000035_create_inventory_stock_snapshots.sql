-- 000035: Stock Snapshots (ADR-094). inventory_stock_snapshots stores what
-- inventory_stock_as_of returns at a boundary instant, so a stock read sums only
-- the movements after the latest boundary instead of the whole sales history.
-- The rows are a cache: deleting any suffix (every row after some instant), or
-- all of them, never changes a result, only its cost.
--
-- Rows with one as_of are written and deleted together, one per Ingredient
-- with a non-voided movement before as_of. So when as_of has rows, an
-- Ingredient without one had no movement before it.

CREATE TABLE IF NOT EXISTS inventory_stock_snapshots (
    as_of TIMESTAMPTZ NOT NULL,                  -- covers movements at < as_of
    ingredient_id UUID NOT NULL REFERENCES inventory_ingredients(id) ON DELETE RESTRICT,
    base_at TIMESTAMPTZ,                         -- Stock Baseline; NULL while only sales exist
    base_is_set BOOLEAN NOT NULL,
    base_quantity NUMERIC,                       -- the SET target; NULL unless base_is_set
    moved NUMERIC NOT NULL,                      -- exact sum of the moves the baseline counts
    last_moved_at TIMESTAMPTZ NOT NULL,          -- latest non-voided movement of any kind
    PRIMARY KEY (as_of, ingredient_id),
    CONSTRAINT inventory_stock_snapshot_base_valid CHECK (
        (base_is_set AND base_at IS NOT NULL AND base_quantity IS NOT NULL)
        OR (NOT base_is_set AND base_quantity IS NULL)),
    CONSTRAINT inventory_stock_snapshot_covers_before CHECK (
        last_moved_at < as_of AND (base_at IS NULL OR base_at < as_of))
);

-- Current Stock at `until` (exclusive) for each distinct id: the state stored in
-- the latest snapshot at or before `until`, carried forward over the movements
-- since. An Ingredient with no non-voided movement before `until` has no row.
-- The baseline is the latest SET, else the earliest manual entry; sales never
-- start one, and base_at is NULL while there is none.
--
-- plpgsql and force_custom_plan are both needed. The planner must see the actual
-- start instant and ids: a generic plan reads every consumption line of the
-- Ingredients, which is the cost this table exists to avoid. STABLE makes both
-- statements use the calling statement's snapshot, so a concurrent invalidation
-- cannot fall between them.
CREATE OR REPLACE FUNCTION inventory_stock_as_of(ids UUID[], until TIMESTAMPTZ)
RETURNS TABLE (ingredient_id UUID, base_at TIMESTAMPTZ, base_is_set BOOLEAN,
               base_quantity NUMERIC, moved NUMERIC, last_moved_at TIMESTAMPTZ)
LANGUAGE plpgsql STABLE
SET plan_cache_mode = force_custom_plan
AS $$
#variable_conflict use_column
DECLARE
    start_at TIMESTAMPTZ;
BEGIN
    SELECT coalesce(max(s.as_of), '-infinity') INTO start_at
      FROM inventory_stock_snapshots s
     WHERE s.as_of <= until;

    RETURN QUERY
    WITH recent AS MATERIALIZED (
        SELECT m.ingredient_id, m.at, m.ref_id, m.quantity, m.manual,
               m.kind = 'ADJUSTMENT_SET' AS is_set
          FROM inventory_stock_movements m
         WHERE NOT m.voided
           AND m.ingredient_id = ANY(ids)
           AND m.at >= start_at
           AND m.at < until
    ),
    sets AS (
        SELECT DISTINCT ON (r.ingredient_id) r.ingredient_id, r.at, r.quantity
          FROM recent r
         WHERE r.is_set
         ORDER BY r.ingredient_id, r.at DESC, r.ref_id DESC
    ),
    firsts AS (
        SELECT r.ingredient_id, min(r.at) AS at
          FROM recent r
         WHERE r.manual AND NOT r.is_set
         GROUP BY r.ingredient_id
    ),
    bases AS (
        SELECT i.id AS ingredient_id,
               coalesce(s.at, p.base_at, f.at) AS at,
               (s.at IS NOT NULL OR coalesce(p.base_is_set, false)) AS is_set,
               CASE WHEN s.at IS NOT NULL THEN s.quantity ELSE p.base_quantity END AS quantity,
               CASE WHEN s.at IS NOT NULL THEN 0 ELSE coalesce(p.moved, 0) END AS moved,
               p.last_moved_at
          FROM unnest(ids) AS i(id)
          LEFT JOIN inventory_stock_snapshots p ON p.as_of = start_at AND p.ingredient_id = i.id
          LEFT JOIN sets s ON s.ingredient_id = i.id
          LEFT JOIN firsts f ON f.ingredient_id = i.id
    )
    -- A move at exactly a SET's instant is absorbed by it; a move at exactly the
    -- first entry's instant counts.
    SELECT b.ingredient_id, b.at, b.is_set, b.quantity,
           b.moved + coalesce(sum(r.quantity) FILTER (WHERE NOT r.is_set
               AND (r.at > b.at OR (r.at = b.at AND NOT b.is_set))), 0),
           greatest(b.last_moved_at, max(r.at))
      FROM bases b
      LEFT JOIN recent r ON r.ingredient_id = b.ingredient_id
     GROUP BY b.ingredient_id, b.at, b.is_set, b.quantity, b.moved, b.last_moved_at
    HAVING greatest(b.last_moved_at, max(r.at)) IS NOT NULL;
END
$$;
