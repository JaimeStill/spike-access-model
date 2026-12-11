--| tier: native
--| native: postgres — pg_stat_activity. Ports: sys.dm_exec_sessions (SQL Server), information_schema.processlist (MySQL), V$SESSION (Oracle), each naming the database by its own column.
-- Counts the client sessions open on a database, leaving out the engine's
-- own workers.
SELECT count(*) FROM pg_stat_activity WHERE datname = {{name}} AND backend_type = 'client backend'
