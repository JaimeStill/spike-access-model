-- Each group's pair with itself, and each pair of a group and a group it
-- contains at any depth, so that a group's containers, or its contents,
-- are one lookup. Both ends reference access_subject through generated
-- 'group' kinds, so it holds no person or machine. access_pk_group_closure
-- reads a group's contents, and access_ix_group_closure_descendant reads its
-- containers. The memberships already stored fill it as it is created.
CREATE TABLE access_group_closure (
  ancestor_id uuid NOT NULL,
  descendant_id uuid NOT NULL,
  ancestor_kind text GENERATED ALWAYS AS ('group') STORED,
  descendant_kind text GENERATED ALWAYS AS ('group') STORED,
  CONSTRAINT access_pk_group_closure PRIMARY KEY (ancestor_id, descendant_id),
  CONSTRAINT access_fk_group_closure_ancestor FOREIGN KEY (ancestor_id, ancestor_kind) REFERENCES access_subject (id, kind),
  CONSTRAINT access_fk_group_closure_descendant FOREIGN KEY (descendant_id, descendant_kind) REFERENCES access_subject (id, kind)
);

CREATE INDEX access_ix_group_closure_descendant ON access_group_closure (descendant_id, ancestor_id);

INSERT INTO access_group_closure (ancestor_id, descendant_id)
WITH RECURSIVE access_reach AS (
  SELECT s.id AS ancestor_id, s.id AS descendant_id
  FROM access_subject s
  WHERE s.kind = 'group'
  UNION
  SELECT m.group_id, r.descendant_id
  FROM access_reach r
  JOIN access_membership m ON m.member_id = r.ancestor_id
)
SELECT r.ancestor_id, r.descendant_id
FROM access_reach r;
