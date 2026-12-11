--| tier: standard
--| key: subject_id, role, target_id
--| field: subject_id uuid not null
--| field: role text not null
--| field: resource_id uuid
--| field: target_id uuid not null
-- The read model of the grants: each grant whose target the caller
-- access_subject holds the capability access_capability on. A grant's
-- target is its resource_id, or, for a service-wide grant, whose
-- resource_id is null, the service resource access_service, which only a
-- service-wide grant reaches. So a caller sees the grants on the resources
-- it manages and beneath them, and the service-wide grants only when it
-- manages service-wide. The key ends in target_id, which is never null, so
-- a sort on the key continues by cursor; a sort on resource_id does not.
SELECT
  g.subject_id,
  g.role,
  g.resource_id,
  r.id AS target_id
FROM access_grant g
JOIN access_resource r ON r.id = COALESCE(g.resource_id, {{access_service:uuid}})
WHERE r.id IN ({{> access.scope}})
