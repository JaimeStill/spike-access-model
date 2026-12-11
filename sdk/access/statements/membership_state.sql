--| tier: standard
-- AddMembership's and RemoveMembership's check: whether group_id is a
-- group, whether the member exists, and whether it is already a direct
-- member of the group.
SELECT
  EXISTS (
    SELECT 1
    FROM access_subject s
    WHERE s.id = {{group_id:uuid}} AND s.kind = 'group'
  ) AS group_known,
  EXISTS (SELECT 1 FROM access_subject s WHERE s.id = {{member_id:uuid}}) AS member_known,
  EXISTS (
    SELECT 1
    FROM access_membership m
    WHERE m.group_id = {{group_id:uuid}} AND m.member_id = {{member_id:uuid}}
  ) AS joined
