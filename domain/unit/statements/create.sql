--| tier: native
--| native: postgres — RETURNING. Ports: OUTPUT INSERTED (SQL Server), RETURNING INTO (Oracle), LAST_INSERT_ID + a read (MySQL).
-- Creates a unit and returns its identity. The engine mints the ID.
INSERT INTO unit (parent_id, name)
VALUES ({{parent_id:uuid}}, {{name}})
RETURNING id, version
