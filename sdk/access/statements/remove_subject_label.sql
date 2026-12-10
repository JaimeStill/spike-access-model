--| tier: standard
-- Takes a label from a subject. RemoveSubjectLabel runs subject_label_state
-- before it.
DELETE FROM access_subject_label
WHERE subject_id = {{subject_id:uuid}} AND label = {{label}}
