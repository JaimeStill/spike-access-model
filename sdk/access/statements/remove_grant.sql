--| tier: standard
-- Removes a grant, the service-wide one when resource_id is null.
-- RemoveGrant runs grant_state before it.
DELETE FROM access_grant
WHERE subject_id = {{subject_id:uuid}}
  AND role = {{role}}
  AND resource_id IS NOT DISTINCT FROM {{resource_id:uuid}}
