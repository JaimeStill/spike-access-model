--| tier: standard
--| transaction: required
-- Removes from access_group_closure every pair that removing the group
-- member_id from group_id may break: group_id or a group that contains it,
-- over member_id or a group it contains. relink_nesting follows it, under
-- the nesting lock, to restore the pairs another path still forms.
DELETE FROM access_group_closure
WHERE ancestor_id IN (
    SELECT a.ancestor_id
    FROM access_group_closure a
    WHERE a.descendant_id = {{group_id:uuid}}
  )
  AND descendant_id IN (
    SELECT d.descendant_id
    FROM access_group_closure d
    WHERE d.ancestor_id = {{member_id:uuid}}
  )
