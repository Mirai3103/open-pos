-- Audit Event history (spec 09a §6). The read is Manager-only and belongs to
-- internal/audit; it joins the actor's Staff Identity for a display name and
-- the linked Service Session for its number. Stored event types are never
-- renamed, so this file only reads rows.

-- name: ListAuditEventsPage :many
-- One keyset page of Audit Events ordered (occurred_at DESC, id DESC). The
-- window is half-open [occurred_from, occurred_to); either bound may be NULL
-- for a Service Session-scoped read. actor_id is an optional exact filter.
-- event_types and service_session_ids are cast arrays: an empty (or NULL)
-- array means "no restriction", which lets the caller pass EventTypesIn's
-- output and ListMergedSessionIDs' output directly.
--
-- The cursor row-value comparison (occurred_at, id) < (cursor_occurred_at,
-- cursor_id) matches the descending ORDER BY exactly, so rows sharing one
-- occurred_at instant are never duplicated or skipped across a page boundary.
SELECT ae.id,
       ae.event_type,
       ae.actor_id,
       ae.session_id,
       ae.details,
       ae.occurred_at,
       ae.service_session_id,
       si.display_name AS actor_display_name,
       ss.service_number AS service_number
FROM audit_events AS ae
LEFT JOIN staff_identities AS si ON si.id = ae.actor_id
LEFT JOIN service_sessions AS ss ON ss.id = ae.service_session_id
WHERE (sqlc.narg('occurred_from')::timestamptz IS NULL
       OR ae.occurred_at >= sqlc.narg('occurred_from')::timestamptz)
  AND (sqlc.narg('occurred_to')::timestamptz IS NULL
       OR ae.occurred_at < sqlc.narg('occurred_to')::timestamptz)
  AND (sqlc.narg('actor_id')::uuid IS NULL
       OR ae.actor_id = sqlc.narg('actor_id')::uuid)
  AND (COALESCE(cardinality(sqlc.arg('event_types')::text[]), 0) = 0
       OR ae.event_type = ANY(sqlc.arg('event_types')::text[]))
  AND (COALESCE(cardinality(sqlc.arg('service_session_ids')::uuid[]), 0) = 0
       OR ae.service_session_id = ANY(sqlc.arg('service_session_ids')::uuid[]))
  AND (sqlc.narg('cursor_occurred_at')::timestamptz IS NULL
       OR (ae.occurred_at, ae.id) < (sqlc.narg('cursor_occurred_at')::timestamptz,
                                     sqlc.narg('cursor_id')::uuid))
ORDER BY ae.occurred_at DESC, ae.id DESC
LIMIT sqlc.arg('row_limit');

-- name: ListAuditActors :many
-- The actor facet for the filter (spec 09a §6.2): every Staff Identity that
-- appears as an Audit Event actor, all time, ordered by display name so the
-- UI offers a stable list.
SELECT DISTINCT si.id, si.display_name
FROM audit_events AS ae
JOIN staff_identities AS si ON si.id = ae.actor_id
ORDER BY si.display_name ASC, si.id ASC;

-- name: ListMergedSessionIDs :many
-- Every Service Session whose events belong to the requested session: the
-- session itself plus every session absorbed into it, recursively, through the
-- append-only session_merges ledger (spec 09a §6.1). A merge chain is
-- followed downward (surviving -> absorbed), so filtering a survivor lists
-- the whole merged family.
WITH RECURSIVE merged AS (
    SELECT sqlc.arg('session_id')::uuid AS id
    UNION
    SELECT sm.absorbed_service_session_id
    FROM session_merges AS sm
    JOIN merged ON merged.id = sm.surviving_service_session_id
)
SELECT id FROM merged;
