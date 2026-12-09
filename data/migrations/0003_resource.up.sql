-- Makes every unit and document a resource with the same ID and parent, and
-- adds the service's roles, each with the capabilities of the one before.
-- It registers no resource for a row that already exists: a database that
-- holds one is refused, with the commands that replace it.
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM unit) OR EXISTS (SELECT 1 FROM document) THEN
    RAISE EXCEPTION 'the database holds units or documents from before they were resources: delete its data with `mise run db:reset`, then start it with `mise run db:up`';
  END IF;
END
$$;

ALTER TABLE unit
  ADD CONSTRAINT fk_unit_resource FOREIGN KEY (id) REFERENCES access_resource (id),
  ADD CONSTRAINT fk_unit_resource_parent FOREIGN KEY (id, parent_id) REFERENCES access_resource (id, parent_id);

ALTER TABLE document
  ADD CONSTRAINT fk_document_resource_parent FOREIGN KEY (id, unit_id) REFERENCES access_resource (id, parent_id);

INSERT INTO access_role (name)
VALUES ('reader'), ('editor'), ('operator');

INSERT INTO access_capability (name)
VALUES
  ('spike.unit.read'),
  ('spike.unit.create'),
  ('spike.document.read'),
  ('spike.document.create'),
  ('spike.document.rename');

INSERT INTO access_role_capability (role, capability)
VALUES
  ('reader', 'spike.unit.read'),
  ('reader', 'spike.document.read'),
  ('editor', 'spike.unit.read'),
  ('editor', 'spike.document.read'),
  ('editor', 'spike.document.create'),
  ('editor', 'spike.document.rename'),
  ('operator', 'spike.unit.read'),
  ('operator', 'spike.document.read'),
  ('operator', 'spike.document.create'),
  ('operator', 'spike.document.rename'),
  ('operator', 'spike.unit.create');
