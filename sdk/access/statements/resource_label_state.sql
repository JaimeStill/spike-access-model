--| tier: standard
-- AddResourceLabel's check: whether the resource exists, whether the label
-- exists, and whether the resource already includes it.
SELECT
  EXISTS (SELECT 1 FROM access_resource r WHERE r.id = {{resource_id:uuid}}) AS resource_known,
  EXISTS (SELECT 1 FROM access_label l WHERE l.name = {{label}}) AS label_known,
  EXISTS (
    SELECT 1
    FROM access_resource_label rl
    WHERE rl.resource_id = {{resource_id:uuid}} AND rl.label = {{label}}
  ) AS included
