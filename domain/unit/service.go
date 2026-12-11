package unit

import (
	"context"

	"github.com/standards-lab/go-web-sdk"

	"github.com/JaimeStill/spike-access-model/caller"
	"github.com/JaimeStill/spike-access-model/data"
	"github.com/JaimeStill/spike-access-model/sdk/access"
)

// Service is the unit domain service, one method per endpoint and
// [Service.Seed]. Queries return data; commands validate their input and
// return [Identity] only.
type Service struct {
	store *store
}

// New builds the service over the database the domains share and registers
// its statements for the startup check. resources adds each unit's
// resource, and events records each command's event in the command's
// transaction. It performs no I/O.
func New(db *data.Database, resources *access.Store, events *Recorder) *Service {
	return &Service{store: newStore(db, resources, events)}
}

// List returns one page of the units subject may read and the read's paging,
// honoring the query's page or cursor, sort, and filters. A refused query is
// the request's error, as [data.Read] states.
func (s *Service) List(ctx context.Context, subject caller.Subject, q web.Query) ([]Unit, web.Paging, error) {
	return s.store.list(ctx, subject, q)
}

// Find returns the unit with the given ID, or sql.ErrNoRows when there is
// none or subject may not read it.
func (s *Service) Find(ctx context.Context, subject caller.Subject, id string) (Unit, error) {
	return s.store.find(ctx, subject, id)
}

// Create creates a unit and its resource, a container, in one transaction
// and returns the unit's identity; the two share an ID and a parent. An
// invalid input is [ErrValidation]. A parent that does not exist, or under
// which subject may not create a unit, is [ErrParentMissing], and a root
// that subject may not create is [ErrRootRefused]. A name a sibling has is
// [ErrNameTaken], only for a subject who may create the unit. It gives
// subject no grant on the unit. A create commits [UnitCreated] in its
// transaction, and a refused one commits no event.
func (s *Service) Create(ctx context.Context, subject caller.Subject, c CreateUnit) (Identity, error) {
	if err := c.Validate(); err != nil {
		return Identity{}, err
	}
	return s.store.create(ctx, subject, c)
}

// Seed is the domain's part of the named states, the rows a state holds
// under "units", each committing [UnitCreated] when the seed adds it. The
// composition root hands it to data.NewSeeder.
func (s *Service) Seed() data.Seed { return seed{s.store} }
