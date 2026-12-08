--| tier: standard
-- The guard's check: the document's current version, or no row.
SELECT version FROM document WHERE id = {{id}}
