--| tier: standard
-- Counts the subjects with an ID: one or none.
SELECT count(*) FROM access_subject WHERE id = {{id:uuid}}
