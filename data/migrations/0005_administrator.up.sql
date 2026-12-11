-- Adds the management capability, which the service names to sdk/access's
-- Manager, and the role administrator, which holds it alone, so an
-- administrator manages access without reading or changing a unit or a
-- document.
INSERT INTO access_capability (name)
VALUES ('spike.access.manage');

INSERT INTO access_role (name)
VALUES ('administrator');

INSERT INTO access_role_capability (role, capability)
VALUES ('administrator', 'spike.access.manage');
