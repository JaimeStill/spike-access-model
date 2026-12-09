--| tier: native
--| native: postgres — ON CONFLICT DO NOTHING. Ports: MERGE (SQL Server, Oracle), INSERT IGNORE (MySQL).
-- Puts a label on a resource, or leaves the label it carries as it is.
INSERT INTO access_resource_label (resource_id, label)
VALUES ({{resource_id:uuid}}, {{label}})
ON CONFLICT (resource_id, label) DO NOTHING
