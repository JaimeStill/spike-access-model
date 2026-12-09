--| tier: standard
-- The label commands' check: whether the label exists and whether the
-- document includes it, or no row when the document does not exist or the
-- caller may not label it.
SELECT
  EXISTS (SELECT 1 FROM access_label l WHERE l.name = {{label}}) AS known,
  EXISTS (
    SELECT 1 FROM access_resource_label rl WHERE rl.resource_id = d.id AND rl.label = {{label}}
  ) AS included
FROM document d
WHERE d.id = {{id}} AND d.id IN ({{> access.scope}})
