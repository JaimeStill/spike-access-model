# Label sets

**Result:** a label on a document blocks every reader whose labels don't pass it, whatever grant
reaches that reader. Each label belongs to a named set marked `all` or `any`. A caller passes a
resource when it passes every set present on it: it holds all of the resource's labels from an `all`
set, and at least one of the resource's labels from an `any` set. The same scope predicate applies
the labels after the grants, in both group forms, so a blocked document is missing from every list,
total, single read, and command, service-wide grants included.

People, machines, and groups hold labels. A caller holds its own labels and those of every group
that contains it, at any depth. A caller ID naming a group holds that group's labels and those of
the groups that contain it. A resource with no labels blocks no one. A label applies only to its own
resource, so a labeled unit blocks nothing beneath it. The service labels documents only.

Label sets, labels, and the labels each subject holds live in [`sdk/access`](../sdk/access/), which
names no unit or document. The `demo` data adds them through `sdk/access`'s Go functions
`Store.AddLabelSet`, `Store.AddLabel`, `Store.AddSubjectLabel`, and `Store.AddResourceLabel`. An
administrator creates label sets and labels, and gives and takes held labels, through the routes
[Access management](access-management.md) describes.

Each function validates before it writes. It refuses, with its own error, a row that already exists,
a missing set, label, subject, or resource, and a mode other than `all` or `any`. It checks the
references before the row, so `Store.AddLabel` refuses a label in a missing set as a missing set,
even when a label of that name exists. `Store.AddLabelSet` checks the mode in Go before it checks the
name, so it refuses a bad mode even when the name is in use. Each function's documentation gives its
order of checks. A refusal writes nothing and leaves the caller's transaction usable. The seed checks
each row before it adds it, so a second start adds nothing.

## The schema it adds

| Table | Holds |
|---|---|
| `access_label_set` | a set's name and its mode, `all` or `any` ([migration 0008](../sdk/access/migrations/0008_label.up.sql)) |
| `access_label` | a label's name, unique across sets, and the set it belongs to (the same migration) |
| `access_subject_label` | each label a person, a machine, or a group holds (the same migration) |
| `access_resource_label` | each label on a resource (the same migration) |

The tables' constraints repeat the functions' checks. The database refuses a name already in use, a
held or resource label already there, a mode other than `all` or `any`, a label in a set that
doesn't exist, and a held or resource label that names a missing subject, resource, or label. A
write fails on a constraint only when another transaction changes the rows between the function's
check and its write, and that refusal aborts the caller's transaction. The primary keys serve the
lookups of a resource's labels and of a subject's labels.

The service's [own migration](../data/migrations/0004_label.up.sql) adds the capability
`spike.document.label` and the role `labeler`, which holds unit read, document read, and document
label. `operator` gains document label. `reader` and `editor` don't have it, so an editor, who can
share and edit a document, can't remove the label that blocks a reader.

## How the predicate decides

The label step is part of `access.scope`, the predicate that
[One predicate decides](one-predicate.md) describes. After `holders` and `held`, the pattern adds
two steps:

- **`worn`** is every label the holders hold: the caller's own, and those of each group it belongs
  to at any depth. [Nested groups](nested-groups.md) describes how each form finds those groups.
- **The label step** keeps a resource the grants reach unless one of its labels isn't worn and that
  label's set is `all`, or is `any` with none of the resource's labels from that set worn. It reads
  only the resource's own labels, never its ancestors'.

The grants reach resources through three branches: the resource itself, beneath a granted
container, and service-wide. The label step filters all three, under every capability, so it blocks
reads, totals, renames, and label changes alike. A create adds a resource with no labels, so labels
never refuse one.

Both forms include the step. [`scope.sql`](../sdk/access/patterns/scope.sql) and
[`closure/scope.sql`](../sdk/access/patterns/closure/scope.sql) differ only in how they build
`holders`. From `held` on, their text is word for word the same, and both take the same two
parameters, the caller and the capability.

## What the service answers

A blocked document behaves like one the caller has no grant on. It is missing from lists and
totals, and a read or rename of it gets `404`, as an unknown ID does. Three routes read and change a
document's labels. Each includes the predicate, so the scope-inclusion check covers them:

| Request | Capability | Answer |
|---|---|---|
| `GET /api/documents/{id}/labels` | `spike.document.read` | `200` with a JSON array of the document's labels, each with its set and mode, sorted by set, then name; `[]` for a document with none |
| `PUT /api/documents/{id}/labels/{label}` | `spike.document.label` | `204` when it puts the label on |
| `DELETE /api/documents/{id}/labels/{label}` | `spike.document.label` | `204` when it takes the label off |

- **A refused caller** gets `404` from any of the three, for any label name, whether the label is
  unknown, already on the document, or not on it. That covers a caller without the capability, a
  caller blocked by one of the document's labels, and a document that doesn't exist.
- **An unknown label** gets `409 Conflict` with the detail "the label does not exist", but only for
  a caller who may label the document.
- **A label already on the document** gets `409 Conflict` from the `PUT`, with the detail "the
  document already includes the label", and **a label not on it** gets `409 Conflict` from the
  `DELETE`, with the detail "the document does not include the label". Each goes only to a caller who
  may label the document.
- **A malformed request** gets `400`: an ID that isn't a UUID, or a label that isn't UTF-8 or holds
  a NUL character.
- **A change** applies from the next read and leaves the document's version as it is. The service
  checks the caller, the label, and whether the document includes it before it writes. When another
  request changes them between the check and the write, the service checks again and answers the
  refusal it finds, or else the `409` for a label already on the document or not on it.
- **A labeler needn't hold the label it adds.** Adding a label it lacks hides the document from it,
  and it can't take the label off again.

## The tests that prove it

`mise run integration` runs the tests below on PostgreSQL, except the last five, which
`mise run check` runs without a database. Each integration test runs under both forms unless the
claim says otherwise. The [warden runs](#what-warden-shows) below show the `demo` reads and label
changes by hand, under the recursive form. These claims are proven only by tests: a labeled
container blocking nothing beneath it, a group as the caller, a label blocking renames and label
changes, the two forms agreeing, a labeler hiding a document from itself, the Go functions'
refusals, a change overtaken between its check and its write, and the `400` answers.

| Claim | Test |
|---|---|
| The built `warden` lists Payroll's labels as Hana; the Finance reporter can't read Payroll; Alice's add and remove get `404` and Hana's add of an unknown label gets `409`; Hana removes `hr`, and a second removal gets `409`, and the reporter reads Payroll; she adds it back, and a second add gets `409`, and the reporter loses it | `TestWarden_HanaChangesPayrollsLabels` in [`warden_test.go`](../integration/warden_test.go) |
| In the `demo` data, Carol's service-wide grant, Dave's grants, and the Finance reporter don't reach Payroll, while Grace, Frank, and Hana read it; Dave doesn't reach Runbook, while Alice, Carol, Frank, and the Backup agent read it; the label lists are sorted by set, then name | `TestDemo_LabelsDecideWhoReadsPayrollAndTheRunbook` in [`demo_test.go`](../integration/demo_test.go) |
| Hana labels Budget and Payroll in Finance, a second add or removal gets `409`, and she gets `404` for Runbook, Handbook, and a rename of Payroll; Alice gets `404` adding a label Payroll includes and removing one it doesn't | `TestDemo_HanaLabelsOnlyWhatHerGrantAndLabelsReach` in the same file |
| Every caller in the `demo` data, Hana among them, gets the lists, totals, single reads, renames, and creates its grants and labels allow | `TestDemo_EachCallerDoesWhatItsGrantsAllow` in the same file |
| One database gives every `demo` caller, Hana among them, the same answers under either form | `TestGroups_OneDatabaseAnswersAlikeUnderEitherForm` in [`group_test.go`](../integration/group_test.go) |
| An add or remove answers `204` and leaves the version | `TestLabels_AddAndRemoveAnswer204AndLeaveTheVersion` in [`label_test.go`](../integration/label_test.go) |
| Adding a label the document includes, or removing one it doesn't, gets `409` with its own detail, for a labeler and an operator, and changes neither the labels nor the document | `TestLabels_ARepeatedChangeIs409ForACallerWhoMayLabel` in the same file |
| A labeler or an operator, on the document, its unit, or the service, may label; a reader or an editor may not; a group's labeler grant reaches its member until the member leaves | `TestLabels_OnlyALabelerOrAnOperatorMayLabel` in the same file |
| A caller with no capability, a grant elsewhere, a blocking label, or no subject, and a document that doesn't exist, all get `404`, for an unknown label, one the document includes, and one it doesn't | `TestLabels_ACallerWhoCannotLabelTheDocumentGets404` in the same file |
| An unknown label gets `409` only for a caller who may label the document, and writes nothing | `TestLabels_AnUnknownLabelIs409ForACallerWhoMayLabel` in the same file |
| A labeler adding a label it lacks loses the document from its lists and its label changes | `TestLabels_ALabelerAddingALabelItLacksLosesTheDocument` in the same file |
| A blocked document is missing from lists and totals and can't be renamed, until the caller holds its labels | `TestLabels_ABlockedDocumentIsMissingFromListsAndTotals` in the same file |
| The list shows each label with its set and mode, `[]` for none, and the same `404` as an unknown ID to a caller who can't read the document | `TestLabels_TheListShowsEachLabelWithItsSetAndMode` in the same file |
| The roles hold the capabilities above | `TestRoles_EachIncludesTheOneBefore` in [`resource_test.go`](../integration/resource_test.go) |
| A start restores a missing held label, resource label, or label set | `TestSeed_AStartRestoresWhatIsMissing` in [`seed_test.go`](../integration/seed_test.go) |
| The `demo` data's document labels are put on through the document package's seed, each with its `spike.document.label.added` event, and a start puts back a missing one | `TestSeed_EachRowTheDemoStateAddsEmitsItsCommandsEvent` in the same file |
| A caller passes a resource only when it passes every set on it, `all` and `any`, as a person and as a machine | `TestScope_PassesAResourceWhenTheCallerPassesEverySetOnIt` in [`labels_test.go`](../sdk/access/test/labels_test.go) |
| A label blocks a grant on the resource, on its container, on an ancestor, and service-wide, under every capability | `TestScope_ALabelBlocksEveryBranchAndCapability` in the same file |
| A labeled container blocks nothing beneath it | `TestScope_ALabeledContainerBlocksNothingBeneathIt` in the same file |
| A member holds the labels of every group containing it at any depth; a group as the caller holds its own and its containers' labels, not its members' | `TestScope_PoolsLabelsThroughGroupsNestedAtAnyDepth` in the same file |
| The two forms select the same resources for callers that hold labels through nested groups | `TestScope_BothFormsAgreeOnLabels` in the same file |
| Adding a set, a label, a held label, or a resource label that exists is refused with its own error, a label of a name in use in a missing set is refused as a missing set, and a set keeps its first mode | `TestLabels_RefuseWhatAlreadyExists` in the same file |
| Every refusal of the four functions, each row that already exists, each missing set, label, subject, or resource, and a bad or absent mode, writes nothing and leaves the transaction usable, with the missing reference refused ahead of the label or row that follows it, under both forms | `TestLabels_EveryRefusalLeavesTheTransactionUsable` in the same file |
| The two forms share their parameters and differ only in how they find groups | `TestScope_BothFormsShareTheirParametersAndAllButHowTheyFindGroups` in [`access_test.go`](../sdk/access/test/access_test.go) |
| The `demo` data's label sets, labels, held labels, and Hana's grant are added through `sdk/access` | `TestSeed_TheDemoStateLabelsThroughTheStore` in [`data/test/seed_test.go`](../data/test/seed_test.go) |
| The label routes answer `204` when they change the labels and bind the caller and `spike.document.label`; the list binds `spike.document.read` | `TestLabelChanges_Answer204WhenTheyChangeTheLabels` and `TestLabels_AnswersTheDocumentsLabels` in [`domain/document/test/handler_test.go`](../domain/document/test/handler_test.go) |
| A malformed ID or label gets `400` before the database, a refusal `404`, and an unknown, included, or not-included label `409`, a change overtaken between the check and the write included | `TestRoutes_RefuseInvalidInputBeforeTheDatabase` and `TestRoutes_MapTheEnginesRefusals` in the same file |
| No statement over a unit or document leaves out the predicate, the label statements included | `TestStatements_EachOverADomainTableIncludesTheScope` in [`internal/app/test/scope_test.go`](../internal/app/test/scope_test.go) |

## What warden shows

The `demo` data has two label sets:

| Set | Mode | Labels | On |
|---|---|---|---|
| `compartment` | `all` | `hr`, `finance` | Payroll includes both |
| `region` | `any` | `emea`, `amer` | Runbook includes both |

| Holder | Labels |
|---|---|
| Finance staff, a group | `hr`, `finance` |
| Engineering staff, a group | `emea` |
| Alice, Carol | `amer` |
| Finance reporter, a machine | `finance` |
| Hana, a labeler on the unit Finance | `hr`, `finance` |

To read Payroll, a caller needs both `hr` and `finance`. To read Runbook, it needs `emea` or `amer`.
Start the database and the service, and build `warden`, as the [README](../README.md#run-it) says,
then set these variables:

```sh
alice=5eed0001-0000-4000-8000-000000000001
carol=5eed0001-0000-4000-8000-000000000003
dave=5eed0001-0000-4000-8000-000000000004
reporter=5eed0001-0000-4000-8000-000000000006
grace=5eed0001-0000-4000-8000-000000000012
hana=5eed0001-0000-4000-8000-000000000014
runbook=5eed0003-0000-4000-8000-000000000003
payroll=5eed0003-0000-4000-8000-000000000006
```

Hana lists Payroll's labels, and Alice lists Runbook's:

```sh
bin/warden document label list "$payroll" --as "$hana"
bin/warden document label list "$runbook" --as "$alice" | jq -c '[.[] | [.name, .set, .mode]]'
```

```text
[
  {
    "name": "finance",
    "set": "compartment",
    "mode": "all"
  },
  {
    "name": "hr",
    "set": "compartment",
    "mode": "all"
  }
]
[["amer","region","any"],["emea","region","any"]]
```

Carol holds an operator grant on the whole service and `amer` alone, so Payroll's `compartment`
labels block her. The Finance reporter holds a reader grant on Finance and `finance` without `hr`.
Dave holds a reader grant on Runbook itself and no label from `region`. Each gets `404 Not Found`.
Grace holds no label of her own, and reads Payroll through Finance staff's labels:

```sh
bin/warden document get "$payroll" --as "$carol"
bin/warden document get "$payroll" --as "$reporter"
bin/warden document get "$runbook" --as "$dave"
bin/warden document get "$payroll" --as "$grace" | jq -c '[.title, .version]'
```

```text
warden document get: 404 Not Found
warden document get: 404 Not Found
warden document get: 404 Not Found
["Payroll",1]
```

Alice may not label Payroll, and Hana may not label Runbook, outside Finance. Both get `404`. Hana
may label Payroll, so an unknown label gets her a `409`:

```sh
bin/warden document label add "$payroll" hr --as "$alice"
bin/warden document label add "$runbook" hr --as "$hana"
bin/warden document label add "$payroll" legal --as "$hana"
```

```text
warden document label add: 404 Not Found
warden document label add: 404 Not Found
warden document label add: 409 Conflict: the label does not exist
```

Hana takes `hr` off Payroll, and taking it off again gets her a `409`. On the next read, the
Finance reporter passes `compartment` and reads Payroll, at the same version. Hana puts `hr` back,
and putting it on again gets her a `409`. The reporter loses Payroll again:

```sh
bin/warden document label remove "$payroll" hr --as "$hana"
bin/warden document label remove "$payroll" hr --as "$hana"
bin/warden document get "$payroll" --as "$reporter" | jq -c '[.title, .version]'
bin/warden document label list "$payroll" --as "$reporter" | jq -c '[.[] | [.name, .set, .mode]]'
bin/warden document label add "$payroll" hr --as "$hana"
bin/warden document label add "$payroll" hr --as "$hana"
bin/warden document get "$payroll" --as "$reporter"
```

```text
removed label "hr" from document 5eed0003-0000-4000-8000-000000000006
warden document label remove: 409 Conflict: the document does not include the label
["Payroll",1]
[["finance","compartment","all"]]
added label "hr" to document 5eed0003-0000-4000-8000-000000000006
warden document label add: 409 Conflict: the document already includes the label
warden document get: 404 Not Found
```

These runs use the default form, `recursive`. The [README](../README.md#the-same-list-by-caller)
shows each caller's document list with the labels in place.

## Limits

- **Nothing removes a label set or a label.** A held label and a document's labels can be taken
  off.
- **Only a service-wide manager follows label changes.** Each change to a document's labels, and
  each label-set, label, and held-label command, emits one event, which only a caller who manages
  access service-wide may follow, as [Access-change events](access-events.md) describes.
- **Labels aren't inherited.** A label on a unit blocks nothing beneath it, and the API labels
  documents only.
- **No test runs two transactions against the label functions.** A constraint refuses a row that
  another transaction adds between a function's check and its write, and that refusal aborts the
  caller's transaction; no test drives it.
- **The cost of the label step isn't covered here.** The planned `measurement` task times it within
  the predicate.
- **A label nobody holds can hide a document from everyone.** A labeler who adds a label it lacks
  loses the document, and only a caller who passes every set on it and may label it can take the
  label off. An administrator gives the label to such a caller, as
  [Access management](access-management.md#the-way-back) shows.
