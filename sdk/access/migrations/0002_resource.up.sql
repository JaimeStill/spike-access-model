-- What grants apply to, each resource with its optional parent, and the
-- containers' ancestors. access_fk_resource_parent refuses a parent that is
-- not a container. access_uq_resource_parent is also the key a consumer's
-- table references with its own ID and parent, so the two parents agree.
-- The closure holds each container under itself and each of its ancestors;
-- a resource that is not a container has no row in it.
CREATE TABLE access_resource (
  id uuid NOT NULL,
  parent_id uuid,
  container boolean NOT NULL,
  parent_container boolean GENERATED ALWAYS AS (true) STORED,
  CONSTRAINT access_pk_resource PRIMARY KEY (id),
  CONSTRAINT access_uq_resource_parent UNIQUE (parent_id, id),
  CONSTRAINT access_uq_resource_container UNIQUE (id, container),
  CONSTRAINT access_fk_resource_parent FOREIGN KEY (parent_id, parent_container) REFERENCES access_resource (id, container),
  CONSTRAINT access_cc_resource_parent_not_self CHECK (parent_id <> id)
);

CREATE TABLE access_resource_closure (
  ancestor_id uuid NOT NULL,
  descendant_id uuid NOT NULL,
  CONSTRAINT access_pk_resource_closure PRIMARY KEY (ancestor_id, descendant_id),
  CONSTRAINT access_fk_resource_closure_ancestor FOREIGN KEY (ancestor_id) REFERENCES access_resource (id),
  CONSTRAINT access_fk_resource_closure_descendant FOREIGN KEY (descendant_id) REFERENCES access_resource (id)
);

CREATE INDEX access_ix_resource_closure_descendant ON access_resource_closure (descendant_id, ancestor_id);
