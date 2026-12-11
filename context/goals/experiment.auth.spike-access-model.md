# goal · experiment.auth.spike-access-model

- **State:** building
- **Task:** sharing
- **Branch:** sharing

## Tasks

1. [x] foundation
2. [x] grants
3. [x] groups
4. [x] labels
5. [x] management
6. [x] events
7. [ ] sharing
8. [ ] dataset
9. [ ] measurement
10. [ ] spicedb
11. [ ] answer

## Task brief · experiment.auth.spike-access-model · sharing

**Problem**

Evidence item 6 asks whether share and revoke are authorized and take effect on the next read.
Today only an administrator grants on one document, through management routes that give any role.
The strategy defers a relationship store until sharing one object with a named individual outside
their unit is needed; the spike shows SQL handles it.

Access to resources (documents here) differs from access to a service's domain layers (which
queries and commands a subject may run; units here). Sharing reaches resources only; unit grants
stay with management. `answer` reports the distinction.

**Behaviors**

1. A new capability, `spike.document.share`, is held by `editor` and `operator` and by no other
   role. `editor` still doesn't hold `spike.document.label`.
2. A caller who holds `share` on a document can give a named subject (a person, a machine or a
   group) the role `reader` or `editor` on that document. The answer is 204. The grantee can read
   the document from its next request.
3. A caller who holds `share` on a document can revoke a `reader` or `editor` grant on that
   document, whoever made the grant. The answer is 204. From its next request the grantee no
   longer reaches the document through that grant. Access through a unit grant or a group grant
   stays in place.
4. A caller without `share` on the document gets 404 and nothing is written, whatever the role,
   subject or grant. That includes a caller who can read the document. A missing document gets
   the same 404, and so does an ID that names a unit.
5. A caller who may share and names a role other than `reader` or `editor` gets 403 on share and
   on revoke, and nothing is written. That includes a role that doesn't exist.
6. A caller who may share gets 409 for an unknown subject, for a grant the subject already holds
   on the document (share), and for a grant it doesn't hold there (revoke). Each check runs
   before anything is written, and none of them is a silent no-op.
7. Sharing reaches documents only. Unit grants, and grants of any other role, stay with the
   management routes, which don't change.
8. A share doesn't lift labels. A grantee who doesn't pass a document's label sets still can't
   reach the document after the share, in lists, totals, reads or commands.
9. A share to a subject outside the document's unit works. For example, Alice (`editor` on
   Engineering) shares Roadmap with Hana (`labeler` on Finance). That is the case the strategy
   names as the trigger for a relationship store.
10. A share emits one `spike.access.grant.added` event and a revoke emits one
    `spike.access.grant.removed`, each in the command's transaction. As on the management routes,
    the event's subject is the grantee, its data is the grant, and its `caller` extension is the
    sharer. A refused, invalid or conflicting command emits nothing.
11. sdk/access's Manager gains `Share` and `Revoke`. They work on any resource and are authorized
    by a share capability and a set of shareable roles, both of which the service passes in.
    sdk/access names no capability, role, unit or document. sdk/accessweb's boundary declares
    both, so `spicedb` replaces them with the other grant writes.
12. `warden document share add|remove <id> <subject> <role>` runs each route and prints one line
    on success, and refusals use warden's refusal output.

**Test seams**

- sdk/access's Manager `Share` and `Revoke`, run against a database. The tests check:
  - the order of the checks: refused, then a role outside the set, then the conflicts
  - that a refusal leaves the transaction usable
  - that both commands work on any resource
- The service's share routes, through the integration suite and warden. In each test the grantee
  has no other path to the document. Event tests match only on IDs the test created, in the
  shared stream `SPIKE`.

**Slices**

1. **Share and revoke in sdk/access.**
   - The Manager takes the share capability and the shareable roles from the service.
   - `Share` checks the capability on the resource through the scope and refuses with the existing
     refusal error. It then refuses a role outside the set with a new error of its own. Last, it
     reports `Store.AddGrant`'s conflicts.
   - `Revoke` makes the same checks in the same order, then reports `Store.RemoveGrant`'s
     conflicts.
   - sdk/accessweb's boundary declares both commands, and its package docs list them.
   - The service is wired to pass in `spike.document.share` and the roles `reader` and `editor`.
   - The tests use sdk/access's own fixtures.
   - Demo: the sdk/access tests pass, and the check passes.
2. **The document share routes.**
   - A service migration gives `spike.document.share` to `editor` and `operator`.
   - The document package serves `PUT` and `DELETE /api/documents/{id}/shares/{subject}/{role}`.
     Each route first confirms the ID is a document the caller may share, and answers 404 if not.
     Then it runs `Share` or `Revoke` and raises the grant event, in one transaction.
   - Status mapping: the refusal error gives 404, the new role error gives 403, and the conflicts
     give 409.
   - warden gains the share commands.
   - Integration tests cover behaviors 2 to 10:
     - a share, after which the grantee's next read succeeds
     - a revoke, after which the grantee's next read gets 404
     - 404 for a reader who isn't a sharer, for a unit ID, and for a missing document
     - 403 for `labeler`, `operator`, `administrator`, and an unknown role
     - each 409 case
     - the cross-unit share of Roadmap with Hana
     - Payroll shared with a grantee who lacks `hr` and `finance`, which stays hidden
     - a revoke that leaves a grantee's unit or group path in place
     - one event per share and per revoke, and none for a refused or conflicting command
   - warden's integration tests cover both commands.
   - Demo: warden shares Roadmap with Hana, Hana reads it, warden revokes the share, and Hana gets
     404.
3. **The evidence page.**
   - A sharing page under the docs, in the pattern of the existing evidence pages, with these
     sections: Result, the routes, "What a refused caller gets", "The tests that prove it", and
     "What warden shows".
   - Its Limits section says three things:
     - a document has no share list
     - a revoke leaves unit and group paths in place
     - nothing records who made a grant except the event's `caller`
   - The page states the difference between access to resources and access to a service's domain
     layers.
   - Evidence item 6 in the context README links to the page, and the capability map gains a
     **sharing** entry. This is the editor's work.
   - Demo: the check passes, including the context and reference lints.

**Out of scope**

- Sharing a unit, or any resource other than a document.
- A list of a document's grants for the people who may share it.
- A column recording where a grant came from or who made it.
- Giving any role other than `reader` or `editor` through sharing.
- New event kinds.
- Changes to the management routes.
- How the `spicedb` version implements share and revoke.

**Door**

Two-way. The service migration adds rows to a spike database that `mise run db:reset` rebuilds.
The new Manager methods and boundary entries live in unreleased spike packages. Nothing is tagged
or published.

## Progress

slices 0/3 committed · standards — · spec — · editor —

## Decisions

- setup: `sdk/access` owns the `access_resource` table, whose IDs units and documents reuse, and one grant table references it; rejected a grant table per domain, which ties sharing and labels to each domain's tables; departs from the `unit_grant` table in `auth-strategy.md` §3; `answer` reports it.
- setup: share and revoke need the `share` capability, and changing a document's labels needs the separate `label` capability, so a sharer can't remove the label that blocks a reader.
- setup: 1 million documents, also measured at 100,000, with no pass bar beforehand; the architect sets any limits from `measurement`'s results.
- foundation: `Dev-Subject` holds the subject's UUID; rejected a readable name, which needs a unique column and a lookup on every request, adding to the measured latency.
- foundation: renaming a document is the one guarded command; rejected moves and deletes, whose cycle checks and cleanup no evidence item asks for.
- grants: `sdk/access` stores each resource's parent and the ancestor closure, and publishes the whole predicate; departs from `auth-strategy.md` §2 and §5, where each service writes the containment test over its own hierarchy; `answer` reports it.
- grants: the scope predicate decides alone, so a caller with no grants gets empty lists and 404s; departs from `auth-strategy.md` §2, whose capability check answers 403 before the statement; rejected for its query on every request, so it stays untested, and `answer` says so.
- grants: a caller who can read a document but not run a command on it gets 404, and `sharing` follows it for share and revoke; rejected 403, which needs a second copy of the predicate under another parameter name.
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
- labels: every command validates before it writes, and adding a row that already exists fails validation with its own error, never a silent no-op; `sharing` follows it.
- labels: `labeler` and `operator` hold `spike.document.label`, and `editor`, which holds `spike.document.share`, doesn't, so an editor who shares can't remove a blocking label; `operator` holds both, and sharing gives it no way past a label it couldn't already remove; a labeler needn't hold a label to change it.
- labels: a labeler can add a label no caller holds and hide a document from every caller, the service-wide operator included, because labels block every capability and a labeler needn't hold a label; the held-label routes are the way back (`management` below); `answer` reports it.
- labels: in the `spicedb` version SpiceDB alone holds grants, memberships, and labels, written by the service's own management routes and never managed directly; only resource containment is written to both stores; it measures that write and lists and totals through LookupResources; rejected SpiceDB as a copy following events, which builds in the dual write; `answer` reports that access management stays per service either way.
- labels: access-change events keep one contract whichever store holds access data: the SQL engine emits them through go-messaging's outbox in the command's transaction, and the `spicedb` version emits the same events from a relay that follows SpiceDB's Watch API, so only committed changes emit and none is lost; rejected emitting from the route after a SpiceDB write, which loses the event on a crash between the two.
- management: `sdk/access` and `sdk/accessweb` are bound for separate repositories: `sdk/access` holds the reusable management infrastructure on the standard library and sqlate, and `sdk/accessweb` is a thin go-web-sdk layer importing no spike package; the topology has no category for a repository importing both an application SDK and an infrastructure library; `answer` reports the split to the intake.
- management: `sdk/accessweb` declares the boundary interface, covering every management command and list; `sdk/access`'s management type implements it, and `spicedb` implements it again with SpiceDB answering the lists.
- management: the SpiceDB implementation of the boundary uses the transaction `sdk/accessweb` opens for each command only for containment.
- management: a fixed service resource in `sdk/access`, checked through `access.scope`, decides service-wide authority for what isn't a resource, and can't take a grant or a label; `measurement` times the check with the root unit create.
- management: one management capability, named by the service and passed in (`spike.access.manage` here), held by the role `administrator` alone; `sdk/access` names no capability; `dataset` and `spicedb` model the role.
- management: a refused manager gets 404 on a grant route naming a resource and 403 on service-wide routes; conflicts get 409 only for a caller who may manage the target; lists refuse with an empty page; `sharing` follows the 404 rule.
- management: labels block the management capability as they block every capability, with no exception, so a service-wide administrator sees and changes the grants on a labeled resource only while it holds the resource's labels; the way back is the held-label routes, through which it gives itself or a labeler those labels; service-wide management is never blocked, because the service resource takes no label; rejected an override route; `answer` reports it.
- management: management removes grants, memberships, and held labels and deletes no subject, group, label set, or label; rejected deletes, for their cascades; removing an absent row is refused.
- management: subjects are created with a UUIDv7 the service generates, in all three kinds, so `spicedb` and warden create callers through the routes.
- events: `sharing`'s share and revoke each emit one event in their transaction, as every state-changing command does (coordinator `messaging.md`).
- events: listeners follow `GET /api/access-events`; rejected NATS over WebSocket, which makes clients NATS clients outside the service's authorization.
- events: only a service-wide manager may follow; `answer` reports that no per-caller feed of changes exists.
- events: the service exits at startup when NATS is unreachable, because go-messaging's broker fails its start; while it runs, the broker reports not ready and the relay catches up; the architect narrowed behavior 9 to a running service.
- events: the service mounts no admin reset, so the reset event is wired as go-database's `OnReset` hook and only unit-tested.
- events: the seed key `resource_labels` became `document_labels`, which the document package seeds after labels; `dataset`'s bulk load keeps that order and emits nothing for rows it loads without the seeder.
- events: a management event's data comes from the command's validated input, which equals the stored row; rejected reading each row back, which adds a query to every command `measurement` times.
- events: every integration service shares the JetStream stream `SPIKE`, so an event test matches on IDs it created; `sharing`'s tests follow it.
- sharing: sharing reaches resources (documents), never a service's domain layers (units): unit grants stay with management; `answer` reports the distinction.
- sharing: share and revoke are generic sdk/access Manager commands, given the share capability and shareable roles by the service and declared in sdk/accessweb's boundary, so `spicedb` replaces them; rejected document-package statements, which `spicedb` would swap separately.
- sharing: `editor` and `operator` hold share, keeping the ladder.
- sharing: a sharer gives only `reader` or `editor`, a fixed set; rejected any role within the sharer's capabilities, which runs the scope once per capability.
- sharing: a role outside the shareable set, unknown roles included, gets 403 from a caller who may share; rejected 409, a conflict no change of state resolves.
- sharing: revoke removes any shareable-role grant on the document, whoever made it; rejected an origin column on `access_grant`.
- sharing: share and revoke emit the grant events; rejected share-specific kinds, which a relay following SpiceDB's Watch API can't tell apart.
- sharing: sharers get no share list.

## Pending edits
