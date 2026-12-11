--| tier: native
--| native: postgres — RETURNING. Ports: OUTPUT INSERTED (SQL Server), RETURNING INTO (Oracle), LAST_INSERT_ID + a read (MySQL).
--| transaction: required
-- Creates a unit under the ID and parent of its resource, which the same
-- transaction has already added, and returns its stored fields, without its
-- timestamps, or no row when the caller may not create a unit there.
INSERT INTO unit (id, parent_id, name)
SELECT r.id, r.parent_id, {{name}}
FROM access_resource r
WHERE r.id = {{id:uuid}} AND r.id IN ({{> access.scope}})
RETURNING id, parent_id, name, version
