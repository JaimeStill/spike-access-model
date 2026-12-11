DELETE FROM access_role_capability
WHERE capability = 'spike.document.share';

DELETE FROM access_capability
WHERE name = 'spike.document.share';
