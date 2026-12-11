--| tier: standard
-- The document as the command that changed it stored it, read in that
-- command's transaction for its event: the stored fields alone, without
-- the read model's timestamps, or no row when the document does not exist
-- or the caller may not run the command.
SELECT id, unit_id, title, version
FROM document
WHERE id = {{id}} AND id IN ({{> access.scope}})
