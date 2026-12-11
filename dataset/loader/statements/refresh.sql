--| tier: native
--| native: postgres — VACUUM ANALYZE. Ports: UPDATE STATISTICS (SQL Server), ANALYZE TABLE (MySQL), DBMS_STATS.GATHER_DATABASE_STATS (Oracle), each gathering statistics alone.
-- Gathers every table's statistics and marks its pages all-visible, so that
-- plans and index-only scans after a load don't wait for autovacuum. It
-- runs outside a transaction.
VACUUM ANALYZE
