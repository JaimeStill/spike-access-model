# goal · experiment.auth.spike-access-model

- **State:** building
- **Task:** labels
- **Branch:** labels

## Tasks

1. [x] foundation
2. [x] grants
3. [x] groups
4. [ ] labels
5. [ ] sharing
6. [ ] dataset
7. [ ] measurement
8. [ ] spicedb
9. [ ] answer

## Task brief · labels

**Problem**

Grants decide every read and command, but nothing yet blocks a reader a grant reaches. Evidence
item 3 needs labels that block a reader despite any grant, in `all` and `any` sets. The labels are
held by people, machines, and groups, and a document's labels change only under the `label`
capability, so a later sharer can't remove the label that blocks a reader.

**Behaviors**

*Labels in sdk/access*
1. A label set has a name and a mode, `all` or `any`, and each label belongs to one set. sdk/access's
   Go functions add a label set, add a label to a set, give a label to a person, machine, or group,
   and put a label on a resource. Each validates before it writes, and refuses, with its own error,
   a row that already exists, a missing set, label, subject, or resource, and a mode other than `all`
   or `any`.
2. A caller holds its own labels and those of every group containing it, at any depth. A caller ID
   naming a group holds that group's labels and those of the groups containing it.
3. A caller passes a resource when it passes every set present on it. It must hold all of the
   resource's labels from an `all` set, and at least one of its labels from an `any` set. A resource
   with no labels blocks no one.
4. The predicate selects only resources the caller passes, under every capability and through all
   three branches, service-wide grants included. A label applies only to its own resource, so a
   labeled container blocks nothing beneath it.
5. Both group forms give the same answers. Their text stays identical from `held` on, and both take
   the same two parameters.

*The service*
6. A blocked document is missing from the caller's lists and totals. A read or rename of it gets
   404, as an unknown ID does.
7. The service adds the capability `spike.document.label` and a role, `labeler`, which holds unit
   read, document read, and document label. `operator` gains document label. `reader` and `editor`
   don't.
8. `PUT /api/documents/{id}/labels/{label}` adds a label and `DELETE` removes it.
   - Each answers 204 when it changes the document's labels, and neither changes its version.
   - Adding a label the document already carries gets 409 "the document already carries the
     label", and removing one it doesn't carry gets 409 "the document does not carry the label".
   - A caller who can't label the document gets 404 for any label name. That covers no capability,
     being blocked by a label, and a document that doesn't exist.
   - An unknown label gets 409 with the detail "the label does not exist", but only for a caller who
     may label the document.
   - The change applies from the next read.
   - A labeler needn't hold the label. Adding a label it lacks hides the document from it.
9. `GET /api/documents/{id}/labels` lists the document's labels, each with its set and mode, sorted
   by set, then name. A caller who may read the document gets the list, and anyone else gets 404.
10. The label statements select through the document and include the predicate. The
    scope-inclusion check covers them and fails if one leaves the predicate out.
11. The `demo` data:
    - **Sets:** an `all` set, `compartment`, with `hr` and `finance`, and an `any` set, `region`,
      with `emea` and `amer`.
    - **Document labels:** Payroll carries `hr` and `finance`. Runbook carries `emea` and `amer`.
    - **Holders:** Finance staff holds `hr` and `finance`. Engineering staff holds `emea`. Alice and
      Carol hold `amer`. The Finance reporter holds `finance` alone.
    - **Hana:** a new person, a labeler on Finance, holding `hr` and `finance`.
    - **Outcomes for Payroll:** Carol's service-wide grant and Dave's Northwind grant don't reach it.
      The Finance reporter can't read it. Grace and Frank read it through nested groups.
    - **Outcomes for Runbook:** Dave's grants don't reach it. Alice, Carol, Frank, and the Backup
      agent read it.
    - The seed adds labels through the Go functions, and leaves existing rows as they are.
12. `warden document label add`, `remove`, and `list` send those requests. Changes print one line;
    the list prints the service's JSON.
13. Documentation:
    - Evidence item 3 gets its own page, linked from the evidence list. It shows the rule, the
      schema, the outcomes, the tests, warden runs against `demo`, and the limits.
    - The evidence list gains two items: subjects, groups, memberships, grants, and labels are
      managed through routes the same predicate authorizes; and every access change emits one event
      that listening clients follow.
    - The capability map marks labels built, and lists `management` and `events` as planned.
    - The README and the existing evidence pages show the `demo` answers that labels change.

**Test seams**
- sdk/access's Go functions and the published predicate on PostgreSQL, under both forms.
- The service's HTTP API, through the integration suite, under both forms.
- The built `warden` against the built service.
- The scope-inclusion check, with no database.

**Slices**
1. sdk/access: label sets, labels, held labels, resource labels, and the label step in both forms
   (behaviors 1–5). Tests cover `all` and `any` sets, labels pooled through nested groups, a group as
   the caller, a service-wide grant blocked, a labeled container, and both forms agreeing.
2. The capability, the `labeler` role, and the three document-label routes, with the
   scope-inclusion check covering them, and integration tests for each outcome under both forms
   (behaviors 6–10).
3. The `demo` labels and Hana, with the demo test's expected answers updated (behavior 11).
4. The warden commands, with a warden test against `demo`: Hana removes `hr` from Payroll, the
   Finance reporter then reads it, and Alice's add gets 404 (behavior 12).
5. The evidence page, the two new evidence items, the capability map, and the README and existing
   pages (behavior 13).

**Out of scope**

- Routes or warden commands that manage label sets, labels, held labels, subjects, groups,
  memberships, or grants. `management` builds them.
- Events for label changes. `events` adds them.
- Labels inherited down the hierarchy, labels on units through the API, and removing a label set, a
  label, or a held label.
- Measuring the label step, and labels in the generated data.
- Share and revoke.

**Door**

Two-way. The spike releases nothing, and `mise run db:reset` clears its new tables from a
development database.

## Progress

slices 5/5 committed · redirect 3 commits · standards ✓ · spec ✓ · editor ✓
- redirect, after review: every command validates first, and adding what already exists fails validation; all four label functions and both label routes too? yes (round 5): behaviors 1 and 8 rewritten.

## Decisions

- setup: `sdk/access` owns the `access_resource` table, whose IDs units and documents reuse, and one grant table references it; rejected a grant table per domain, which ties sharing and labels to each domain's tables; departs from the `unit_grant` table in `auth-strategy.md` §3; `answer` reports it.
- setup: share and revoke need the `share` capability, and changing a document's labels needs the separate `label` capability, so a sharer can't remove the label that blocks a reader.
- setup: 1 million documents, also measured at 100,000, with no pass bar beforehand; the architect sets any limits from `measurement`'s results.
- foundation: `Dev-Subject` carries the subject's UUID; rejected a readable name, which needs a unique column and a lookup on every request, adding to the measured latency.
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
- grants: an empty page past the first carries no total, by sqlate's rule, and `dataset`'s expected totals must allow for it.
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
- labels: a document's labels change through `PUT` and `DELETE /api/documents/{id}/labels/{label}`, with no version, under `spike.document.label`; a refused caller gets 404, and an unknown label, a label already carried, or one not carried gets 409 only for a caller who may label; rejected replacing the whole list under If-Match.
- labels: every command validates before it writes, and adding a row that already exists fails validation with its own error, never a silent no-op; `management` and `sharing` follow it.
- labels: `AddGrant` and `AddMembership` still leave an existing row as it is with no error, so the seeder checks each grant and membership first (`data/statements/has_*.sql`); both owe the validate-first refusal, which `management` adds when its routes expose them.
- labels: `labeler` and `operator` carry `spike.document.label`, and `editor` and the roles `sharing` gives `share` don't, so a sharer can't remove a blocking label; a labeler needn't hold a label to change it.
- labels: label sets, labels, and held labels come from the seed and sdk/access's Go functions until `management` adds their routes; the document-label routes emit nothing until `events`.
- labels: `management` is its own task after `labels`: a package beside sdk/access imports go-web-sdk and publishes a route group any service mounts for subjects, groups, memberships, grants, and labels; sdk/access keeps to the standard library and sqlate; the same predicate authorizes it, on the resource or an ancestor, or service-wide for what isn't a resource; rejected each service writing its own routes, and an unauthorized `/admin` mount.
- labels: `events` is its own task after `management` and before `sharing`: the management route group and the service's access-changing routes emit one event per command through go-messaging's outbox in the command's transaction, for listening clients; sdk/access emits nothing; meets `auth-strategy.md` §9.
- labels: in the `spicedb` version SpiceDB alone holds grants, memberships, and labels, written by the service's own management routes and never managed directly; only resource containment is written to both stores; it measures that write and lists and totals through LookupResources; rejected SpiceDB as a copy following events, which carries the dual write by design; `answer` reports that access management stays per service either way.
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
  subjects hold, each authorized by the same predicate, with `warden` commands for its routes.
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
