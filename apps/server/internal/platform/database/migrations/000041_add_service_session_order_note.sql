-- 000041: Add optional order_note on service_sessions (trimmed, 1..200 runes).
ALTER TABLE service_sessions
    ADD COLUMN IF NOT EXISTS order_note TEXT;

ALTER TABLE service_sessions
    DROP CONSTRAINT IF EXISTS service_session_order_note_valid;
ALTER TABLE service_sessions
    ADD CONSTRAINT service_session_order_note_valid
    CHECK (
        order_note IS NULL
        OR (
            char_length(order_note) BETWEEN 1 AND 200
            AND btrim(order_note) = order_note
        )
    );
