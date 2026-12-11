--| tier: standard
--| key: name
--| field: name text not null
--| field: mode text not null
-- The read model of the label sets: every set when the caller
-- access_subject holds the capability access_capability on the service
-- resource access_service, and none otherwise. A sort on any field
-- continues by cursor.
SELECT s.name, s.mode
FROM access_label_set s
WHERE EXISTS (
  SELECT 1
  FROM access_resource r
  WHERE r.id = {{access_service:uuid}} AND r.id IN ({{> access.scope}})
)
