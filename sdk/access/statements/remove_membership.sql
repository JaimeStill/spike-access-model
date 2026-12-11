--| tier: standard
-- Removes a member from a group. RemoveMembership runs membership_state
-- before it.
DELETE FROM access_membership
WHERE group_id = {{group_id:uuid}} AND member_id = {{member_id:uuid}}
