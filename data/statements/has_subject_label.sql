--| tier: standard
-- Counts the holdings of a label by a subject: one or none.
SELECT count(*)
FROM access_subject_label
WHERE subject_id = {{subject_id:uuid}}
  AND label = {{label}}
