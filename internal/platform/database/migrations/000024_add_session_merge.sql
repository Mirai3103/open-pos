-- 000024: Session Merge (BA-5, ADR-071).
--
-- Two dine-in Service Sessions become one bill: the absorbed Session ends in
-- the terminal MERGED state and names the surviving Session, and one
-- append-only session_merges row records what moved. Nothing financial is
-- rewritten: the merge only repoints service_session_id on drafts, Orders and
-- Checks, and folds open Checks through the existing MERGED Check state.
-- Every statement is rerunnable.

ALTER TABLE service_sessions
    ADD COLUMN IF NOT EXISTS merged_into_service_session_id UUID
        CONSTRAINT service_sessions_merged_into_service_session_id_fkey
        REFERENCES service_sessions (id) ON DELETE RESTRICT;

ALTER TABLE service_sessions DROP CONSTRAINT IF EXISTS service_session_state_valid;
ALTER TABLE service_sessions ADD CONSTRAINT service_session_state_valid
    CHECK (state IN ('ACTIVE', 'CLOSED', 'ABANDONED', 'MERGED'));

-- A Session names its survivor if and only if it was merged.
ALTER TABLE service_sessions DROP CONSTRAINT IF EXISTS service_session_merge_link_valid;
ALTER TABLE service_sessions ADD CONSTRAINT service_session_merge_link_valid
    CHECK ((state = 'MERGED') = (merged_into_service_session_id IS NOT NULL));

CREATE TABLE IF NOT EXISTS session_merges (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    absorbed_service_session_id UUID NOT NULL
        CONSTRAINT session_merges_absorbed_service_session_id_fkey
        REFERENCES service_sessions (id) ON DELETE RESTRICT,
    surviving_service_session_id UUID NOT NULL
        CONSTRAINT session_merges_surviving_service_session_id_fkey
        REFERENCES service_sessions (id) ON DELETE RESTRICT,
    absorbed_service_number TEXT NOT NULL,
    sales_shift_id UUID NOT NULL
        CONSTRAINT session_merges_sales_shift_id_fkey
        REFERENCES sales_shifts (id) ON DELETE RESTRICT,
    actor_staff_identity_id UUID NOT NULL
        CONSTRAINT session_merges_actor_staff_identity_id_fkey
        REFERENCES staff_identities (id) ON DELETE RESTRICT,
    staff_access_session_id UUID NOT NULL
        CONSTRAINT session_merges_staff_access_session_id_fkey
        REFERENCES staff_access_sessions (id) ON DELETE RESTRICT,
    occurred_at TIMESTAMPTZ NOT NULL,
    moved_order_draft_ids UUID[] NOT NULL,
    moved_order_ids UUID[] NOT NULL,
    moved_check_ids UUID[] NOT NULL,
    folded_check_ids UUID[] NOT NULL,
    CONSTRAINT session_merge_absorbed_unique UNIQUE (absorbed_service_session_id),
    CONSTRAINT session_merge_distinct_sessions CHECK (
        absorbed_service_session_id <> surviving_service_session_id)
);

CREATE INDEX IF NOT EXISTS session_merge_surviving_index
    ON session_merges (surviving_service_session_id);

COMMENT ON TABLE session_merges IS
    'Owned by internal/sales (BA-5). The append-only record of a Session Merge: what the absorbed Service Session handed to the surviving one.';
