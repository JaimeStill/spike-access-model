--| tier: standard
--| transaction: required
-- Adds a new container's closure rows: itself, and every ancestor its
-- parent's rows name, the parent among them.
INSERT INTO access_resource_closure (ancestor_id, descendant_id)
SELECT r.id, r.id
FROM access_resource r
WHERE r.id = {{id:uuid}}
UNION ALL
SELECT c.ancestor_id, r.id
FROM access_resource r
JOIN access_resource_closure c ON c.descendant_id = r.parent_id
WHERE r.id = {{id:uuid}}
