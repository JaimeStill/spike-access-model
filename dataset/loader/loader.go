package loader

import (
	"context"
	"embed"
	"fmt"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/query"

	"github.com/JaimeStill/spike-access-model/dataset"
	"github.com/JaimeStill/spike-access-model/sdk/access"
)

//go:embed statements/*.sql
var statementFiles embed.FS

// Loader adds datasets to one database.
type Loader struct {
	db      *sqlate.DB
	access  *access.Store
	refresh query.Statement
}

// New returns a Loader over db, whose pool must be pgx's database/sql
// driver, that adds through store what sdk/access writes. It performs no
// I/O.
func New(db *sqlate.DB, store *access.Store) *Loader {
	stmts := query.MustCatalog(query.Patterns()).MustCompile(statementFiles, "statements", db.Dialect())
	return &Loader{db: db, access: store, refresh: stmts.Statement("refresh")}
}

// Load adds every row of d, each unit and document with its resource, and
// ends by gathering the database's statistics. The database holds the
// service's migrations and none of d's rows, and every constraint stays on.
// Load emits no event. A database not reached through pgx is [ErrDriver],
// found before any write.
//
// The rows sdk/access writes commit first, and the copied rows commit
// together after them, so a load that fails or is interrupted can leave the
// first without the second.
func (l *Loader) Load(ctx context.Context, d *dataset.Dataset) error {
	if err := l.onPgx(ctx, func(*pgx.Conn) error { return nil }); err != nil {
		return err
	}
	p := split(d)
	if _, err := l.db.Transact(ctx, func(tx *sqlate.Tx) (struct{}, error) {
		return struct{}{}, l.addManaged(ctx, tx, p)
	}, nil); err != nil {
		return err
	}
	if err := l.copyFlat(ctx, p); err != nil {
		return err
	}
	if _, err := l.refresh.Exec(ctx, l.db, nil); err != nil {
		return fmt.Errorf("loader: refresh the statistics: %w", err)
	}
	return nil
}

type parts struct {
	*dataset.Dataset
	groups   []dataset.Subject
	others   []dataset.Subject
	nestings []dataset.Membership
	joins    []dataset.Membership
}

func split(d *dataset.Dataset) parts {
	p := parts{Dataset: d}
	isGroup := map[uuid.UUID]bool{}
	for _, s := range d.Subjects {
		if s.Kind == dataset.Group {
			isGroup[s.ID] = true
			p.groups = append(p.groups, s)
		} else {
			p.others = append(p.others, s)
		}
	}
	for _, m := range d.Memberships {
		if isGroup[m.MemberID] {
			p.nestings = append(p.nestings, m)
		} else {
			p.joins = append(p.joins, m)
		}
	}
	return p
}

func (l *Loader) addManaged(ctx context.Context, tx *sqlate.Tx, p parts) error {
	for _, g := range p.groups {
		if err := l.access.AddSubject(ctx, tx, access.Subject{ID: g.ID, Kind: access.Kind(g.Kind)}); err != nil {
			return fmt.Errorf("loader: group %s: %w", g.ID, err)
		}
	}
	for _, m := range p.nestings {
		if err := l.access.AddMembership(ctx, tx, access.Membership{GroupID: m.GroupID, MemberID: m.MemberID}); err != nil {
			return fmt.Errorf("loader: group %s in %s: %w", m.MemberID, m.GroupID, err)
		}
	}
	for _, u := range p.Units {
		if err := l.access.AddResource(ctx, tx, access.Resource{ID: u.ID, ParentID: u.ParentID, Container: true}); err != nil {
			return fmt.Errorf("loader: the resource of unit %s: %w", u.ID, err)
		}
	}
	for _, s := range p.LabelSets {
		if err := l.access.AddLabelSet(ctx, tx, access.LabelSet{Name: s.Name, Mode: access.Mode(s.Mode)}); err != nil {
			return fmt.Errorf("loader: label set %s: %w", s.Name, err)
		}
	}
	for _, label := range p.Labels {
		if err := l.access.AddLabel(ctx, tx, access.Label{Name: label.Name, Set: label.Set}); err != nil {
			return fmt.Errorf("loader: label %s: %w", label.Name, err)
		}
	}
	return nil
}
