-- Adds the capability that shares a document, which the service names to
-- sdk/access's Manager: editor and operator hold it, and no other role, so
-- an editor shares without changing a document's labels.
INSERT INTO access_capability (name)
VALUES ('spike.document.share');

INSERT INTO access_role_capability (role, capability)
VALUES
  ('editor', 'spike.document.share'),
  ('operator', 'spike.document.share');
