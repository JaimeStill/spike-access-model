-- Label sets, each marked all or any, the labels in each, the labels each
-- subject holds, and the labels on each resource. A label's name is unique
-- across sets. access_pk_resource_label reads a resource's labels, and
-- access_pk_subject_label a subject's.
CREATE TABLE access_label_set (
  name text NOT NULL,
  mode text NOT NULL,
  CONSTRAINT access_pk_label_set PRIMARY KEY (name),
  CONSTRAINT access_cc_label_set_mode CHECK (mode IN ('all', 'any'))
);

CREATE TABLE access_label (
  name text NOT NULL,
  set_name text NOT NULL,
  CONSTRAINT access_pk_label PRIMARY KEY (name),
  CONSTRAINT access_fk_label_set FOREIGN KEY (set_name) REFERENCES access_label_set (name)
);

CREATE TABLE access_subject_label (
  subject_id uuid NOT NULL,
  label text NOT NULL,
  CONSTRAINT access_pk_subject_label PRIMARY KEY (subject_id, label),
  CONSTRAINT access_fk_subject_label_subject FOREIGN KEY (subject_id) REFERENCES access_subject (id),
  CONSTRAINT access_fk_subject_label_label FOREIGN KEY (label) REFERENCES access_label (name)
);

CREATE TABLE access_resource_label (
  resource_id uuid NOT NULL,
  label text NOT NULL,
  CONSTRAINT access_pk_resource_label PRIMARY KEY (resource_id, label),
  CONSTRAINT access_fk_resource_label_resource FOREIGN KEY (resource_id) REFERENCES access_resource (id),
  CONSTRAINT access_fk_resource_label_label FOREIGN KEY (label) REFERENCES access_label (name)
);
