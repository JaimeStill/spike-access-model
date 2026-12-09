--| tier: standard
-- AddLabelSet's check: whether another set already has the name.
SELECT EXISTS (SELECT 1 FROM access_label_set s WHERE s.name = {{name}})
