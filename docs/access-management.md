# Access management

**Result:** subjects, groups, memberships, grants, label sets, labels, and held labels are managed
through routes the same predicate authorizes. Each command checks the caller with `access.scope`
before it reads anything else, and each list includes `access.scope` in its statement, so no Go code
filters rows after a query. Labels block the management capability as they block every other: a
service-wide administrator manages the grants on a labeled resource only while it holds the
resource's labels, and giving itself those labels is the way back from a label nobody holds.

## Two packages

- **[`sdk/access`](../sdk/access/)** holds the management infrastructure on the standard library and
  sqlate alone. Its `Manager`, built by `NewManager` over a `Store`, the name of the management
  capability, the name of the share capability, and the shareable roles, runs each command in the
  transaction it is given and each list in the session it is given. It names no capability or role
  of its own, and no unit or document. [Sharing](sharing.md) describes its share commands.
- **[`sdk/accessweb`](../sdk/accessweb/)** is a thin go-web-sdk layer that imports `sdk/access`,
  go-core's `event` package, go-web-sdk, sqlate, and the standard library, and no other spike
  package. It declares the interface it consumes, `accessweb.Manager`, which covers every command
  and list, the service-wide authority check, and the share commands, and a compile-time assertion
  proves that `sdk/access`'s `Manager` satisfies it. Its `Routes` takes a `sqlate.Beginner`, a
  function that returns the caller's ID from a request, the paging limits, a logger, and an optional
  event recorder with the prefix of its event types. It opens each command's transaction, and a
  read-only one for each list, and passes it to the `Manager`. With a recorder, each command commits
  its event in the same transaction, as [Access-change events](access-events.md) describes.

The two are bound for separate repositories. The spike keeps them as packages in this module.

The service names the capability `spike.access.manage` to `NewManager`, and mounts the route groups
under `/api` behind the middleware that identifies the caller. Its
[own migration](../data/migrations/0005_administrator.up.sql) adds that capability and the role
`administrator`, which holds it alone, so an administrator manages access without reading or
changing a unit or a document. In the `demo` data, Ivan is an administrator on the whole service.

## How authority is decided

`sdk/access`'s [migration 0009](../sdk/access/migrations/0009_service.up.sql) adds the service
resource, published as `access.ServiceResource`. It has no parent and contains nothing, and
`sdk/access` refuses it as the target of a grant or a label, so only a service-wide grant reaches
it, and no label blocks it.

- **Service-wide management** tests the service resource against `access.scope` under the
  management capability. Every subject, group, membership, label set, label, and held-label command
  and list needs it, as does a service-wide grant.
- **A grant on a resource** tests that resource against `access.scope` under the same capability. A
  grant of `administrator` on a unit lets its holder grant any role on the unit or anything beneath
  it, `administrator` included. A resource that doesn't exist is one the caller doesn't manage.
- **The grant list** shows the grants on the resources the caller manages, and the service-wide
  grants only when it manages service-wide. Its read model,
  [`grant_view.sql`](../sdk/access/statements/grant_view.sql), tests each grant's resource, or the
  service resource for a service-wide grant, against `access.scope`.

A grant to a group reaches its members at any depth, and a held label reaches the members of the
group that holds it, as [Nested groups](nested-groups.md) and [Label sets](label-sets.md) describe.
A change applies from the next request.

## The routes

| Request | Does |
|---|---|
| `POST /api/subjects` | creates a `human`, `machine`, or `group` under a UUIDv7 the service generates; `201` with its ID and kind |
| `GET /api/subjects` | lists the subjects; a `kind` filter lists one kind |
| `PUT`, `DELETE /api/subjects/{group}/members/{member}` | adds or removes a membership; `204` |
| `GET /api/subjects/{group}/members` | lists a group's direct members |
| `PUT`, `DELETE /api/grants/{subject}/{role}` | adds or removes a grant; `204`. A `resource` query parameter puts it on that resource, and without one it is service-wide |
| `GET /api/grants` | lists the grants the caller manages; filters on `subject_id`, `role`, and `resource_id` narrow it |
| `POST /api/label-sets` | creates a label set marked `all` or `any`; `201` |
| `GET /api/label-sets` | lists the label sets |
| `POST /api/labels` | creates a label in a set; `201` |
| `GET /api/labels` | lists the labels; a `set` filter lists one set's |
| `PUT`, `DELETE /api/subjects/{subject}/labels/{label}` | gives or takes a held label; `204` |
| `GET /api/subjects/{subject}/labels` | lists the labels a subject holds directly |

Every list is paged by number or by cursor, sorts and filters as the unit and document lists do,
and carries its total. `warden access` has one command for each route: `subject`, `group`,
`group member`, `grant`, `label-set`, `label`, and `subject label`.

## What a refused caller gets

- **A service-wide command** from a caller who may not manage service-wide gets `403 Forbidden`
  with the detail "the caller may not manage access".
- **A grant command that names a resource** from a caller who may not manage that resource gets
  `404 Not Found`, as for a resource that doesn't exist. A service-wide grant command gets `403`.
- **A conflict** gets `409 Conflict` with its own detail, and only a caller who may manage ever gets
  one, because the check of the caller comes first: a missing subject, role, group, label set, or
  label; a row that already exists; a removal of a row that isn't there; a membership in what isn't
  a group; a cycle; and a grant on the service resource.
- **A list** the caller may not read is an empty page with a total of `0`.
- **A malformed request** gets `400`: a path ID or resource that isn't one UUID, a body or query the
  routes can't take, a kind other than `human`, `machine`, or `group`, a mode other than `all` or
  `any`, and a name that can't be stored as text or used as one path segment. A database that can't
  be reached gets `503`.

A refusal writes nothing.

## The way back

A labeler needn't hold a label it adds. When it adds one nobody holds, the label step blocks every
caller, under every capability, so the document is missing from every list, total, single read, and
command, for the service-wide operator too. The label blocks the management capability as well: the
grants on the document leave the administrator's grant list, and a grant on the document gets `404`,
as for a document that doesn't exist. No route removes a resource's labels without the label step,
and a new grant, service-wide included, doesn't pass a label.

The held-label routes are service-wide, and the service resource takes no label, so the
administrator can still give labels. Once it holds the label, it manages the grants on the document
again. Once it gives the label to a labeler whose grant on the document carries
`spike.document.label`, the labeler reads the document and takes the label off through
`DELETE /api/documents/{id}/labels/{label}`, and every caller whose grants reach the document reads
it again.

## The tests that prove it

`mise run integration` runs the integration tests below on PostgreSQL, and `mise run check` runs
the `sdk/accessweb` tests and warden's own, which need no database. Each integration test runs under
both group forms unless the claim says otherwise.

| Claim | Test |
|---|---|
| A label nobody holds, added by a labeler, hides the document from the service-wide operator, the labeler, a reader, and a fresh service-wide operator and administrator, from lists, totals, single reads, renames, and label changes, and hides its grants from the administrator, whose grant changes on it get `404`; the administrator gives itself the label and manages those grants again, gives it to the labeler, who reads the document and takes the label off, and every caller reads it again | `TestManagement_ALabelNobodyHoldsHidesTheDocumentUntilAnAdministratorGivesItToALabeler` in [`way_back_test.go`](../integration/way_back_test.go) |
| The same through the built `warden` on the `demo` data: Hana labels Budget with a label Ivan made, Bob, Carol, Dave, the Finance reporter, Frank, Grace, and Hana lose it, Ivan loses Bob's grant on it, and Carol, Hana, and Ivan can't take the label off; a service-wide operator grant restores nothing; Ivan gives himself and Hana the label, and Hana takes it off | `TestWarden_TheDemoAdministratorGivesBackADocumentALabelNobodyHeldHid` in the same file |
| An administrator creates each kind of subject under a UUIDv7 and lists them by number, by cursor, and by kind | `TestManagement_AnAdministratorCreatesEachKindAndListsThem` in [`management_test.go`](../integration/management_test.go) |
| An operator, a reader, and an ID with no subject get `403` and an empty subject list | `TestManagement_AnOperatorAndAReaderAreRefusedAndListNothing` in the same file |
| An administrator nests groups and adds members, who read through the group on the next request; each membership conflict gets `409` | `TestManagement_AnAdministratorNestsGroupsAndAddsPeople` in the same file |
| An operator, a reader, and a group's member change no membership and list no member | `TestManagement_AnOperatorAndAReaderChangeNoMembershipAndListNoMember` in the same file |
| Through the built `warden`, under the recursive form, Ivan creates subjects and groups; Carol and Bob are refused | `TestWarden_TheDemoAdministratorManagesSubjectsAndOthersAreRefused` in the same file |
| Through the built `warden`, Ivan changes Finance staff's members; Carol and Bob are refused | `TestWarden_TheDemoAdministratorManagesMembersAndOthersAreRefused` in the same file |
| A unit's administrator grants beneath the unit, including `administrator`, and the grantee reads on the next request | `TestGrants_AUnitsManagerGrantsBeneathItAndTheGranteeReadsOnTheNextRequest` in [`grant_test.go`](../integration/grant_test.go) |
| A unit's administrator gets `404` outside the unit, `403` service-wide, and `409` for each conflict within it | `TestGrants_AUnitsManagerIsRefusedOutsideItAndConflictsWithinIt` in the same file |
| The grant list shows the grants on what the caller manages, and the service-wide grants to a service-wide administrator alone | `TestGrants_TheListShowsTheGrantsOnWhatTheCallerManages` in the same file |
| Through the built `warden`, a new unit administrator grants beneath Engineering, and Ivan's grant list leaves out the grants on the labeled Runbook and Payroll | `TestWarden_AUnitsManagerGrantsBeneathItsUnitAndOthersAreRefused` in the same file |
| An administrator makes a label set and a label, and a person given the label, directly or through a group, reads the labeled document on the next request | `TestManagement_AnAdministratorLabelsAPersonWhoReadsTheLabeledDocumentOnTheNextRequest` in [`label_management_test.go`](../integration/label_management_test.go) |
| The label lists page and filter, and each label conflict gets `409` and each malformed name `400` | `TestManagement_AnAdministratorListsLabelsAndMeetsEachConflict` in the same file |
| An operator, a labeler, a reader, and an ID with no subject change no label and list none | `TestManagement_AnOperatorALabelerAndAReaderChangeNoLabelAndListNone` in the same file |
| Through the built `warden`, Ivan manages labels and Carol, Hana, and Bob are refused | `TestWarden_TheDemoAdministratorManagesLabelsAndOthersAreRefused` in the same file |
| The service resource takes no grant and no label, under the recursive form | `TestServiceResource_TakesNoGrantOrLabel` in [`manager_test.go`](../sdk/access/test/manager_test.go) |
| The `Manager` refuses a caller without service-wide management before anything else, for subjects, memberships, and labels | `TestManager_RefusesACallerWithoutServiceWideManagementBeforeAnythingElse`, `TestManager_RefusesMembershipChangesFromACallerWithoutServiceWideManagement`, and `TestManager_RefusesLabelChangesWithoutServiceWideManagementBeforeAnythingElse` in [`sdk/access/test`](../sdk/access/test/) |
| The `Manager` refuses a grant outside what the caller manages before anything else | `TestManager_RefusesAGrantOutsideWhatTheCallerManagesBeforeAnythingElse` in [`grants_test.go`](../sdk/access/test/grants_test.go) |
| Each conflict leaves the transaction usable | `TestManager_RefusesEachGrantConflictForAManagerAndLeavesTheTransactionUsable`, `TestManager_RefusesEachMembershipConflictForAManagerAndLeavesTheTransactionUsable`, and `TestManager_RefusesEachLabelConflictForAManagerAndLeavesTheTransactionUsable` in [`sdk/access/test`](../sdk/access/test/) |
| The routes answer from a committed transaction, roll back on a refusal, map each refusal to its status, and take a malformed request as `400` before the `Manager` | the tests in [`sdk/accessweb/test`](../sdk/accessweb/test/) |
| `warden` has one command for each route | `TestAPI_OneCommandPerRoute` in [`tools/warden/internal/app/test/api_test.go`](../tools/warden/internal/app/test/api_test.go) |

## What warden shows

Start the database and the service, and build `warden`, as the [README](../README.md#run-it) says,
then set these variables:

```sh
bob=5eed0001-0000-4000-8000-000000000002
carol=5eed0001-0000-4000-8000-000000000003
hana=5eed0001-0000-4000-8000-000000000014
ivan=5eed0001-0000-4000-8000-000000000015
finance=5eed0002-0000-4000-8000-000000000005
budget=5eed0003-0000-4000-8000-000000000005
```

Ivan manages access through `warden access`. He creates a person and a group, makes the person a
member of the group, and grants the group reader on Finance. Each command prints what it changed,
with the IDs the service gave, which differ from run to run. On its next request the person reads
Budget, and Payroll's labels block it:

```sh
person=$(bin/warden access subject create --kind human --as "$ivan" | cut -d' ' -f3)
auditors=$(bin/warden access group create --as "$ivan" | cut -d' ' -f3)
bin/warden access group member add "$auditors" "$person" --as "$ivan"
bin/warden access grant add "$auditors" reader --resource "$finance" --as "$ivan"
bin/warden document list --as "$person" | jq -c '[.total, .items[].title]'
```

```text
added 01a261ef-4d30-7dc7-b3ec-ce07f96e1239 to group 01a261ef-4d37-7744-a92b-3f72a913ec50
granted "reader" to 01a261ef-4d37-7744-a92b-3f72a913ec50 on 5eed0002-0000-4000-8000-000000000005
[1,"Budget"]
```

He creates a label set and a label, and gives the group `hr` and `finance`. The group's labels
reach its member, which reads Payroll on its next request:

```sh
bin/warden access label-set create --name project --mode any --as "$ivan"
bin/warden access label create --name apollo --set project --as "$ivan"
bin/warden access subject label add "$auditors" hr --as "$ivan"
bin/warden access subject label add "$auditors" finance --as "$ivan"
bin/warden document list --as "$person" | jq -c '[.total, .items[].title]'
```

```text
created label set "project", marked any
created label "apollo" in set "project"
added label "hr" to subject 01a261ef-4d37-7744-a92b-3f72a913ec50
added label "finance" to subject 01a261ef-4d37-7744-a92b-3f72a913ec50
[2,"Budget","Payroll"]
```

Carol's operator grant on the whole service doesn't include managing access. A service-wide
command gets her `403 Forbidden`, a grant on a resource `404 Not Found`, and a list an empty page:

```sh
bin/warden access subject create --kind human --as "$carol"
bin/warden access grant add "$person" reader --resource "$finance" --as "$carol"
bin/warden access subject list --as "$carol" | jq -c '[.total]'
```

```text
warden access subject create: 403 Forbidden: the caller may not manage access
warden access grant add: 404 Not Found
[0]
```

Hana may add a label she doesn't hold. She adds `apollo`, which nobody holds, to Budget. Every
caller loses Budget, Bob, Carol, and Hana herself included, and nobody can take the label off. Ivan
manages access, but the label blocks that too: Bob's grant on Budget leaves Ivan's grant list, and a
new grant on Budget gets `404`:

```sh
grants='[.total, (.items[] | [.subject_id, .role])]'
bin/warden access grant list --filter "resource_id=$budget" --as "$ivan" | jq -c "$grants"
bin/warden document label add "$budget" apollo --as "$hana"
bin/warden document get "$budget" --as "$bob"
bin/warden document get "$budget" --as "$carol"
bin/warden document label remove "$budget" apollo --as "$hana"
bin/warden access grant list --filter "resource_id=$budget" --as "$ivan" | jq -c "$grants"
bin/warden access grant add "$bob" editor --resource "$budget" --as "$ivan"
```

```text
[1,["5eed0001-0000-4000-8000-000000000002","reader"]]
added label "apollo" to document 5eed0003-0000-4000-8000-000000000005
warden document get: 404 Not Found
warden document get: 404 Not Found
warden document label remove: 404 Not Found
[0]
warden access grant add: 404 Not Found
```

Labels are given service-wide, so Ivan still gives them. He gives himself `apollo`, and Bob's grant
is back in his list. He gives Hana `apollo`, and she takes it off Budget. Bob and Carol read Budget
again, at the same version:

```sh
bin/warden access subject label add "$ivan" apollo --as "$ivan"
bin/warden access grant list --filter "resource_id=$budget" --as "$ivan" | jq -c "$grants"
bin/warden access subject label add "$hana" apollo --as "$ivan"
bin/warden document label remove "$budget" apollo --as "$hana"
bin/warden document get "$budget" --as "$bob" | jq -c '[.title, .version]'
bin/warden document get "$budget" --as "$carol" | jq -c '[.title, .version]'
```

```text
added label "apollo" to subject 5eed0001-0000-4000-8000-000000000015
[1,["5eed0001-0000-4000-8000-000000000002","reader"]]
added label "apollo" to subject 5eed0001-0000-4000-8000-000000000014
removed label "apollo" from document 5eed0003-0000-4000-8000-000000000005
["Budget",1]
["Budget",1]
```

These runs use the default form, `recursive`.

## Limits

- **Nothing is deleted.** No route deletes or renames a subject, a group, a label set, or a label.
  Memberships, grants, and held labels are removed.
- **No route overrides a resource's labels.** Only a caller who passes them and holds
  `spike.document.label` takes one off.
- **Roles and capabilities stay migrations.** No route adds a role or a capability, or changes what
  a role holds.
- **Only a service-wide manager follows the changes.** Each management command emits one event,
  and only a caller who manages access service-wide may follow them, as
  [Access-change events](access-events.md) describes.
