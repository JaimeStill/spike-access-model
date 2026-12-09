package document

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
	db          *data.Database
	resources   *access.Store
	stmts       *query.Statements
	view        query.Projection[Document]
	createRows  query.Rows[Identity]
	renameGuard query.Guard
}

func newStore(db *data.Database, resources *access.Store) *store {
	stmts := db.Catalog.MustCompile(files, "statements", db.Dialect())
	s := &store{
		db:          db,
		resources:   resources,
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
	id := uuid.NewV7()
	return s.db.Transact(ctx, func(tx *sqlate.Tx) (Identity, error) {
		err := s.resources.AddResource(ctx, tx, access.Resource{ID: id, ParentID: c.UnitID})
		if errors.Is(err, access.ErrParentRefused) {
			return Identity{}, fmt.Errorf("%w: %w", ErrUnitMissing, err)
		}
		if err != nil {
			return Identity{}, err
		}
		return s.createRows.One(ctx, tx, query.Args{"id": id.String(), "unit_id": c.UnitID.String(), "title": c.Title})
	}, nil)
}

func (s *store) rename(ctx context.Context, id string, version int64, r RenameDocument) (Identity, error) {
	v, err := s.renameGuard.Run(ctx, s.db, version, query.ArgsOf(r).With("id", id))
	if err != nil {
		return Identity{}, err
	}
	return Identity{ID: id, Version: v}, nil
}
