-- Groups, a third kind of subject, and each subject's ID with its kind as
-- the key access_membership references, so that only a group can have
-- members.
ALTER TABLE access_subject
  DROP CONSTRAINT access_cc_subject_kind,
  ADD CONSTRAINT access_cc_subject_kind CHECK (kind IN ('human', 'machine', 'group')),
  ADD CONSTRAINT access_uq_subject_kind UNIQUE (id, kind);
