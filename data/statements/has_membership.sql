--| tier: standard
-- Counts the memberships of a member in a group: one or none.
SELECT count(*)
FROM access_membership
WHERE group_id = {{group_id:uuid}}
  AND member_id = {{member_id:uuid}}
