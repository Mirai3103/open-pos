-- 000025: Audit Session link (09a, ADR-048).
--
-- An Audit Event names the Service Session it happened in, so the Event Log can
-- open the sale. The column is a navigation aid, never a business fact: it does
-- not authorise or compute money.
--
-- Every AuditRecord construction site would otherwise have to set the column,
-- and a missed site fails silently, so the database fills it: one resolver
-- function reads the ids the details already carry, and a BEFORE INSERT trigger
-- sets the column when the writer leaves it NULL. Unknown or malformed ids
-- resolve to NULL and never raise. Existing rows are backfilled through the
-- same function after the trigger exists; the backfill never fails on a
-- dangling id.
--
-- Every statement is rerunnable.

ALTER TABLE audit_events
    ADD COLUMN IF NOT EXISTS service_session_id UUID
        CONSTRAINT audit_events_service_session_id_fkey
        REFERENCES service_sessions (id) ON DELETE RESTRICT;

-- Reads the Session from whichever id the details carry, first non-NULL hit
-- wins. Direct Session ids come first (a Session Merge event names the
-- surviving Session), then a Check, a Payment or Refund through its Check, an
-- Order Draft, and a Preparation Unit through its Order Item and Order.
--
-- Each key is cast only when it is shaped like a UUID; anything else is treated
-- as absent. Every branch resolves against the real table, so an id that does
-- not exist falls through as NULL instead of writing a dangling reference.
CREATE OR REPLACE FUNCTION audit_event_service_session(details jsonb) RETURNS UUID
LANGUAGE plpgsql STABLE AS $$
DECLARE
    uuid_pattern CONSTANT TEXT :=
        '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$';
    candidate UUID;
    resolved UUID;
BEGIN
    IF details IS NULL THEN
        RETURN NULL;
    END IF;

    -- A Session id carried directly, in the spec's precedence order.
    candidate := CASE WHEN details->>'service_session_id' ~* uuid_pattern
                      THEN (details->>'service_session_id')::UUID END;
    IF candidate IS NOT NULL THEN
        SELECT id INTO resolved FROM service_sessions WHERE id = candidate;
        IF resolved IS NOT NULL THEN RETURN resolved; END IF;
    END IF;

    candidate := CASE WHEN details->>'surviving_service_session_id' ~* uuid_pattern
                      THEN (details->>'surviving_service_session_id')::UUID END;
    IF candidate IS NOT NULL THEN
        SELECT id INTO resolved FROM service_sessions WHERE id = candidate;
        IF resolved IS NOT NULL THEN RETURN resolved; END IF;
    END IF;

    candidate := CASE WHEN details->>'into_service_session_id' ~* uuid_pattern
                      THEN (details->>'into_service_session_id')::UUID END;
    IF candidate IS NOT NULL THEN
        SELECT id INTO resolved FROM service_sessions WHERE id = candidate;
        IF resolved IS NOT NULL THEN RETURN resolved; END IF;
    END IF;

    -- A Check id: the Check knows its Session.
    candidate := CASE WHEN details->>'check_id' ~* uuid_pattern
                      THEN (details->>'check_id')::UUID END;
    IF candidate IS NOT NULL THEN
        SELECT service_session_id INTO resolved FROM checks WHERE id = candidate;
        IF resolved IS NOT NULL THEN RETURN resolved; END IF;
    END IF;

    candidate := CASE WHEN details->>'surviving_check_id' ~* uuid_pattern
                      THEN (details->>'surviving_check_id')::UUID END;
    IF candidate IS NOT NULL THEN
        SELECT service_session_id INTO resolved FROM checks WHERE id = candidate;
        IF resolved IS NOT NULL THEN RETURN resolved; END IF;
    END IF;

    candidate := CASE WHEN details->>'source_check_id' ~* uuid_pattern
                      THEN (details->>'source_check_id')::UUID END;
    IF candidate IS NOT NULL THEN
        SELECT service_session_id INTO resolved FROM checks WHERE id = candidate;
        IF resolved IS NOT NULL THEN RETURN resolved; END IF;
    END IF;

    -- A Payment id: its Check knows the Session.
    candidate := CASE WHEN details->>'payment_id' ~* uuid_pattern
                      THEN (details->>'payment_id')::UUID END;
    IF candidate IS NOT NULL THEN
        SELECT c.service_session_id INTO resolved
        FROM payments p
        JOIN checks c ON c.id = p.check_id
        WHERE p.id = candidate;
        IF resolved IS NOT NULL THEN RETURN resolved; END IF;
    END IF;

    -- A Refund id: its Check knows the Session.
    candidate := CASE WHEN details->>'refund_id' ~* uuid_pattern
                      THEN (details->>'refund_id')::UUID END;
    IF candidate IS NOT NULL THEN
        SELECT c.service_session_id INTO resolved
        FROM refunds r
        JOIN checks c ON c.id = r.check_id
        WHERE r.id = candidate;
        IF resolved IS NOT NULL THEN RETURN resolved; END IF;
    END IF;

    -- An Order Draft id.
    candidate := CASE WHEN details->>'order_draft_id' ~* uuid_pattern
                      THEN (details->>'order_draft_id')::UUID END;
    IF candidate IS NOT NULL THEN
        SELECT service_session_id INTO resolved
        FROM order_drafts WHERE id = candidate;
        IF resolved IS NOT NULL THEN RETURN resolved; END IF;
    END IF;

    -- A Preparation Unit id: Order Item -> Order -> Session.
    candidate := CASE WHEN details->>'preparation_unit_id' ~* uuid_pattern
                      THEN (details->>'preparation_unit_id')::UUID END;
    IF candidate IS NOT NULL THEN
        SELECT o.service_session_id INTO resolved
        FROM preparation_units pu
        JOIN order_items oi ON oi.id = pu.order_item_id
        JOIN orders o ON o.id = oi.order_id
        WHERE pu.id = candidate;
        IF resolved IS NOT NULL THEN RETURN resolved; END IF;
    END IF;

    candidate := CASE WHEN details->>'unit_id' ~* uuid_pattern
                      THEN (details->>'unit_id')::UUID END;
    IF candidate IS NOT NULL THEN
        SELECT o.service_session_id INTO resolved
        FROM preparation_units pu
        JOIN order_items oi ON oi.id = pu.order_item_id
        JOIN orders o ON o.id = oi.order_id
        WHERE pu.id = candidate;
        IF resolved IS NOT NULL THEN RETURN resolved; END IF;
    END IF;

    RETURN NULL;
END $$;

CREATE OR REPLACE FUNCTION audit_events_fill_service_session() RETURNS TRIGGER
LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.service_session_id IS NULL THEN
        NEW.service_session_id := audit_event_service_session(NEW.details);
    END IF;
    RETURN NEW;
END $$;

DROP TRIGGER IF EXISTS audit_events_service_session_fill ON audit_events;
CREATE TRIGGER audit_events_service_session_fill
    BEFORE INSERT ON audit_events
    FOR EACH ROW
    EXECUTE FUNCTION audit_events_fill_service_session();

-- The Event Log pages by (occurred_at DESC, id DESC); the Session view pages by
-- the Session key; the actor view by the actor. The old single-column index is
-- replaced so keyset paging keeps its tie-breaker.
DROP INDEX IF EXISTS idx_audit_events_occurred_at;
CREATE INDEX IF NOT EXISTS idx_audit_events_occurred_at
    ON audit_events (occurred_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_audit_events_service_session
    ON audit_events (service_session_id, occurred_at DESC, id DESC)
    WHERE service_session_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_audit_events_actor
    ON audit_events (actor_id, occurred_at DESC, id DESC);

-- Best effort: rows that resolve to nothing stay NULL.
UPDATE audit_events
SET service_session_id = audit_event_service_session(details)
WHERE service_session_id IS NULL;

COMMENT ON COLUMN audit_events.service_session_id IS
    'Owned by the database (09a): the Service Session this Event belongs to, filled by audit_events_service_session_fill. A navigation aid, never an authorisation input.';
