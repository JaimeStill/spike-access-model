# goal · experiment.auth.spike-access-model

- **State:** brief ready
- **Task:** foundation
- **Branch:** foundation

## Tasks

1. [ ] foundation
2. [ ] grants
3. [ ] groups
4. [ ] labels
5. [ ] sharing
6. [ ] dataset
7. [ ] measurement
8. [ ] spicedb
9. [ ] answer

## Task brief · foundation

**Problem**

The spike has no code. Every later task needs a running service with units and documents to
authorize, a CLI to drive it, and a check that covers Go. This task builds them with no
authorization, so `grants` adds `sdk/access` to a service already known to work.

**Behaviors**
1. The service, built from go-web-sdk-template on current releases, starts against PostgreSQL,
   applies its migrations, and checks its SQL statements against the live schema before it reports
   ready. It has no `/admin` routes.
2. The service refuses to start on any host that isn't a literal loopback address, including one
   set through the environment. Its default is 127.0.0.1.
3. Every `/api` request needs a `Dev-Subject` header holding one UUID. A missing, repeated, or
   malformed header gets 401. A valid caller is logged with the request's ID. Health probes need no
   header. Nothing stores the caller or decides by it.
4. Units can be created, read, and listed. A unit has an optional parent and a name unique among its
   siblings, roots included.
5. Documents can be created, read, and listed. A document has one required unit and a title. The
   list filters by unit, matching that unit alone and not its descendants.
6. Both lists page by number or by cursor, with the exact total on every page that has rows.
7. A document can be renamed by a caller who sends its current version in `If-Match`: 428 without
   one, 412 when it is stale, and 404 when the document doesn't exist.
8. Invalid input gets 400, an unknown ID on a read 404, and a duplicate sibling name, a missing
   parent, or a missing unit 409.
9. `warden`, its own module built from go-cli-sdk-template, has one command per `/api` route. It
   takes the service's address from a flag or the environment, and its caller from `--as` or
   `WARDEN_AS`. Without a valid caller it fails before sending anything. A refused request prints
   the service's reason and exits nonzero.
10. The check runs the Go gates in both modules (format, vet, lint, build, tests), sqlint, and the
    two context lints. It needs no PostgreSQL and writes nothing to the working tree.
11. Currency also reports both modules' direct requirements, their Go tools such as sqlint, and the
    PostgreSQL image. A failed scan still exits nonzero with nothing on stdout.
12. A separate integration task starts a throwaway PostgreSQL, runs the suites that need it, and
    removes it, whether they pass or fail.

**Test seams**
- The service's HTTP API, in process with a scripted database driver for the check, and over real
  PostgreSQL in the integration task.
- The built `warden` against the built service: it creates units and documents, pages through both
  lists, and renames a document, naming its caller each time. This is the task's proof.

**Slices**
1. The service from its template, loopback only, answering its health probes, with the Go gates in
   the check and Go requirements in currency.
2. Units end to end over PostgreSQL: migrations, the startup statement check, the caller header,
   create, read, and paged list, with sqlint in the check, the image in currency, and the
   integration task.
3. Documents end to end: create, read, the paged list filtered by unit, and the guarded rename.
4. `warden` from its template, with a command per route, and its module in the check and currency.
5. The proof: the built `warden` against the built service in the integration task, and how to run
   both by hand.

**Out of scope**

`sdk/access`, the subject and `resource` tables, grants, groups, labels, and sharing. Tokens and
login. Renaming, moving, or deleting units; moving or deleting documents; document bodies and
files. The generated data and any measurement. CI and releases.

**Door**

Two-way. Nothing is released, and the development database can be discarded. `grants` ties unit and
document IDs to `resource` with a later migration.

## Progress

slices 5/5 committed · standards done · spec done, 1 gap closed · editor done

## Decisions

- setup: `sdk/access` owns a `resource` table whose IDs units and documents reuse, and one grant table references it; rejected a grant table per domain, which ties sharing and labels to each domain's tables.
- setup: nested groups are built through both a recursive query and a closure table, and compared.
- setup: a label belongs to a named set marked `all` or `any`, and a reader must pass every set present on a document: all its labels from an `all` set, at least one from an `any` set; rejected one required and one any-of collection per document, where two any-of rules could satisfy each other.
- setup: people, machines, and groups can hold labels.
- setup: share and revoke need the `share` capability, and changing a document's labels needs the separate `label` capability, so a sharer can't remove the label that blocks a reader.
- setup: 1 million documents, also measured at 100,000, with no pass bar beforehand; the architect sets any limits from `measurement`'s results.
- setup: SpiceDB is bulk loaded once from the same data, with no outbox; synchronization delay and recovery stay unmeasured.
- foundation: `Dev-Subject` carries the subject's UUID; rejected a readable name, which needs a unique column and a lookup on every request, adding to the measured latency.
- foundation: renaming a document is the one guarded command; rejected moves and deletes, whose cycle checks and cleanup no evidence item asks for.
- foundation: the rename runs an update and, when no row changed, a version read, and `grants` puts the scope predicate in both; with it in the update alone, a caller outside the scope gets 412 for a stale version and 500 for the current one, not 404.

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
