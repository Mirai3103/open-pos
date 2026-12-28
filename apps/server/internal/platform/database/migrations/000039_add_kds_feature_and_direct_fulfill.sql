-- 000039: Seed kds Store Feature (default TRUE) and allow direct counter fulfillment transitions (ADR-027).
INSERT INTO store_features (key, enabled)
VALUES ('kds', TRUE)
ON CONFLICT (key) DO NOTHING;

-- Keep all 9 existing transition pairs from migration 000014 and add the two
-- direct fulfillment pairs used when KDS is turned off.
ALTER TABLE preparation_unit_transitions
    DROP CONSTRAINT IF EXISTS preparation_unit_transition_states_valid;
ALTER TABLE preparation_unit_transitions
    ADD CONSTRAINT preparation_unit_transition_states_valid
    CHECK (
        (prior_state, resulting_state) IN (
            ('QUEUED', 'IN_PREPARATION'),
            ('IN_PREPARATION', 'READY'),
            ('READY', 'FULFILLED'),
            ('IN_PREPARATION', 'WASTED'),
            ('READY', 'WASTED'),
            ('IN_PREPARATION', 'QUEUED'),
            ('READY', 'IN_PREPARATION'),
            ('FULFILLED', 'READY'),
            ('QUEUED', 'CANCELLED'),
            ('QUEUED', 'FULFILLED'),
            ('IN_PREPARATION', 'FULFILLED')
        )
    );
