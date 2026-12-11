// Package data is the service's database as the domains see it: the session
// grouped with the pattern catalog, the migrations, the named states, and
// the translation between a request's query and the library's collection
// read. It sits at the root because the domains import it and a root-level
// package never imports internal/*.
//
// The package's API:
//
//   - [Database], built by [New]: the session and the catalog.
//     [Database.Register] records a store, and [Database.Verify]
//     checks every recorded store against the live schema.
//   - [Migrations]: the service's own migration set.
//   - [Seeder], built by [NewSeeder]: applies a named state, a file under
//     seeds/, from each domain's [Seed], committing one event for each row
//     it adds. [SeedTx] is the transaction it runs in, with the queue of
//     its events, and [SeedRows] decodes a state's rows.
//   - [Scope]: the arguments that limit a statement to what a caller's
//     grants reach.
//   - [Read] and [Paging]: a projection's collection read as a request
//     addressed it, and its outcome in the page envelope's terms.
//   - [Status]: the problem matcher over the libraries' errors.
//   - [StateReset]: the event a state reset emits, which [OnReset] commits
//     through a [Recorder], the hook go-database's admin service runs.
package data
