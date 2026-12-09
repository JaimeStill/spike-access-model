-- One subject's role on one resource, or service-wide when resource_id is
-- null.
CREATE TABLE access_grant (
  subject_id uuid NOT NULL,
  role text NOT NULL,
  resource_id uuid,
  CONSTRAINT access_uq_grant UNIQUE NULLS NOT DISTINCT (subject_id, role, resource_id),
  CONSTRAINT access_fk_grant_subject FOREIGN KEY (subject_id) REFERENCES access_subject (id),
  CONSTRAINT access_fk_grant_role FOREIGN KEY (role) REFERENCES access_role (name),
  CONSTRAINT access_fk_grant_resource FOREIGN KEY (resource_id) REFERENCES access_resource (id)
);
