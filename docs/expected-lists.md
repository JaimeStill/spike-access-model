# Every list matches

**Result:** on generated data, every list page and total checked equals an expected result computed
without SQL, at 2,000, 100,000, and 1 million documents. Seventeen readers, from one who holds
nothing to a service-wide `operator`, list units and documents through the service's API in both
group forms. At the two full sizes each reader's whole lists are checked in 10,000-row pages, and
100-row pages are only sampled. A reader whose reach is fixed gets the same lists at both full
sizes.

The expected lists come from an evaluator in Go,
[`dataset/evaluator`](../dataset/evaluator/doc.go), over rows that [`dataset`](../dataset/doc.go)
generates. The same rows are loaded into PostgreSQL, and the proof compares what the service returns
with what the evaluator computed. Each row is compared in full: every field, in order.

## The data

A fixed seed always generates the same rows. The 1 million size holds every row of the 100,000
size.

| | 100,000 | 1 million |
|---|---|---|
| Organizations (root units) | 4 | 10 |
| Documents in the largest | 50,000 | 500,000 |
| Units, up to six deep | 1,000 | 10,000 |
| People and machines | 5,000 | 50,000 |
| Groups, the largest nesting 500 in five levels | 700 | 7,000 |
| Documents with grants of their own | 20,000 | 200,000 |
| Grants on single documents | 60,000 | 600,000 |
| Labeled documents | 10,000 | 100,000 |

The 2,000 size has the same shape, scaled down. **The shares are assumptions, not measured usage.**
One document in five is shared, with one to five holders. One in ten is labeled: 40% of those with
`all` labels only, 40% with `any` only, and 20% with both.

The readers cover each way to reach a document: a grant on the document, on a unit, or on the whole
service, held by a person, by a machine, or by a group. One belongs to nested groups and one to 100
groups. One overlaps its own grants. Two hold the same unit grant, one with the labels and one
without. Two read nothing: one holds no grant, and one is a service-wide `administrator`. These are
the sixteen named readers, and the constants in [`readers.go`](../dataset/readers.go) describe each.

The seventeenth has no name in the data. Each of the sixteen holds every label its documents need
from an `all` set, or none, so none of them shows whether an `all` set asks for every label. The
proof adds a person who holds some but not all, directly or through a group. Its output calls that
reader `part-of-an-all-set`.

- **How the person is chosen.** The evaluator lists each unnamed person's documents twice: once by
  the rules, and once with every `all` set marked `any`. The first person, in the order generated,
  whose second list is longer is the reader. The proof fails if there is none.
- **What that guarantees.** The extra documents are ones the person's grants reach and only a partly
  held `all` set blocks. A service that treated `all` as `any` would return them, and the lists
  would differ.

| | 2,000 | 100,000 | 1 million |
|---|---|---|---|
| Documents the person reads | 217 | 919 | 919 |
| Documents only a partly held `all` set blocks | 1 | 5 | 5 |

The person is the same at 100,000 and 1 million, and another at 2,000.

## What the two sides share

The evaluator states the access rules a second time, from this project's documentation. It starts
from the base facts: parents, memberships, grants, roles, and labels. It reads no database and no
closure table, and has its own table of which roles read. It imports `dataset` and the standard
library alone, so it shares no code with [`sdk/access`](../sdk/access/).

The two sides still share the documentation. A rule misread the same way on both would match and be
wrong. The `demo` data guards against that: its answers are written by hand, and the evaluator and
the service must each reproduce them.

## What is compared

**At 2,000 documents**, inside `mise run integration`:

- every page at the service's 100-row limit, by number, and by cursor wherever the sort gives one
- every sort field in both directions, sorts on two fields, and mixed directions
- titles that repeat from one page to the next, and the missing parent of a root unit
- documents filtered by unit, by title pattern, and by both

**At 100,000 and 1 million documents**, in `mise run integration:standing`:

- the whole of each list by cursor, in 10,000-row pages, with the service's page limit raised to
  that by configuration
- the first, middle, and last 100-row pages by number, and the middle and last again by the cursor
  of the page before
- units by `id` and by name, and documents by `id` and by descending title

Both compare the rows, the total on every page, whether more rows follow, and whether the page gives
a cursor.

The proof was also run against a service whose predicate was changed to be wrong. With `all` sets
treated as `any`, it fails in both forms, at 2,000 and at 100,000 documents. Only the seventeenth
reader's lists differ at 2,000, and at 100,000 that reader alone was run. With `any` sets treated as
`all`, it fails in both forms at 2,000, on the reader who belongs to nested groups.

For fixed reach, the proof keeps every row the service returned in the 100,000 walk and compares it
with the row in the same place in the 1 million walk. It compares the service with itself here, not
with the evaluator. This covers thirteen readers. The other four are the reader of the largest
organization, who gets a second grant at 1 million, and the three service-wide readers.

## The tests that prove it

`mise run check` runs the tests in `dataset/` without a database. `mise run integration` runs the
next three on a throwaway PostgreSQL, and `mise run integration:standing` runs the last.

| Claim | Test |
|---|---|
| One seed always generates the same rows | `TestGenerate_PinsTheSeededRows` in [`dataset_test.go`](../dataset/test/dataset_test.go) |
| Each size holds the counts above, and 1 million holds every row of 100,000 | `TestGenerate_HoldsTheCounts` and `TestGenerate_GrownSizeContainsTheSmallerAndLeavesItAlone` in the same file |
| The evaluator gives the `demo` answers written by hand | `TestDemo_EachCallerReadsTheHandWrittenAnswers` in [`demo_test.go`](../dataset/evaluator/test/demo_test.go) |
| The evaluator's totals at each size are those the data's shape gives by arithmetic, such as 900,000 documents for the service-wide `reader` at 1 million and 1,000,000 for the `operator` | `TestGenerated_TotalsFollowFromTheShape` in [`generated_test.go`](../dataset/evaluator/test/generated_test.go) |
| The service gives the `demo` answers written by hand | `TestDemo_EachCallerDoesWhatItsGrantsAllow` in [`demo_test.go`](../integration/demo_test.go) |
| The loader's bulk copy adds the rows that `sdk/access`'s functions add one at a time | `TestDataset_TheBulkCopyAddsWhatTheProductionFunctionsAdd` in [`dataset_test.go`](../integration/dataset_test.go) |
| At 2,000 documents, every reader's lists match on every page | `TestDataset_EveryReadersListsMatchTheEvaluator` in [`dataset_list_test.go`](../integration/dataset_list_test.go) |
| At both full sizes, every reader's lists match, readers of fixed reach get the same lists, and the databases are left as they were loaded | `TestStanding_EveryReadersListsMatchTheEvaluatorAtBothSizes` in [`standing_test.go`](../integration/standing_test.go) |

## Run the full-size proof

Start the development PostgreSQL and NATS and load both sizes, then run it:

```sh
mise run db:up
mise run db:load 100k
mise run db:load 1m
mise run integration:standing
```

The proof first compares every loaded table with the generator's rows, and checks that the database
is migrated and analyzed. It fails, and names the command to run, when a database is missing or
holds anything else, such as a `demo` row. It only reads, and it makes the same comparison again at
the end. The databases and containers stay up.

These are from this machine's development PostgreSQL. The pages, the slowest page, and the run time
below are from the first full run, which covered the sixteen named readers. The seventeenth was
added to the proof after that run. It has been run on its own at both sizes, in 28 seconds, and adds
40 pages at each.

| | 100,000 | 1 million |
|---|---|---|
| Load time | 5.2 to 7.1 seconds | 49.5 to 60.3 seconds |
| Database size | 61 MB | 527 MB |
| Pages the proof read | 744 | 1,608 |
| Slowest page | 0.74 seconds | 18.1 seconds |

That run took 85 minutes. The proof prints each page's time and fails none for being slow, up to a
limit of ten minutes a page. **These times show what the proof costs, not how fast the service is.**
They are single readings, many of them of pages a hundred times the service's limit. The
`measurement` task reports latency.

## Limits

- **100-row pages are only sampled at the full sizes.** At most five such pages of each list are
  read. Every row is still checked, in the 10,000-row pages.
- **Filters, and the other sorts, are proven at 2,000 documents only.**
- **Some sorts page by number only.** sqlate gives no cursor for a sort that mixes directions, or
  for one on a unit's `parent_id`, which can be null. Their pages are checked by number.
- **One reader at each size holds only part of an `all` set.** It proves the rule on the few
  documents in the table above. [Label sets](label-sets.md) lists the tests that cover this rule.
- **Single reads and commands aren't run at the full sizes.**
- **The data is one shape from one seed.** It says nothing about how real usage is spread.
