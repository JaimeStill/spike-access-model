--| tier: native
--| native: postgres — pg_advisory_xact_lock over hashtext. Ports: sp_getapplock (SQL Server), GET_LOCK (MySQL), DBMS_LOCK (Oracle), each taking the name directly.
--| transaction: required
-- Takes the nesting lock for the rest of the transaction unless member_id is
-- a person or a machine the transaction can see, so changes that nest one
-- group in another, or a group this transaction can't yet see, take turns.
-- Under READ COMMITTED, the statements after it read every change that held
-- the lock before.
SELECT pg_advisory_xact_lock(hashtext('access_membership'))
WHERE NOT EXISTS (
  SELECT 1
  FROM access_subject s
  WHERE s.id = {{member_id:uuid}} AND s.kind <> 'group'
)
