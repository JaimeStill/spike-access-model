--| tier: native
--| native: postgres — RETURNING. Ports: OUTPUT INSERTED (SQL Server), RETURNING INTO (Oracle), LAST_INSERT_ID + a read (MySQL).
--| transaction: required
-- Creates a document under the ID and parent of its resource, which the
-- same transaction has already added, and returns its stored fields,
-- without its timestamps, or no row when the caller may not create a
-- document there.
INSERT INTO document (id, unit_id, title)
SELECT r.id, r.parent_id, {{title}}
FROM access_resource r
WHERE r.id = {{id:uuid}} AND r.id IN ({{> access.scope}})
RETURNING id, unit_id, title, version
