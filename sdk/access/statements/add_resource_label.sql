--| tier: standard
-- Puts a label on a resource.
INSERT INTO access_resource_label (resource_id, label)
VALUES ({{resource_id:uuid}}, {{label}})
