--| tier: standard
-- Removes a member from a group; a membership that does not exist removes
-- nothing.
DELETE FROM access_membership
WHERE group_id = {{group_id:uuid}} AND member_id = {{member_id:uuid}}
