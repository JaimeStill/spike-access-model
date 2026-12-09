--| tier: native
--| native: postgres — RETURNING. Ports: OUTPUT INSERTED (SQL Server), RETURNING INTO (Oracle), LAST_INSERT_ID + a read (MySQL).
--| transaction: required
-- Creates a unit under the ID and parent of its resource, which the same
-- transaction has already added, and returns its identity.
INSERT INTO unit (id, parent_id, name)
VALUES ({{id:uuid}}, {{parent_id:uuid}}, {{name}})
RETURNING id, version
