--| tier: standard
-- The label commands' check: whether the label exists, or no row when the
-- document does not exist or the caller may not label it.
SELECT EXISTS (SELECT 1 FROM access_label l WHERE l.name = {{label}}) AS known
FROM document d
WHERE d.id = {{id}} AND d.id IN ({{> access.scope}})
