--| tier: standard
-- Takes a label off a document, when the caller may label the document;
-- otherwise, or when the document does not include the label, it changes
-- nothing.
DELETE FROM access_resource_label
WHERE label = {{label}}
  AND resource_id IN (
    SELECT d.id
    FROM document d
    WHERE d.id = {{id}} AND d.id IN ({{> access.scope}})
  )
