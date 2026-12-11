// Package apptest builds the composition root's test fixtures over the
// graph the App publishes, so a test drives the whole service with no
// PostgreSQL and no NATS server.
//
// The package exports:
//
//   - [ScriptDatabase], which replaces the database node's pool with one
//     over sqltest's scripted driver
//   - [MemoryBroker], which replaces the broker node with go-messaging's
//     in-memory broker
//   - [SchemaCurrent], the responses a start on a migrated database reads
//   - [OutboxEmpty], the response a relay pass reads from an empty outbox
package apptest
