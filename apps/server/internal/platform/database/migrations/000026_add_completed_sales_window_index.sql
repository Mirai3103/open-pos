-- 000026: Completed Sales window index (09a).
--
-- The Đơn đã bán list reads Completed Sales newest first inside a window and
-- pages by (completed_at DESC, id DESC). A Manager's read is not narrowed by
-- the Shift, so without this index it scans completed_sales and sorts. The
-- index matches the ORDER BY and the keyset tie-breaker exactly.
CREATE INDEX IF NOT EXISTS idx_completed_sales_completed_at
    ON completed_sales (completed_at DESC, id DESC);
