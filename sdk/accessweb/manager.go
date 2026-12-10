package accessweb

import (
	"context"
	"uuid"

	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/query"

	"github.com/JaimeStill/spike-access-model/sdk/access"
)

// Manager is every management command and list the routes serve. A command
// runs in the transaction the route opens for it, and a list in the
// read-only one the route opens for it; caller is the ID the route's caller
// function returned. A command refuses a caller who may not manage with
// access.ErrRefused before it reads anything else, and reports a conflict
// with sdk/access's error for it; a list gives a caller who may not read it
// an empty page.
type Manager interface {
	// CreateSubject creates a subject of kind under an ID it generates
	// and returns it; a kind it doesn't know is access.ErrKindRefused.
	CreateSubject(ctx context.Context, tx *sqlate.Tx, caller uuid.UUID, kind access.Kind) (access.Subject, error)
	// Subjects returns one page of the subjects caller may list; a read
	// it refuses unwraps to query.ErrDirectives.
	Subjects(ctx context.Context, s sqlate.Session, caller uuid.UUID, read access.Read) (query.Collection[access.Subject], error)
}

var _ Manager = (*access.Manager)(nil)
