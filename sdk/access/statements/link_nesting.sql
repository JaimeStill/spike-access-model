--| tier: standard
--| transaction: required
-- Adds to access_group_closure the pairs that making the group member_id a
-- member of group_id forms: group_id and each group that contains it, over
-- member_id and each group it contains. A pair another path already formed
-- is left as it is. It follows add_membership under the nesting lock.
INSERT INTO access_group_closure (ancestor_id, descendant_id)
SELECT a.ancestor_id, d.descendant_id
FROM access_group_closure a
CROSS JOIN access_group_closure d
WHERE a.descendant_id = {{group_id:uuid}}
  AND d.ancestor_id = {{member_id:uuid}}
  AND NOT EXISTS (
    SELECT 1
    FROM access_group_closure x
    WHERE x.ancestor_id = a.ancestor_id AND x.descendant_id = d.descendant_id
  )
