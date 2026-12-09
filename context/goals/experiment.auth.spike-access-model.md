# goal · experiment.auth.spike-access-model

- **State:** brief ready
- **Task:** grants
- **Branch:** grants

## Tasks

1. [x] foundation
2. [ ] grants
3. [ ] groups
4. [ ] labels
5. [ ] sharing
6. [ ] dataset
7. [ ] measurement
8. [ ] spicedb
9. [ ] answer

## Task brief · grants

**Problem**

The service authorizes nothing: any caller can read and change everything. The spike's question
rests on one SQL predicate deciding every read and command, and `groups`, `labels`, and `sharing`
all extend it. This task builds `sdk/access` and puts its predicate on every route.

**Behaviors**

*The access module*
1. `sdk/access` ships its own migration set, applied beneath the service's: subjects (`human` or
   `machine`), resources, roles, capabilities, and grants. It names no unit or document, and
   references no table of theirs.
2. A grant gives one subject one role on one resource, or service-wide when it names no resource.
   Adding the same grant twice leaves one.
3. A resource has an optional parent. Whoever registers it says whether it can contain others, and
   a parent that can't is refused. Ancestors are stored only for resources that can.
4. One published predicate decides. A subject holds a capability on a resource when one of its
   grants has a role with that capability, and the grant is service-wide, on the resource itself,
   or on its parent or any ancestor of that parent. People and machines are decided alike.
5. Go functions add subjects, resources, and grants in the caller's transaction. Those for subjects
   and grants check no authority; `sharing` adds that.

*The service's model*

6. Every unit and document is a resource with the same ID, written in one transaction: both rows
   exist or neither does. The database refuses a document or child unit whose parent differs from
   its resource's.
7. The service's migrations define three roles, each including the one before:
   - `reader`: `spike.unit.read` and `spike.document.read`
   - `editor`: adds `spike.document.create` and `spike.document.rename`
   - `operator`: adds `spike.unit.create`
8. A development database that already holds units or documents fails to start until
   `mise run db:reset` deletes its data. An empty one upgrades in place.

*Reads*

9. Lists and single reads return only what the caller may read, and a list's total counts exactly
   those rows under its filters. An unreadable ID gets the same 404 as an unknown one.
10. A row covered by several grants, at any mix of levels, appears once and counts once.
11. A cursor continues under the scope of the caller who sends it, not the one it was issued to.
12. A grant on one document makes neither its unit nor its siblings readable. The document still
    shows its unit's ID.
13. A caller ID with no subject is not an error: it is a caller with no grants. Any caller with no
    grants gets empty lists with a total of 0, 404 on single reads and renames, and the create
    refusals below. The 401 rules stay as they are.

*Commands*

14. A rename needs the rename capability on the document. Without it the answer is 404, whether the
    version sent is current or stale, and even when the caller can read the document. With it, a
    stale version still gets 412.
15. Creating a document, or a unit under a parent, needs that create capability on the containing
    unit. Without it the answer is the same 409 as for a unit that doesn't exist, even when the
    caller can read the unit. A document's ID given as the unit gets that 409 too.
16. Creating a root unit needs `spike.unit.create` service-wide. The same predicate decides, with no
    check ahead of it: with no parent, only a service-wide grant can match. A refusal is 403,
    because there is no row to hide.
17. Scope is decided before name uniqueness, so a refused caller never learns that a name is taken.
18. Creating something gives its creator no grant. Access comes only from existing grants.

*Setup and safeguards*

19. A `demo` seed holds a small unit tree, documents, people, a machine, and unit, document, and
    service-wide grants. The local configuration applies it at every start, adding what is missing
    and leaving existing rows alone. The base configuration applies none, so there no caller can
    read or create anything until grants are added outside the API.
20. The API gains no routes and `warden` no commands.
21. The check, without a database, fails when a domain's read model, its rename, or the rename's
    version read leaves out the predicate.

**Test seams**
- The service's HTTP API over real PostgreSQL, with subjects and grants added through `sdk/access`:
  each kind of grant, for a person and a machine, on lists, totals, single reads, and commands.
- `sdk/access` against real PostgreSQL, with resources that are neither units nor documents.
- The HTTP API over the scripted driver, for the check.
- The built `warden` against the seeded service, as each kind of seeded caller. This is the task's
  proof.

**Slices**
1. `sdk/access` on its own: the migration set, the Go functions, and the predicate, proven on
   PostgreSQL for each kind of grant, overlapping grants, and a person and a machine. The service
   applies the set at startup and still authorizes nothing.
2. Units and documents become resources: the roles and capabilities, the link to resources, and
   creates that write both rows together. The API answers as before.
3. The `demo` seed and its setting. The existing integration and `warden` suites move to callers
   with service-wide operator grants, so they keep passing once the predicate applies. The API
   still authorizes nothing.
4. Reads: the caller reaches every domain operation as an explicit argument, and the predicate
   decides both lists, their totals, and single reads. The check catches a read model without it.
5. Commands: the predicate decides creates and the rename, with the 403, 404, and 409 outcomes. The
   check covers the rename and its version read.
6. The proof: `warden` as each kind of seeded caller, the evidence page for "one predicate decides",
   and the instructions and context brought up to date.

**Out of scope**

Groups, labels, and the `share` and `label` capabilities. Routes or commands that manage subjects,
roles, or grants, and revoking a grant. A capability check before the statement. Moving or deleting
units and documents. Backfilling existing development data. The generated data, latency, and query
plans. Tokens and login.

**Door**

Two-way. Nothing is released, and the development database can be discarded. The schema and
predicate are evidence for go-auth, not a commitment by it.

## Progress

slices 6/6 committed · standards ✓ · spec ✓ · editor ✓

## Decisions

- setup: `sdk/access` owns the `access_resource` table, whose IDs units and documents reuse, and one grant table references it; rejected a grant table per domain, which ties sharing and labels to each domain's tables; departs from the `unit_grant` table in `auth-strategy.md` §3; `answer` reports it.
- setup: nested groups are built through both a recursive query and a closure table, and compared.
- setup: a label belongs to a named set marked `all` or `any`, and a reader must pass every set present on a document: all its labels from an `all` set, at least one from an `any` set; rejected one required and one any-of collection per document, where two any-of rules could satisfy each other.
- setup: people, machines, and groups can hold labels.
- setup: share and revoke need the `share` capability, and changing a document's labels needs the separate `label` capability, so a sharer can't remove the label that blocks a reader.
- setup: 1 million documents, also measured at 100,000, with no pass bar beforehand; the architect sets any limits from `measurement`'s results.
- setup: SpiceDB is bulk loaded once from the same data, with no outbox; synchronization delay and recovery stay unmeasured.
- foundation: `Dev-Subject` carries the subject's UUID; rejected a readable name, which needs a unique column and a lookup on every request, adding to the measured latency.
- foundation: renaming a document is the one guarded command; rejected moves and deletes, whose cycle checks and cleanup no evidence item asks for.
- grants: `sdk/access` stores each resource's parent and the ancestor closure, and publishes the whole predicate; departs from `auth-strategy.md` §2 and §5, where each service writes the containment test over its own hierarchy; `answer` reports it.
- grants: the scope predicate decides alone, so a caller with no grants gets empty lists and 404s; departs from `auth-strategy.md` §2, whose capability check answers 403 before the statement; rejected for its query on every request, so it stays untested, and `answer` says so.
- grants: a caller who can read a document but not run a command on it gets 404, and `sharing` follows it for share and revoke; rejected 403, which needs a second copy of the predicate under another parameter name.
- grants: a create outside the caller's scope gets the missing unit's 409, and only a root unit's create gets 403, from the same predicate with no parent; `auth-strategy.md` §2 gives no outcome for a create; `answer` reports it.
- grants: subjects, unit grants, and service-wide grants come from the seed or `sdk/access`'s Go functions; rejected API routes and `warden` commands, which no evidence item asks for.
- grants: a caller ID with no subject row is a caller with no grants; rejected a per-request lookup and the 403 `auth-strategy.md` §3 gives an unlinked subject; `answer` reports it.
- grants: sqlate includes take no arguments, so the published predicate can't depend on a table alias, as the sample in the coordinator's `docs/auth-strategy.md` §2 does; `answer` reports it for go-auth.
- grants: the predicate is three `UNION ALL` branches, fastest for narrow readers in single runs at 200,000 resources (0.1 to 0.5 ms a list) and slowest service-wide (about 330 ms); rejected one `OR` (about 130 ms service-wide, 40 ms narrow), distinct `UNION` (about 150 ms, 25 to 29 ms), and a correlated `EXISTS` (over 60 s at 10,000 direct grants); `measurement` looks at the service-wide list first.
- grants: the seeder looks up subjects, resources, and grants in `sdk/access`'s tables itself, because `AddSubject` and `AddResource` refuse an existing ID, which aborts the transaction, and `AddGrant` doesn't say whether it added a row; `answer` may report it for go-auth.
- grants: the check proves that each statement over a domain table includes the predicate, not that the predicate decides, so `WHERE 1=1 OR id IN (...)` passes; it treats any table or CTE not named `access_*` as a domain table, and exempts a statement containing `ON CONFLICT (id) DO NOTHING`, for the seeds; it covers creates and the rename as well as read models, which the `sqlint` check `auth-strategy.md` §4 plans does not; `answer` may report it.
- grants: the database doesn't refuse a root unit whose resource has a parent, so if `dataset` inserts rows without the service's create, it must keep the two parents equal itself.
- grants: an empty page past the first carries no total, by sqlate's rule, and `dataset`'s expected totals must allow for it.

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
