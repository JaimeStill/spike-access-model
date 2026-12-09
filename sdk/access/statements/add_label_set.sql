--| tier: native
--| native: postgres — ON CONFLICT DO NOTHING. Ports: MERGE (SQL Server, Oracle), INSERT IGNORE (MySQL).
-- Adds a label set, or leaves a set of the same name as it is, with the
-- mode it has.
INSERT INTO access_label_set (name, mode)
VALUES ({{name}}, {{mode}})
ON CONFLICT (name) DO NOTHING
