--| tier: native
--| native: postgres — ON CONFLICT DO NOTHING with RETURNING. Ports: MERGE with OUTPUT INSERTED (SQL Server), MERGE with RETURNING INTO (Oracle), INSERT IGNORE + a read (MySQL).
--| transaction: required
-- Adds one unit of a named state under the ID and parent of its resource,
-- and returns its stored fields, without its timestamps, or leaves the unit
-- with that ID as it is and returns no row.
INSERT INTO unit (id, parent_id, name)
VALUES ({{id:uuid}}, {{parent_id:uuid}}, {{name}})
ON CONFLICT (id) DO NOTHING
RETURNING id, parent_id, name, version
