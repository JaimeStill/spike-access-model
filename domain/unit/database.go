package unit

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"uuid"

	"github.com/standards-lab/go-core/event"
	"github.com/standards-lab/go-web-sdk"
	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/query"

	"github.com/JaimeStill/spike-access-model/caller"
	"github.com/JaimeStill/spike-access-model/data"
	"github.com/JaimeStill/spike-access-model/sdk/access"
)

const (
	readCapability   = "spike.unit.read"
	createCapability = "spike.unit.create"
)

//go:embed statements/*.sql
var files embed.FS

type store struct {
	db         *data.Database
	resources  *access.Store
	events     *Recorder
	stmts      *query.Statements
	view       query.Projection[Unit]
	createRows query.Rows[UnitData]
	seedRows   query.Rows[UnitData]
}

func newStore(db *data.Database, resources *access.Store, events *Recorder) *store {
	stmts := db.Catalog.MustCompile(files, "statements", db.Dialect())
	s := &store{
		db:         db,
		resources:  resources,
		events:     events,
		stmts:      stmts,
		view:       stmts.Statement("unit_view").Project(query.Scanner[Unit]()),
		createRows: stmts.Statement("create").Scan(query.Scanner[UnitData]()),
		seedRows:   stmts.Statement("seed").Scan(query.Scanner[UnitData]()),
	}
	db.Register("unit", s)
	return s
}

func (s *store) Verify(ctx context.Context, sess sqlate.Session) error {
	return query.Verify(ctx, sess, s.stmts, s.view)
}

func (s *store) list(ctx context.Context, subject caller.Subject, q web.Query) ([]Unit, web.Paging, error) {
	c, err := data.Read(ctx, s.db, s.view, q, data.Scope(subject, readCapability))
	return c.Items, data.Paging(c), err
}

func (s *store) find(ctx context.Context, subject caller.Subject, id string) (Unit, error) {
	return s.view.One(ctx, s.db, "id", id, data.Scope(subject, readCapability))
}

func (s *store) create(ctx context.Context, subject caller.Subject, c CreateUnit) (Identity, error) {
	id := uuid.NewV7()
	args := data.Scope(subject, createCapability).With("id", id.String()).With("name", c.Name)
	return s.db.Transact(ctx, s.events.Emit(ctx, func(tx *sqlate.Tx, q *event.Queue) (Identity, error) {
		err := s.resources.AddResource(ctx, tx, access.Resource{ID: id, ParentID: c.ParentID, Container: true})
		if errors.Is(err, access.ErrParentRefused) {
			return Identity{}, fmt.Errorf("%w: %w", ErrParentMissing, err)
		}
		if err != nil {
			return Identity{}, err
		}
		created, err := s.createRows.One(ctx, tx, args)
		switch {
		case errors.Is(err, sqlate.ErrUniqueViolation):
			return Identity{}, fmt.Errorf("%w: %w", ErrNameTaken, err)
		case errors.Is(err, sql.ErrNoRows) && c.ParentID == nil:
			return Identity{}, fmt.Errorf("%w: %w", ErrRootRefused, err)
		case errors.Is(err, sql.ErrNoRows):
			return Identity{}, fmt.Errorf("%w: %w", ErrParentMissing, err)
		case err != nil:
			return Identity{}, err
		}
		raiseCreated(q, subject, created)
		return Identity{ID: created.ID, Version: created.Version}, nil
	}), nil)
}

type seed struct{ store *store }

func (seed) Key() string { return "units" }

func (s seed) Apply(ctx context.Context, tx *data.SeedTx, raw json.RawMessage) (int, error) {
	rows, err := data.SeedRows[seededUnit](raw)
	if err != nil {
		return 0, err
	}
	added := 0
	for _, r := range rows {
		args := query.Args{"id": r.ID.String(), "parent_id": nil, "name": r.Name}
		if r.ParentID != nil {
			args["parent_id"] = r.ParentID.String()
		}
		if err := tx.AddResource(ctx, access.Resource{ID: r.ID, ParentID: r.ParentID, Container: true}); err != nil {
			return 0, fmt.Errorf("%s: %w", r.Name, err)
		}
		created, err := s.store.seedRows.All(ctx, tx.Tx, args)
		if err != nil {
			return 0, fmt.Errorf("%s: %w", r.Name, err)
		}
		for _, u := range created {
			UnitCreated.Raise(tx.Events, u.ID, u, event.RaiseOptions{})
		}
		added += len(created)
	}
	return added, nil
}
