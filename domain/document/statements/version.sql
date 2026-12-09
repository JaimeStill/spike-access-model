--| tier: standard
-- The guard's check: the document's current version, or no row when there
-- is none or the caller may not rename it.
SELECT version FROM document
WHERE id = {{id}} AND id IN ({{> access.scope}})
