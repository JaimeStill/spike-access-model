--| tier: native
--| native: postgres — ON CONFLICT DO NOTHING. Ports: MERGE (SQL Server, Oracle), INSERT IGNORE (MySQL).
-- Adds a grant, service-wide when resource_id is null, or leaves the same
-- grant as it is.
INSERT INTO access_grant (subject_id, role, resource_id)
VALUES ({{subject_id:uuid}}, {{role}}, {{resource_id:uuid}})
ON CONFLICT (subject_id, role, resource_id) DO NOTHING
