--| tier: standard
-- Counts the label sets with a name: one or none.
SELECT count(*) FROM access_label_set WHERE name = {{name}}
