--| tier: standard
-- AddGrant's and RemoveGrant's check: whether the subject, the role, and
-- the resource exist, a null resource_id naming every resource, and
-- whether the subject already holds the same grant.
SELECT
  EXISTS (SELECT 1 FROM access_subject s WHERE s.id = {{subject_id:uuid}}) AS subject_known,
  EXISTS (SELECT 1 FROM access_role r WHERE r.name = {{role}}) AS role_known,
  (
    {{resource_id:uuid}} IS NULL
    OR EXISTS (SELECT 1 FROM access_resource r WHERE r.id = {{resource_id:uuid}})
  ) AS resource_known,
  EXISTS (
    SELECT 1
    FROM access_grant g
    WHERE g.subject_id = {{subject_id:uuid}}
      AND g.role = {{role}}
      AND g.resource_id IS NOT DISTINCT FROM {{resource_id:uuid}}
  ) AS granted
