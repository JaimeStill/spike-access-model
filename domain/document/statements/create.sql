--| tier: native
--| native: postgres — RETURNING. Ports: OUTPUT INSERTED (SQL Server), RETURNING INTO (Oracle), LAST_INSERT_ID + a read (MySQL).
--| transaction: required
-- Creates a document under the ID and parent of its resource, which the
-- same transaction has already added, and returns its identity.
INSERT INTO document (id, unit_id, title)
VALUES ({{id:uuid}}, {{unit_id:uuid}}, {{title}})
RETURNING id, version
