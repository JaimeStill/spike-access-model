# spike-access-model

## Question

Can authorization evaluated as SQL in the service's own database support document sharing, with no
relationship store?

Grants apply to organization units, to single documents, and service-wide, and are held by people,
machines, and nested groups. Labels block a reader despite a grant. Lists are paged with correct
totals. A web service proves the access module, `sdk/access`, and the `warden` CLI runs against its
API. A small SpiceDB version on the same generated data is the comparison.

## The decision it changes

go-auth's grant schema and scope predicate, and whether per-document sharing still triggers a
relationship store. The goal it serves is `experiment.auth`'s intake in the standards-lab roadmap,
and the strategy it tests is `context/auth-strategy.md` in
[standards-lab/org](https://github.com/standards-lab/org), sections 2, 3, 9, and 10. Its sub-goal is
`experiment.auth.spike-access-model`, whose tasks the coordinator's roadmap lists.

A working spike is evidence, not a decision. experiment.auth's intake reads the answer and decides
what the workspace takes from it. Tokens, login, and group sync belong to spike-identity.

## The evidence

Each item's result gets its own page under `docs/`, linked here when it lands.

1. One predicate decides unit, document, and service-wide grants, for people and machines, on lists,
   totals, single reads, and commands: [One predicate decides](../docs/one-predicate.md).
2. Nested groups work through a recursive query and a closure table, compared on reads and on
   membership changes: [Nested groups](../docs/nested-groups.md). The cost comparison waits for the
   `measurement` task.
3. Labels block a reader despite any grant, in `all` and `any` sets:
   [Label sets](../docs/label-sets.md). The cost of the label step waits for the `measurement` task.
4. Subjects, groups, memberships, grants, and labels are managed through routes the same predicate
   authorizes: [Access management](../docs/access-management.md).
5. Every access change emits one event that listening clients follow:
   [Access-change events](../docs/access-events.md).
6. Share and revoke are authorized, and take effect on the next read:
   [Sharing](../docs/sharing.md).
7. Every page and total matches an expected result computed independently of the SQL:
   [Every list matches](../docs/expected-lists.md).
8. Latency and query plans are reported at 100,000 and 1 million documents, by kind of reader.
9. SpiceDB makes the same decisions on the same data, with the cost of its checks, lists, and totals.
10. The recommendation: go-auth's grant schema and scope predicate, and whether per-document
    sharing still triggers a relationship store.

## The answer

## Capability map

- **access** (built): [`sdk/access`](../sdk/access/), the subjects, resources, roles, grants, and
  the scope predicate, with its own migration set
- **groups** (built): nested groups that hold grants, in [`sdk/access`](../sdk/access/) and its
  predicate, in a recursive form and a closure form that the service's `access.form` setting
  chooses
- **labels** (built): label sets that block a reader despite a grant, in
  [`sdk/access`](../sdk/access/) and its predicate, and the service's document-label routes:
  [Label sets](../docs/label-sets.md)
- **management** (built): the management commands and lists in [`sdk/access`](../sdk/access/), and
  the route group that serves them, [`sdk/accessweb`](../sdk/accessweb/), for subjects, groups,
  memberships, grants, label sets, labels, and held labels:
  [Access management](../docs/access-management.md)
- **events** (built): one event per access-changing command, seed row, and reset, through
  go-messaging's outbox to a NATS JetStream stream, and the route in the
  [`events`](../events/) package through which a service-wide manager follows them:
  [Access-change events](../docs/access-events.md)
- **sharing** (built): share and revoke of `reader` and `editor` on one document, through the
  `Manager`'s `Share` and `Revoke` in [`sdk/access`](../sdk/access/) and the document package's
  share routes: [Sharing](../docs/sharing.md)
- **service** (built): the web service, [`cmd/server`](../cmd/server/), that keeps units and documents
  in PostgreSQL and authorizes every API route with the `sdk/access` predicate
- **warden** (built): the CLI with one command per route of the service's API, its own module at
  [`tools/warden`](../tools/warden/)
- **dataset** (built): the generated data at 100,000 and 1 million documents, in
  [`dataset`](../dataset/), with the evaluator that computes the expected lists without SQL, the
  loader, and the command behind `mise run db:load`, [`cmd/dataset`](../cmd/dataset/):
  [Every list matches](../docs/expected-lists.md)
- **measurement** (planned): latency and query plans by kind of reader
- **spicedb** (planned): the SpiceDB version, the only store of grants, memberships, and labels,
  loaded from the same generated data

## Prior art

`references.toml` lists the repositories this spike reads. go-web-service's organization domain and
`slab` are the models for the service and the CLI.
