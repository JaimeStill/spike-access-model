--| tier: standard
--| key: id
--| field: id uuid not null
--| field: kind text not null
-- The read model of a group's direct members: every subject that is a
-- direct member of the group group_id when the caller access_subject
-- holds the capability access_capability on the service resource
-- access_service, and none otherwise. A group that does not exist, or a
-- subject that is not a group, has no members. A sort on any field
-- continues by cursor.
SELECT s.id, s.kind
FROM access_membership m
JOIN access_subject s ON s.id = m.member_id
WHERE m.group_id = {{group_id:uuid}}
  AND EXISTS (
    SELECT 1
    FROM access_resource r
    WHERE r.id = {{access_service:uuid}} AND r.id IN ({{> access.scope}})
  )
