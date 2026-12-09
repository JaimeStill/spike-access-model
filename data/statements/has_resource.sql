--| tier: standard
-- Counts the resources with an ID: one or none.
SELECT count(*) FROM access_resource WHERE id = {{id:uuid}}
