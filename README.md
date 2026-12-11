# spike-access-model

This spike tests whether authorization evaluated as SQL, in a service's own database, can support
document sharing with no relationship store. [context/README.md](context/README.md) has the question
and the evidence it needs.

The service stores organization units, which nest, and documents, each in one unit. `warden` is the
command-line client for its API. Every API request names its caller by UUID. Lists, their totals,
and single reads show only what the caller's grants let it read, and a create, a rename, or a share
needs a grant that allows it. A document's labels block a caller that doesn't hold the labels they
require, whatever its grants. Creating something gives its creator no grant.

## Run it

You need Docker and [mise](https://mise.jdx.dev), activated in your shell. From the repository's
root, install the tools, start PostgreSQL and NATS, and start the service on 127.0.0.1:8085:

```sh
mise install
mise run db:up
cp secrets.example.json secrets.json
mise run serve
```

`mise run serve` uses the local configuration, whose `admin.seed` setting adds the `demo` data in
`data/seeds/demo.json` at every start. Rows that already exist stay unchanged.

The `access.form` setting chooses how the service follows groups nested in groups: `recursive`, the
default, walks the memberships with a recursive query, and `closure` reads a table of groups within
groups. `APP_ACCESS_FORM` overrides it. Both forms read the same database and give the same answers.
[Nested groups](docs/nested-groups.md) explains both.

In a second terminal at the root, build `warden` and set a variable to each caller's ID. The
`--as` flag names a command's caller:

```sh
go build -C tools/warden -o ../../bin/warden ./cmd/warden
alice=5eed0001-0000-4000-8000-000000000001
bob=5eed0001-0000-4000-8000-000000000002
carol=5eed0001-0000-4000-8000-000000000003
dave=5eed0001-0000-4000-8000-000000000004
erin=5eed0001-0000-4000-8000-000000000005
reporter=5eed0001-0000-4000-8000-000000000006
frank=5eed0001-0000-4000-8000-000000000011
grace=5eed0001-0000-4000-8000-000000000012
backup=5eed0001-0000-4000-8000-000000000013
hana=5eed0001-0000-4000-8000-000000000014
ivan=5eed0001-0000-4000-8000-000000000015
```

Each grant gives its caller a role. A reader reads units and documents, an editor also creates,
renames, and shares documents, and an operator also creates units and changes documents' labels. A
labeler reads units and documents and changes documents' labels. An administrator manages access and
reads no unit or document. A grant on a unit covers the unit and everything beneath it. A grant to a
group covers its members, and the members of any group inside it:

| Caller | Grants |
|---|---|
| Alice | editor on the unit Engineering |
| Bob | reader on the document Budget |
| Carol | operator on the whole service |
| Dave | reader on the root unit Northwind, editor on the unit Platform, reader on the document Runbook |
| Erin | none |
| Finance reporter, a machine | reader on the unit Finance |
| Frank | none of his own; a member of the group On call |
| Grace | none of her own; a member of the group Finance staff |
| Backup agent, a machine | none of its own; a member of the group Engineering staff |
| Hana | labeler on the unit Finance |
| Ivan | administrator on the whole service |

The groups nest two deep:

| Group | Grants | Members |
|---|---|---|
| Staff | reader on the document Handbook | Engineering staff, Finance staff |
| Engineering staff | reader on the unit Engineering | On call, Backup agent |
| Finance staff | reader on the unit Finance | On call, Grace |
| On call | editor on the unit Storage | Frank |

Two documents include labels. Payroll includes `hr` and `finance`, from the set `compartment`, whose
mode is `all`, so a reader needs both. Runbook includes `emea` and `amer`, from the set `region`,
whose mode is `any`, so a reader needs one. A caller holds its own labels and those of every group
that contains it:

| Holder | Labels |
|---|---|
| Finance staff, a group | `hr`, `finance` |
| Engineering staff, a group | `emea` |
| Alice, Carol | `amer` |
| Finance reporter, a machine | `finance` |
| Hana | `hr`, `finance` |

### The same list, by caller

```sh
for caller in $alice $bob $carol $dave $erin $reporter $frank $grace $backup $hana; do
  bin/warden document list --as "$caller" | jq -c '[.total, .items[].title]'
done
```

Each line is one caller's total, then the titles. Dave's grants overlap, and Frank reaches Staff's
grant through both of On call's groups. Each document still appears and counts once. Labels block
Payroll from Carol, Dave, and the Finance reporter, and Runbook from Dave, although their grants
reach those documents. Frank, Grace, and Hana read Payroll because they hold `hr` and `finance`:

```text
[3,"Roadmap","Runbook","Backup plan"]
[1,"Budget"]
[5,"Handbook","Roadmap","Runbook","Backup plan","Budget"]
[4,"Handbook","Roadmap","Backup plan","Budget"]
[0]
[1,"Budget"]
[6,"Handbook","Roadmap","Runbook","Backup plan","Budget","Payroll"]
[3,"Handbook","Budget","Payroll"]
[4,"Handbook","Roadmap","Runbook","Backup plan"]
[2,"Budget","Payroll"]
```

A page's `next` is the cursor that `--cursor` takes to read the following page. A cursor gives its
sender no access. When the Finance reporter sends Carol's, it gets only what it may read, with its
own total:

```sh
next=$(bin/warden document list --size 1 --as "$carol" | jq -r .next)
bin/warden document list --cursor "$next" --as "$carol" | jq -c '[.total, .items[].title]'
bin/warden document list --cursor "$next" --as "$reporter" | jq -c '[.total, .items[].title]'
```

### Frank under each form

Frank holds no grant of his own. Through On call he may rename Backup plan, in Storage, and through
Engineering staff the Backup agent reads the new title. Under the default form:

```sh
backup_plan=5eed0003-0000-4000-8000-000000000004
bin/warden unit list --as "$frank" | jq -c '[.total, .items[].name]'
bin/warden document rename "$backup_plan" --version 1 --title "Backup plan, recursive" --as "$frank"
bin/warden document get "$backup_plan" --as "$backup" | jq -c '[.title, .version]'
```

```text
[4,"Engineering","Platform","Storage","Finance"]
renamed document 5eed0003-0000-4000-8000-000000000004, now at version 2
["Backup plan, recursive",2]
```

Stop the service with Ctrl+C, start it with `APP_ACCESS_FORM=closure mise run serve`, and run the
same commands from version 2:

```sh
bin/warden unit list --as "$frank" | jq -c '[.total, .items[].name]'
bin/warden document rename "$backup_plan" --version 2 --title "Backup plan, closure" --as "$frank"
bin/warden document get "$backup_plan" --as "$backup" | jq -c '[.title, .version]'
```

```text
[4,"Engineering","Platform","Storage","Finance"]
renamed document 5eed0003-0000-4000-8000-000000000004, now at version 3
["Backup plan, closure",3]
```

### What a refusal looks like

Set variables to the `demo` units' and documents' IDs:

```sh
northwind=5eed0002-0000-4000-8000-000000000001
engineering=5eed0002-0000-4000-8000-000000000002
finance=5eed0002-0000-4000-8000-000000000005
roadmap=5eed0003-0000-4000-8000-000000000002
budget=5eed0003-0000-4000-8000-000000000005
payroll=5eed0003-0000-4000-8000-000000000006
```

Bob can read the one document he holds a grant on. For its unit, and the unit's other document, he
gets `404 Not Found`, the same as for an ID that doesn't exist:

```sh
bin/warden document get "$budget" --as "$bob"
bin/warden document get "$payroll" --as "$bob"
bin/warden unit get "$finance" --as "$bob"
```

A rename takes the version you last read. Alice's first rename advances the document to version 2,
so her second gets `412 Precondition Failed`. Dave can read the document but not rename it, so he
gets `404 Not Found` at any version:

```sh
bin/warden document rename "$roadmap" --version 1 --title "Next year" --as "$alice"
bin/warden document rename "$roadmap" --version 1 --title "Last year" --as "$alice"
bin/warden document rename "$roadmap" --version 1 --title "My year" --as "$dave"
bin/warden document rename "$roadmap" --version 2 --title "My year" --as "$dave"
```

Alice may create documents in Engineering. In Finance she gets `409 Conflict: the unit does not
exist`, the same as for a unit that doesn't:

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

`bin/warden --help` lists the commands. The service logs a `caller` record for each request. These
pages explain the answers and what proves them:

- [One predicate decides](docs/one-predicate.md)
- [Nested groups](docs/nested-groups.md)
- [Label sets](docs/label-sets.md), where Hana changes Payroll's labels
- [Access management](docs/access-management.md), where Ivan manages access
- [Access-change events](docs/access-events.md), where Ivan follows the events
- [Sharing](docs/sharing.md)
- [Every list matches](docs/expected-lists.md)

### Serve the generated data

Load 100,000 or 1 million generated documents into `dataset_100k` or `dataset_1m`:

```sh
mise run db:load 100k
mise run db:load 1m
```

Loading a size again replaces its database and no other, and clears what an interrupted load left.
It refuses while anything is connected to that database.

Stop the service, then serve one without the `demo` rows:

```sh
mise run serve:dataset 100k
```

[List as a generated reader](docs/expected-lists.md#list-as-a-generated-reader) gives callers' IDs.

### Clean up

Stop the service with Ctrl+C, then delete the PostgreSQL and NATS containers and their data, the
generated databases included:

```sh
mise run db:reset
```

`mise run db:down` stops them and keeps their data.

## Test it

```sh
mise run check
mise run integration
```

The check builds, lints, and tests the code without a database or NATS. The integration task needs
Docker: it tests `sdk/access` and the built commands on a throwaway PostgreSQL and NATS, which it
always removes. The spike has no CI: run both, and the
[full-size proof](docs/expected-lists.md#run-the-full-size-proof).
