-- Adds the capability that changes a document's labels, and the role
-- labeler, which reads units and documents and changes documents' labels;
-- operator gains the capability. labeler sits outside the ladder of the
-- other roles.
INSERT INTO access_capability (name)
VALUES ('spike.document.label');

INSERT INTO access_role (name)
VALUES ('labeler');

INSERT INTO access_role_capability (role, capability)
VALUES
  ('labeler', 'spike.unit.read'),
  ('labeler', 'spike.document.read'),
  ('labeler', 'spike.document.label'),
  ('operator', 'spike.document.label');
