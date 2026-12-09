DELETE FROM access_role_capability
WHERE capability = 'spike.document.label' OR role = 'labeler';

DELETE FROM access_capability
WHERE name = 'spike.document.label';

DELETE FROM access_role
WHERE name = 'labeler';
