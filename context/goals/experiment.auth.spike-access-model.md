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
8. [ ] dataset
9. [ ] measurement
10. [ ] spicedb
11. [ ] answer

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
- grants: the database doesn't refuse a root unit whose resource has a parent, so if `dataset` inserts rows without the service's create, it must keep the two parents equal itself.
- groups: a group is a third subject kind, so the grant table's one subject column holds people, machines, and groups; rejected a group table, which needs a second nullable holder column wherever a group can hold; departs from `auth-strategy.md` §3's two kinds; `answer` reports it.
- groups: a membership that would form a cycle is refused, because SpiceDB doesn't support cycles; `spicedb` relies on the data having none.
- groups: the group closure lists only groups within groups, and reads join the caller's direct memberships to it; rejected listing every person and machine under each group, which simplifies reads but makes nesting a large group write a row per member; `measurement` times this design.
- groups: a startup setting selects the recursive or the closure form, both published under `access.scope` with the same parameters, defaulting to recursive until `measurement` reports; rejected running the second form only in `sdk/access`'s tests.
- groups: every membership change maintains the closure, in statements apart from the membership row, whichever form runs; rejected upkeep only under the closure form, where switching forms could restore removed access; `measurement` subtracts the upkeep from the recursive form's change cost.
- groups: each form checks cycles its own way, the recursive form by walking memberships and the closure form from the closure, so `measurement` doesn't charge the closure form for a recursive walk; rejected one shared recursive check.
- groups: a caller ID naming a group gets the group's grants, with no lookup of the caller's kind in the predicate; rejected refusing it, which adds a subject lookup to every statement, as the `grants` latency decisions rejected; go-auth's identity link must never resolve to a group, and `answer` reports it.
- groups: the group closure holds each group's pair with itself, which `AddSubject` writes for a group, and the closure form's cycle check and scope depend on it; if `dataset` bulk-loads groups or memberships without the Go functions, it must write each group's self pair and the closure rows itself.
- labels: the label step sits inside `access.scope` after `held`, word for word in both forms, so it blocks every capability in every statement including the predicate; rejected a second pattern beside scope, which walks memberships twice; `measurement` times labels within the predicate.
- labels: a caller holds its own labels and those of every group containing it at any depth; `dataset`'s expected results and `spicedb`'s schema follow the same rule.
- labels: a document's labels change through `PUT` and `DELETE /api/documents/{id}/labels/{label}`, with no version, under `spike.document.label`; a refused caller gets 404, and an unknown label, a label already included, or one not included gets 409 only for a caller who may label; rejected replacing the whole list under If-Match.
- labels: every command validates before it writes, and adding a row that already exists fails validation with its own error, never a silent no-op.
- labels: a labeler can add a label no caller holds and hide a document from every caller, the service-wide operator included, because labels block every capability and a labeler needn't hold a label; the held-label routes are the way back (`management` below); `answer` reports it.
- labels: in the `spicedb` version SpiceDB alone holds grants, memberships, and labels, written by the service's own management routes and never managed directly; only resource containment is written to both stores; it measures that write and lists and totals through LookupResources; rejected SpiceDB as a copy following events, which builds in the dual write; `answer` reports that access management stays per service either way.
- labels: access-change events keep one contract whichever store holds access data: the SQL engine emits them through go-messaging's outbox in the command's transaction, and the `spicedb` version emits the same events from a relay that follows SpiceDB's Watch API, so only committed changes emit and none is lost; rejected emitting from the route after a SpiceDB write, which loses the event on a crash between the two.
- management: `sdk/access` and `sdk/accessweb` are bound for separate repositories: `sdk/access` holds the reusable management infrastructure on the standard library and sqlate, and `sdk/accessweb` is a thin go-web-sdk layer importing no spike package; the topology has no category for a repository importing both an application SDK and an infrastructure library; `answer` reports the split to the intake.
- management: `sdk/accessweb` declares the boundary interface, covering every management command and list; `sdk/access`'s management type implements it, and `spicedb` implements it again with SpiceDB answering the lists.
- management: the SpiceDB implementation of the boundary uses the transaction `sdk/accessweb` opens for each command only for containment.
- management: a fixed service resource in `sdk/access`, checked through `access.scope`, decides service-wide authority for what isn't a resource, and can't take a grant or a label; `measurement` times the check with the root unit create.
- management: one management capability, named by the service and passed in (`spike.access.manage` here), held by the role `administrator` alone; `sdk/access` names no capability; `dataset` and `spicedb` model the role.
- management: a refused manager gets 404 on a grant route naming a resource and 403 on service-wide routes; conflicts get 409 only for a caller who may manage the target; lists refuse with an empty page.
- management: labels block the management capability as they block every capability, with no exception, so a service-wide administrator sees and changes the grants on a labeled resource only while it holds the resource's labels; the way back is the held-label routes, through which it gives itself or a labeler those labels; service-wide management is never blocked, because the service resource takes no label; rejected an override route; `answer` reports it.
- management: management removes grants, memberships, and held labels and deletes no subject, group, label set, or label; rejected deletes, for their cascades; removing an absent row is refused.
- management: subjects are created with a UUIDv7 the service generates, in all three kinds, so `spicedb` and warden create callers through the routes.
- events: listeners follow `GET /api/access-events`; rejected NATS over WebSocket, which makes clients NATS clients outside the service's authorization.
- events: only a service-wide manager may follow; `answer` reports that no per-caller feed of changes exists.
- events: the service exits at startup when NATS is unreachable, because go-messaging's broker fails its start; while it runs, the broker reports not ready and the relay catches up; the architect narrowed behavior 9 to a running service.
- events: the service mounts no admin reset, so the reset event is wired as go-database's `OnReset` hook and only unit-tested.
- events: the seed key `resource_labels` became `document_labels`, which the document package seeds after labels; `dataset`'s bulk load keeps that order and emits nothing for rows it loads without the seeder.
- events: a management event's data comes from the command's validated input, which equals the stored row; rejected reading each row back, which adds a query to every command `measurement` times.
- events: every integration service shares the JetStream stream `SPIKE`, so an event test matches on IDs it created.
- sharing: sharing reaches resources (documents), never a service's domain layers (units): unit grants stay with management; `answer` reports the distinction.
- sharing: share and revoke are generic sdk/access Manager commands, given the share capability and shareable roles by the service and declared in sdk/accessweb's boundary, so `spicedb` replaces them; rejected document-package statements, which `spicedb` would swap separately.
- sharing: share and revoke emit the grant events; rejected share-specific kinds, which a relay following SpiceDB's Watch API can't tell apart.
- sharing: rejected letting a sharer give any role within its own capabilities (one scope run per capability), 409 for a role outside the shareable set (403 instead), and an origin column on `access_grant`.

## Pending edits
