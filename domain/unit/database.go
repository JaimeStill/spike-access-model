package unit

import (
	"context"
	"embed"
	"errors"
	"fmt"

	"github.com/standards-lab/go-web-sdk"
	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/query"

	"github.com/JaimeStill/spike-access-model/data"
)

//go:embed statements/*.sql
var files embed.FS

type store struct {
	db         *data.Database
	stmts      *query.Statements
	view       query.Projection[Unit]
	createRows query.Rows[Identity]
}

func newStore(db *data.Database) *store {
	stmts := db.Catalog.MustCompile(files, "statements", db.Dialect())
	s := &store{
		db:         db,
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
	args := query.Args{"parent_id": nil, "name": c.Name}
	if c.ParentID != nil {
		args["parent_id"] = c.ParentID.String()
	}
	id, err := s.createRows.One(ctx, s.db, args)
	switch {
	case errors.Is(err, sqlate.ErrUniqueViolation):
		return Identity{}, fmt.Errorf("%w: %w", ErrNameTaken, err)
	case errors.Is(err, sqlate.ErrForeignKeyViolation):
		return Identity{}, fmt.Errorf("%w: %w", ErrParentMissing, err)
	}
	return id, err
}
