--| tier: standard
-- Replaces a document's title and advances its version, when the document
-- is at the version the caller read and the caller may rename it.
UPDATE document
SET title = {{title}}, {{> sql.guard_set}}
WHERE {{> sql.guard_where}} AND id IN ({{> access.scope}})
