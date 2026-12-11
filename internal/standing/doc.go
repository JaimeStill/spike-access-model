// Package standing is the composition root of cmd/dataset. It loads one size
// of the dataset package's data into a database of its own, named
// dataset_<size>, on the server the service's configuration names.
//
// The package exports:
//
//   - [Run], which makes one load from the command's arguments and returns
//     the exit code
//
// The size comes from the command line and picks an entry in a fixed list,
// which holds every database name the package writes into a statement.
//
// A load fills dataset_<size>_loading and takes the final name only once the
// data is complete, so a database under the final name is always a whole
// one. An interrupted load leaves the _loading database, which the next load
// of that size removes. The previous database stays until the new one is
// complete. The server checks each second that a load is still connected, so
// the work of a killed one doesn't outlast it.
//
// The package ends no session. A load refuses to replace a database that has
// one, before it starts and again before the replacement, and leaves that
// database as it was. An advisory lock refuses a second load of the same
// size while one runs.
package standing
