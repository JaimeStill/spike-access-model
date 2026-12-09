-- The roles and the capabilities each one carries. The consumer's own
-- migrations add the rows.
CREATE TABLE access_role (
  name text NOT NULL,
  CONSTRAINT access_pk_role PRIMARY KEY (name)
);

CREATE TABLE access_capability (
  name text NOT NULL,
  CONSTRAINT access_pk_capability PRIMARY KEY (name)
);

CREATE TABLE access_role_capability (
  role text NOT NULL,
  capability text NOT NULL,
  CONSTRAINT access_pk_role_capability PRIMARY KEY (role, capability),
  CONSTRAINT access_fk_role_capability_role FOREIGN KEY (role) REFERENCES access_role (name),
  CONSTRAINT access_fk_role_capability_capability FOREIGN KEY (capability) REFERENCES access_capability (name)
);
