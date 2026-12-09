--| tier: native
--| native: postgres — ON CONFLICT DO NOTHING. Ports: MERGE (SQL Server, Oracle), INSERT IGNORE (MySQL).
--| transaction: required
-- Adds one unit of a named state under the ID and parent of its resource,
-- or leaves the unit with that ID as it is.
INSERT INTO unit (id, parent_id, name)
VALUES ({{id:uuid}}, {{parent_id:uuid}}, {{name}})
ON CONFLICT (id) DO NOTHING
