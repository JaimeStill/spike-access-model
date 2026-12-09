--| tier: standard
-- The IDs of the resources on which the subject access_subject holds the
-- capability access_capability and passes every label set on the resource.
-- holders is the subject and each group it belongs to, directly or through
-- groups nested at any depth, each once; held is the resources their
-- grants with the capability name, and worn is the labels they hold.
-- reached is three branches: those resources, those whose parent is a
-- granted container or beneath one, and every resource under a service-wide
-- grant. Of those, a resource passes unless one of its own labels is not
-- worn and that label's set is all, or is any with none of the resource's
-- labels from it worn; a resource with no labels passes, and a container's
-- labels block nothing beneath it. A statement includes it as the subquery
-- of id IN (...). A resource several grants cover can repeat in it, so it
-- is never joined to or counted directly.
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
),
worn AS (
  SELECT sl.label
  FROM holders hs
  JOIN access_subject_label sl ON sl.subject_id = hs.subject_id
),
reached AS (
  SELECT h.resource_id AS id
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
)
SELECT x.id
FROM reached x
WHERE NOT EXISTS (
  SELECT 1
  FROM access_resource_label rl
  JOIN access_label l ON l.name = rl.label
  JOIN access_label_set ls ON ls.name = l.set_name
  WHERE rl.resource_id = x.id
    AND NOT EXISTS (SELECT 1 FROM worn w WHERE w.label = rl.label)
    AND (
      ls.mode = 'all'
      OR NOT EXISTS (
        SELECT 1
        FROM access_resource_label ra
        JOIN access_label la ON la.name = ra.label
        JOIN worn w ON w.label = ra.label
        WHERE ra.resource_id = x.id AND la.set_name = l.set_name
      )
    )
)
