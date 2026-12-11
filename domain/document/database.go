package document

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
	"github.com/JaimeStill/spike-access-model/sdk/accessweb"
)

const (
	readCapability   = "spike.document.read"
	createCapability = "spike.document.create"
	renameCapability = "spike.document.rename"
	labelCapability  = "spike.document.label"
)

// ShareCapability is the capability a share and a revoke need on the
// document, which the composition root names to the [Sharer] as its share
// capability.
const ShareCapability = "spike.document.share"

//go:embed statements/*.sql
var files embed.FS

type store struct {
	db          *data.Database
	resources   *access.Store
	events      *Recorder
	sharer      Sharer
	kinds       accessweb.Kinds
	stmts       *query.Statements
	view        query.Projection[Document]
	createRows  query.Rows[DocumentData]
	storedRows  query.Rows[DocumentData]
	seedRows    query.Rows[DocumentData]
	renameGuard query.Guard
	addLabel    query.Statement
	removeLabel query.Statement
	labelState  query.Rows[labelState]
	labels      query.Rows[Label]
	target      query.Rows[target]
}

func newStore(db *data.Database, resources *access.Store, events *Recorder, sharer Sharer, kinds accessweb.Kinds) *store {
	stmts := db.Catalog.MustCompile(files, "statements", db.Dialect())
	s := &store{
		db:          db,
		resources:   resources,
		events:      events,
		sharer:      sharer,
		kinds:       kinds,
		stmts:       stmts,
		view:        stmts.Statement("document_view").Project(query.Scanner[Document]()),
		createRows:  stmts.Statement("create").Scan(query.Scanner[DocumentData]()),
		storedRows:  stmts.Statement("stored").Scan(query.Scanner[DocumentData]()),
		seedRows:    stmts.Statement("seed").Scan(query.Scanner[DocumentData]()),
		renameGuard: stmts.Statement("rename").Guarded(stmts.Statement("version"), "version"),
		addLabel:    stmts.Statement("add_label"),
		removeLabel: stmts.Statement("remove_label"),
		labelState:  stmts.Statement("label_state").Scan(query.Scanner[labelState]()),
		labels:      stmts.Statement("labels").Scan(query.Scanner[Label]()),
		target:      stmts.Statement("target").Scan(query.Scanner[target]()),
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
	return s.db.Transact(ctx, s.events.Emit(ctx, func(tx *sqlate.Tx, q *event.Queue) (Identity, error) {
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
		if err != nil {
			return Identity{}, err
		}
		raiseDocument(q, DocumentCreated, subject, created)
		return Identity{ID: created.ID, Version: created.Version}, nil
	}), nil)
}

func (s *store) rename(ctx context.Context, subject caller.Subject, id string, version int64, r RenameDocument) (Identity, error) {
	args := data.Scope(subject, renameCapability).With("id", id).With("title", r.Title)
	return s.db.Transact(ctx, s.events.Emit(ctx, func(tx *sqlate.Tx, q *event.Queue) (Identity, error) {
		v, err := s.renameGuard.Run(ctx, tx, version, args)
		if errors.Is(err, query.ErrRefused) {
			return Identity{}, fmt.Errorf("%w: %w", sql.ErrNoRows, err)
		}
		if err != nil {
			return Identity{}, err
		}
		renamed, err := s.storedRows.One(ctx, tx, args)
		if err != nil {
			return Identity{}, fmt.Errorf("the document %s after its rename: %w", id, err)
		}
		raiseDocument(q, DocumentRenamed, subject, renamed)
		return Identity{ID: id, Version: v}, nil
	}), nil)
}

type labelState struct {
	Known    bool `db:"known"`
	Included bool `db:"included"`
}

func (s *store) changeLabel(ctx context.Context, subject caller.Subject, id, label string, adding bool) error {
	args := data.Scope(subject, labelCapability).With("id", id).With("label", label)
	change, unchanged, kind := s.removeLabel, ErrLabelNotIncluded, LabelRemoved
	if adding {
		change, unchanged, kind = s.addLabel, ErrLabelIncluded, LabelAdded
	}
	_, err := s.db.Transact(ctx, s.events.Emit(ctx, func(tx *sqlate.Tx, q *event.Queue) (struct{}, error) {
		if err := s.checkLabel(ctx, tx, args, adding); err != nil {
			return struct{}{}, err
		}
		n, err := change.Exec(ctx, tx, args)
		if err != nil {
			return struct{}{}, err
		}
		if n == 0 {
			if err := s.checkLabel(ctx, tx, args, adding); err != nil {
				return struct{}{}, err
			}
			return struct{}{}, unchanged
		}
		raiseLabel(q, kind, subject, LabelData{DocumentID: id, Label: label})
		return struct{}{}, nil
	}), nil)
	return err
}

func (s *store) checkLabel(ctx context.Context, tx *sqlate.Tx, args query.Args, adding bool) error {
	state, err := s.labelState.One(ctx, tx, args)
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

type target struct {
	ID string `db:"id"`
}

func (s *store) changeShare(ctx context.Context, subject caller.Subject, id uuid.UUID, grantee uuid.UUID, role string, sharing bool) error {
	run, kind := s.sharer.Revoke, s.kinds.GrantRemoved
	if sharing {
		run, kind = s.sharer.Share, s.kinds.GrantAdded
	}
	_, err := s.db.Transact(ctx, s.events.Emit(ctx, func(tx *sqlate.Tx, q *event.Queue) (struct{}, error) {
		if _, err := s.target.One(ctx, tx, data.Scope(subject, ShareCapability).With("id", id.String())); err != nil {
			return struct{}{}, err
		}
		err := run(ctx, tx, subject.ID, grantee, role, id)
		if errors.Is(err, access.ErrRefused) {
			return struct{}{}, fmt.Errorf("%w: %w", sql.ErrNoRows, err)
		}
		if err != nil {
			return struct{}{}, err
		}
		accessweb.RaiseGrant(q, kind, accessweb.Grant{SubjectID: grantee, Role: role, ResourceID: &id}, subject.ID)
		return struct{}{}, nil
	}), nil)
	return err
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
		created, err := s.store.seedRows.All(ctx, tx.Tx, args)
		if err != nil {
			return 0, fmt.Errorf("%s: %w", r.Title, err)
		}
		for _, d := range created {
			DocumentCreated.Raise(tx.Events, d.ID, d, event.RaiseOptions{})
		}
		added += len(created)
	}
	return added, nil
}

type labelSeed struct{}

func (labelSeed) Key() string { return "document_labels" }

func (labelSeed) Apply(ctx context.Context, tx *data.SeedTx, raw json.RawMessage) (int, error) {
	rows, err := data.SeedRows[seededLabel](raw)
	if err != nil {
		return 0, err
	}
	added := 0
	for _, r := range rows {
		ok, err := tx.AddResourceLabel(ctx, access.ResourceLabel{ResourceID: r.DocumentID, Label: r.Label})
		if err != nil {
			return 0, fmt.Errorf("%s on %s: %w", r.Label, r.DocumentID, err)
		}
		if ok {
			LabelAdded.Raise(tx.Events, r.DocumentID.String(), LabelData{DocumentID: r.DocumentID.String(), Label: r.Label}, event.RaiseOptions{})
			added++
		}
	}
	return added, nil
}
