package document

import (
	"context"

	"github.com/standards-lab/go-web-sdk"

	"github.com/JaimeStill/spike-access-model/data"
)

// Service is the document domain service, one method per endpoint. Queries
// return data; commands validate their input and return [Identity] only.
type Service struct {
	store *store
}

// New builds the service over the database the domains share and registers
// its statements for the startup check. It performs no I/O.
func New(db *data.Database) *Service {
	return &Service{store: newStore(db)}
}

// List returns one page of documents and the read's paging, honoring the
// query's page or cursor, sort, and filters. A filter on unit_id matches
// the documents in that unit alone, not those in its descendants. A refused
// query is the request's error, as [data.Read] states.
func (s *Service) List(ctx context.Context, q web.Query) ([]Document, web.Paging, error) {
	return s.store.list(ctx, q)
}

// Find returns the document with the given ID, or sql.ErrNoRows.
func (s *Service) Find(ctx context.Context, id string) (Document, error) {
	return s.store.find(ctx, id)
}

// Create creates a document and returns its identity. An invalid input is
// [ErrValidation], and a unit that does not exist is [ErrUnitMissing].
func (s *Service) Create(ctx context.Context, c CreateDocument) (Identity, error) {
	if err := c.Validate(); err != nil {
		return Identity{}, err
	}
	return s.store.create(ctx, c)
}

// Rename replaces the title of the document with the given ID, when the
// document is at version, and returns its identity at the next version. An
// invalid input is [ErrValidation], a document at another version is
// query.ErrVersionMismatch, and one that does not exist is sql.ErrNoRows.
func (s *Service) Rename(ctx context.Context, id string, version int64, r RenameDocument) (Identity, error) {
	if err := r.Validate(); err != nil {
		return Identity{}, err
	}
	return s.store.rename(ctx, id, version, r)
}
