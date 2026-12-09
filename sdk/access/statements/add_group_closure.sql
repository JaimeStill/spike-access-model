--| tier: standard
--| transaction: required
-- Adds a new group's pair with itself to access_group_closure.
INSERT INTO access_group_closure (ancestor_id, descendant_id)
VALUES ({{id:uuid}}, {{id:uuid}})
