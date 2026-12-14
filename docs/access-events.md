# Access-change events

**Result:** every public command that changes state commits exactly one event in its own
transaction when it succeeds, and a refused, invalid, or conflicting command commits none. A seed
commits one event per row it adds, and a reset commits one ahead of them. A relay publishes the
committed events, oldest first, to a NATS JetStream stream, and a caller who manages access
service-wide follows them through `GET /api/access-events` or `warden events`, resuming from a
cursor with no gap and no duplicate. Any other caller gets `403`.

## What emits

Sixteen routes emit, one event per command, in the transaction that makes the change true:

- **The domains:** unit create, document create, document rename, a document label's put and
  delete, and a document share's put and delete. A label change checks the caller and the label,
  writes, and emits in one transaction, as does a rename's guarded write. A share and a revoke emit
  the grant kinds the management grant routes emit, as [Sharing](sharing.md) describes.
- **The management routes:** subject create, membership add and remove, held-label give and take,
  grant add and remove, label-set create, and label create.

A command refused for its caller, its input, its version, or a conflict commits no event, and
neither does a transaction that rolls back after its write. When the outbox write fails, a
management command rolls back and answers `500`. Reads emit nothing. When two callers make the
same label change at once, one gets `204` and its event, and the rest get the `409` for a label
already included or not included, and no event.

A seed commits one event per row it adds, in the seed's transaction, with the type and data of the
command that adds such a row: a seeded document label uses the document-label kind. A row already
there emits nothing, so a second start of the `demo` data adds no event. A reset commits
`spike.database.reset` in a transaction of its own, after the reset's apply and before its seed, so
it precedes the seed's events on the stream.

## The events

Each event is a CloudEvents 1.0 document with source `spike`, a UUIDv7 ID, and JSON data. The data
is the entity's stored state after the command, with no timestamps, derived fields, or effects. A
removal carries the row it removed.

| Type | Subject | Data |
|---|---|---|
| `spike.unit.created` | the unit's ID | `id`, `parent_id`, `name`, `version` |
| `spike.document.created`, `spike.document.renamed` | the document's ID | `id`, `unit_id`, `title`, `version` |
| `spike.document.label.added`, `.removed` | the document's ID | `document_id`, `label` |
| `spike.access.subject.created` | the subject's ID | `id`, `kind` |
| `spike.access.membership.added`, `.removed` | the group's ID | `group_id`, `member_id` |
| `spike.access.held_label.given`, `.taken` | the holder's ID | `subject_id`, `label` |
| `spike.access.grant.added`, `.removed` | the grantee's ID | `subject_id`, `role`, `resource_id`, `null` for a service-wide grant |
| `spike.access.label_set.created` | the set's name | `name`, `mode` |
| `spike.access.label.created` | the label's name | `name`, `set` |
| `spike.database.reset` | the state's name | the state's name, a JSON string |

An event a route raises carries the extension attribute `caller`, the caller's ID. A seed or reset
event carries none.

## Where the kinds live

Each package that produces events defines its kinds in its own `messaging.go`:
[`domain/unit`](../domain/unit/messaging.go), [`domain/document`](../domain/document/messaging.go),
[`data`](../data/messaging.go) for the reset, and [`sdk/accessweb`](../sdk/accessweb/messaging.go)
for management. `sdk/accessweb` defines no service name. The service passes the route group a
prefix, here `spike.access`, and an optional recorder, go-core's `event.Recorder`, so the group
imports go-core's `event` package and not go-messaging. Without a recorder the routes emit nothing
and answer as with one. `sdk/accessweb` exports `Kinds` and `DefineKinds`, so the seeder raises the
same management kinds under the same prefix. [`sdk/access`](../sdk/access/) emits nothing.

## Delivery

The recorder is go-messaging's: each event is a row in its PostgreSQL outbox, written in the
command's transaction. The outbox's migration set is applied ahead of `sdk/access`'s and the
service's own, and its statements are verified against the live schema at startup. The relay
publishes each committed row, oldest first, to the JetStream stream `SPIKE`, which the service owns
under the prefix `spike`. The relay starts only after the schema is migrated and verified.

The service exits at startup when it can't reach NATS, because go-messaging's broker fails its start
when it can't connect. That exit is the intended behavior: the architect chose it over starting not
ready and retrying. Once the service runs, the broker and the relay are readiness checks, so a lost
connection leaves the service running but not ready, and the relay publishes the waiting rows when
the connection returns.

`mise run db:up` starts a NATS server with JetStream beside PostgreSQL, from the pinned image in
[`compose/nats/Dockerfile`](../compose/nats/Dockerfile), and `mise run integration` starts its own
on tmpfs. `mise run check` needs neither.

## Following the events

`GET /api/access-events` serves web-app-sdk's server-sent event wire contract:

- **Each event's `id:`** is its cursor, `<created>:<sequence>`: the stream's creation time in Unix
  nanoseconds and the event's stream sequence. Its `data:` is the CloudEvents JSON document.
- **A follow without `Last-Event-ID`** starts at the stream's oldest event. One with it resumes
  after that cursor, with no gap and no duplicate. Then each event follows as it is stored.
- **Each `type` parameter** narrows the follow to that type. A type that breaks go-core's type rule
  or lies outside the prefix `spike` gets `400`.
- **A cursor** that doesn't parse, was taken in a stream since recreated, or lies past the stream's
  last sequence gets `400` with the problem type `urn:standards-lab:problem:unknown-cursor`.
- **Only a caller who manages access service-wide** may follow. Any other caller gets `403` before
  the stream opens. The check is `AuthorizeService` on the management boundary, `sdk/access`'s
  `Manager`, and it runs once, when the stream opens.

`warden events` follows the route as its caller and prints each event on one line: its cursor, then
its CloudEvents document. `--type` repeats, `--after` resumes after a cursor, and `--limit` exits
after that many events. A refusal exits nonzero.

## The tests that prove it

`mise run integration` runs the tests in [`integration`](../integration/) on PostgreSQL and NATS,
and `mise run check` runs the rest without either.

| Claim | Test |
|---|---|
| Unit create, document create, rename, and a label's put and delete each emit one event under a UUIDv7 ID with the stored state and the caller; a refused rename, a stale rename, a create in an unreadable unit, a refused root unit, and each label `404` and `409` emit nothing; a type filter follows only its types; a follow resumed after a cursor has no gap and no duplicate | `TestEvents_EachDomainCommandEmitsOneEventForItsCaller` in [`events_test.go`](../integration/events_test.go) |
| Eight concurrent puts of one label give one `204` and seven `409`s, as do eight deletes, and only the winners emit | `TestEvents_OneOfTheLabelChangesAtOnceEmits` in the same file |
| Each of the nine management commands emits one event with its data and Ivan as its caller; each `403`, `404`, and `409` emits nothing | `TestEvents_EachManagementCommandEmitsOneEventForItsCaller` in the same file |
| Carol, a service-wide operator, Hana, and Bob get `403` from `warden events` | `TestWarden_OnlyAServiceWideManagerFollowsTheEvents` in the same file |
| A cursor from another stream and a malformed cursor get `400` | `TestWarden_AFollowFromACursorTheStreamDoesNotKnowIsRefused` in the same file |
| The `demo` seed commits one event per row, with no caller, and the follow reads them; another start adds none; a start that restores a label adds its one event | `TestSeed_EachRowTheDemoStateAddsEmitsItsCommandsEvent` in [`seed_test.go`](../integration/seed_test.go) |
| An empty database applies the messaging migrations, and the broker and the relay report ready | `TestSchema_EmptyDatabaseMigratesBeforeReady` in [`schema_test.go`](../integration/schema_test.go) |
| `AuthorizeService` passes a service-wide administrator, directly or through nested groups, and refuses every other caller, under both forms | `TestManager_AuthorizesServiceWideManagementAlone` in [`manager_test.go`](../sdk/access/test/manager_test.go) |
| Each management route commits its one event in the command's transaction, with the prefix, subject, data, and caller; a refusal, a conflict, or a failed outbox write rolls back with no event; without a recorder the routes answer as with one; a prefix that isn't an event type panics | `TestEvents_EachCommandCommitsOneEventInItsTransaction`, `TestEvents_ARefusedOrConflictingCommandEmitsNothing`, `TestEvents_AnEventTheSinkCantWriteRollsTheCommandBack`, `TestEvents_WithoutARecorderTheRoutesAnswerAsWithOne`, and `TestRoutes_GroupsNeedsAPrefixThatIsAnEventTypeWithARecorder` in [`sdk/accessweb/test/events_test.go`](../sdk/accessweb/test/events_test.go) |
| A unit's create commits one event in its transaction, and a refused one rolls back with none | `TestCreate_AnswersTheIdentityWithItsLocation` and `TestCreate_ARefusalRollsTheTransactionBack` in [`domain/unit/test/handler_test.go`](../domain/unit/test/handler_test.go) |
| A document's create, rename, and label changes each commit one event in their transaction, with the caller; a refusal, a conflict, and a rename whose document leaves scope commit none | `TestCreate_AnswersTheIdentityWithItsLocation`, `TestCreate_ARefusalRollsTheTransactionBack`, `TestRename_AnswersTheNextVersion`, `TestRename_ADocumentOutOfScopeAtItsReadRollsTheRenameBack`, `TestLabelChanges_Answer204WhenTheyChangeTheLabels`, and `TestRoutes_MapTheEnginesRefusals` in [`domain/document/test/handler_test.go`](../domain/document/test/handler_test.go) |
| A domain command's event carries its caller's ID alone as its caller extension attribute | `TestRaised_SetsTheCallerExtensionToTheSubjectsID` in [`caller/test/caller_test.go`](../caller/test/caller_test.go) |
| The seed commits each row's event in its transaction with no caller, none for a row already there, and the reset event ahead of them | `TestSeed_EachRowItAddsCommitsItsCommandsEventInTheSeedsTransaction`, `TestSeed_ARowAlreadyThereCommitsNoEvent`, and `TestSeed_TheResetEventPrecedesTheSeedsEvents` in [`data/test/seed_test.go`](../data/test/seed_test.go) |
| A reset commits its event in a transaction of its own, and a failed write stops the reset | `TestOnReset_CommitsTheResetEventInATransactionOfItsOwn` and `TestOnReset_AFailedWriteRollsBackAndStopsTheReset` in [`data/test/messaging_test.go`](../data/test/messaging_test.go) |
| The follow route checks authority once, sends events from the oldest, narrows by type, resumes with no gap or duplicate, refuses unknown cursors, types, and callers, ends when the stream is recreated, and answers `503` when the stream can't be described | the tests in [`events/test/handler_test.go`](../events/test/handler_test.go) |
| The service mounts the follow route over the broker, refuses a caller who may not manage service-wide, and streams to one who may | `TestFollow_RefusesACallerWhoMayNotManageServiceWide` and `TestFollow_StreamsTheBrokersEventsToAServiceWideManager` in [`internal/app/test/follow_test.go`](../internal/app/test/follow_test.go) |
| A NATS server unreachable at startup stops the service's start | `TestRun_UnreachableBrokerStopsTheStart` in [`internal/app/test/app_test.go`](../internal/app/test/app_test.go) |
| The broker and the relay are readiness checks, and the relay sits above the schema and the broker | `TestGraph_ReadinessChecks` and `TestGraph_RelayAboveTheSchemaAndTheBroker` in [`internal/app/test/graph_test.go`](../internal/app/test/graph_test.go) |
| `warden events` prints one line per event, stops at `--limit`, sends each `--type` and the `--after` cursor, and fails on a reply that isn't an event stream | the tests in [`tools/warden/internal/app/test/events_test.go`](../tools/warden/internal/app/test/events_test.go) |

## What warden shows

Start the database, NATS, and the service with no data from an earlier run, and build `warden`, as
the [README](../README.md#run-it) says, then set these variables. `event` is a jq filter that
prints each line's cursor, type, and caller:

```sh
bob=5eed0001-0000-4000-8000-000000000002
carol=5eed0001-0000-4000-8000-000000000003
hana=5eed0001-0000-4000-8000-000000000014
ivan=5eed0001-0000-4000-8000-000000000015
payroll=5eed0003-0000-4000-8000-000000000006
event='index(" ") as $i | [.[:$i], (.[$i+1:] | fromjson | .type, .caller)]'
```

The stream starts with the seed's events, which carry no caller. The cursors differ from run to
run:

```sh
bin/warden events --limit 2 --as "$ivan" | jq -Rc "$event"
```

```text
["1796985947504422242:1","spike.access.subject.created",null]
["1796985947504422242:2","spike.access.subject.created",null]
```

Hana takes `hr` off Payroll, Bob's attempt to put it back gets `404`, and Hana puts it back. Ivan
follows the removal, then resumes after its cursor. The next event is Hana's put, with no event for
Bob's refusal:

```sh
bin/warden document label remove "$payroll" hr --as "$hana"
bin/warden document label add "$payroll" hr --as "$bob"
bin/warden document label add "$payroll" hr --as "$hana"
removed=$(bin/warden events --type spike.document.label.removed --limit 1 --as "$ivan")
echo "$removed" | jq -Rc "$event"
bin/warden events --after "${removed%% *}" --limit 1 --as "$ivan" | jq -Rc "$event"
```

```text
removed label "hr" from document 5eed0003-0000-4000-8000-000000000006
warden document label add: 404 Not Found
added label "hr" to document 5eed0003-0000-4000-8000-000000000006
["1796985947504422242:65","spike.document.label.removed","5eed0001-0000-4000-8000-000000000014"]
["1796985947504422242:66","spike.document.label.added","5eed0001-0000-4000-8000-000000000014"]
```

Carol operates the whole service but doesn't manage access, so she may not follow. A cursor the
stream doesn't know is refused:

```sh
bin/warden events --limit 1 --as "$carol"
bin/warden events --after 1:0 --limit 1 --as "$ivan"
```

```text
warden events: 403 Forbidden: the caller may not manage access
warden events: 400 Bad Request: the stream does not know the cursor: "1:0" was taken in a stream since recreated
```

## Limits

- **No per-caller feed.** Only a service-wide manager may follow. A caller learns of a change to
  what it may see through the predicate on its next request, not from the stream.
- **A follower keeps its stream.** Authority is checked when the stream opens, so a manager who
  loses it keeps following until it reconnects.
- **The reset event is unit-tested only.** The service mounts no `/admin` route, so no integration
  test drives a reset.
- **No test drops the NATS connection.** The readiness and catch-up described under Delivery were
  shown on the running service, with NATS stopped and restarted, and no spike test drives them.
- **A cursor doesn't survive a recreated stream.** It names the stream's creation time, so a cursor
  from before a recreation gets `400`, and a follow open when the stream is recreated ends.
- **Nothing consumes the events.** No inbox consumer, outbox retention, or effect computed from a
  change is built.

## What a SpiceDB version would match

No SpiceDB version was built. One would keep access data in SpiceDB and emit from a relay that
follows SpiceDB's Watch API, so only committed changes emit and none is lost. To keep one contract,
it would emit the same types, data, and subjects as the table above, set `caller` from the SpiceDB
transaction's metadata, and implement `AuthorizeService` on its management boundary, so the same
follow route decides who may follow.
