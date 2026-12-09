--| tier: standard
--| transaction: required
-- Restores to access_group_closure, after unlink_nesting, each pair of a
-- group that contains group_id and a group member_id contains that the
-- remaining memberships still form. Such a path leaves the groups that
-- contain group_id through one membership, whose container's own pairs and
-- whose member's own pairs unlink_nesting kept, so the pair is the kept
-- pairs joined across that membership; no path is counted.
INSERT INTO access_group_closure (ancestor_id, descendant_id)
SELECT DISTINCT a.ancestor_id, d.descendant_id
FROM access_group_closure a
JOIN access_membership m ON m.group_id = a.descendant_id
JOIN access_group_closure d ON d.ancestor_id = m.member_id
WHERE a.descendant_id IN (
    SELECT u.ancestor_id
    FROM access_group_closure u
    WHERE u.descendant_id = {{group_id:uuid}}
  )
  AND d.descendant_id IN (
    SELECT b.descendant_id
    FROM access_group_closure b
    WHERE b.ancestor_id = {{member_id:uuid}}
  )
  AND NOT EXISTS (
    SELECT 1
    FROM access_group_closure x
    WHERE x.ancestor_id = a.ancestor_id AND x.descendant_id = d.descendant_id
  )
