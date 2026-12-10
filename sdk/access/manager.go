package access

import (
	"context"
	"fmt"
	"slices"
	"uuid"

	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/query"
)

// Read is one page of a management list: the sorts and filters the caller
// asked for, and the page, by number, or, when After holds a cursor a
// previous page returned, the Page.Size items past it under the same sorts
// and filters.
type Read struct {
	Directives query.Directives
	Page       query.Page
	After      query.Cursor
}

// Manager runs the management commands and lists over a [Store], each
// authorized by the management capability the service names, through the
// scope pattern every statement of the service applies. A command or a list
// that isn't about a resource needs the capability service-wide, which the
// scope pattern finds on [ServiceResource]. A command checks the caller's
// authority before anything else, so a caller who may not manage learns
// nothing about what exists, and runs in the transaction it is given. A
// list includes the scope pattern in its statement, so a caller who may not
// manage gets an empty page, not an error.
type Manager struct {
	store      *Store
	capability string
}

// NewManager returns the Manager over store, authorizing by the capability
// the service names. A nil store or an empty capability is a wiring defect
// and panics. It performs no I/O.
func NewManager(store *Store, capability string) *Manager {
	if store == nil {
		panic("access: NewManager requires a Store")
	}
	if capability == "" {
		panic("access: NewManager requires a capability")
	}
	return &Manager{store: store, capability: capability}
}

// CreateSubject creates a subject of kind under a UUIDv7 it generates and
// returns it. It needs caller to hold the management capability
// service-wide, and refuses any other caller with [ErrRefused] before it
// reads anything else; then a kind other than [Human], [Machine], or
// [Group] is [ErrKindRefused]. Either refusal writes nothing and leaves tx
// usable.
func (m *Manager) CreateSubject(ctx context.Context, tx *sqlate.Tx, caller uuid.UUID, kind Kind) (Subject, error) {
	if err := m.authorize(ctx, tx, caller); err != nil {
		return Subject{}, err
	}
	subject := Subject{ID: uuid.NewV7(), Kind: kind}
	if err := m.store.AddSubject(ctx, tx, subject); err != nil {
		return Subject{}, err
	}
	return subject, nil
}

// Subjects returns one page of every subject, with the total, when caller
// holds the management capability service-wide, and an empty page with a
// total of 0 otherwise. The fields are id, a uuid, and kind, a text; a sort
// on either continues by cursor. A refused read, such as an unknown field,
// a like filter on a field that isn't text, or a cursor another read
// issued, is an error that unwraps to query.ErrDirectives.
func (m *Manager) Subjects(ctx context.Context, s sqlate.Session, caller uuid.UUID, read Read) (query.Collection[Subject], error) {
	return list(ctx, s, m.store.subjectView, read, m.scope(caller))
}

// AddMembership makes a subject a member of a group, as
// [Store.AddMembership] does. It needs caller to hold the management
// capability service-wide, and refuses any other caller with [ErrRefused]
// before it reads anything else; then it refuses what
// [Store.AddMembership] refuses, in its order. Every refusal writes nothing
// and leaves tx usable.
func (m *Manager) AddMembership(ctx context.Context, tx *sqlate.Tx, caller uuid.UUID, membership Membership) error {
	if err := m.authorize(ctx, tx, caller); err != nil {
		return err
	}
	return m.store.AddMembership(ctx, tx, membership)
}

// RemoveMembership removes a subject from a group, as
// [Store.RemoveMembership] does. It needs caller to hold the management
// capability service-wide, and refuses any other caller with [ErrRefused]
// before it reads anything else; then a membership the group does not
// have is [ErrMembershipMissing]. Either refusal writes nothing and leaves
// tx usable.
func (m *Manager) RemoveMembership(ctx context.Context, tx *sqlate.Tx, caller uuid.UUID, membership Membership) error {
	if err := m.authorize(ctx, tx, caller); err != nil {
		return err
	}
	return m.store.RemoveMembership(ctx, tx, membership)
}

// Members returns one page of group's direct members, with the total, when
// caller holds the management capability service-wide, and an empty page
// with a total of 0 otherwise. A group that does not exist, or a subject
// that is not a group, has no members, so its page is empty too. The
// fields and the refused reads are those of [Manager.Subjects].
func (m *Manager) Members(ctx context.Context, s sqlate.Session, caller, group uuid.UUID, read Read) (query.Collection[Subject], error) {
	args := m.scope(caller)
	args["group_id"] = group.String()
	return list(ctx, s, m.store.memberView, read, args)
}

func (m *Manager) authorize(ctx context.Context, s sqlate.Session, caller uuid.UUID) error {
	manages, err := m.store.manages.One(ctx, s, m.scope(caller))
	switch {
	case err != nil:
		return err
	case !manages:
		return ErrRefused
	}
	return nil
}

func (m *Manager) scope(caller uuid.UUID) query.Args {
	return query.Args{
		"access_subject":    caller.String(),
		"access_capability": m.capability,
		"access_service":    ServiceResource,
	}
}

func list[T any](ctx context.Context, s sqlate.Session, p query.Projection[T], read Read, args query.Args) (query.Collection[T], error) {
	fields := p.Statement().Fields()
	for _, f := range read.Directives.Filters {
		if f.Op == query.OpLike && !matchesText(fields, f.Field) {
			return query.Collection[T]{}, fmt.Errorf("%w: like applies to a text field, and %s is not one", query.ErrDirectives, f.Field)
		}
	}
	if read.After != "" {
		return p.Continue(ctx, s, read.Directives, read.After, read.Page.Size, args)
	}
	return p.List(ctx, s, read.Directives, read.Page, args)
}

func matchesText(fields []query.Field, name string) bool {
	i := slices.IndexFunc(fields, func(f query.Field) bool { return f.Name == name })
	return i < 0 || fields[i].Type == "text"
}

func scanSubject(row query.Row) (Subject, error) {
	var id, kind string
	if err := row.Scan(&id, &kind); err != nil {
		return Subject{}, err
	}
	parsed, err := uuid.Parse(id)
	if err != nil {
		return Subject{}, fmt.Errorf("access: subject ID %q: %w", id, err)
	}
	return Subject{ID: parsed, Kind: Kind(kind)}, nil
}
