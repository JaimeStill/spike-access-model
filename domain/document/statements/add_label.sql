--| tier: standard
-- Puts a label on a document, when the label exists and the caller may
-- label the document; otherwise it changes nothing.
INSERT INTO access_resource_label (resource_id, label)
SELECT d.id, l.name
FROM document d
JOIN access_label l ON l.name = {{label}}
WHERE d.id = {{id}} AND d.id IN ({{> access.scope}})
