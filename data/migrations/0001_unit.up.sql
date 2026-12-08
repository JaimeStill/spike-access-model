CREATE TABLE unit (
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  parent_id uuid REFERENCES unit (id),
  name text NOT NULL,
  version bigint NOT NULL DEFAULT 1,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT uq_unit_parent_name UNIQUE NULLS NOT DISTINCT (parent_id, name),
  CONSTRAINT cc_unit_name CHECK (char_length(name) BETWEEN 1 AND 200),
  CONSTRAINT cc_unit_parent_not_self CHECK (parent_id <> id)
);
