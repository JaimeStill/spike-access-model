# goal · experiment.auth.spike-access-model

- **State:** idle
- **Task:** none
- **Branch:** none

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
