--| tier: standard
-- The share commands' check that an ID names a document the caller may
-- share: the document's ID, or no row when no document has it or the
-- caller doesn't hold the share capability on it, so a unit's ID, a
-- missing document, and a refusal are one answer.
SELECT d.id
FROM document d
WHERE d.id = {{id}} AND d.id IN ({{> access.scope}})
