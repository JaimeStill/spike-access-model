--| tier: native
--| native: postgres — ON CONFLICT DO NOTHING. Ports: MERGE (SQL Server, Oracle), INSERT IGNORE (MySQL).
-- Puts a label on a document, when the label exists and the caller may
-- label the document; otherwise, or when the document already includes the
-- label, it changes nothing.
INSERT INTO access_resource_label (resource_id, label)
SELECT d.id, l.name
FROM document d
JOIN access_label l ON l.name = {{label}}
WHERE d.id = {{id}} AND d.id IN ({{> access.scope}})
ON CONFLICT (resource_id, label) DO NOTHING
