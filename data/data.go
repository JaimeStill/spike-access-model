package data

import (
	"context"
	"errors"
	"fmt"

	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/query"
)

// Database is the database as a domain sees it: the session, and the
// catalog a domain compiles its statements against. It also records each
// store built over it, so the startup check covers every statement the
// service runs with no list to keep in the composition root.
type Database struct {
	*sqlate.DB
	Catalog *query.Catalog

	stores []registered
}

type registered struct {
	name  string
	store query.Verifier
}

// New groups a session with the catalog its statements compile against. It
// performs no I/O.
func New(db *sqlate.DB, catalog *query.Catalog) *Database {
	return &Database{DB: db, Catalog: catalog}
}

// Register records store under name, its domain's or its module's, for
// [Database.Verify]. It is called once for each store, at wiring; it is not
// safe for use beside a running Verify.
func (d *Database) Register(name string, store query.Verifier) {
	d.stores = append(d.stores, registered{name, store})
}

// Verify prepares the statements of every registered store against the live
// schema and joins their failures, each store's under its name and naming the
// statements that failed.
func (d *Database) Verify(ctx context.Context) error {
	var errs []error
	for _, r := range d.stores {
		if err := r.store.Verify(ctx, d.DB); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", r.name, err))
		}
	}
	return errors.Join(errs...)
}
