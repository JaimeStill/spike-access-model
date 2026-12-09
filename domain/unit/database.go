package unit

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"uuid"

	"github.com/standards-lab/go-web-sdk"
	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/query"

	"github.com/JaimeStill/spike-access-model/data"
	"github.com/JaimeStill/spike-access-model/sdk/access"
)

//go:embed statements/*.sql
var files embed.FS

type store struct {
	db         *data.Database
	resources  *access.Store
	stmts      *query.Statements
	view       query.Projection[Unit]
	createRows query.Rows[Identity]
}

func newStore(db *data.Database, resources *access.Store) *store {
	stmts := db.Catalog.MustCompile(files, "statements", db.Dialect())
	s := &store{
		db:         db,
		resources:  resources,
		stmts:      stmts,
		view:       stmts.Statement("unit_view").Project(query.Scanner[Unit]()),
		createRows: stmts.Statement("create").Scan(query.Scanner[Identity]()),
	}
	db.Register("unit", s)
	return s
}

func (s *store) Verify(ctx context.Context, sess sqlate.Session) error {
	return query.Verify(ctx, sess, s.stmts, s.view)
}

func (s *store) list(ctx context.Context, q web.Query) ([]Unit, web.Paging, error) {
	c, err := data.Read(ctx, s.db, s.view, q)
	return c.Items, data.Paging(c), err
}

func (s *store) find(ctx context.Context, id string) (Unit, error) {
	return s.view.One(ctx, s.db, "id", id)
}

func (s *store) create(ctx context.Context, c CreateUnit) (Identity, error) {
	id := uuid.NewV7()
	args := query.Args{"id": id.String(), "parent_id": nil, "name": c.Name}
	if c.ParentID != nil {
		args["parent_id"] = c.ParentID.String()
	}
	return s.db.Transact(ctx, func(tx *sqlate.Tx) (Identity, error) {
		err := s.resources.AddResource(ctx, tx, access.Resource{ID: id, ParentID: c.ParentID, Container: true})
		if errors.Is(err, access.ErrParentRefused) {
			return Identity{}, fmt.Errorf("%w: %w", ErrParentMissing, err)
		}
		if err != nil {
			return Identity{}, err
		}
		created, err := s.createRows.One(ctx, tx, args)
		if errors.Is(err, sqlate.ErrUniqueViolation) {
			return Identity{}, fmt.Errorf("%w: %w", ErrNameTaken, err)
		}
		return created, err
	}, nil)
}
