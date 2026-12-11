--| tier: standard
-- AddSubjectLabel's and RemoveSubjectLabel's check: whether the subject
-- exists, whether the label exists, and whether the subject already holds
-- it.
SELECT
  EXISTS (SELECT 1 FROM access_subject s WHERE s.id = {{subject_id:uuid}}) AS subject_known,
  EXISTS (SELECT 1 FROM access_label l WHERE l.name = {{label}}) AS label_known,
  EXISTS (
    SELECT 1
    FROM access_subject_label sl
    WHERE sl.subject_id = {{subject_id:uuid}} AND sl.label = {{label}}
  ) AS held
