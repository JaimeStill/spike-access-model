--| tier: standard
-- Adds a subject under the caller's ID.
INSERT INTO access_subject (id, kind)
VALUES ({{id:uuid}}, {{kind}})
