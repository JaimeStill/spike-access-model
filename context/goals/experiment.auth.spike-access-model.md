# goal · experiment.auth.spike-access-model

- **State:** idle
- **Task:** none
- **Branch:** none

## Tasks

1. [x] foundation
2. [x] grants
3. [x] groups
4. [x] labels
5. [x] management
6. [x] events
7. [x] sharing
8. [x] dataset
9. [ ] measurement
10. [ ] spicedb
11. [ ] answer

## Task brief · dataset

**Problem**

The predicate is proven only on a handful of rows. `measurement` and `spicedb` need the same
realistic data at 100,000 and 1 million documents, and the evidence needs every list page and total
checked against answers that SQL didn't produce.

**Behaviors**

*The data*

1. A fixed seed always generates the same rows. Tests pin the output, and no generated data is
   committed.
2. The sizes hold:

   | | 100,000 | 1 million |
   |---|---|---|
   | Organizations (root units) | 4 | 10 |
   | Documents in the largest | 50,000 | 500,000 |
   | Units, up to six deep, unevenly filled | 1,000 | 10,000 |
   | People and machines | 5,000 | 50,000 |
   | Groups | 700 | 7,000 |
   | Documents with grants of their own | 20,000 | 200,000 |
   | Grants on single documents | 60,000 | 600,000 |
   | Labeled documents | 10,000 | 100,000 |

3. Shared documents have one to five holders, people or groups, in equal numbers of documents for
   each count. Each holder is a `reader` or an `editor`. Every single-document grant, the named
   readers' included, counts in the totals above.
4. The largest nesting has 500 groups, five levels deep, with at least one group reached by two
   paths. Both sizes contain it, and no cycle exists. Five more groups form a separate chain for
   `measurement` to nest it under.
5. Two label sets are `all` and two are `any`, with five labels each, the same at both sizes. Of the
   labeled documents, 40% carry `all` labels only, 40% `any` only, and 20% both.
6. The larger dataset contains every row of the smaller, unchanged. No added row refers to an
   original subject or resource, except one grant (behavior 7, largest organization).
7. These 16 readers exist at both sizes. Background sharing, grants, and memberships never pick them
   or the groups made for them. They hold no labels unless stated.
   - No grants
   - One shared document, which is unlabeled
   - Heavy recipient: 10,000 single-document grants and nothing else
   - Small unit: under 200 documents
   - Large unit: about 10,000 documents beneath it
   - Largest organization: at 1 million, it also gets a grant on the new largest one
   - Overlapping grants: an organization, a unit in it, and a document in that unit
   - A machine with a grant on a unit
   - A member of one group that isn't nested
   - A member of a deepest group in the 500-group nesting, whose top group holds a label
   - A member of 100 groups that aren't nested, each with a unit grant
   - Two readers with the same unit grant, one holding the labels its documents need and one not
   - Service-wide `reader` with no labels
   - Service-wide `operator` with every label
   - Service-wide `administrator`, who reads no unit or document
8. IDs are UUIDv7-shaped and follow creation time. Names and titles use only lowercase letters and
   digits, and some titles repeat.

*The expected results*

9. A Go evaluator computes each reader's rows, order, pages, and totals from base facts: parents,
   memberships, grants, roles, and labels. It is written from the project's documentation. It uses no
   SQL, no closure rows, and no `sdk/access` logic, and its role table is its own.
10. The evaluator reproduces the hand-written `demo` answers before it judges generated data. At both
    full sizes, totals known by arithmetic also hold: the service-wide `operator` reads 100,000 and
    1,000,000 documents, and the service-wide `reader` 90,000 and 900,000.

*The load*

11. `sdk/access`'s functions add groups, nestings, units' resources, label sets, and labels, so
    production code writes both closures. A bulk copy adds the large flat tables. Constraints stay
    on, no event is emitted, and the load ends with `VACUUM ANALYZE`.
12. One command loads a size into its own database on the development PostgreSQL, `dataset_100k` or
    `dataset_1m`. A rerun replaces that database and touches no other. An interrupted load is never
    taken for a complete one.

*The proof*

13. `mise run integration` proves a 2,000-document dataset of the same shape, scaled down: 200 grants
    for the heavy recipient, a nesting of 50 groups, and 10 groups for the many-groups reader.
    - Every table equals the same data added without the bulk copy.
    - In both group forms, every reader's unit and document lists match on every page, by number and
      by cursor, at the service's 100-row limit.
    - Sorts cover each kind of field, both directions, mixed directions, repeated titles, and a null
      parent, which pages by number only. Filters cover a document's unit and a title pattern.
14. A separate task proves both full sizes against the standing databases, for all 16 readers in both
    forms. Documents sort by `id` and by descending title; units by `id` and by name.
    - The whole list is walked by cursor in 10,000-row pages, with the limit raised by configuration.
    - The first, middle, and last 100-row pages are checked by number, and the middle and last also
      by the previous page's cursor.
    - Readers whose reach is fixed get identical lists at both sizes.
15. The full-size task raises the service's write timeout and its own client timeout to ten minutes.
    It reports each page's time and fails none for being slow. If a page exceeds ten minutes, BUILD
    escalates with the reader, form, and time. The predicate, indexes, and planner settings stay as
    they are. The database container's memory limits may be raised if a query fails on one.
16. Both databases stay after the task, migrated, analyzed, and free of `demo` rows. The README shows
    how to load them, how to serve one without the `demo` seed, and that `mise run db:reset` deletes
    them.
17. An evidence page reports item 7, including that 100-row pages were only sampled at the full
    sizes, with load times and database sizes.

**Test seams**
- The service's HTTP API, for every list comparison.
- The generator's and evaluator's exported API, without a database.
- The loaded tables, for the comparison in behavior 13.

**Slices**
1. Generator: the 2,000-document dataset and a grown version that contains it, with counts,
   references, no cycles, and reproducibility tested.
2. Evaluator: the `demo` answers, then expected pages for the 2,000-document dataset.
3. Loader and small proof: behavior 13 passes inside `mise run integration`.
4. Standing databases: both sizes load by command, and the README says how to serve them.
5. Full-size proof: its task passes at both sizes, and the evidence page reports it.

**Out of scope**
- `measurement`: latency by kind of reader, query plans, timed membership changes, the choice of group
  form, and any tuning or limit.
- `spicedb`: loading SpiceDB and comparing decisions. This task only keeps the generator reusable.
- Single reads and commands at the full sizes.
- New routes, `warden` commands, schema changes, or changes to the `demo` seed.

**Door**

Two-way. The data is regenerated from its seed, and nothing is released.

## Decisions

- setup: `sdk/access` owns the `access_resource` table, whose IDs units and documents reuse, and one grant table references it; rejected a grant table per domain, which ties sharing and labels to each domain's tables; departs from the `unit_grant` table in `auth-strategy.md` §3; `answer` reports it.
- setup: 1 million documents, also measured at 100,000, with no pass bar beforehand; the architect sets any limits from `measurement`'s results.
- foundation: `Dev-Subject` holds the subject's UUID; rejected a readable name, which needs a unique column and a lookup on every request, adding to the measured latency.
- foundation: renaming a document is the one guarded command; rejected moves and deletes, whose cycle checks and cleanup no evidence item asks for.
- grants: `sdk/access` stores each resource's parent and the ancestor closure, and publishes the whole predicate; departs from `auth-strategy.md` §2 and §5, where each service writes the containment test over its own hierarchy; `answer` reports it.
- grants: the scope predicate decides alone, so a caller with no grants gets empty lists and 404s; departs from `auth-strategy.md` §2, whose capability check answers 403 before the statement; rejected for its query on every request, so it stays untested, and `answer` says so.
- grants: a caller who can read a document but not run a command on it gets 404; rejected 403, which needs a second copy of the predicate under another parameter name.
- grants: a create outside the caller's scope gets the missing unit's 409, and only a root unit's create gets 403, from the same predicate with no parent; `auth-strategy.md` §2 gives no outcome for a create; `answer` reports it.
- grants: a caller ID with no subject row is a caller with no grants; rejected a per-request lookup and the 403 `auth-strategy.md` §3 gives an unlinked subject; `answer` reports it.
- grants: sqlate includes take no arguments, so the published predicate can't depend on a table alias, as the sample in the coordinator's `docs/auth-strategy.md` §2 does; `answer` reports it for go-auth.
- grants: the predicate is three `UNION ALL` branches, fastest for narrow readers in single runs at 200,000 resources (0.1 to 0.5 ms a list) and slowest service-wide (about 330 ms); rejected one `OR` (about 130 ms service-wide, 40 ms narrow), distinct `UNION` (about 150 ms, 25 to 29 ms), and a correlated `EXISTS` (over 60 s at 10,000 direct grants); `measurement` looks at the service-wide list first.
- grants: the seeder looks each row up in `sdk/access`'s tables before adding it, because `AddSubject` and `AddResource` refuse an existing ID through a constraint, which aborts the transaction; `answer` may report it for go-auth.
- grants: the check proves that each statement over a domain table includes the predicate, not that the predicate decides, so `WHERE 1=1 OR id IN (...)` passes; it treats any table or CTE not named `access_*` as a domain table, and exempts a statement containing `ON CONFLICT (id) DO NOTHING`, for the seeds; it covers creates and the rename as well as read models, which the `sqlint` check `auth-strategy.md` §4 plans does not; `answer` may report it.
- groups: a group is a third subject kind, so the grant table's one subject column holds people, machines, and groups; rejected a group table, which needs a second nullable holder column wherever a group can hold; departs from `auth-strategy.md` §3's two kinds; `answer` reports it.
- groups: a membership that would form a cycle is refused, because SpiceDB doesn't support cycles; `spicedb` relies on the data having none.
- groups: the group closure lists only groups within groups, and reads join the caller's direct memberships to it; rejected listing every person and machine under each group, which simplifies reads but makes nesting a large group write a row per member; `measurement` times this design.
- groups: a startup setting selects the recursive or the closure form, both published under `access.scope` with the same parameters, defaulting to recursive until `measurement` reports; rejected running the second form only in `sdk/access`'s tests.
- groups: every membership change maintains the closure, in statements apart from the membership row, whichever form runs; rejected upkeep only under the closure form, where switching forms could restore removed access; `measurement` subtracts the upkeep from the recursive form's change cost.
- groups: each form checks cycles its own way, the recursive form by walking memberships and the closure form from the closure, so `measurement` doesn't charge the closure form for a recursive walk; rejected one shared recursive check.
- groups: a caller ID naming a group gets the group's grants, with no lookup of the caller's kind in the predicate; rejected refusing it, which adds a subject lookup to every statement, as the `grants` latency decisions rejected; go-auth's identity link must never resolve to a group, and `answer` reports it.
- labels: the label step sits inside `access.scope` after `held`, word for word in both forms, so it blocks every capability in every statement including the predicate; rejected a second pattern beside scope, which walks memberships twice; `measurement` times labels within the predicate.
- labels: a caller holds its own labels and those of every group containing it at any depth; `spicedb`'s schema follows the same rule.
- labels: a document's labels change through `PUT` and `DELETE /api/documents/{id}/labels/{label}`, with no version, under `spike.document.label`; a refused caller gets 404, and an unknown label, a label already included, or one not included gets 409 only for a caller who may label; rejected replacing the whole list under If-Match.
- labels: every command validates before it writes, and adding a row that already exists fails validation with its own error, never a silent no-op.
- labels: a labeler can add a label no caller holds and hide a document from every caller, the service-wide operator included, because labels block every capability and a labeler needn't hold a label; the held-label routes are the way back (`management` below); `answer` reports it.
- labels: in the `spicedb` version SpiceDB alone holds grants, memberships, and labels, written by the service's own management routes and never managed directly; only resource containment is written to both stores; it measures that write and lists and totals through LookupResources; rejected SpiceDB as a copy following events, which builds in the dual write; `answer` reports that access management stays per service either way.
- labels: access-change events keep one contract whichever store holds access data: the SQL engine emits them through go-messaging's outbox in the command's transaction, and the `spicedb` version emits the same events from a relay that follows SpiceDB's Watch API, so only committed changes emit and none is lost; rejected emitting from the route after a SpiceDB write, which loses the event on a crash between the two.
- management: `sdk/access` and `sdk/accessweb` are bound for separate repositories: `sdk/access` holds the reusable management infrastructure on the standard library and sqlate, and `sdk/accessweb` is a thin go-web-sdk layer importing no spike package; the topology has no category for a repository importing both an application SDK and an infrastructure library; `answer` reports the split to the intake.
- management: `sdk/accessweb` declares the boundary interface, covering every management command and list; `sdk/access`'s management type implements it, and `spicedb` implements it again with SpiceDB answering the lists.
- management: the SpiceDB implementation of the boundary uses the transaction `sdk/accessweb` opens for each command only for containment.
- management: a fixed service resource in `sdk/access`, checked through `access.scope`, decides service-wide authority for what isn't a resource, and can't take a grant or a label; `measurement` times the check with the root unit create.
- management: one management capability, named by the service and passed in (`spike.access.manage` here), held by the role `administrator` alone; `sdk/access` names no capability; `spicedb` models the role.
- management: a refused manager gets 404 on a grant route naming a resource and 403 on service-wide routes; conflicts get 409 only for a caller who may manage the target; lists refuse with an empty page.
- management: labels block the management capability as they block every capability, with no exception, so a service-wide administrator sees and changes the grants on a labeled resource only while it holds the resource's labels; the way back is the held-label routes, through which it gives itself or a labeler those labels; service-wide management is never blocked, because the service resource takes no label; rejected an override route; `answer` reports it.
- management: management removes grants, memberships, and held labels and deletes no subject, group, label set, or label; rejected deletes, for their cascades; removing an absent row is refused.
- management: subjects are created with a UUIDv7 the service generates, in all three kinds, so `spicedb` and warden create callers through the routes.
- events: listeners follow `GET /api/access-events`; rejected NATS over WebSocket, which makes clients NATS clients outside the service's authorization.
- events: only a service-wide manager may follow; `answer` reports that no per-caller feed of changes exists.
- events: the service exits at startup when NATS is unreachable, because go-messaging's broker fails its start; while it runs, the broker reports not ready and the relay catches up; the architect narrowed behavior 9 to a running service.
- events: the service mounts no admin reset, so the reset event is wired as go-database's `OnReset` hook and only unit-tested.
- events: a management event's data comes from the command's validated input, which equals the stored row; rejected reading each row back, which adds a query to every command `measurement` times.
- events: every integration service shares the JetStream stream `SPIKE`, so an event test matches on IDs it created.
- sharing: sharing reaches resources (documents), never a service's domain layers (units): unit grants stay with management; `answer` reports the distinction.
- sharing: share and revoke are generic sdk/access Manager commands, given the share capability and shareable roles by the service and declared in sdk/accessweb's boundary, so `spicedb` replaces them; rejected document-package statements, which `spicedb` would swap separately.
- sharing: share and revoke emit the grant events; rejected share-specific kinds, which a relay following SpiceDB's Watch API can't tell apart.
- sharing: rejected letting a sharer give any role within its own capabilities (one scope run per capability), 409 for a role outside the shareable set (403 instead), and an origin column on `access_grant`.
- dataset: the 1 million dataset contains the 100,000 one unchanged and adds organizations, so `measurement` compares fixed-reach readers directly; rejected denser units and separate datasets.
- dataset: one document in five has its own grants, three holders on average, one person holding 10,000, and one in ten is labeled; assumed, not measured, and `answer` says so.
- dataset: the 500-group nesting has one person in it, its named reader, and the separate chain of five groups, which `measurement` nests it under, holds no grant; so that change alters the closure and no one's access, unless `measurement` adds a grant.
- dataset: `measurement` and `spicedb` report by the 16 named readers; only the largest-organization and service-wide ones grow.
- dataset: `spicedb` loads from the Go generator and compares with the Go evaluator, never with rows read from PostgreSQL.
- dataset: none of the 16 readers tells an `all` set from an `any` set, so both proofs also list as a background person who holds part of an `all` set, chosen by that property in `integration/listing_test.go`; `spicedb`'s comparison needs the same reader.
- dataset: in two full proof runs the closure form took longer than the recursive one at 1 million documents (48 and 53 minutes against 30) and less at 100,000 (54 and 48 seconds against 84 and 86), in single readings on a busy machine; `measurement` looks at the closure form's plan for the service-wide and largest-organization readers.
- dataset: sqlate issues no cursor for a sort that mixes directions, so such lists page by number only.

## Pending edits

- coordinator · roadmap/experiment.auth.spike-access-model.toml: add a task before `answer`, `review`: a comprehensive review, with the architect, of the access model's ontology and every feature of the capability, layer by layer, so that behavior and terminology are right before the answer; append it to `order` between `spicedb` and `answer`. Asked for by the architect at dataset's brief; a `plan` session lands it before `answer` starts.
