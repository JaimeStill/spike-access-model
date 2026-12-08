# goal · experiment.auth.spike-access-model

- **State:** idle
- **Task:** none
- **Branch:** none

## Tasks

1. [ ] foundation
2. [ ] grants
3. [ ] groups
4. [ ] labels
5. [ ] sharing
6. [ ] dataset
7. [ ] measurement
8. [ ] spicedb
9. [ ] answer

## Decisions

- setup: a web service proves `sdk/access`; `warden`, its own module at `tools/warden`, runs against the API as go-web-service's `slab` does.
- setup: `sdk/access` owns a `resource` table whose IDs units and documents reuse, and one grant table references it; rejected a grant table per domain, which ties sharing and labels to each domain's tables.
- setup: nested groups are built through both a recursive query and a closure table, and compared.
- setup: a label belongs to a named set marked `all` or `any`, and a reader must pass every set present on a document: all its labels from an `all` set, at least one from an `any` set; rejected one required and one any-of collection per document, where two any-of rules could satisfy each other.
- setup: people, machines, and groups can hold labels.
- setup: share and revoke need the `share` capability, and changing a document's labels needs the separate `label` capability, so a sharer can't remove the label that blocks a reader.
- setup: a development-only header names the calling subject, and the service listens only on loopback; tokens and login belong to spike-identity.
- setup: 1 million documents, also measured at 100,000, with no pass bar beforehand; the architect sets any limits from `measurement`'s results.
- setup: SpiceDB is bulk loaded once from the same data, with no outbox; synchronization delay and recovery stay unmeasured.

## Pending edits
