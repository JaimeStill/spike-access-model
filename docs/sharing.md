# Sharing

**Result:** a caller who holds `spike.document.share` on a document gives a named person, machine,
or group the role `reader` or `editor` on that document, and takes such a grant away, whoever gave
it. The grantee reads the document from its next request, and after a revoke it no longer reaches
the document through that grant. Each share and revoke is authorized by the same `access.scope`
predicate that decides every read, so a caller who may not share gets the `404` a missing document
gets, and nothing is written. A share to a subject outside the document's unit works in SQL, in the
service's own database, with no relationship store.

The case the strategy names as the trigger for a relationship store is sharing one object with a
named individual outside their unit. In the `demo` data, Alice, `editor` on Engineering, shares
Roadmap, in Engineering, with Hana, `labeler` on Finance, who reaches nothing in Engineering. Hana
reads Roadmap on her next request and loses it on the request after the revoke, as the commands
under [What warden shows](#what-warden-shows) show.

## Resources, not domain layers

Access to resources differs from access to a service's own domain layers. Resources are the files,
folders, and the like that a service holds, and documents stand for them here. Domain layers are
the queries and commands a subject may run in a service, and units stand for them here, because a
grant on a unit gives a role over everything beneath it. Sharing reaches resources only: the share
routes take a document, and an ID that names a unit gets `404`. Unit grants, and grants of any role
other than `reader` or `editor`, stay with the management routes that
[Access management](access-management.md) describes, which sharing doesn't change.

## How a share is decided

- **The capability.** The service's [migration 0006](../data/migrations/0006_share.up.sql) adds
  `spike.document.share`, held by `editor` and `operator` and by no other role. `editor` still
  doesn't hold `spike.document.label`, so an editor who shares can't take off the label that blocks a
  reader, as [Label sets](label-sets.md) describes.
- **The commands.** [`sdk/access`](../sdk/access/manager.go)'s `Manager` has `Share` and `Revoke`,
  which take a caller, a subject, a role, and one resource of any kind. The service passes
  `NewManager` the share capability and the shareable roles, `reader` and `editor`, so `sdk/access`
  names no capability, role, unit, or document. Each command checks the share capability on the
  resource through `access.scope`, then refuses a role outside the shareable set, then reports the
  conflicts of `Store.AddGrant` or `Store.RemoveGrant`. Every check runs before anything is written.
  [`sdk/accessweb`](../sdk/accessweb/manager.go)'s boundary declares both commands, beside the
  other grant writes.
- **The routes.** The document package runs each command in one transaction. Its
  [`target.sql`](../domain/document/statements/target.sql) first confirms the ID names a document on
  which the caller holds share, through `access.scope`, and answers `404` when it doesn't, before
  anything else is read. Then it runs `Share` or `Revoke` and raises the grant event in the same
  transaction.
- **Labels.** A share adds a grant and nothing else. The label step in `access.scope` applies after
  the grants, so a grantee who doesn't pass a document's label sets still can't reach it after a
  share, in lists, totals, single reads, or commands.
- **Events.** A share emits one `spike.access.grant.added` and a revoke one
  `spike.access.grant.removed`, the events the management grant routes emit, through the same
  `accessweb.RaiseGrant`. The event's subject is the grantee, its data is the grant, and its
  `caller` extension is the sharer. A refused, invalid, or conflicting command emits nothing, as
  [Access-change events](access-events.md) describes.

## The routes

| Request | Does |
|---|---|
| `PUT /api/documents/{id}/shares/{subject}/{role}` | gives the subject the role on the document; `204` |
| `DELETE /api/documents/{id}/shares/{subject}/{role}` | takes the role on the document from the subject, whoever gave it; `204` |

`warden document share add` and `warden document share remove`, each taking `<id> <subject>
<role>`, run them and print one line on success. A refusal prints the status and the service's
detail.

## What a refused caller gets

- **A caller who may not share the document** gets `404 Not Found`, whatever the role, subject, or
  grant, and so does a caller who can read the document. A document that doesn't exist and an ID
  that names a unit get the same `404`.
- **A role outside `reader` and `editor`** gets `403 Forbidden` with the detail "the role is not one
  a sharer may give or take", on share and on revoke, from a caller who may share. A role that
  doesn't exist gets the same `403`.
- **A conflict** gets `409 Conflict` with its own detail, from a caller who may share: a subject
  that doesn't exist, a grant the subject already holds on the document (share), and a grant it
  doesn't hold there (revoke).
- **A malformed request** gets `400`: an ID or a subject that isn't one UUID. A database that can't
  be reached gets `503`.

A refusal writes nothing and emits nothing.

## The tests that prove it

`mise run integration` runs the tests in
[`integration/sharing_test.go`](../integration/sharing_test.go) and
[`sdk/access/test/sharing_test.go`](../sdk/access/test/sharing_test.go) on PostgreSQL, and
`mise run check` runs the document package's and `warden`'s own tests, which need no database.
Each integration test runs under both group forms unless the claim says otherwise.

| Claim | Test |
|---|---|
| An editor shares `reader` with a person and `editor` with a machine, and an operator shares with a group; each grantee, the group's member included, reads the document from its next request, and the machine renames its document; an operator revokes the editor's share, and after the revokes no grantee reads anything and no grant is left | `TestSharing_TheGranteeReadsFromTheNextRequestUntilARevoke` in [`sharing_test.go`](../integration/sharing_test.go) |
| A reader, a labeler, an editor of another unit, and a machine with no grant get `404` on share and revoke for every role, `reader`, `editor`, `operator`, `labeler`, `administrator`, and an unknown one, the same answer as for a document that doesn't exist; an editor gets it for a unit's ID, and a service-wide operator for the root unit's; no grant changes, and an earlier share stays in place | `TestSharing_ACallerWhoMayNotShareGets404AndWritesNothing` in the same file |
| An editor and a service-wide operator get `403` on share and revoke for `labeler`, `operator`, `administrator`, an unknown role, and a role that only reads documents, for a grantee who holds `labeler` on the document and one with no grant, and no grant changes | `TestSharing_ARoleASharerMayNotGiveIs403` in the same file |
| An unknown subject, a grant already held, a revoke of a role the grantee doesn't hold, a revoke on another document, and a second revoke each get `409`, and no grant changes | `TestSharing_AConflictIs409AndWritesNothing` in the same file |
| A share and a revoke of a grantee who reaches a document through a unit grant or a group grant leave those paths in place | `TestSharing_ARevokeLeavesTheUnitAndGroupPathsInPlace` in the same file |
| Through the built `warden` on the `demo` data, Alice shares Roadmap with Hana, who reads it in her list and by ID; Hana, now a reader, can't share it with Bob; Alice revokes the share and Hana gets `404` | `TestWarden_AliceSharesRoadmapWithHanaAcrossUnits` in the same file |
| Through the built `warden`, Hana gets `404` sharing Payroll; Alice gets `404` for a unit and an unknown document, `403` for `labeler` and an unknown role, and `409` for an unknown subject and a grant Hana doesn't hold | `TestWarden_AShareRefusesWhatItMayNotDo` in the same file |
| After Grace, given `editor` on Finance, shares Payroll with Bob as `editor`, Bob still can't list, read, rename, share, or take a label off Payroll; once he holds `hr` and `finance` he reads it | `TestWarden_AShareDoesNotLiftPayrollsLabels` in the same file |
| Each share and revoke that succeeds emits one grant event, with the grantee as subject, the grant as data, and the sharer as `caller`, Carol's revoke of Alice's share included; a `404`, a `403`, and a `409` emit nothing, under the recursive form | `TestEvents_EachShareAndRevokeEmitsOneGrantEvent` in the same file |
| `editor` and `operator` hold `spike.document.share`, and `editor` doesn't hold `spike.document.label` | `TestRoles_EachIncludesTheOneBefore` in [`resource_test.go`](../integration/resource_test.go) |
| The `Manager` shares and revokes a shareable role on a root, a container, a resource beneath one, and a resource with no parent, to a person, a machine, and a group, and the grantee is in scope after the share and out of it after the revoke | `TestManager_ASharerGivesAndTakesAShareableRoleOnAnyResource` in [`sharing_test.go`](../sdk/access/test/sharing_test.go) |
| `Revoke` takes away a shareable grant an administrator gave, and grants on a container, whoever gave them | `TestManager_RevokesAShareableGrantWhoeverGaveIt` in the same file |
| `Share` and `Revoke` refuse a caller without share on the resource before anything else, for an ancestor, another root, a missing resource, and the service resource, ahead of a missing subject, a role outside the set, and each conflict; a service-wide reader and a service-wide manager are refused too; each refusal leaves the transaction usable and no grant changes | `TestManager_RefusesAShareOutsideWhatTheCallerMayShareBeforeAnythingElse` in the same file |
| A role outside the shareable set, the management role, an unknown role, and no role are refused with their own error before any conflict, the transaction stays usable, and no grant changes | `TestManager_RefusesARoleOutsideTheShareableSetBeforeAnyConflict` in the same file |
| Each conflict is reported with its own error and leaves the transaction usable: a share after four refusals in one transaction commits | `TestManager_ReportsEachShareConflictAndLeavesTheTransactionUsable` in the same file |
| A share or revoke answers `204`, runs the document check bound to the ID, the caller, and `spike.document.share`, then the command, in one committed transaction, and raises one grant event in it, with the grantee as subject, the grant as data, and the caller as the only extension | `TestShares_Answer204AndRaiseTheGrantEvent` in [`domain/document/test/share_test.go`](../domain/document/test/share_test.go) |
| No document and a refusal give `404`, a role outside the set `403`, each conflict `409`, another failure `500`, and an unreachable database `503`; none emits an event or shows the engine's text | `TestShares_MapTheirRefusals` in the same file |
| A malformed ID or subject gets `400` before the database | `TestRoutes_RefuseInvalidInputBeforeTheDatabase` in [`domain/document/test/handler_test.go`](../domain/document/test/handler_test.go) |
| `warden` has a command for each share route, and prints a refusal's status and the service's detail | `TestAPI_OneCommandPerRoute` and `TestAPI_ARefusalPrintsTheServicesReason` in [`tools/warden/internal/app/test/api_test.go`](../tools/warden/internal/app/test/api_test.go) |

## What warden shows

Start the database, NATS, and the service with no data from an earlier run, and build `warden`, as
the [README](../README.md#run-it) says, then set these variables:

```sh
alice=5eed0001-0000-4000-8000-000000000001
bob=5eed0001-0000-4000-8000-000000000002
hana=5eed0001-0000-4000-8000-000000000014
ivan=5eed0001-0000-4000-8000-000000000015
roadmap=5eed0003-0000-4000-8000-000000000002
```

Hana reads Budget and Payroll, in Finance, and gets `404` for Roadmap. Alice shares Roadmap with
her as `reader`, and on her next request Hana lists it and reads it:

```sh
bin/warden document list --as "$hana" | jq -c '[.total, .items[].title]'
bin/warden document get "$roadmap" --as "$hana"
bin/warden document share add "$roadmap" "$hana" reader --as "$alice"
bin/warden document list --as "$hana" | jq -c '[.total, .items[].title]'
bin/warden document get "$roadmap" --as "$hana" | jq -c '[.title, .version]'
```

```text
[2,"Budget","Payroll"]
warden document get: 404 Not Found
shared document 5eed0003-0000-4000-8000-000000000002 with 5eed0001-0000-4000-8000-000000000014 as "reader"
[3,"Roadmap","Budget","Payroll"]
["Roadmap",1]
```

Hana reads Roadmap but may not share it, so she gets `404`. Alice may share it, but not as
`labeler`, and a second share of the grant Hana holds is a conflict:

```sh
bin/warden document share add "$roadmap" "$bob" reader --as "$hana"
bin/warden document share add "$roadmap" "$hana" labeler --as "$alice"
bin/warden document share add "$roadmap" "$hana" reader --as "$alice"
```

```text
warden document share add: 404 Not Found
warden document share add: 403 Forbidden: the role is not one a sharer may give or take
warden document share add: 409 Conflict: the subject already holds the grant
```

Alice revokes the share. Hana's next request gets `404` for Roadmap, and a second revoke is a
conflict:

```sh
bin/warden document share remove "$roadmap" "$hana" reader --as "$alice"
bin/warden document get "$roadmap" --as "$hana"
bin/warden document list --as "$hana" | jq -c '[.total, .items[].title]'
bin/warden document share remove "$roadmap" "$hana" reader --as "$alice"
```

```text
revoked "reader" on document 5eed0003-0000-4000-8000-000000000002 from 5eed0001-0000-4000-8000-000000000014
warden document get: 404 Not Found
[2,"Budget","Payroll"]
warden document share remove: 409 Conflict: the subject does not hold the grant
```

Ivan follows the grant events. The `demo` data's thirteen seeded grants come first, then one event
for the share and one for the revoke, each about Hana with Alice as its caller. The refusals and
conflicts emitted nothing:

```sh
grant='index(" ") as $i | .[$i+1:] | fromjson | [.type, .subject, .caller]'
bin/warden events --type spike.access.grant.added --type spike.access.grant.removed \
  --limit 15 --as "$ivan" | tail -n 2 | jq -Rc "$grant"
```

```text
["spike.access.grant.added","5eed0001-0000-4000-8000-000000000014","5eed0001-0000-4000-8000-000000000001"]
["spike.access.grant.removed","5eed0001-0000-4000-8000-000000000014","5eed0001-0000-4000-8000-000000000001"]
```

These runs use the default form, `recursive`.

## Limits

- **A document has no share list for sharers.** No route shows a sharer who holds a grant on a
  document. An administrator lists them through the management grant list, `GET /api/grants`
  filtered on `resource_id`, as [Access management](access-management.md) describes. On a labeled
  document such as Payroll, that list is empty unless the administrator holds the document's labels.
- **A revoke leaves unit and group paths in place.** It takes away one grant on the document. A
  grantee who also reaches the document through a grant on its unit or through a group keeps
  reading it.
- **Nothing records who made a grant except the event's `caller`.** The grant row holds the subject,
  the role, and the resource, so a revoke can't tell a share from a management grant, and removes
  either.
- **A share runs the scope twice.** The route checks the scope with share to confirm the document,
  and the `Manager` checks it again before it writes.
