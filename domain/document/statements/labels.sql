--| tier: standard
-- The labels on a document the caller may read, each with its set and the
-- set's mode, by set and then name; no row when the document includes none,
-- does not exist, or the caller may not read it.
SELECT l.name, l.set_name AS set, ls.mode
FROM document d
JOIN access_resource_label rl ON rl.resource_id = d.id
JOIN access_label l ON l.name = rl.label
JOIN access_label_set ls ON ls.name = l.set_name
WHERE d.id = {{id}} AND d.id IN ({{> access.scope}})
ORDER BY l.set_name, l.name
