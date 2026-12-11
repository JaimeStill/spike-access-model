# spike-access-model

A spike that tests whether authorization evaluated as SQL, in a service's own database, can support
document sharing with no relationship store. It is a `code` project run with the marathon workflow;
its goals live in the standards-lab coordinator's roadmap. Start from `context/README.md`.
`STANDARDS.md` lists the judgement calls the check can't enforce.

- **Check:** `mise run check` runs the Go gates (build, vet, gofmt, fix, tidy, test, lint) in each
  module `mise.toml`'s `GO_MODULES` lists, then sqlint, lint-context, and lint-references. It needs
  no PostgreSQL or running service. `mise run integration` runs the built binaries, as `README.md`
  says. `mise run integration:standing` proves the generated data's lists at full size, as
  `docs/expected-lists.md` says.
- **Run:** `README.md` starts the database and the service, drives them with `warden`, and loads and
  serves the generated data (`mise run db:load`, `mise run serve:dataset`).
- **Currency:** `mise run currency` reports every `mise.toml` pin, and each module's go directive,
  direct requirements, and Go tools, and the PostgreSQL image, behind their latest.
