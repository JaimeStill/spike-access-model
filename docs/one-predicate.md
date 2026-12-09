# One predicate decides

**Result:** one SQL predicate decides unit, document, and service-wide grants, for people and
machines alike, on every list, total, single read, create, and rename in this service. No Go code
filters rows after a query, and no separate check runs before one.

The service stores units, which nest, and documents, each in one unit. The predicate and its tables
are in the [`sdk/access`](../sdk/access/) package, which refers to neither units nor documents, only
to resources. The service adds a resource for each unit and document.

## How it decides

A subject holds a capability on a resource when one of its grants has a role with that capability,
and the grant is one of these:

- on the resource itself
- on the resource's parent, or any ancestor of that parent
- service-wide

The subject must also pass the labels on the resource. A label blocks a subject that doesn't hold
the labels it needs, whichever grant reaches the resource. [Label sets](label-sets.md) explains
the rule and its step in the predicate.

The predicate is a sqlate pattern, [`scope.sql`](../sdk/access/patterns/scope.sql): SQL text that
sqlate copies into each statement that includes it. It takes a subject and a capability and selects
the IDs of the resources on which the subject holds that capability, with one branch for each of
those cases. A statement tests its own ID column against the pattern:

```sql
WHERE id IN ({{> access.scope}})
```

- **Reads.** Units and documents each have one read model, a `SELECT` that includes the pattern. The
  list, its total, and the read by ID all wrap that `SELECT`.
- **The rename.** The update includes the pattern. When it changes no row, a second statement reads
  the version to tell a stale version from a missing document, and it includes the pattern too.
- **Creates.** A create adds the new resource, then inserts the unit or document only if the pattern
  selects that resource. A new resource has no grant of its own, so only its ancestors' grants and
  service-wide grants can match. For a root unit, only service-wide grants can. A refusal rolls back
  both rows.

The predicate never reads the subject's kind, human or machine. A caller whose ID has no subject
gets the same answers as a subject with no grants.

## The schema it needs

| Table | Holds |
|---|---|
| `access_subject` | an ID and a kind, `human` or `machine` |
| `access_resource` | an ID, an optional parent, and whether it can contain others |
| `access_resource_closure` | each container paired with itself and with each of its ancestors |
| `access_role`, `access_capability`, `access_role_capability` | the roles, and the capabilities each one has |
| `access_grant` | a subject, a role, and a resource, or no resource for a service-wide grant |

The closure holds containers only, so a document adds one resource row and no closure rows, however
deep its unit is.

The service's [own migration](../data/migrations/0003_resource.up.sql) links its tables to these.
Units and documents reuse their resources' IDs, and foreign keys on the ID and parent together make
the database refuse a document or child unit whose parent differs from its resource's. The same
migration adds the roles `reader`, `editor`, and `operator`.

## What a refused caller gets

| Request | Outside the caller's grants |
|---|---|
| List units or documents | `200` with only the readable rows and their total, or no rows and a total of 0 |
| Read a unit or document | `404`, the same as for an unknown ID |
| Rename a document | `404`, the same as for an unknown ID, at any version |
| Create a document, or a unit under a parent | `409`, the same as for a unit that doesn't exist |
| Create a root unit | `403`, because there is no row to hide |

A caller who may rename a document still gets `412` for a stale version. A caller refused a create
never learns that a name is taken, because the insert that would report it has no row to insert.

## The tests that prove it

`mise run integration` runs the tests below on PostgreSQL, except the last, which `mise run check`
runs without a database. The [README](../README.md#run-it) shows the same answers by hand.

| Claim | Test |
|---|---|
| The built `warden` gets these answers from the built service as each caller in the `demo` data: a unit editor, a document reader, a service-wide operator, a caller with overlapping grants, one with none, and a machine that reads a unit | `TestDemo_EachCallerDoesWhatItsGrantsAllow` in [`demo_test.go`](../integration/demo_test.go) |
| Each kind of grant, held by a person and by a machine, decides lists, totals, filters, pages, and single reads, and a row that several grants cover appears and counts once | `TestReads_ShowWhatTheGrantsReach` in [`scope_test.go`](../integration/scope_test.go) |
| A cursor continues under the grants of the caller who sends it | `TestReads_ACursorContinuesUnderItsSendersScope` in the same file |
| Each kind of grant, held by a person and by a machine, decides renames and creates, and a refusal matches the answer for an unknown ID | `TestCommands_RunWhereTheGrantsReach` in [`command_test.go`](../integration/command_test.go) |
| A refused caller never learns that a name is taken | `TestCommands_ARefusedCallerNeverLearnsANameIsTaken` in the same file |
| Creating something gives its creator no grant | `TestCommands_ACreatorGetsNoGrant` in the same file |
| The predicate works over resources that are neither units nor documents | `TestScope_SelectsWhatTheGrantsReach` in [`postgres_test.go`](../sdk/access/test/postgres_test.go) |
| The database refuses a document or child unit whose parent differs from its resource's | `TestResources_TheDatabaseRefusesARowItsResourceDisagreesWith` in [`resource_test.go`](../integration/resource_test.go) |
| No statement over a unit or document leaves out the predicate, except the inserts that add the `demo` data | `TestStatements_EachOverADomainTableIncludesTheScope` in [`internal/app/test/scope_test.go`](../internal/app/test/scope_test.go) |

## Limits

- **The tree is stored twice**, in the service's tables and in `access_resource`. The database
  doesn't refuse a root unit whose resource has a parent, because PostgreSQL skips a foreign key
  when one of its columns is null. Grants on that parent would then reach the unit. The service's
  create can't cause this, because it copies the parent from the resource.
- **Nothing moves or deletes a resource.** Closure rows are only ever added, so the cost of keeping
  them correct through a move is unknown.
- **No capability check runs before the statement.** Section 2 of `context/auth-strategy.md` in
  [standards-lab/org](https://github.com/standards-lab/org) answers `403` to a caller who lacks the
  capability altogether. Here that caller gets the answers above, so that `403` is untested.
- **A caller who can read a unit or document but not act on it is told it doesn't exist.** The `404`
  and `409` hide rows from callers who can't see them, and they mislead callers who can.
- **The pattern can select an ID more than once**, when several grants cover it. It is safe only
  inside `IN`. A statement that joined to it or counted it directly would repeat rows.
- **The pattern can't refer to the statement around it.** sqlate's includes take no arguments, so
  the pattern can't name a table alias that each statement chooses. It selects IDs on its own
  instead.
- **Latency isn't covered here.** The planned `measurement` task reports it, with query plans, at
  100,000 and 1 million documents.
