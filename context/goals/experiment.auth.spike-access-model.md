# goal · experiment.auth.spike-access-model

- **State:** idle
- **Task:** none
- **Branch:** none

## Tasks

1. [x] foundation
2. [x] grants
3. [x] groups
4. [x] labels
5. [ ] sharing
6. [ ] dataset
7. [ ] measurement
8. [ ] spicedb
9. [ ] answer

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

## Pending edits

- coordinator · roadmap/go-maintenance.toml: add `go-web-sdk` to the goal's `repos`, before `go-web-sdk-template`; add `decode-json-utf8` to `order`, before `template-upgrade-action-pins`; and add its task:

  ```toml
  [tasks.decode-json-utf8]
  name = "DecodeJSON refuses text that isn't valid Unicode"
  summary = '''
  go-web-sdk's `web.DecodeJSON` uses `encoding/json`, which replaces an invalid UTF-8 byte or a lone
  surrogate escape with U+FFFD and reports no error, so a service stores text the client didn't send.
  `DecodeJSON` refuses such a body with a 400 instead.
  '''
  repos = ["go-web-sdk"]
  ```

- coordinator · roadmap/experiment.auth.spike-access-model.toml: insert `"management"` and
  `"events"` in `order` after `"labels"`; add the tasks:

  ```toml
  [tasks.management]
  name = "Access management routes"
  summary = '''
  A package beside `sdk/access` that imports go-web-sdk and publishes a route group any service
  mounts, managing subjects, groups and memberships, grants, label sets and labels, and the labels
  subjects hold, each authorized by the same predicate, with `warden` commands for its routes, and
  a way back for an administrator when a label hides a document from every caller.
  '''

  [tasks.events]
  name = "Access-change events"
  summary = '''
  One event per access-changing command, emitted by the management route group and the service's
  access-changing routes through go-messaging's outbox in the command's transaction, with
  `sdk/access` emitting nothing, so listening clients follow access changes.
  '''
  ```

  and rewrite `[tasks.spicedb]`'s summary: "The same model in SpiceDB as the only store of grants,
  memberships, and labels, written through the service's management routes, with only resource
  containment written to both stores, and the same access-change events emitted from a relay that
  follows SpiceDB's Watch API: its decisions compared, and the cost of its containment writes,
  checks, lists, and totals measured."
  In the goal's summary, reword "carry document sharing" without "carry", to match the spike's
  question in `context/README.md`.
