--| tier: standard
-- Adds a label to a set, when the set exists; otherwise it changes nothing.
INSERT INTO access_label (name, set_name)
SELECT {{name}}, s.name
FROM access_label_set s
WHERE s.name = {{set_name}}
