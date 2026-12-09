package access

import (
	"context"
	"embed"
	"fmt"
	"uuid"

	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/query"
)

//go:embed statements/*.sql
var statementFiles embed.FS

// Store adds subjects, resources, grants, label sets, labels, and the
// labels subjects hold and resources carry, and adds and removes
// memberships, keeping the group closure current in either [Form]. It
// checks no authority: the caller decides who may add what. It holds no
// session; each method runs in the transaction it is given, so its rows
// commit or roll back with the caller's own. A refusal the database raises
// aborts that transaction; [ErrCycleRefused] and [ErrLabelSetMissing],
// found before any write, leave it usable.
type Store struct {
	stmts            *query.Statements
	addSubject       query.Statement
	addGroupClosure  query.Statement
	addResource      query.Statement
	addAncestors     query.Statement
	addGrant         query.Statement
	addMembership    query.Statement
	removeMembership query.Statement
	lockNesting      query.Statement
	linkNesting      query.Statement
	unlinkNesting    query.Statement
	relinkNesting    query.Statement
	closesCycle      query.Rows[bool]
	addLabelSet      query.Statement
	addLabel         query.Statement
	addSubjectLabel  query.Statement
	addResourceLabel query.Statement
}

var cycleChecks = map[Form]string{Recursive: "closes_cycle", Closure: "closes_cycle_in_closure"}

// New compiles the package's statements for dialect, checking cycles the
// way form does. It performs no I/O. A form other than [Recursive] or
// [Closure] is a wiring defect and panics.
func New(dialect sqlate.Dialect, form Form) *Store {
	cycleCheck, ok := cycleChecks[form]
	if !ok {
		panic(fmt.Sprintf("access: no form %q", form))
	}
	stmts := query.MustCatalog().MustCompile(statementFiles, "statements", dialect)
	return &Store{
		stmts:            stmts,
		addSubject:       stmts.Statement("add_subject"),
		addGroupClosure:  stmts.Statement("add_group_closure"),
		addResource:      stmts.Statement("add_resource"),
		addAncestors:     stmts.Statement("add_ancestors"),
		addGrant:         stmts.Statement("add_grant"),
		addMembership:    stmts.Statement("add_membership"),
		removeMembership: stmts.Statement("remove_membership"),
		lockNesting:      stmts.Statement("lock_nesting"),
		linkNesting:      stmts.Statement("link_nesting"),
		unlinkNesting:    stmts.Statement("unlink_nesting"),
		relinkNesting:    stmts.Statement("relink_nesting"),
		closesCycle:      stmts.Statement(cycleCheck).Scan(query.Scalar[bool]),
		addLabelSet:      stmts.Statement("add_label_set"),
		addLabel:         stmts.Statement("add_label"),
		addSubjectLabel:  stmts.Statement("add_subject_label"),
		addResourceLabel: stmts.Statement("add_resource_label"),
	}
}

// Verify prepares every statement against the schema sess reaches and joins
// the failures, each naming its statement.
func (s *Store) Verify(ctx context.Context, sess sqlate.Session) error {
	return s.stmts.Verify(ctx, sess)
}

// AddSubject adds a subject, and a group's pair with itself in the group
// closure. An ID already in use is [ErrSubjectExists], and a kind other
// than [Human], [Machine], or [Group] is sqlate.ErrCheckViolation.
func (s *Store) AddSubject(ctx context.Context, tx *sqlate.Tx, subject Subject) error {
	args := query.Args{"id": subject.ID.String(), "kind": string(subject.Kind)}
	if _, err := s.addSubject.Exec(ctx, tx, args); err != nil {
		return classify(err)
	}
	if subject.Kind != Group {
		return nil
	}
	_, err := s.addGroupClosure.Exec(ctx, tx, args)
	return err
}

// AddResource adds a resource, and its ancestors when it is a container. An
// ID already in use is [ErrResourceExists], and a parent that can't contain
// it is [ErrParentRefused].
func (s *Store) AddResource(ctx context.Context, tx *sqlate.Tx, resource Resource) error {
	args := query.Args{
		"id":        resource.ID.String(),
		"parent_id": nullable(resource.ParentID),
		"container": resource.Container,
	}
	if _, err := s.addResource.Exec(ctx, tx, args); err != nil {
		return classify(err)
	}
	if !resource.Container {
		return nil
	}
	_, err := s.addAncestors.Exec(ctx, tx, args)
	return classify(err)
}

// AddGrant adds a grant; one that already exists is left as it is, with no
// error. A subject, role, or resource that does not exist is
// [ErrSubjectMissing], [ErrRoleMissing], or [ErrResourceMissing].
func (s *Store) AddGrant(ctx context.Context, tx *sqlate.Tx, grant Grant) error {
	_, err := s.addGrant.Exec(ctx, tx, query.Args{
		"subject_id":  grant.SubjectID.String(),
		"role":        grant.Role,
		"resource_id": nullable(grant.ResourceID),
	})
	return classify(err)
}

// AddMembership makes a subject, a person, a machine, or another group, a
// member of a group; a membership that already exists is left as it is,
// with no error. A group that does not exist or is not a [Group] is
// [ErrGroupRefused], a member that does not exist is [ErrSubjectMissing],
// and a membership that would make a group contain itself, directly or
// through other groups, is [ErrCycleRefused]; a refusal writes nothing. The
// member, and every member it holds for at any depth, holds the group's
// grants from the next statement that reads them. The cycle check walks the
// memberships in the [Recursive] form and reads the group closure in the
// [Closure] form. A new nesting of a group adds its pairs to the closure, in
// a statement after the membership's; a person or a machine writes the
// membership alone.
//
// A change whose member is a group waits for every other such change in
// flight, so two concurrent changes can't together form a cycle; one whose
// member is a person or a machine waits for none. It relies on the
// transaction's isolation level being READ COMMITTED, PostgreSQL's default,
// so that the cycle check reads what the change before it committed.
func (s *Store) AddMembership(ctx context.Context, tx *sqlate.Tx, membership Membership) error {
	nesting, err := s.lock(ctx, tx, membership)
	if err != nil {
		return err
	}
	args := membershipArgs(membership)
	cycle, err := s.closesCycle.One(ctx, tx, args)
	if err != nil {
		return err
	}
	if cycle {
		return ErrCycleRefused
	}
	added, err := s.addMembership.Exec(ctx, tx, args)
	if err != nil || !nesting || added == 0 {
		return classify(err)
	}
	_, err = s.linkNesting.Exec(ctx, tx, args)
	return err
}

// RemoveMembership removes a subject from a group; a membership that does
// not exist changes nothing, with no error. The member, and every member it
// holds for at any depth, stops holding the group's grants from the next
// statement that reads them. A change whose member is a group waits for
// every other such change in flight, as [Store.AddMembership] does, and
// relies on READ COMMITTED as it does. A removed nesting of a group
// recomputes, in statements after the membership's, the closure pairs it
// may have formed from the memberships that remain, so a group another path
// still reaches stays a container; a person or a machine removes the
// membership alone.
func (s *Store) RemoveMembership(ctx context.Context, tx *sqlate.Tx, membership Membership) error {
	nesting, err := s.lock(ctx, tx, membership)
	if err != nil {
		return err
	}
	args := membershipArgs(membership)
	removed, err := s.removeMembership.Exec(ctx, tx, args)
	if err != nil || !nesting || removed == 0 {
		return classify(err)
	}
	if _, err := s.unlinkNesting.Exec(ctx, tx, args); err != nil {
		return err
	}
	_, err = s.relinkNesting.Exec(ctx, tx, args)
	return err
}

// AddLabelSet adds a label set. A mode other than [All] or [Any] is
// [ErrModeRefused], and a name another set already has is
// [ErrLabelSetExists]; a set that is both is [ErrModeRefused].
func (s *Store) AddLabelSet(ctx context.Context, tx *sqlate.Tx, set LabelSet) error {
	_, err := s.addLabelSet.Exec(ctx, tx, query.Args{"name": set.Name, "mode": string(set.Mode)})
	return classify(err)
}

// AddLabel adds a label to a set. A set that does not exist is
// [ErrLabelSetMissing], found before any write, even when a label of the
// same name exists; a name another label already has, in any set, is
// [ErrLabelExists].
func (s *Store) AddLabel(ctx context.Context, tx *sqlate.Tx, label Label) error {
	added, err := s.addLabel.Exec(ctx, tx, query.Args{"name": label.Name, "set_name": label.Set})
	if err != nil {
		return classify(err)
	}
	if added == 0 {
		return ErrLabelSetMissing
	}
	return nil
}

// AddSubjectLabel gives a label to a person, a machine, or a group. The
// subject, and every member it holds for at any depth, holds the label
// from the next statement that reads it. A subject that does not exist is
// [ErrSubjectMissing], a label that does not exist is [ErrLabelMissing],
// and a label the subject already holds is [ErrSubjectLabelExists].
func (s *Store) AddSubjectLabel(ctx context.Context, tx *sqlate.Tx, label SubjectLabel) error {
	_, err := s.addSubjectLabel.Exec(ctx, tx, query.Args{"subject_id": label.SubjectID.String(), "label": label.Label})
	return classify(err)
}

// AddResourceLabel puts a label on a resource. From the next statement
// that reads it, the scope pattern selects the resource only for a subject
// that passes the label's set, and selects what lies beneath the resource
// as before. A resource that does not exist is [ErrResourceMissing], a
// label that does not exist is [ErrLabelMissing], and a label the resource
// already carries is [ErrResourceLabelExists].
func (s *Store) AddResourceLabel(ctx context.Context, tx *sqlate.Tx, label ResourceLabel) error {
	_, err := s.addResourceLabel.Exec(ctx, tx, query.Args{"resource_id": label.ResourceID.String(), "label": label.Label})
	return classify(err)
}

func (s *Store) lock(ctx context.Context, tx *sqlate.Tx, membership Membership) (bool, error) {
	locked, err := s.lockNesting.Exec(ctx, tx, query.Args{"member_id": membership.MemberID.String()})
	return locked > 0, err
}

func membershipArgs(m Membership) query.Args {
	return query.Args{"group_id": m.GroupID.String(), "member_id": m.MemberID.String()}
}

func nullable(id *uuid.UUID) any {
	if id == nil {
		return nil
	}
	return id.String()
}
