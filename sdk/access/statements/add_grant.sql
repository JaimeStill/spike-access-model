--| tier: standard
-- Adds a grant, service-wide when resource_id is null. AddGrant runs
-- grant_state before it.
INSERT INTO access_grant (subject_id, role, resource_id)
VALUES ({{subject_id:uuid}}, {{role}}, {{resource_id:uuid}})
