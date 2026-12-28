-- 000040: Add manual_discounts table, extend check_discounts for manual snapshots,
-- and split order_draft_items composition uniqueness by discount_key.
CREATE TABLE IF NOT EXISTS manual_discounts (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    draft_item_id UUID REFERENCES order_draft_items(id) ON DELETE CASCADE,
    order_draft_id UUID REFERENCES order_drafts(id) ON DELETE CASCADE,
    committed_item_id UUID REFERENCES committed_items(id) ON DELETE RESTRICT,
    check_id UUID REFERENCES checks(id) ON DELETE RESTRICT,
    kind TEXT NOT NULL,
    value BIGINT NOT NULL,
    reason TEXT NOT NULL,
    staff_identity_id UUID NOT NULL REFERENCES staff_identities(id) ON DELETE RESTRICT,
    staff_access_session_id UUID NOT NULL REFERENCES staff_access_sessions(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT manual_discount_owner_exactly_one CHECK (
        num_nonnulls(draft_item_id, order_draft_id, committed_item_id, check_id) = 1
    ),
    CONSTRAINT manual_discount_kind_valid CHECK (kind IN ('PERCENT', 'FIXED')),
    CONSTRAINT manual_discount_value_valid CHECK (
        (kind = 'PERCENT' AND value BETWEEN 1 AND 100)
        OR (kind = 'FIXED' AND value > 0)
    ),
    CONSTRAINT manual_discount_reason_valid CHECK (
        char_length(reason) BETWEEN 1 AND 200
        AND btrim(reason) = reason
    )
);

CREATE UNIQUE INDEX IF NOT EXISTS manual_discount_draft_item_unique
    ON manual_discounts (draft_item_id)
    WHERE draft_item_id IS NOT NULL;

CREATE UNIQUE INDEX IF NOT EXISTS manual_discount_order_draft_unique
    ON manual_discounts (order_draft_id)
    WHERE order_draft_id IS NOT NULL;

CREATE UNIQUE INDEX IF NOT EXISTS manual_discount_committed_item_unique
    ON manual_discounts (committed_item_id)
    WHERE committed_item_id IS NOT NULL;

-- No unique index on check_id: a Check may hold several bill manual discount
-- rows after a merge.
CREATE INDEX IF NOT EXISTS manual_discount_check_index
    ON manual_discounts (check_id)
    WHERE check_id IS NOT NULL;

ALTER TABLE check_discounts
    ADD COLUMN IF NOT EXISTS source TEXT NOT NULL DEFAULT 'PROMOTION',
    ADD COLUMN IF NOT EXISTS reason TEXT,
    ADD COLUMN IF NOT EXISTS staff_identity_id UUID REFERENCES staff_identities(id) ON DELETE RESTRICT,
    ADD COLUMN IF NOT EXISTS entered_at TIMESTAMPTZ;

ALTER TABLE check_discounts
    ALTER COLUMN promotion_id DROP NOT NULL,
    ALTER COLUMN campaign_id DROP NOT NULL;

ALTER TABLE check_discounts
    DROP CONSTRAINT IF EXISTS check_discount_source_valid;
ALTER TABLE check_discounts
    ADD CONSTRAINT check_discount_source_valid
    CHECK (source IN ('PROMOTION', 'MANUAL'));

ALTER TABLE check_discounts
    DROP CONSTRAINT IF EXISTS check_discount_source_fields_valid;
ALTER TABLE check_discounts
    ADD CONSTRAINT check_discount_source_fields_valid
    CHECK (
        (
            source = 'PROMOTION'
            AND promotion_id IS NOT NULL
            AND campaign_id IS NOT NULL
            AND reason IS NULL
            AND staff_identity_id IS NULL
            AND entered_at IS NULL
        )
        OR (
            source = 'MANUAL'
            AND promotion_id IS NULL
            AND campaign_id IS NULL
            AND reason IS NOT NULL
            AND char_length(reason) BETWEEN 1 AND 200
            AND btrim(reason) = reason
            AND staff_identity_id IS NOT NULL
            AND entered_at IS NOT NULL
        )
    );

ALTER TABLE order_draft_items
    ADD COLUMN IF NOT EXISTS discount_key TEXT NOT NULL DEFAULT '';

DROP INDEX IF EXISTS order_draft_item_composition_unique;
CREATE UNIQUE INDEX order_draft_item_composition_unique
    ON order_draft_items (order_draft_id, menu_item_id, size_key, note_key, modifier_key, discount_key);
