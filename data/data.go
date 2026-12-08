package data

import (
	"context"

	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/query"
)

// Database is the database as a domain sees it: the session, and the
// catalog a domain compiles its statements against. It also records each
// domain's store, so the startup check covers every statement the service
// runs with no list to keep in the composition root.
type Database struct {
	*sqlate.DB
	Catalog *query.Catalog

	stores []query.Verifier
}

// New groups a session with the catalog its statements compile against. It
// performs no I/O.
func New(db *sqlate.DB, catalog *query.Catalog) *Database {
	return &Database{DB: db, Catalog: catalog}
}

// Register records store for [Database.Verify]. A domain's constructor calls
// it once, at wiring; it is not safe for use beside a running Verify.
func (d *Database) Register(store query.Verifier) {
	d.stores = append(d.stores, store)
}

// Verify prepares the statements of every registered store against the live
// schema and joins their failures, each naming its statement.
func (d *Database) Verify(ctx context.Context) error {
	return query.Verify(ctx, d.DB, d.stores...)
}
