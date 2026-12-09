DELETE FROM access_role_capability
WHERE role IN ('reader', 'editor', 'operator');

DELETE FROM access_capability
WHERE name IN (
  'spike.unit.read',
  'spike.unit.create',
  'spike.document.read',
  'spike.document.create',
  'spike.document.rename'
);

DELETE FROM access_role
WHERE name IN ('reader', 'editor', 'operator');

ALTER TABLE document
  DROP CONSTRAINT fk_document_resource_parent;

ALTER TABLE unit
  DROP CONSTRAINT fk_unit_resource_parent,
  DROP CONSTRAINT fk_unit_resource;
