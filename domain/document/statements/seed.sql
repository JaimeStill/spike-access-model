--| tier: native
--| native: postgres — ON CONFLICT DO NOTHING with RETURNING. Ports: MERGE with OUTPUT INSERTED (SQL Server), MERGE with RETURNING INTO (Oracle), INSERT IGNORE + a read (MySQL).
--| transaction: required
-- Adds one document of a named state under the ID and parent of its
-- resource, and returns its stored fields, without its timestamps, or
-- leaves the document with that ID as it is and returns no row.
INSERT INTO document (id, unit_id, title)
VALUES ({{id:uuid}}, {{unit_id:uuid}}, {{title}})
ON CONFLICT (id) DO NOTHING
RETURNING id, unit_id, title, version
