# spike-access-model

This spike tests whether authorization evaluated as SQL, in a service's own database, can carry
document sharing with no relationship store. [context/README.md](context/README.md) has the question
and the evidence it needs.

The service stores organization units, which nest, and documents, each in one unit. `warden` is the
command-line client for its API. Every API request names its caller by UUID. Lists, their totals,
and single reads show only what the caller's grants let it read, and creates and the rename need a
grant that allows them. Creating something gives its creator no grant.

## Run it

You need Docker and [mise](https://mise.jdx.dev), activated in your shell. From the repository's root,
install the tools, start PostgreSQL, and start the service on 127.0.0.1:8085:

```sh
mise install
mise run db:up
cp secrets.example.json secrets.json
mise run serve
```

`mise run serve` uses the local configuration, whose `admin.seed` adds the `demo` units, documents,
people, machine, and grants in `data/seeds/demo.json` at every start. It leaves rows that already
exist as they are.

In a second terminal, also at the root, build `warden` and choose a caller. This one is Carol, whose
grant in the `demo` data covers the whole service:

```sh
go build -C tools/warden -o ../../bin/warden ./cmd/warden
export WARDEN_AS=5eed0001-0000-4000-8000-000000000003
```

Create a unit and two documents in it. A create prints the new ID, which `cut` keeps for the next
command:

```sh
unit=$(bin/warden unit create --name Acme | cut -d ' ' -f 3)
document=$(bin/warden document create --unit "$unit" --title Plan | cut -d ' ' -f 3)
bin/warden document create --unit "$unit" --title Budget
```

List the units, then read the second page of the unit's documents, one to a page, first by number and
then by cursor. In a list's output, `total` counts every match, and `next` is the cursor that
`--cursor` takes to read the following page:

```sh
bin/warden unit list
bin/warden document list --unit "$unit" --size 1 --page 2
next=$(bin/warden document list --unit "$unit" --size 1 | jq -r .next)
bin/warden document list --unit "$unit" --size 1 --cursor "$next"
```

Rename a document, giving the version you last read. The service refuses the second rename, because
the first one advanced the document to version 2:

```sh
bin/warden document rename "$document" --version 1 --title "Final plan"
bin/warden document rename "$document" --version 1 --title "Stale plan"
bin/warden document get "$document"
```

`bin/warden --help` lists the commands. The service's terminal shows a `caller` record for each
request `warden` sends. Stop the service with Ctrl+C, then delete the database and its data:

```sh
mise run db:reset
```

`mise run db:down` stops the database and keeps the data.

## Test it

```sh
mise run check
mise run integration
```

The check builds, lints, and tests the code, and needs no database. The integration task needs Docker:
it tests `sdk/access`, and the built `warden` against the built service, on a throwaway PostgreSQL,
which it removes whether the tests pass or fail. The spike has no CI, so run both yourself.
