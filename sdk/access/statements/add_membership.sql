--| tier: standard
-- Adds a member to a group. AddMembership runs membership_state before it.
INSERT INTO access_membership (group_id, member_id)
VALUES ({{group_id:uuid}}, {{member_id:uuid}})
