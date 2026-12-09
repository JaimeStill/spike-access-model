--| tier: native
--| native: postgres — ON CONFLICT DO NOTHING. Ports: MERGE (SQL Server, Oracle), INSERT IGNORE (MySQL).
-- Adds a label to a set, or leaves a label of the same name as it is, in
-- the set it is in.
INSERT INTO access_label (name, set_name)
VALUES ({{name}}, {{set_name}})
ON CONFLICT (name) DO NOTHING
