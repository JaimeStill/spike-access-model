DELETE FROM access_role_capability
WHERE capability = 'spike.access.manage' OR role = 'administrator';

DELETE FROM access_capability
WHERE name = 'spike.access.manage';

DELETE FROM access_role
WHERE name = 'administrator';
