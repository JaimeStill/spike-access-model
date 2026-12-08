--| tier: native
--| native: postgres — RETURNING. Ports: OUTPUT INSERTED (SQL Server), RETURNING INTO (Oracle), LAST_INSERT_ID + a read (MySQL).
-- Creates a document and returns its identity. The engine mints the ID.
INSERT INTO document (unit_id, title)
VALUES ({{unit_id:uuid}}, {{title}})
RETURNING id, version
