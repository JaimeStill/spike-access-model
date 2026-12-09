ALTER TABLE access_subject
  DROP CONSTRAINT access_uq_subject_kind,
  DROP CONSTRAINT access_cc_subject_kind,
  ADD CONSTRAINT access_cc_subject_kind CHECK (kind IN ('human', 'machine'));
