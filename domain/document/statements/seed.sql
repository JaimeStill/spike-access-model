--| tier: native
--| native: postgres — ON CONFLICT DO NOTHING. Ports: MERGE (SQL Server, Oracle), INSERT IGNORE (MySQL).
--| transaction: required
-- Adds one document of a named state under the ID and parent of its
-- resource, or leaves the document with that ID as it is.
INSERT INTO document (id, unit_id, title)
VALUES ({{id:uuid}}, {{unit_id:uuid}}, {{title}})
ON CONFLICT (id) DO NOTHING
