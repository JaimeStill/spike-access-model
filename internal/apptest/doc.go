// Package apptest builds the composition root's test fixtures over the
// graph the App publishes, so a test drives the whole service with no
// PostgreSQL.
//
// The package exports:
//
//   - [ScriptDatabase], which replaces the database node's pool with one
//     over sqltest's scripted driver
//   - [SchemaCurrent], the responses a start on a migrated database reads
package apptest
