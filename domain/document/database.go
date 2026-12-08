package document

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
	db          *data.Database
	stmts       *query.Statements
	view        query.Projection[Document]
	createRows  query.Rows[Identity]
	renameGuard query.Guard
}

func newStore(db *data.Database) *store {
	stmts := db.Catalog.MustCompile(files, "statements", db.Dialect())
	s := &store{
		db:          db,
		stmts:       stmts,
		view:        stmts.Statement("document_view").Project(query.Scanner[Document]()),
		createRows:  stmts.Statement("create").Scan(query.Scanner[Identity]()),
		renameGuard: stmts.Statement("rename").Guarded(stmts.Statement("version"), "version"),
	}
	db.Register("document", s)
	return s
}

func (s *store) Verify(ctx context.Context, sess sqlate.Session) error {
	return query.Verify(ctx, sess, s.stmts, s.view)
}

func (s *store) list(ctx context.Context, q web.Query) ([]Document, web.Paging, error) {
	c, err := data.Read(ctx, s.db, s.view, q)
	return c.Items, data.Paging(c), err
}

func (s *store) find(ctx context.Context, id string) (Document, error) {
	return s.view.One(ctx, s.db, "id", id)
}

func (s *store) create(ctx context.Context, c CreateDocument) (Identity, error) {
	id, err := s.createRows.One(ctx, s.db, query.Args{"unit_id": c.UnitID.String(), "title": c.Title})
	if errors.Is(err, sqlate.ErrForeignKeyViolation) {
		return Identity{}, fmt.Errorf("%w: %w", ErrUnitMissing, err)
	}
	return id, err
}

func (s *store) rename(ctx context.Context, id string, version int64, r RenameDocument) (Identity, error) {
	v, err := s.renameGuard.Run(ctx, s.db, version, query.ArgsOf(r).With("id", id))
	if err != nil {
		return Identity{}, err
	}
	return Identity{ID: id, Version: v}, nil
}
