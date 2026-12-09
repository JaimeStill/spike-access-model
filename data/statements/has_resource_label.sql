--| tier: standard
-- Counts the times a label is on a resource: one or none.
SELECT count(*)
FROM access_resource_label
WHERE resource_id = {{resource_id:uuid}}
  AND label = {{label}}
