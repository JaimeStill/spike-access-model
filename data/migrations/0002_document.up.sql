CREATE TABLE document (
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  unit_id uuid NOT NULL REFERENCES unit (id),
  title text NOT NULL,
  version bigint NOT NULL DEFAULT 1,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT cc_document_title CHECK (char_length(title) BETWEEN 1 AND 200)
);

CREATE INDEX ix_document_unit ON document (unit_id);
