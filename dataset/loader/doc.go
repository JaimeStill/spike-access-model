// Package loader adds a [dataset.Dataset] to the service's database. What
// carries a rule beyond its table's constraints goes through sdk/access:
// groups, nestings, units' resources, label sets, and labels, so production
// code writes both closures. The large flat tables are copied in bulk.
//
// The package is the one that imports pgx, for the bulk copy alone, which
// database/sql doesn't offer: it copies through the pgx connection beneath
// the [sqlate.DB] it is given, and presents nothing of pgx.
//
// The package's API:
//
//   - [Loader], built by [New]: adds a dataset with [Loader.Load].
//   - [ErrDriver]: a database that isn't reached through pgx.
package loader
