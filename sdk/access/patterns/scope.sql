--| tier: standard
-- The IDs of the resources on which the subject access_subject holds the
-- capability access_capability, in three branches: those its grants name,
-- those whose parent is a granted container or beneath one, and every
-- resource under a service-wide grant. A statement includes it as the
-- subquery of id IN (...). A resource several grants cover can repeat in
-- it, so it is never joined to or counted directly.
WITH held AS (
  SELECT g.resource_id
  FROM access_grant g
  JOIN access_role_capability rc ON rc.role = g.role
  WHERE g.subject_id = {{access_subject:uuid}} AND rc.capability = {{access_capability}}
)
SELECT h.resource_id
FROM held h
WHERE h.resource_id IS NOT NULL
UNION ALL
SELECT r.id
FROM held h
JOIN access_resource_closure c ON c.ancestor_id = h.resource_id
JOIN access_resource r ON r.parent_id = c.descendant_id
UNION ALL
SELECT r.id
FROM access_resource r
WHERE EXISTS (SELECT 1 FROM held h WHERE h.resource_id IS NULL)
