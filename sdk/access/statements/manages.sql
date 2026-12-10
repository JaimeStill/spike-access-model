--| tier: standard
-- A management command's check: whether the subject access_subject holds
-- the capability access_capability on the resource resource_id, or, when
-- resource_id is null, on the service resource access_service, which only
-- a service-wide grant reaches. A resource that does not exist is one the
-- subject does not hold it on.
SELECT EXISTS (
  SELECT 1
  FROM access_resource r
  WHERE r.id = COALESCE({{resource_id:uuid}}, {{access_service:uuid}})
    AND r.id IN ({{> access.scope}})
)
