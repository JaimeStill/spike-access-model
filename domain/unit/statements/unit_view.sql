--| tier: standard
--| key: id
--| field: id uuid not null
--| field: parent_id uuid
--| field: name text not null
--| field: version bigint not null
--| field: created_at timestamp with time zone not null
--| field: updated_at timestamp with time zone not null
-- The read model: the units the caller may read. A sort on any field but
-- parent_id, the one nullable field, continues by cursor; a sort on
-- parent_id pages by number alone.
SELECT id, parent_id, name, version, created_at, updated_at
FROM unit
WHERE id IN ({{> access.scope}})
