# spike-access-model

A spike that tests whether authorization evaluated as SQL, in a service's own database, can carry
document sharing with no relationship store. It is a `code` project run with the marathon workflow;
its goals live in the standards-lab coordinator's roadmap. Start from `context/README.md`.
`STANDARDS.md` lists the judgement calls the check can't enforce.

- **Check:** `mise run check` runs the Go gates (build, vet, gofmt, fix, tidy, test, lint) in each
  module `mise.toml`'s `GO_MODULES` lists, then lint-context and lint-references. It needs no
  running service.
- **Currency:** `mise run currency` reports every `mise.toml` pin, and each module's go directive,
  direct requirements, and Go tools, behind their latest.
