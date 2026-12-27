-- 000034: Promotion Campaigns and Check discounts.
--
-- Definitions live in promotion_campaigns and promotions. What a Check was
-- granted lives in check_discounts and check_discount_allocations, and what a
-- correction of a locked Check handed back lives in discount_releases.
-- Every statement is rerunnable.

CREATE TABLE IF NOT EXISTS promotion_campaigns (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    name TEXT NOT NULL,
    starts_on DATE NOT NULL,
    ends_on DATE,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    archived_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT promotion_campaign_name_valid
        CHECK (name = btrim(name) AND char_length(name) BETWEEN 1 AND 80),
    CONSTRAINT promotion_campaign_dates_valid CHECK (ends_on >= starts_on)
);

CREATE TABLE IF NOT EXISTS promotions (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    campaign_id UUID NOT NULL REFERENCES promotion_campaigns(id) ON DELETE RESTRICT,
    name TEXT NOT NULL,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    scope TEXT NOT NULL,
    kind TEXT NOT NULL,
    value BIGINT NOT NULL,
    max_discount_vnd BIGINT,
    whole_menu BOOLEAN NOT NULL DEFAULT FALSE,
    min_bill_vnd BIGINT,
    max_bill_vnd BIGINT,
    starts_on DATE,
    ends_on DATE,
    archived_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT promotion_name_valid
        CHECK (name = btrim(name) AND char_length(name) BETWEEN 1 AND 80),
    CONSTRAINT promotion_scope_valid CHECK (scope IN ('ITEM', 'BILL')),
    CONSTRAINT promotion_value_valid CHECK (
        (kind = 'PERCENT' AND value BETWEEN 1 AND 100) OR
        (kind = 'FIXED' AND value > 0)
    ),
    CONSTRAINT promotion_max_discount_valid CHECK (
        max_discount_vnd IS NULL OR
        (max_discount_vnd > 0 AND scope = 'BILL' AND kind = 'PERCENT')
    ),
    CONSTRAINT promotion_whole_menu_valid CHECK (NOT whole_menu OR scope = 'ITEM'),
    CONSTRAINT promotion_bill_bounds_valid CHECK (
        min_bill_vnd >= 0 AND max_bill_vnd >= 0 AND min_bill_vnd <= max_bill_vnd
    ),
    CONSTRAINT promotion_dates_valid CHECK (ends_on >= starts_on)
);

CREATE INDEX IF NOT EXISTS promotion_campaign_index ON promotions (campaign_id);

CREATE TABLE IF NOT EXISTS promotion_target_categories (
    promotion_id UUID NOT NULL REFERENCES promotions(id) ON DELETE CASCADE,
    category_id UUID NOT NULL REFERENCES menu_categories(id) ON DELETE CASCADE,
    PRIMARY KEY (promotion_id, category_id)
);

CREATE TABLE IF NOT EXISTS promotion_target_items (
    promotion_id UUID NOT NULL REFERENCES promotions(id) ON DELETE CASCADE,
    item_id UUID NOT NULL REFERENCES menu_items(id) ON DELETE CASCADE,
    PRIMARY KEY (promotion_id, item_id)
);

CREATE TABLE IF NOT EXISTS promotion_windows (
    promotion_id UUID NOT NULL REFERENCES promotions(id) ON DELETE CASCADE,
    weekday SMALLINT NOT NULL,
    start_minute SMALLINT NOT NULL,
    end_minute SMALLINT NOT NULL,
    CONSTRAINT promotion_window_valid CHECK (
        weekday BETWEEN 1 AND 7
        AND start_minute BETWEEN 0 AND 1439
        AND end_minute BETWEEN 1 AND 1440
        AND end_minute > start_minute
    )
);

CREATE INDEX IF NOT EXISTS promotion_window_promotion_index
    ON promotion_windows (promotion_id);

-- The name and value columns are a snapshot: editing a Promotion must not
-- rewrite what a Check was granted.
CREATE TABLE IF NOT EXISTS check_discounts (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    check_id UUID NOT NULL REFERENCES checks(id) ON DELETE RESTRICT,
    promotion_id UUID NOT NULL REFERENCES promotions(id) ON DELETE RESTRICT,
    campaign_id UUID NOT NULL REFERENCES promotion_campaigns(id) ON DELETE RESTRICT,
    campaign_name TEXT NOT NULL,
    promotion_name TEXT NOT NULL,
    scope TEXT NOT NULL,
    kind TEXT NOT NULL,
    value BIGINT NOT NULL,
    max_discount_vnd BIGINT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS check_discount_check_index ON check_discounts (check_id);

CREATE TABLE IF NOT EXISTS check_discount_allocations (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    check_discount_id UUID NOT NULL REFERENCES check_discounts(id) ON DELETE CASCADE,
    charge_allocation_id UUID NOT NULL REFERENCES charge_allocations(id) ON DELETE RESTRICT,
    amount_vnd BIGINT NOT NULL,
    CONSTRAINT check_discount_allocation_amount_positive CHECK (amount_vnd > 0),
    CONSTRAINT check_discount_allocation_pair_unique
        UNIQUE (check_discount_id, charge_allocation_id)
);

CREATE INDEX IF NOT EXISTS check_discount_allocation_charge_index
    ON check_discount_allocations (charge_allocation_id);

CREATE TABLE IF NOT EXISTS discount_releases (
    charge_adjustment_id UUID NOT NULL
        REFERENCES charge_adjustments(id) ON DELETE RESTRICT,
    check_discount_allocation_id UUID NOT NULL
        REFERENCES check_discount_allocations(id) ON DELETE RESTRICT,
    amount_vnd BIGINT NOT NULL,
    PRIMARY KEY (charge_adjustment_id, check_discount_allocation_id),
    CONSTRAINT discount_release_amount_positive CHECK (amount_vnd > 0)
);

CREATE INDEX IF NOT EXISTS discount_release_allocation_index
    ON discount_releases (check_discount_allocation_id);

-- discount_evaluated_at is the moment a BILL Promotion is judged at. A Check is
-- locked once money was recorded or it left OPEN.
ALTER TABLE checks
    ADD COLUMN IF NOT EXISTS discount_evaluated_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS discounts_locked_at TIMESTAMPTZ;
UPDATE checks SET discount_evaluated_at = created_at WHERE discount_evaluated_at IS NULL;
ALTER TABLE checks
    ALTER COLUMN discount_evaluated_at SET DEFAULT now(),
    ALTER COLUMN discount_evaluated_at SET NOT NULL;
UPDATE checks AS c
SET discounts_locked_at = COALESCE(
    (SELECT min(p.received_at) FROM payments AS p WHERE p.check_id = c.id),
    c.settled_at, c.created_at)
WHERE c.discounts_locked_at IS NULL
  AND (c.state <> 'OPEN' OR EXISTS (SELECT 1 FROM payments AS p WHERE p.check_id = c.id));

ALTER TABLE committed_items
    ADD COLUMN IF NOT EXISTS menu_category_id UUID REFERENCES menu_categories(id) ON DELETE RESTRICT,
    ADD COLUMN IF NOT EXISTS promotion_eligible_at TIMESTAMPTZ;
UPDATE committed_items AS ci
SET menu_category_id = mi.category_id
FROM menu_items AS mi
WHERE mi.id = ci.menu_item_id AND ci.menu_category_id IS NULL;
UPDATE committed_items SET promotion_eligible_at = committed_at WHERE promotion_eligible_at IS NULL;
ALTER TABLE committed_items
    ALTER COLUMN promotion_eligible_at SET DEFAULT now(),
    ALTER COLUMN promotion_eligible_at SET NOT NULL;

-- A fully discounted unit is corrected at zero.
ALTER TABLE charge_adjustments DROP CONSTRAINT IF EXISTS charge_adjustment_amount_positive;
ALTER TABLE charge_adjustments DROP CONSTRAINT IF EXISTS charge_adjustment_amount_nonnegative;
ALTER TABLE charge_adjustments ADD CONSTRAINT charge_adjustment_amount_nonnegative
    CHECK (amount_vnd >= 0);

-- What each discount still takes off. Cancelled and withdrawn units give their
-- share back; a comped unit's share stays counted as discount.
CREATE OR REPLACE VIEW effective_check_discounts AS
SELECT a.check_discount_id, d.check_id, a.charge_allocation_id, ca.committed_item_id,
       (a.amount_vnd - COALESCE((
            SELECT sum(r.amount_vnd)
            FROM discount_releases AS r
            JOIN charge_adjustments AS adj ON adj.id = r.charge_adjustment_id
            WHERE r.check_discount_allocation_id = a.id
              AND adj.kind IN ('CANCELLATION', 'WITHDRAWAL')), 0))::BIGINT AS amount_vnd
FROM check_discount_allocations AS a
JOIN check_discounts AS d ON d.id = a.check_discount_id
JOIN charge_allocations AS ca ON ca.id = a.charge_allocation_id;

-- The discount on each charged Preparation Unit of the given Committed Items. A
-- corrected unit holds what its adjustment released. The others share what
-- remains on their allocation: the division's remainder goes one VND each to the
-- last of them by unit_number, which is what correcting them one at a time
-- releases.
--
-- A function rather than a view: a view's windows would be computed over all
-- history whatever the caller joins it to, so the items are filtered first.
-- Pass the Committed Items the caller is reading.
CREATE OR REPLACE FUNCTION preparation_unit_discounts(committed_item_ids UUID[])
RETURNS TABLE (preparation_unit_id UUID, amount_vnd BIGINT)
LANGUAGE sql STABLE AS $$
WITH ranges AS (
    SELECT id AS charge_allocation_id, committed_item_id,
           sum(quantity) OVER w - quantity AS range_start, sum(quantity) OVER w AS range_end
    FROM charge_allocations
    WHERE committed_item_id = ANY(committed_item_ids)
    WINDOW w AS (PARTITION BY committed_item_id ORDER BY created_at, id)
),
units AS (
    SELECT pu.id, pu.unit_number, r.charge_allocation_id,
           EXISTS (SELECT 1 FROM charge_adjustments AS adj WHERE adj.preparation_unit_id = pu.id) AS corrected
    FROM ranges AS r
    JOIN order_items AS oi ON oi.committed_item_id = r.committed_item_id
    JOIN preparation_units AS pu ON pu.order_item_id = oi.id
     AND pu.unit_number > r.range_start AND pu.unit_number <= r.range_end
    WHERE pu.priority = 'STANDARD'
),
remaining_units AS (
    SELECT id, charge_allocation_id,
           count(*) OVER (PARTITION BY charge_allocation_id) AS unit_count,
           row_number() OVER (PARTITION BY charge_allocation_id ORDER BY unit_number DESC) AS from_last
    FROM units WHERE NOT corrected
),
remaining_discounts AS (
    SELECT a.charge_allocation_id,
           a.amount_vnd - COALESCE((SELECT sum(r.amount_vnd) FROM discount_releases AS r
                                    WHERE r.check_discount_allocation_id = a.id), 0) AS amount_vnd
    FROM ranges AS g JOIN check_discount_allocations AS a ON a.charge_allocation_id = g.charge_allocation_id
)
SELECT u.id, COALESCE((SELECT sum(r.amount_vnd) FROM charge_adjustments AS adj
                       JOIN discount_releases AS r ON r.charge_adjustment_id = adj.id
                       WHERE adj.preparation_unit_id = u.id), 0)::BIGINT
FROM units AS u WHERE u.corrected
UNION ALL
SELECT u.id, COALESCE(sum(div(d.amount_vnd, u.unit_count)
           + CASE WHEN u.from_last <= mod(d.amount_vnd, u.unit_count) THEN 1 ELSE 0 END), 0)::BIGINT
FROM remaining_units AS u
LEFT JOIN remaining_discounts AS d ON d.charge_allocation_id = u.charge_allocation_id
GROUP BY u.id
$$;
