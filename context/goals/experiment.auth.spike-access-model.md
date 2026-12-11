# goal · experiment.auth.spike-access-model

- **State:** building
- **Task:** events
- **Branch:** events

## Tasks

1. [x] foundation
2. [x] grants
3. [x] groups
4. [x] labels
5. [x] management
6. [ ] events
7. [ ] sharing
8. [ ] dataset
9. [ ] measurement
10. [ ] spicedb
11. [ ] answer

## Task brief · events

**Problem**

Evidence item 5 asks that every access change emit one event that listening clients follow, and
`auth-strategy.md` §9 commits grant writes to emit. The coordinator's messaging rule says every
public command that changes state emits exactly one event in the transaction that makes it true.
No command emits today, so a client that caches what it may see can't learn of a change, and
`spicedb` has no contract to match.

**Behaviors**

1. Each of the 14 public commands that change state commits exactly one event in its own
   transaction when it succeeds: subject create; membership add and remove; held-label give and
   take; grant add and remove; label-set create; label create; document-label put and delete; unit
   create; document create; and document rename. A refused, invalid, or conflicting command commits
   no event, nor does a transaction that rolls back after its write.
2. Each kind has one CloudEvents type, `<service>.<domain>.<operation>` or
   `<service>.<domain>.<element>.<operation>`. Domain kinds: `spike.unit.created`,
   `spike.document.created`, `spike.document.renamed`, `spike.document.label.added` and
   `.removed`. Management kinds sit under the prefix the service passes the route group,
   `spike.access`: `subject.created`, `membership.added`/`.removed`, `held_label.given`/`.taken`,
   `grant.added`/`.removed`, `label_set.created`, `label.created`.
3. The data is the entity's stored state after the command, as JSON, with no timestamps, derived
   fields, or effects: a unit's id, parent_id, name, and version; a document's id, unit_id, title,
   and version; a subject's id and kind; a label set's name and mode; a label's name and set. An
   access row (membership, held label, grant, document label) carries the IDs and names that
   identify it, and a removal carries the row it removed. The CloudEvents subject is the entity's
   ID or name, and for an access row the group, the holder, the grantee, or the document.
4. An event from a route carries the extension attribute `caller`, the caller's ID; a seed or reset
   event carries none.
5. The management route group emits through an optional recorder the service passes in; without
   one it emits nothing and answers as today. The access module emits nothing.
6. A document-label change checks, writes, and emits in one transaction, as does a rename's guarded
   write. Every status stays as today: when two callers race to make the same label change, one
   gets 204 and an event, the other the 409 for "included" or "not included" and no event.
7. A seed commits one event per row it adds, with the type and data of the command that adds such
   a row; a seeded document label uses the document-label kind. A row already there emits nothing.
8. A reset emits `spike.database.reset`, with the state's name as subject and as JSON string data,
   committed before the seed's events.
9. A relay publishes committed events, oldest first, to a JetStream stream the service owns under
   the prefix `spike`. At startup the outbox's migration set is applied ahead of the service's own
   sets and its statements verified. A broker the service can't reach leaves the service not
   ready, not stopped.
10. `GET /api/access-events` serves web-app-sdk's SSE wire contract. Each event's `id:` is its
    cursor: the stream's creation time and the event's sequence, as Bunrei's relay does. Its
    `data:` is the CloudEvents JSON document. Each `type` parameter narrows the follow. A
    `Last-Event-ID` resumes after that cursor with no gap and no duplicate. A cursor that doesn't
    parse, names another incarnation of the stream, or lies beyond its last sequence is refused
    with a 400 `urn:standards-lab:problem:unknown-cursor`. A type that breaks the type rule or lies
    outside the prefix is a 400.
11. Only a caller holding the management capability service-wide may follow; any other caller gets
    403 before the stream opens. The check is a service-wide authority method on the route group's
    management boundary, so `spicedb` implements it too. Authority is checked once, when the stream
    opens, so a caller who loses it keeps the open stream until it reconnects.
12. `warden events` follows the route as its caller, with a repeatable `--type`, an `--after`
    cursor, and a bound on how many events to print before it exits. It prints each event on one
    line with its cursor, and reports a refusal, such as an unknown cursor or a 403, with a nonzero
    exit.
13. The development compose file and `mise run integration` run a NATS JetStream container whose
    image is pinned, and `mise run currency` reports the pin. `mise run check` still needs neither
    NATS nor PostgreSQL.

**Test seams**

- The HTTP API through warden in the integration suite: a command, then `warden events` from a
  cursor taken before it.
- The management route group over a fake transaction and a capturing sink: one event on commit,
  none on refusal or rollback, none without a recorder.
- The follow route over go-messaging's in-memory broker.

**Slices**

1. **Messaging runtime and the follow route.** go-messaging's PostgreSQL outbox and NATS broker as
   graph nodes with their configuration; the outbox migrations applied and verified; NATS in
   compose and the integration task; the reset event; the follow route with its 403, filters,
   resume, and unknown cursor, tested over the in-memory broker.
2. **`warden events`.** The command, and integration cases for the reset event, the 403, a type
   filter, a resume with no gap, and the unknown cursor.
3. **Domain events.** Unit create, document create, rename, and document-label put and delete, the
   last three moved into transactions; integration cases for each kind and its `caller`, and for no
   event after a refusal or a 409.
4. **Management events.** The route group's recorder and prefix, the nine kinds, route-group tests,
   and integration cases for each kind.
5. **Seed events.** One per seeded row, none for an existing row, the reset event ahead of them.
6. **Docs.** The evidence page for item 5, linked from the evidence list and the capability map;
   the two pages that say no event is emitted revised; go-core's event package added to the route
   group's stated dependencies.

**Out of scope**

- A per-caller feed of "changes affecting me", recorded for `answer`.
- Consumers that react to the events, an inbox consumer, outbox retention, and effects computed
  from a change.
- The SpiceDB Watch relay, which belongs to `spicedb`.
- A cursor that survives a recreated stream.
- Share and revoke, which `sharing` adds under the same rule.

**Door**

Two-way. The outbox tables are a migration set a reset reverts, and the spike releases nothing.

## Progress

slices 0/6 committed · standards — · spec — · editor —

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
- labels: `labeler` and `operator` hold `spike.document.label`, and `editor` and the roles `sharing` gives `share` don't, so a sharer can't remove a blocking label; a labeler needn't hold a label to change it.
- labels: a labeler can add a label no caller holds and hide a document from every caller, the service-wide operator included, because labels block every capability and a labeler needn't hold a label; the held-label routes are the way back (`management` below); `answer` reports it.
- labels: the document-label routes and the management routes emit nothing until `events`.
- labels: `events` is its own task after `management` and before `sharing`: the management route group and the service's access-changing routes emit one event per command through go-messaging's outbox in the command's transaction, for listening clients; sdk/access emits nothing; meets `auth-strategy.md` §9.
- labels: in the `spicedb` version SpiceDB alone holds grants, memberships, and labels, written by the service's own management routes and never managed directly; only resource containment is written to both stores; it measures that write and lists and totals through LookupResources; rejected SpiceDB as a copy following events, which builds in the dual write; `answer` reports that access management stays per service either way.
- labels: access-change events keep one contract whichever store holds access data: the SQL engine emits them through go-messaging's outbox in the command's transaction, and the `spicedb` version emits the same events from a relay that follows SpiceDB's Watch API, so only committed changes emit and none is lost; rejected emitting from the route after a SpiceDB write, which loses the event on a crash between the two; `management` keeps its writes behind one boundary that `spicedb` can swap.
- management: `sdk/access` and `sdk/accessweb` are bound for separate repositories: `sdk/access` holds the reusable management infrastructure on the standard library and sqlate, and `sdk/accessweb` is a thin go-web-sdk layer importing no spike package; the topology has no category for a repository importing both an application SDK and an infrastructure library; `answer` reports the split to the intake.
- management: `sdk/accessweb` declares the boundary interface, covering every management command and list; `sdk/access`'s management type implements it, and `spicedb` implements it again with SpiceDB answering the lists.
- management: `sdk/accessweb` opens each command's transaction and passes it to the boundary, so `events` writes the outbox row there; the SpiceDB implementation uses it only for containment.
- management: a fixed service resource in `sdk/access`, checked through `access.scope`, decides service-wide authority for what isn't a resource, and can't take a grant or a label; `measurement` times the check with the root unit create.
- management: one management capability, named by the service and passed in (`spike.access.manage` here), held by the role `administrator` alone; `sdk/access` names no capability; `dataset` and `spicedb` model the role.
- management: a refused manager gets 404 on a grant route naming a resource and 403 on service-wide routes; conflicts get 409 only for a caller who may manage the target; lists refuse with an empty page; `sharing` follows the 404 rule.
- management: labels block the management capability as they block every capability, with no exception, so a service-wide administrator sees and changes the grants on a labeled resource only while it holds the resource's labels; the way back is the held-label routes, through which it gives itself or a labeler those labels; service-wide management is never blocked, because the service resource takes no label; rejected an override route; `answer` reports it.
- management: management removes grants, memberships, and held labels and deletes no subject, group, label set, or label; rejected deletes, for their cascades; removing an absent row is refused.
- management: subjects are created with a UUIDv7 the service generates, in all three kinds, so `spicedb` and warden create callers through the routes.

- events: every public command that changes state emits one event in its transaction, seeds and
  the reset included (coordinator `messaging.md`); `sharing` emits for share and revoke.
- events: management kinds live in `sdk/accessweb` under a prefix the service passes in, through an
  optional go-core `event.Recorder`; `sdk/accessweb` imports go-core `event`, not go-messaging.
- events: the caller rides as CloudEvents extension `caller`; `spicedb` sets it from SpiceDB
  transaction metadata and emits the same types, data, and subjects.
- events: listeners follow `GET /api/access-events`, web-app-sdk's SSE wire contract over a NATS
  JetStream stream; rejected NATS over WebSocket, which makes clients NATS clients outside the
  service's authorization.
- events: only a service-wide manager may follow, through an authority method on the management
  boundary that `spicedb` implements; the per-caller feed is out of scope and `answer` reports it.
- events: `dataset` emits nothing for rows it bulk-loads without the seeder.

## Pending edits
