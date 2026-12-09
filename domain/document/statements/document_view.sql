--| tier: standard
--| key: id
--| field: id uuid not null
--| field: unit_id uuid not null
--| field: title text not null
--| field: version bigint not null
--| field: created_at timestamp with time zone not null
--| field: updated_at timestamp with time zone not null
-- The read model: the documents the caller may read. A sort on any field
-- continues by cursor.
SELECT id, unit_id, title, version, created_at, updated_at
FROM document
WHERE id IN ({{> access.scope}})
