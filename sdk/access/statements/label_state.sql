--| tier: standard
-- AddLabel's check: whether the set exists and whether another label, in
-- any set, already has the name.
SELECT
  EXISTS (SELECT 1 FROM access_label_set s WHERE s.name = {{set_name}}) AS set_known,
  EXISTS (SELECT 1 FROM access_label l WHERE l.name = {{name}}) AS taken
