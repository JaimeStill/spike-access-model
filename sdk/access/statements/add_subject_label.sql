--| tier: native
--| native: postgres — ON CONFLICT DO NOTHING. Ports: MERGE (SQL Server, Oracle), INSERT IGNORE (MySQL).
-- Gives a subject a label, or leaves the label it holds as it is.
INSERT INTO access_subject_label (subject_id, label)
VALUES ({{subject_id:uuid}}, {{label}})
ON CONFLICT (subject_id, label) DO NOTHING
