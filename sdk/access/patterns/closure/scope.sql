--| tier: standard
-- The closure form of scope: the IDs of the resources on which the subject
-- access_subject holds the capability access_capability and passes every
-- label set on the resource. holders is the subject and each group it
-- belongs to, directly or through groups nested at any depth, each once:
-- the groups it is a direct member of, joined to access_group_closure,
-- which pairs each group with itself and with each group that contains it.
-- held, worn, reached, and the label step are the recursive form's, word
-- for word. A statement includes it as the subquery of id IN (...). A
-- resource several grants cover can repeat in it, so it is never joined to
-- or counted directly.
WITH holders AS (
  SELECT s.id AS subject_id
  FROM access_subject s
  WHERE s.id = {{access_subject:uuid}}
  UNION
  SELECT c.ancestor_id
  FROM access_membership m
  JOIN access_group_closure c ON c.descendant_id = m.group_id
  WHERE m.member_id = {{access_subject:uuid}}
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
