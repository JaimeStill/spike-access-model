# Standards

This file lists, one line each, the judgement calls the standards-reviewer applies that
`mise run check` can't enforce. It never restates what the check enforces.

These pages in the architecture repository apply:

- `principles/comments.md`
- `principles/composition-root.md`
- `principles/minimal-footprint.md`
- `principles/rolling-currency.md`
- `principles/service-tiers.md`
- `principles/validation-first.md`
- `standards/go-elemental/principles/cli-applications.md`: `tools/warden`.
- `standards/go-elemental/principles/construction-and-execution.md`
- `standards/go-elemental/principles/dependencies.md`: `sdk/access` imports the standard library and
  sqlate alone; `sdk/accessweb` imports `sdk/access`, go-core's `event` package, go-web-sdk, sqlate,
  and the standard library, and no spike package.
- `standards/go-elemental/principles/domain-files.md`
- `standards/go-elemental/principles/dsl-driven-services.md`: every `.sql` file.
- `standards/go-elemental/principles/lifecycle-and-context.md`
- `standards/go-elemental/principles/release-and-ci.md`: the check and currency; the spike runs no
  CI and releases nothing.
- `standards/go-elemental/principles/tests-and-docs.md`
- `standards/go-elemental/principles/topology-and-naming.md`

## The access module

- `sdk/access` is shaped to graduate into go-auth: its schema references no domain table, and it
  names no unit or document.
- Every read of a protected resource, its total, and its guarded commands apply the same predicate;
  no Go code filters rows after a query.

## Dependencies and references

- The repositories in `references.toml` are read-only: the spike reads them and never writes to them.
- Dependencies are published versions, never a `replace` directive.
- The spike serves the `standards-lab` coordinator and never edits it.
