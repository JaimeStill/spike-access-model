# Nested groups

**Result:** a group holds grants for its members, and a group can be a member of another group, at
any depth. A member holds the grants of every group that contains it, directly or through other
groups. The same scope predicate decides every list, total, single read, create, and rename, in two
forms: a recursive query over the memberships, or a closure table of groups within groups. The
service chooses the form at startup. Both forms read the same tables and give the same answers.

A group is a third kind of subject, beside `human` and `machine`. Its members are people, machines,
and other groups. Like the rest of the access model, groups live in
[`sdk/access`](../sdk/access/), which names no unit or document. The service has no route that
changes a group. The `demo` data adds its groups through `sdk/access`'s Go functions.

## The schema it adds

| Table | Holds |
|---|---|
| `access_subject` | the kind `group`, beside `human` and `machine` ([migration 0005](../sdk/access/migrations/0005_group.up.sql)) |
| `access_membership` | each group's direct members, a person, a machine, or a group ([migration 0006](../sdk/access/migrations/0006_membership.up.sql)) |
| `access_group_closure` | each group paired with itself and with each group that contains it, at any depth ([migration 0007](../sdk/access/migrations/0007_group_closure.up.sql)) |

The database refuses a membership whose container is not a group, and a closure row whose ends are
not both groups. Memberships are indexed in both directions: a group's members, and a member's
groups. Migration 0007 fills the closure from the memberships already stored, so a database migrated
before it can switch to the closure form at once.

## How each form decides

Both forms add one step, `holders`, to the predicate that
[One predicate decides](one-predicate.md) describes. `holders` is the caller and each group it
belongs to at any depth, each once. The grants of every holder then decide, through the same three
branches as before. Neither form reads the caller's kind.

- **Recursive.** [`scope.sql`](../sdk/access/patterns/scope.sql) builds `holders` with
  `WITH RECURSIVE` over `access_membership`. It starts at the caller and walks up from each member
  to its groups. `UNION` keeps each group once, so a group reached by two paths (a diamond) adds
  its grants once.
- **Closure.** [`closure/scope.sql`](../sdk/access/patterns/closure/scope.sql) builds `holders`
  from the caller's direct groups, joined to `access_group_closure`. No step recurses. The rest of
  the pattern is the recursive form's, word for word.

`access.Patterns` and `access.New` each take the form. The service reads it from the `access.form`
setting, or `APP_ACCESS_FORM`, which is `recursive` (the default) or `closure`. Any other value
stops the service at startup with an error that names both. Both forms read the same database, so
the service can switch forms between starts.

## Cycles

A membership that would make a group contain itself is refused as `ErrCycleRefused`, and nothing is
written. The check runs before the insert, so the caller's transaction stays usable.

- **Recursive.** [`closes_cycle.sql`](../sdk/access/statements/closes_cycle.sql) walks up from the
  group through the groups that contain it, and refuses when the new member is among them.
- **Closure.** [`closes_cycle_in_closure.sql`](../sdk/access/statements/closes_cycle_in_closure.sql)
  is one lookup: it refuses when the new member is the group or contains it. The group's pair with
  itself answers "a group as its own member" with the same lookup.

A membership in a person or a machine is refused as `ErrGroupRefused` in both forms.

## Keeping the closure

`Store.AddSubject`, `Store.AddMembership`, and `Store.RemoveMembership` keep the closure current in
both forms, so the service can switch forms without a rebuild. Each runs its closure statements
after the row it adds or removes, in the caller's transaction:

- **A new group.** `Store.AddSubject` adds its pair with itself.
- **Adding a group to a group.** [`link_nesting.sql`](../sdk/access/statements/link_nesting.sql)
  pairs the container and every group that contains it with the new member and every group the
  member contains. A pair another path already formed is left as it is.
- **Removing a group from a group.**
  [`unlink_nesting.sql`](../sdk/access/statements/unlink_nesting.sql) deletes every pair the
  removal may break. [`relink_nesting.sql`](../sdk/access/statements/relink_nesting.sql) then
  restores each pair that a remaining membership still forms. It joins the pairs the delete kept
  across one membership, so it walks no path and counts none.
- **A person or a machine** joins or leaves a group with the membership row alone. The closure holds
  groups only.

## The lock

A change whose member is a group first takes a transaction-scoped advisory lock
([`lock_nesting.sql`](../sdk/access/statements/lock_nesting.sql)), so such changes take turns and
two concurrent changes can't together form a cycle. The change skips the lock only when its member
is a person or a machine the transaction can see. A member created in another transaction that
hasn't committed is invisible, so a change naming it takes the lock too. A change whose member is a
person or a machine waits for no other.

The cycle check and the closure upkeep rely on READ COMMITTED, PostgreSQL's default. Each statement
after the lock then reads what the change before it committed.

## The tests that prove it

`mise run integration` runs the tests below on PostgreSQL, except the last two, which
`mise run check` runs without a database. Each integration test runs under both forms unless the
claim says otherwise.

| Claim | Test |
|---|---|
| The built `warden` gets these answers from the built service as members of nested groups in the `demo` data: Frank through the diamond, Grace, and the Backup agent page through units and documents with their totals and read a document; Frank renames a document in Storage, the Backup agent reads the new title, and Grace and the Backup agent can't rename it | `TestWarden_ActsAsMembersOfNestedGroups` in [`warden_test.go`](../integration/warden_test.go) |
| Every caller in the `demo` data, the groups among them, gets the lists, totals, single reads, renames, and creates its grants allow | `TestDemo_EachCallerDoesWhatItsGrantsAllow` in [`demo_test.go`](../integration/demo_test.go) |
| A person and a machine in a group read and rename what the group's grants allow, and lose it when removed | `TestGroups_AMemberReadsAndRenamesWhatItsGroupGrants` in [`group_test.go`](../integration/group_test.go) |
| A member of nested groups holds the grants of every level, keeps them while one path of a diamond remains, and loses them when both go | `TestGroups_AMemberOfNestedGroupsHoldsTheGrantsOfEveryLevel` in the same file |
| A group as the caller holds its own grants and those of the groups that contain it | `TestGroups_AGroupAsTheCallerHoldsItsOwnGrantsAndItsContainers` in the same file |
| One database gives every `demo` caller the same answers under either form | `TestGroups_OneDatabaseAnswersAlikeUnderEitherForm` in the same file |
| The setting chooses the form: with one closure pair removed, only the closure form loses the grant | `TestGroups_TheSettingChoosesTheForm` in the same file |
| A form other than `recursive` or `closure` stops the service at startup | `TestConfig_AnUnknownAccessFormRefusesToStart` in [`config_test.go`](../integration/config_test.go) |
| A group reaches resources through groups nested at any depth | `TestScope_ReachesThroughGroupsNestedAtAnyDepth` in [`nesting_test.go`](../sdk/access/test/nesting_test.go) |
| A diamond reaches each resource once until both paths go | `TestScope_ADiamondReachesEachResourceOnceUntilBothPathsGo` in the same file |
| A membership that would close a cycle is refused and writes nothing | `TestAddMembership_RefusesACycleAndWritesNothing` in the same file |
| Concurrent nestings take turns, so they can't together close a cycle | `TestAddMembership_ConcurrentNestingsTakeTurns` in the same file |
| Through random membership adds and removes, both forms match a model computed in Go, and the closure matches the memberships | `TestScope_MatchesAModelThroughRandomMembershipChanges` in the same file |
| A person's or a machine's membership writes no closure row | `TestMemberships_APersonOrAMachineWritesNoClosureRow` in the same file |
| Pages and totals count a resource reached through a group once | `TestScope_PagesAndTotalsCountAResourceReachedThroughAGroupOnce` in [`postgres_test.go`](../sdk/access/test/postgres_test.go) |
| Migration 0007 fills the closure from the memberships already stored | `TestMigrations_TheGroupClosureStartsFromTheMembershipsThere` in the same file |
| The `demo` data's groups are added through `sdk/access`, so the closure is kept | `TestSeed_TheDemoStateNestsGroupsThroughTheStore` in [`data/test/seed_test.go`](../data/test/seed_test.go) |
| The two forms share their parameters and differ only in how they find groups | `TestScope_BothFormsShareTheirParametersAndAllButHowTheyFindGroups` in [`access_test.go`](../sdk/access/test/access_test.go) |
| No statement over a unit or document leaves out the predicate, and the closure form's predicate reads the closure while the recursive form's doesn't | `TestStatements_EachOverADomainTableIncludesTheScope` in [`internal/app/test/scope_test.go`](../internal/app/test/scope_test.go) |

## What warden shows

The `demo` data nests four groups two deep, with a diamond:

| Group | Grant | Members |
|---|---|---|
| Staff | reader on the document Handbook | Engineering staff, Finance staff |
| Engineering staff | reader on the unit Engineering | On call, the Backup agent (a machine) |
| Finance staff | reader on the unit Finance | On call, Grace |
| On call | editor on the unit Storage | Frank |

Frank is in On call, which is in both Engineering staff and Finance staff, which are both in Staff.
Start the database and the service, and build `warden`, as the [README](../README.md#run-it) says,
then set these variables:

```sh
frank=5eed0001-0000-4000-8000-000000000011
grace=5eed0001-0000-4000-8000-000000000012
backup=5eed0001-0000-4000-8000-000000000013
backup_plan=5eed0003-0000-4000-8000-000000000004
```

Under the default form, `recursive`, list as each member:

```sh
bin/warden unit list --as "$frank" | jq -c '[.total, .items[].name]'
for caller in $frank $grace $backup; do
  bin/warden document list --as "$caller" | jq -c '[.total, .items[].title]'
done
```

```text
[4,"Engineering","Platform","Storage","Finance"]
[6,"Handbook","Roadmap","Runbook","Backup plan","Budget","Payroll"]
[3,"Handbook","Budget","Payroll"]
[4,"Handbook","Roadmap","Runbook","Backup plan"]
```

Frank reads Handbook through Staff, two levels up, and Budget through Finance staff. The diamond
gives him Staff's grant by two paths, and Handbook still appears and counts once. Frank and
Grace read Payroll, which includes the labels `hr` and `finance`, because Finance staff holds both
and a member holds the labels of every group that contains it. The Backup agent reads Runbook through
Engineering staff's label `emea`. [Label sets](label-sets.md) explains labels. Frank renames
Backup plan, in Storage, through On call's editor grant. The Backup agent reads the new title
through Engineering staff. Grace can't rename it, and gets `404 Not Found`:

```sh
bin/warden document rename "$backup_plan" --version 1 --title "Backup plan, recursive" --as "$frank"
bin/warden document get "$backup_plan" --as "$backup" | jq -c '[.title, .version]'
bin/warden document rename "$backup_plan" --version 2 --title Mine --as "$grace"
```

```text
renamed document 5eed0003-0000-4000-8000-000000000004, now at version 2
["Backup plan, recursive",2]
warden document rename: 404 Not Found
```

Stop the service with Ctrl+C and start it again under the closure form, on the same database:

```sh
APP_ACCESS_FORM=closure mise run serve
```

The lists give the same totals and titles, with Backup plan's new title. Frank renames it again from
version 2:

```sh
bin/warden document rename "$backup_plan" --version 2 --title "Backup plan, closure" --as "$frank"
bin/warden document get "$backup_plan" --as "$backup" | jq -c '[.title, .version]'
```

```text
renamed document 5eed0003-0000-4000-8000-000000000004, now at version 3
["Backup plan, closure",3]
```

## Limits

- **The cost of each form isn't covered here.** Both forms give the same answers. Which one reads
  faster, and what a membership change costs in each, waits for the planned `measurement` task.
- **Both forms keep the closure.** The recursive form never reads it, but its membership changes
  still write it, so the service can switch forms between starts.
- **Changes that nest groups take turns** across the whole database, through one advisory lock.
- **The cycle check and the upkeep rely on READ COMMITTED.** No test runs a membership change at
  another isolation level.
- **Nothing adds or removes a membership through the API or `warden`.** Only the seed and
  `sdk/access`'s Go functions do.
