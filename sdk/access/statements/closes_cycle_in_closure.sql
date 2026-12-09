--| tier: standard
-- Whether making member_id a member of group_id would make a group contain
-- itself, read from access_group_closure: it would when member_id is
-- group_id, when that is a group, or a group that contains it.
SELECT EXISTS (
  SELECT 1
  FROM access_group_closure c
  WHERE c.ancestor_id = {{member_id:uuid}} AND c.descendant_id = {{group_id:uuid}}
)
