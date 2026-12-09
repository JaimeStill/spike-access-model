--| tier: native
--| native: postgres — ON CONFLICT DO NOTHING. Ports: MERGE (SQL Server, Oracle), INSERT IGNORE (MySQL).
-- Adds a member to a group, or leaves the same membership as it is.
INSERT INTO access_membership (group_id, member_id)
VALUES ({{group_id:uuid}}, {{member_id:uuid}})
ON CONFLICT (group_id, member_id) DO NOTHING
