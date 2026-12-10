# goal · experiment.auth.spike-access-model

- **State:** building
- **Task:** management
- **Branch:** management

## Tasks

1. [x] foundation
2. [x] grants
3. [x] groups
4. [x] labels
5. [ ] management
6. [ ] events
7. [ ] sharing
8. [ ] dataset
9. [ ] measurement
10. [ ] spicedb
11. [ ] answer

## Task brief · management

**Problem**

Subjects, groups, memberships, grants, label sets, labels and held labels come only from the seed and
`sdk/access`'s Go functions: no caller can manage access through the service, and a labeler can hide
a document from every caller with no route back. Evidence item 4 needs management routes the same
predicate authorizes; `spicedb` needs one boundary it can swap, and `events` one transaction to
write the outbox row into. The reusable infrastructure belongs in `sdk/access`, on the standard
library and sqlate; `sdk/accessweb` is a thin go-web-sdk layer over it that imports no spike
package, the two bound for separate repositories.

**Behaviors**

1. `sdk/access`'s add and remove commands validate before they write and leave the transaction
   usable on refusal: adding a grant or membership that exists, and removing a grant, membership, or
   held label that doesn't, is refused with its own error, never a silent no-op.
2. `sdk/access` adds a fixed service resource, published as a constant, and refuses it as a grant
   or label target.
3. A service-wide check tests the service resource against `access.scope` under the management
   capability, whose name the service supplies; this service's migration adds `spike.access.manage`
   and the role `administrator`, holding that capability alone, and the demo seed adds a
   service-wide administrator.
4. A grant on a resource is authorized when the caller manages that resource or an ancestor; a
   service-wide grant, and every subject, group, membership, label-set, label, and held-label
   command, needs service-wide management.
5. `sdk/access` reports a refused authorization as `ErrRefused`; `sdk/accessweb` answers it with 404
   on a grant route that names a resource and 403 on service-wide routes.
6. A conflict gets 409 only for a caller who may manage the target: a missing subject, role, group,
   label set, or label; a duplicate; an absent row; a membership in a non-group; a cycle.
7. `POST /subjects` creates a person, machine, or group with a UUIDv7 the service generates, and
   answers 201 with its identity.
8. `PUT` and `DELETE /subjects/{group}/members/{member}` change a membership, answering 204.
9. `PUT` and `DELETE /grants/{subject}/{role}` change a grant, answering 204; `?resource={id}` makes
   it a grant on that resource, and without it the grant is service-wide.
10. `POST /label-sets` and `POST /labels` create a label set or a label, answering 201.
11. `PUT` and `DELETE /subjects/{id}/labels/{label}` change a held label, answering 204.
12. Paged lists with totals and cursors, authorized by the management capability: subjects; grants,
    limited to resources the caller manages, plus service-wide grants for a service-wide manager;
    label sets; labels; a group's members; a subject's held labels. A caller without the capability
    gets an empty page.
13. The way back: when a document carries a label nobody holds, an administrator gives itself or a
    labeler that label, the document reads again, and a caller holding `spike.document.label` who
    passes the label removes it; the label step has no exception.
14. `sdk/accessweb` declares the boundary interface it consumes, covering every command and list,
    and `sdk/access`'s management type satisfies it, as a compile-time assertion proves.
15. `sdk/accessweb` takes a `sqlate.Beginner` and a function returning the caller's ID from a
    request, opens each command's transaction, and passes it to the boundary; the service mounts
    the group under `/api` behind its caller middleware.
16. `warden access subject|group|grant|label-set|label|held-label` has a command per route, printing
    the service's refusals as the other domains do.
17. After the upgrades, every counted page carries its total, an empty page past the last included.

**Test seams**

- `sdk/access`'s management type against PostgreSQL, in both group forms.
- `sdk/accessweb`'s route group over a fake boundary, for status mapping, paging translation, and
  the caller function.
- The running service through its API and `warden`, in the integration suite.

**Slices**

1. **Upgrade spike-access-model**: sqlate v0.9.0, sqlate/postgres v0.10.0, go-database v0.14.0,
   go-database/postgres v0.8.0, sqlint v0.5.1, go-web-sdk v0.22.0, go-cli-sdk v0.5.0 (warden),
   claude-plugins 0.27.0, golangci-lint 2.16.0; absorb the always-present total and the new
   `DecodeJSON` refusal detail. Done when the currency command exits 0 and the check passes.
2. **Validate-first refusals**: `sdk/access` refuses an existing grant or membership and an absent
   membership, and gains the grant and held-label removals refusing an absent row; the seeder keeps
   working.
3. **Authority and subjects**: in `sdk/access`, the service resource, the management capability by
   name, `ErrRefused`, and the management type's subject commands and lists; the service's
   capability, `administrator` role, and seed administrator; in `sdk/accessweb`, the boundary
   interface, the transaction, the caller function, the error mapping, the paging translation, and
   the subject routes; the mount; `warden access subject` and `group`; integration tests.
4. **Memberships**: the member routes, members list, and warden commands, refusing cycles and
   non-groups, in both forms.
5. **Grants**: the grant routes and list, with warden commands; integration covers a unit manager
   granting beneath its unit, the 404 outside it, the 403 for a service-wide grant, and the 409s
   for a manager.
6. **Label sets, labels, and held labels**: their routes, lists, and warden commands.
7. **The way back**: the integration test that hides a document from every caller and restores it
   through held-label and document-label routes; the README's caller table and walkthrough, and
   evidence item 4's page under `docs/`.

**Out of scope**

Emitting events (`events`); deleting or renaming subjects, groups, label sets, or labels; a route
overriding a resource's labels; managing roles and capabilities, which stay migrations; identity
links (spike-identity); the SpiceDB implementation of the boundary (`spicedb`); sharing (`sharing`);
splitting `sdk/access` and `sdk/accessweb` into repositories.

**Door**

Two-way. No release; the new migrations have down migrations, and the spike's database resets.

## Progress

slices 7/7 committed · standards — · spec — · editor —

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
- grants: the seeder looks up subjects, resources, and grants in `sdk/access`'s tables itself, because `AddSubject` and `AddResource` refuse an existing ID, which aborts the transaction, and `AddGrant` doesn't say whether it added a row; `answer` may report it for go-auth.
- grants: the check proves that each statement over a domain table includes the predicate, not that the predicate decides, so `WHERE 1=1 OR id IN (...)` passes; it treats any table or CTE not named `access_*` as a domain table, and exempts a statement containing `ON CONFLICT (id) DO NOTHING`, for the seeds; it covers creates and the rename as well as read models, which the `sqlint` check `auth-strategy.md` §4 plans does not; `answer` may report it.
- grants: the database doesn't refuse a root unit whose resource has a parent, so if `dataset` inserts rows without the service's create, it must keep the two parents equal itself.
- grants: an empty page past the first has no total, by sqlate's rule, and `dataset`'s expected totals must allow for it.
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
- labels: every command validates before it writes, and adding a row that already exists fails validation with its own error, never a silent no-op; `management` and `sharing` follow it.
- labels: `AddGrant` and `AddMembership` still leave an existing row as it is with no error, so the seeder checks each grant and membership first (`data/statements/has_*.sql`); both owe the validate-first refusal, which `management` adds when its routes expose them.
- labels: `labeler` and `operator` hold `spike.document.label`, and `editor` and the roles `sharing` gives `share` don't, so a sharer can't remove a blocking label; a labeler needn't hold a label to change it.
- labels: a labeler can add a label no caller holds and hide a document from every caller, the service-wide operator included, and no route undoes it (labels block every capability, and a labeler needn't hold a label); `management` must give an administrator a way back, such as granting itself the label through its held-label routes; `answer` reports it.
- labels: label sets, labels, and held labels come from the seed and sdk/access's Go functions until `management` adds their routes; the document-label routes emit nothing until `events`.
- labels: `management` is its own task after `labels`: a package beside sdk/access imports go-web-sdk and publishes a route group any service mounts for subjects, groups, memberships, grants, and labels; sdk/access keeps to the standard library and sqlate; the same predicate authorizes it, on the resource or an ancestor, or service-wide for what isn't a resource; rejected each service writing its own routes, and an unauthorized `/admin` mount.
- labels: `events` is its own task after `management` and before `sharing`: the management route group and the service's access-changing routes emit one event per command through go-messaging's outbox in the command's transaction, for listening clients; sdk/access emits nothing; meets `auth-strategy.md` §9.
- labels: in the `spicedb` version SpiceDB alone holds grants, memberships, and labels, written by the service's own management routes and never managed directly; only resource containment is written to both stores; it measures that write and lists and totals through LookupResources; rejected SpiceDB as a copy following events, which builds in the dual write; `answer` reports that access management stays per service either way.
- labels: access-change events keep one contract whichever store holds access data: the SQL engine emits them through go-messaging's outbox in the command's transaction, and the `spicedb` version emits the same events from a relay that follows SpiceDB's Watch API, so only committed changes emit and none is lost; rejected emitting from the route after a SpiceDB write, which loses the event on a crash between the two; `management` keeps its writes behind one boundary that `spicedb` can swap.
- management: `sdk/access` and `sdk/accessweb` are bound for separate repositories: `sdk/access` holds the reusable management infrastructure on the standard library and sqlate, and `sdk/accessweb` is a thin go-web-sdk layer importing no spike package; the topology has no category for a repository importing both an application SDK and an infrastructure library; `answer` reports the split to the intake.
- management: `sdk/accessweb` declares the boundary interface, covering every management command and list; `sdk/access`'s management type implements it, and `spicedb` implements it again with SpiceDB answering the lists.
- management: `sdk/accessweb` opens each command's transaction and passes it to the boundary, so `events` writes the outbox row there; the SpiceDB implementation uses it only for containment.
- management: a fixed service resource in `sdk/access`, checked through `access.scope`, decides service-wide authority for what isn't a resource, and can't take a grant or a label; `measurement` times the check with the root unit create.
- management: one management capability, named by the service and passed in (`spike.access.manage` here), held by the role `administrator` alone; `sdk/access` names no capability; `dataset` and `spicedb` model the role.
- management: a refused manager gets 404 on a grant route naming a resource and 403 on service-wide routes; conflicts get 409 only for a caller who may manage the target; lists refuse with an empty page; `sharing` follows the 404 rule.
- management: the way back is the held-label routes; the label step has no exception; rejected an override route.
- management: management removes grants, memberships, and held labels and deletes no subject, group, label set, or label; rejected deletes, for their cascades; removing an absent row is refused.
- management: subjects are created with a UUIDv7 the service generates, in all three kinds, so `spicedb` and warden create callers through the routes.

## Pending edits
