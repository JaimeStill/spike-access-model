--| tier: standard
-- Counts the labels with a name, in any set: one or none.
SELECT count(*) FROM access_label WHERE name = {{name}}
