-- The service resource, under the ID the package publishes as
-- ServiceResource: the resource that stands for the whole service. It has
-- no parent and contains nothing, and the package puts no grant and no
-- label on it, so only a service-wide grant reaches it, and a service-wide
-- check tests a subject's capability against it through the scope pattern.
INSERT INTO access_resource (id, parent_id, container)
VALUES ('00000000-0000-4000-8000-000000000001', NULL, false);
