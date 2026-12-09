-- Each group's direct members. access_fk_membership_group refuses a
-- container that is not a group. The primary key reads a group's members,
-- and access_ix_membership_member reads a member's groups.
CREATE TABLE access_membership (
  group_id uuid NOT NULL,
  member_id uuid NOT NULL,
  group_kind text GENERATED ALWAYS AS ('group') STORED,
  CONSTRAINT access_pk_membership PRIMARY KEY (group_id, member_id),
  CONSTRAINT access_fk_membership_group FOREIGN KEY (group_id, group_kind) REFERENCES access_subject (id, kind),
  CONSTRAINT access_fk_membership_member FOREIGN KEY (member_id) REFERENCES access_subject (id)
);

CREATE INDEX access_ix_membership_member ON access_membership (member_id, group_id);
