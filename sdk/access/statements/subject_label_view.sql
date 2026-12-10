--| tier: standard
--| key: name
--| field: name text not null
--| field: set text not null
-- The read model of a subject's own labels: every label the subject
-- subject_id holds directly, with the name of its set, when the caller
-- access_subject holds the capability access_capability on the service
-- resource access_service, and none otherwise. A label the subject holds
-- only through a group is not its own, and a subject that does not exist
-- holds none. A sort on any field continues by cursor.
SELECT l.name, l.set_name AS set
FROM access_subject_label sl
JOIN access_label l ON l.name = sl.label
WHERE sl.subject_id = {{subject_id:uuid}}
  AND EXISTS (
    SELECT 1
    FROM access_resource r
    WHERE r.id = {{access_service:uuid}} AND r.id IN ({{> access.scope}})
  )
