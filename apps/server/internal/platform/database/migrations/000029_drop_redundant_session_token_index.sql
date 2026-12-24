-- 000029: Drop the partial token_hash index from 000002.
--
-- The UNIQUE constraint on staff_access_sessions.token_hash already indexes the
-- column. The one query that filters on token_hash (GetSessionByTokenHash) has
-- no revoked_at predicate, so the planner could not use the partial copy for it;
-- the copy only added write cost.

DROP INDEX IF EXISTS idx_staff_access_sessions_lookup;
