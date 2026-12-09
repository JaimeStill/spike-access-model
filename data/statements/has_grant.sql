--| tier: standard
-- Counts the grants of a role to a subject on a resource, or service-wide
-- when resource_id is null: one or none.
SELECT count(*)
FROM access_grant
WHERE subject_id = {{subject_id:uuid}}
  AND role = {{role}}
  AND resource_id IS NOT DISTINCT FROM {{resource_id:uuid}}
