# goal · experiment.auth.spike-access-model

- **State:** building
- **Task:** groups
- **Branch:** groups

## Tasks

1. [x] foundation
2. [x] grants
3. [ ] groups
4. [ ] labels
5. [ ] sharing
6. [ ] dataset
7. [ ] measurement
8. [ ] spicedb
9. [ ] answer

## Task brief · groups

**Problem**

Grants reach only the person or machine that holds them. The spike's question needs nested groups
that hold grants, and evidence item 2 compares a recursive query with a closure table for them.
`labels` and `sharing` name a group as a holder the same way. This task adds groups to `sdk/access`
and its predicate, in both forms, selectable when the service starts.

**Behaviors**

*Groups and memberships*
1. A group is a third kind of subject, beside `human` and `machine`. It holds unit, document, and
   service-wide grants exactly as they do; the grant table is unchanged.
2. Go functions add and remove a membership in the caller's transaction. A group's member is a
   person, a machine, or another group; a container that isn't a group is refused. Adding a
   membership twice leaves one, and removing one that doesn't exist changes nothing.
3. A membership that would make a group contain itself, directly or through other groups, is
   refused with its own error, and nothing is written.
4. Changes that nest one group in another take turns, so two concurrent changes can't together
   form a cycle. This holds under PostgreSQL's default isolation level, and the Go documentation
   says the functions rely on it.
5. A group closure lists only groups within groups, never people or machines. Every membership
   change keeps it current, whichever form the service uses, and its upkeep runs as statements of
   its own, apart from the membership row. Adding a person or machine writes one row.
6. Removing a nesting recomputes the affected closure pairs from the remaining memberships, so a
   group still reached by another path stays an ancestor.
7. Each form checks cycles its own way, the recursive form by walking memberships and the closure
   form from the closure; both refuse the same memberships.

*The predicate*

8. A caller holds a capability through its own grants and through those of every group it belongs
   to, directly or through any depth of nesting, combined with unit, document, and service-wide
   grants as before.
9. Two forms decide this, one by a recursive query over memberships and one through the closure.
   Both publish under the same name with the same parameters, so no domain statement changes, and
   the three branches of the grant lookup are identical in both. The caller's groups are
   de-duplicated before the lookup, and the predicate never reads a subject's kind.
10. Both forms give the same pages, totals, single reads, and command outcomes as each other and as
    the result worked out in Go from the memberships and grants. A row reached through several
    groups, or through a group and a direct grant, appears once and counts once.
11. A membership change takes effect on the caller's next request.
12. A request whose `Dev-Subject` names a group gets that group's grants, and those of the groups
    containing it. No lookup is added to refuse it.

*The service*

13. A startup setting selects the form, `recursive` or `closure`, defaulting to `recursive`. Any
    other value fails startup. Both forms work on the same database.
14. The `demo` seed adds groups nested at least two deep, with a diamond, people and a machine as
    members, and grants held by groups at each level. The local configuration applies it as before.
15. Memberships come only from the seed and the Go functions: the API gains no routes and `warden`
    no commands.
16. New migrations add groups beneath the existing ones, which stay unchanged; an existing
    development database upgrades in place.
17. The check, without a database, still fails when a domain statement leaves out the predicate,
    with either form published.

**Test seams**
- `sdk/access` against real PostgreSQL, under each form: chains, diamonds, nested and removed
  memberships, cycles direct and indirect, concurrent nesting, and random sequences of adds and
  removes compared with closures and holders worked out in Go.
- Without a database: both forms' parameters and their three grant branches compared, and the scope
  check run with each form published.
- The service's HTTP API over real PostgreSQL, once per form, with groups added through
  `sdk/access`, including a group's ID as the caller.
- The built `warden` against the seeded service as members of nested groups, under each form. This
  is the task's proof.

Only `mise run integration` proves behaviors 1 to 8, 10 to 12, 14, and 16, and the parts of 9 and
13 that need a database. The check proves 9's shared name, parameters, and branches, 13's default
and refused values, and 17.

**Slices**

Each slice leaves `mise run check` passing.

1. Direct groups: the group kind, memberships of people and machines added and removed, and the
   recursive predicate taking in groups' grants, one level deep. The service runs the recursive form
   with no setting yet.
2. Nesting: groups within groups through the recursive form, the cycle refusal, and nesting changes
   taking turns, proven concurrently.
3. The closure form: the closure kept current on every change, the second predicate and its cycle
   check under the same name, and the tests comparing both forms with each other and with Go.
4. The service: the setting, the seeded groups, the group integration tests and the scope check
   under each form, and a group's ID as the caller.
5. The proof: `warden` as seeded group members under each form, the evidence page for item 2 on
   correctness, and the README, capability map, and context brought up to date.

**Out of scope**

Timing either form, its query plans, or membership-change cost: `measurement`'s, so the evidence
page proves correctness and says the comparison waits. Deleting a group or a subject. Cycles stored
rather than refused. Routes or `warden` commands for groups or memberships. Group claims, sync, and
the identity link: spike-identity's. Bulk-loaded memberships and their closure rows: `dataset`'s.
Labels and sharing.

**Door**

Two-way. Nothing is released, and the development database can be discarded. The group schema and
both predicates are evidence for go-auth, not a commitment by it.

## Progress

slices 0/5 committed · standards — · spec — · editor —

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
- groups: a group is a third subject kind, so the grant table's one subject column holds people, machines, and groups; rejected a group table, which needs a second nullable holder column wherever a group can hold; departs from `auth-strategy.md` §3's two kinds; `answer` reports it.
- groups: a membership that would form a cycle is refused, and nesting changes take turns under a transaction lock that relies on READ COMMITTED; rejected storing cycles, which SpiceDB doesn't support and which give every group in one the same members.
- groups: the group closure lists only groups within groups, and reads join the caller's direct memberships to it; rejected listing every person and machine under each group, which simplifies reads but makes nesting a large group write a row per member; `measurement` times this design.
- groups: a startup setting selects the recursive or the closure form, both published under `access.scope` with the same parameters, defaulting to recursive until `measurement` reports; rejected running the second form only in `sdk/access`'s tests.
- groups: every membership change maintains the closure, in statements apart from the membership row, whichever form runs; rejected upkeep only under the closure form, where switching forms could restore removed access; `measurement` subtracts the upkeep from the recursive form's change cost.
- groups: each form checks cycles its own way, the recursive form by walking memberships and the closure form from the closure, so `measurement` doesn't charge the closure form for a recursive walk; rejected one shared recursive check.
- groups: a caller ID naming a group gets the group's grants, with no lookup of the caller's kind in the predicate; rejected refusing it, which adds a subject lookup to every statement, as the `grants` latency decisions rejected; go-auth's identity link must never resolve to a group, and `answer` reports it.
- groups: memberships come only from the seed or `sdk/access`'s Go functions; rejected API routes and `warden` commands, as for grants.
- groups: if `dataset` bulk-loads memberships without the Go functions, it must write the group closure rows itself.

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
