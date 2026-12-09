-- The people and machines that hold grants.
CREATE TABLE access_subject (
  id uuid NOT NULL,
  kind text NOT NULL,
  CONSTRAINT access_pk_subject PRIMARY KEY (id),
  CONSTRAINT access_cc_subject_kind CHECK (kind IN ('human', 'machine'))
);
