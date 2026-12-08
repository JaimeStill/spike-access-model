# spike-access-model

A spike that tests whether authorization evaluated as SQL, in a service's own database, can carry
document sharing with no relationship store. It is a `code` project run with the marathon workflow;
its goals live in the standards-lab coordinator's roadmap. Start from `context/README.md`.
`STANDARDS.md` lists the judgement calls the check can't enforce.

- **Check:** `mise run check` runs lint-context and lint-references. `foundation` adds the Go gates
  with the first module.
- **Currency:** `mise run currency` reports every `mise.toml` pin behind its latest. `foundation`
  adds the Go requirements and the image pins.
