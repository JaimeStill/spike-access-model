--| tier: standard
-- Whether making member_id a member of group_id would make a group contain
-- itself. access_container is group_id, when it is a group, and every group
-- that contains it at any depth; the membership closes a cycle when
-- member_id is one of them.
WITH RECURSIVE access_container AS (
  SELECT s.id AS group_id
  FROM access_subject s
  WHERE s.id = {{group_id:uuid}} AND s.kind = 'group'
  UNION
  SELECT m.group_id
  FROM access_container c
  JOIN access_membership m ON m.member_id = c.group_id
)
SELECT EXISTS (
  SELECT 1
  FROM access_container c
  WHERE c.group_id = {{member_id:uuid}}
)
