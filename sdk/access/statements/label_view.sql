--| tier: standard
--| key: name
--| field: name text not null
--| field: set text not null
-- The read model of the labels: every label, with the name of its set,
-- when the caller access_subject holds the capability access_capability on
-- the service resource access_service, and none otherwise. A sort on any
-- field continues by cursor.
SELECT l.name, l.set_name AS set
FROM access_label l
WHERE EXISTS (
  SELECT 1
  FROM access_resource r
  WHERE r.id = {{access_service:uuid}} AND r.id IN ({{> access.scope}})
)
