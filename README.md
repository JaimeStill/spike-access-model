# spike-access-model

This spike tests whether authorization evaluated as SQL, in a service's own database, can carry
document sharing with no relationship store. [context/README.md](context/README.md) has the question
and the evidence it needs.

The service stores organization units, which nest, and documents, each in one unit. `warden` is the
command-line client for its API. Every API request names its caller by UUID. Lists, their totals,
and single reads show only what the caller's grants let it read, and creates and the rename need a
grant that allows them. Creating something gives its creator no grant.

## Run it

You need Docker and [mise](https://mise.jdx.dev), activated in your shell. From the repository's
root, install the tools, start PostgreSQL, and start the service on 127.0.0.1:8085:

```sh
mise install
mise run db:up
cp secrets.example.json secrets.json
mise run serve
```

`mise run serve` uses the local configuration, whose `admin.seed` adds the `demo` units, documents,
people, machine, and grants in `data/seeds/demo.json` at every start. It leaves rows that already
exist as they are.

In a second terminal, also at the root, build `warden` and name the callers. `--as` gives a
command's caller:

```sh
go build -C tools/warden -o ../../bin/warden ./cmd/warden
alice=5eed0001-0000-4000-8000-000000000001
bob=5eed0001-0000-4000-8000-000000000002
carol=5eed0001-0000-4000-8000-000000000003
dave=5eed0001-0000-4000-8000-000000000004
erin=5eed0001-0000-4000-8000-000000000005
reporter=5eed0001-0000-4000-8000-000000000006
```

A reader reads units and documents, an editor also creates and renames documents, and an operator
also creates units. A grant on a unit covers everything beneath it:

| Caller | Grants |
|---|---|
| Alice | editor on the unit Engineering |
| Bob | reader on the document Budget |
| Carol | operator on the whole service |
| Dave | reader on the root unit Northwind, editor on the unit Platform, reader on the document Runbook |
| Erin | none |
| Finance reporter, a machine | reader on the unit Finance |

### The same list, by caller

```sh
for caller in $alice $bob $carol $dave $erin $reporter; do
  bin/warden document list --as "$caller" | jq -c '[.total, .items[].title]'
done
```

Each line is the list's total, then its titles. Dave's grants overlap, and each document still
appears and counts once:

```text
[3,"Roadmap","Runbook","Backup plan"]
[1,"Budget"]
[6,"Handbook","Roadmap","Runbook","Backup plan","Budget","Payroll"]
[6,"Handbook","Roadmap","Runbook","Backup plan","Budget","Payroll"]
[0]
[2,"Budget","Payroll"]
```

A page's `next` is the cursor that `--cursor` takes to read the following page. The cursor carries
no access: here Carol's shows the Finance reporter only what the reporter may read, with its own
total:

```sh
next=$(bin/warden document list --size 1 --as "$carol" | jq -r .next)
bin/warden document list --cursor "$next" --as "$carol" | jq -c '[.total, .items[].title]'
bin/warden document list --cursor "$next" --as "$reporter" | jq -c '[.total, .items[].title]'
```

### What a refusal looks like

Name three units and three documents from the `demo` data:

```sh
northwind=5eed0002-0000-4000-8000-000000000001
engineering=5eed0002-0000-4000-8000-000000000002
finance=5eed0002-0000-4000-8000-000000000005
roadmap=5eed0003-0000-4000-8000-000000000002
budget=5eed0003-0000-4000-8000-000000000005
payroll=5eed0003-0000-4000-8000-000000000006
```

Bob reads the one document he was granted. Its neighbor in the same unit, and the unit itself,
answer `404 Not Found`, as an ID that doesn't exist does:

```sh
bin/warden document get "$budget" --as "$bob"
bin/warden document get "$payroll" --as "$bob"
bin/warden unit get "$finance" --as "$bob"
```

A rename takes the version you last read. Alice's first rename advances the document to version 2,
so her second gets `412 Precondition Failed`. Dave can read the document but not rename it, so he
gets `404 Not Found`, whatever version he sends:

```sh
bin/warden document rename "$roadmap" --version 1 --title "Next year" --as "$alice"
bin/warden document rename "$roadmap" --version 1 --title "Last year" --as "$alice"
bin/warden document rename "$roadmap" --version 1 --title "My year" --as "$dave"
bin/warden document rename "$roadmap" --version 2 --title "My year" --as "$dave"
```

Alice may create documents in Engineering. In Finance she gets `409 Conflict: the unit does not
exist`, as for a unit that doesn't:

```sh
bin/warden document create --unit "$engineering" --title Design --as "$alice"
bin/warden document create --unit "$finance" --title Design --as "$alice"
```

Creating a unit needs an operator's grant, and creating a root unit needs one on the whole service.
Dave gets a `409` under a parent and `403 Forbidden` at the root, and Carol creates both:

```sh
bin/warden unit create --name Legal --parent "$northwind" --as "$dave"
bin/warden unit create --name Contoso --as "$dave"
bin/warden unit create --name Legal --parent "$northwind" --as "$carol"
bin/warden unit create --name Contoso --as "$carol"
```

`bin/warden --help` lists the commands. The service's terminal shows a `caller` record for each
request `warden` sends. [One predicate decides](docs/one-predicate.md) explains how the service
reaches these answers and what proves them.

### Clean up

Stop the service with Ctrl+C, then delete the database and its data:

```sh
mise run db:reset
```

`mise run db:down` stops the database and keeps the data.

## Test it

```sh
mise run check
mise run integration
```

The check builds, lints, and tests the code, and needs no database. The integration task needs
Docker: it tests `sdk/access`, and the built `warden` against the built service, on a throwaway
PostgreSQL, which it removes whether the tests pass or fail. The spike has no CI, so run both
yourself.
