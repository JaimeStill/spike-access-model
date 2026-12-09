package document

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"uuid"

	"github.com/standards-lab/go-web-sdk"
	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/query"

	"github.com/JaimeStill/spike-access-model/caller"
	"github.com/JaimeStill/spike-access-model/data"
	"github.com/JaimeStill/spike-access-model/sdk/access"
)

const (
	readCapability   = "spike.document.read"
	createCapability = "spike.document.create"
	renameCapability = "spike.document.rename"
	labelCapability  = "spike.document.label"
)

//go:embed statements/*.sql
var files embed.FS

type store struct {
	db          *data.Database
	resources   *access.Store
	stmts       *query.Statements
	view        query.Projection[Document]
	createRows  query.Rows[Identity]
	seedRow     query.Statement
	renameGuard query.Guard
	addLabel    query.Statement
	removeLabel query.Statement
	labelState  query.Rows[labelState]
	labels      query.Rows[Label]
}

func newStore(db *data.Database, resources *access.Store) *store {
	stmts := db.Catalog.MustCompile(files, "statements", db.Dialect())
	s := &store{
		db:          db,
		resources:   resources,
		stmts:       stmts,
		view:        stmts.Statement("document_view").Project(query.Scanner[Document]()),
		createRows:  stmts.Statement("create").Scan(query.Scanner[Identity]()),
		seedRow:     stmts.Statement("seed"),
		renameGuard: stmts.Statement("rename").Guarded(stmts.Statement("version"), "version"),
		addLabel:    stmts.Statement("add_label"),
		removeLabel: stmts.Statement("remove_label"),
		labelState:  stmts.Statement("label_state").Scan(query.Scanner[labelState]()),
		labels:      stmts.Statement("labels").Scan(query.Scanner[Label]()),
	}
	db.Register("document", s)
	return s
}

func (s *store) Verify(ctx context.Context, sess sqlate.Session) error {
	return query.Verify(ctx, sess, s.stmts, s.view)
}

func (s *store) list(ctx context.Context, subject caller.Subject, q web.Query) ([]Document, web.Paging, error) {
	c, err := data.Read(ctx, s.db, s.view, q, data.Scope(subject, readCapability))
	return c.Items, data.Paging(c), err
}

func (s *store) find(ctx context.Context, subject caller.Subject, id string) (Document, error) {
	return s.view.One(ctx, s.db, "id", id, data.Scope(subject, readCapability))
}

func (s *store) create(ctx context.Context, subject caller.Subject, c CreateDocument) (Identity, error) {
	id := uuid.NewV7()
	args := data.Scope(subject, createCapability).With("id", id.String()).With("title", c.Title)
	return s.db.Transact(ctx, func(tx *sqlate.Tx) (Identity, error) {
		err := s.resources.AddResource(ctx, tx, access.Resource{ID: id, ParentID: c.UnitID})
		if errors.Is(err, access.ErrParentRefused) {
			return Identity{}, fmt.Errorf("%w: %w", ErrUnitMissing, err)
		}
		if err != nil {
			return Identity{}, err
		}
		created, err := s.createRows.One(ctx, tx, args)
		if errors.Is(err, sql.ErrNoRows) {
			return Identity{}, fmt.Errorf("%w: %w", ErrUnitMissing, err)
		}
		return created, err
	}, nil)
}

func (s *store) rename(ctx context.Context, subject caller.Subject, id string, version int64, r RenameDocument) (Identity, error) {
	args := data.Scope(subject, renameCapability).With("id", id).With("title", r.Title)
	v, err := s.renameGuard.Run(ctx, s.db, version, args)
	if errors.Is(err, query.ErrRefused) {
		return Identity{}, fmt.Errorf("%w: %w", sql.ErrNoRows, err)
	}
	if err != nil {
		return Identity{}, err
	}
	return Identity{ID: id, Version: v}, nil
}

type labelState struct {
	Known    bool `db:"known"`
	Included bool `db:"included"`
}

func (s *store) changeLabel(ctx context.Context, subject caller.Subject, id, label string, adding bool) error {
	args := data.Scope(subject, labelCapability).With("id", id).With("label", label)
	change, unchanged := s.removeLabel, ErrLabelNotIncluded
	if adding {
		change, unchanged = s.addLabel, ErrLabelIncluded
	}
	if err := s.checkLabel(ctx, args, adding); err != nil {
		return err
	}
	n, err := change.Exec(ctx, s.db, args)
	if errors.Is(err, sqlate.ErrUniqueViolation) || err == nil && n == 0 {
		if err := s.checkLabel(ctx, args, adding); err != nil {
			return err
		}
		return unchanged
	}
	return err
}

func (s *store) checkLabel(ctx context.Context, args query.Args, adding bool) error {
	state, err := s.labelState.One(ctx, s.db, args)
	switch {
	case err != nil:
		return err
	case !state.Known:
		return ErrLabelMissing
	case adding && state.Included:
		return ErrLabelIncluded
	case !adding && !state.Included:
		return ErrLabelNotIncluded
	}
	return nil
}

func (s *store) listLabels(ctx context.Context, subject caller.Subject, id string) ([]Label, error) {
	args := data.Scope(subject, readCapability).With("id", id)
	labels, err := s.labels.All(ctx, s.db, args)
	if err != nil || len(labels) > 0 {
		return labels, err
	}
	if _, err := s.find(ctx, subject, id); err != nil {
		return nil, err
	}
	return []Label{}, nil
}

type seed struct{ store *store }

func (seed) Key() string { return "documents" }

func (s seed) Apply(ctx context.Context, tx *data.SeedTx, raw json.RawMessage) (int, error) {
	rows, err := data.SeedRows[seededDocument](raw)
	if err != nil {
		return 0, err
	}
	added := 0
	for _, r := range rows {
		args := query.Args{"id": r.ID.String(), "unit_id": r.UnitID.String(), "title": r.Title}
		if err := tx.AddResource(ctx, access.Resource{ID: r.ID, ParentID: &r.UnitID}); err != nil {
			return 0, fmt.Errorf("%s: %w", r.Title, err)
		}
		n, err := s.store.seedRow.Exec(ctx, tx.Tx, args)
		if err != nil {
			return 0, fmt.Errorf("%s: %w", r.Title, err)
		}
		added += int(n)
	}
	return added, nil
}
