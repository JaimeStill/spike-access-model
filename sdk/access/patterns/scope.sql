--| tier: standard
-- The IDs of the resources on which the subject access_subject holds the
-- capability access_capability. holders is the subject and each group it
-- belongs to, directly or through groups nested at any depth, each once;
-- held is the resources their grants with the capability name. The three
-- branches are those resources, those whose parent is a granted container
-- or beneath one, and every resource under a service-wide grant. A
-- statement includes it as the subquery of id IN (...). A resource several
-- grants cover can repeat in it, so it is never joined to or counted
-- directly.
WITH RECURSIVE holders AS (
  SELECT s.id AS subject_id
  FROM access_subject s
  WHERE s.id = {{access_subject:uuid}}
  UNION
  SELECT m.group_id
  FROM holders hs
  JOIN access_membership m ON m.member_id = hs.subject_id
),
held AS (
  SELECT g.resource_id
  FROM holders hs
  JOIN access_grant g ON g.subject_id = hs.subject_id
  JOIN access_role_capability rc ON rc.role = g.role
  WHERE rc.capability = {{access_capability}}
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
