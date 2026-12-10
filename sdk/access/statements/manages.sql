--| tier: standard
-- The service-wide check: whether the subject access_subject holds the
-- capability access_capability on the service resource access_service,
-- which only a service-wide grant reaches.
SELECT EXISTS (
  SELECT 1
  FROM access_resource r
  WHERE r.id = {{access_service:uuid}} AND r.id IN ({{> access.scope}})
)
