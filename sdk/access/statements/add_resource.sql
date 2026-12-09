--| tier: standard
--| transaction: required
-- Adds a resource under the caller's ID. add_ancestors follows it in the
-- same transaction when the resource is a container.
INSERT INTO access_resource (id, parent_id, container)
VALUES ({{id:uuid}}, {{parent_id:uuid}}, {{container}})
