--| tier: standard
--| key: id
--| field: id uuid not null
--| field: kind text not null
-- The read model of the subjects: every subject when the caller
-- access_subject holds the capability access_capability on the service
-- resource access_service, and none otherwise. A sort on any field
-- continues by cursor.
SELECT s.id, s.kind
FROM access_subject s
WHERE EXISTS (
  SELECT 1
  FROM access_resource r
  WHERE r.id = {{access_service:uuid}} AND r.id IN ({{> access.scope}})
)
