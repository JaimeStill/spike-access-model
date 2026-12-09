--| tier: native
--| native: postgres — pg_advisory_xact_lock over hashtext. Ports: sp_getapplock (SQL Server), GET_LOCK (MySQL), DBMS_LOCK (Oracle), each taking the name directly.
--| transaction: required
-- Takes the named advisory lock for the rest of the transaction, so one
-- instance at a time reads what a state is missing and adds it.
SELECT pg_advisory_xact_lock(hashtext({{name}}))
