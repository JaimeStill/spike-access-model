package access

import (
	"context"
	"embed"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
	"uuid"

	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/query"
)

//go:embed statements/*.sql
var statementFiles embed.FS

// Store adds subjects, resources, label sets, labels, and the labels
// resources include, adds and removes grants, memberships, and the labels
// subjects hold, and keeps the group closure current in either [Form]. It
// checks no authority: the caller decides who may change what. It holds no
// session; each method runs in the transaction it is given, so its rows
// commit or roll back with the caller's own. A refusal the database raises
// aborts that transaction: [Store.AddSubject]'s and [Store.AddResource]'s,
// and a row another transaction changes between a check and its write.
// Every other method checks before it writes, and its refusals leave the
// transaction usable. It also holds the statements a [Manager] authorizes
// and lists with, so [Store.Verify] covers them.
type Store struct {
	stmts              *query.Statements
	addSubject         query.Statement
	addGroupClosure    query.Statement
	addResource        query.Statement
	addAncestors       query.Statement
	grantState         query.Rows[grantState]
	addGrant           query.Statement
	removeGrant        query.Statement
	membershipState    query.Rows[membershipState]
	addMembership      query.Statement
	removeMembership   query.Statement
	lockNesting        query.Statement
	linkNesting        query.Statement
	unlinkNesting      query.Statement
	relinkNesting      query.Statement
	closesCycle        query.Rows[bool]
	labelSetState      query.Rows[bool]
	addLabelSet        query.Statement
	labelState         query.Rows[labelState]
	addLabel           query.Statement
	subjectLabelState  query.Rows[subjectLabelState]
	addSubjectLabel    query.Statement
	removeSubjectLabel query.Statement
	resourceLabelState query.Rows[resourceLabelState]
	addResourceLabel   query.Statement
	manages            query.Rows[bool]
	subjectView        query.Projection[Subject]
	memberView         query.Projection[Subject]
	grantView          query.Projection[Grant]
	labelSetView       query.Projection[LabelSet]
	labelView          query.Projection[Label]
	subjectLabelView   query.Projection[Label]
}

type grantState struct {
	SubjectKnown  bool `db:"subject_known"`
	RoleKnown     bool `db:"role_known"`
	ResourceKnown bool `db:"resource_known"`
	Granted       bool `db:"granted"`
}

type membershipState struct {
	GroupKnown  bool `db:"group_known"`
	MemberKnown bool `db:"member_known"`
	Joined      bool `db:"joined"`
}

type labelState struct {
	SetKnown bool `db:"set_known"`
	Taken    bool `db:"taken"`
}

type subjectLabelState struct {
	SubjectKnown bool `db:"subject_known"`
	LabelKnown   bool `db:"label_known"`
	Held         bool `db:"held"`
}

type resourceLabelState struct {
	ResourceKnown bool `db:"resource_known"`
	LabelKnown    bool `db:"label_known"`
	Included      bool `db:"included"`
}

const maxNameLength = 200

var cycleChecks = map[Form]string{Recursive: "closes_cycle", Closure: "closes_cycle_in_closure"}

// New compiles the package's statements for dialect against a catalog of
// query.Patterns and [Patterns] in form, checking cycles the way form does.
// It performs no I/O. A form other than [Recursive] or
// [Closure] is a wiring defect and panics.
func New(dialect sqlate.Dialect, form Form) *Store {
	cycleCheck, ok := cycleChecks[form]
	if !ok {
		panic(fmt.Sprintf("access: no form %q", form))
	}
	stmts := query.MustCatalog(query.Patterns(), Patterns(form)).MustCompile(statementFiles, "statements", dialect)
	return &Store{
		stmts:              stmts,
		addSubject:         stmts.Statement("add_subject"),
		addGroupClosure:    stmts.Statement("add_group_closure"),
		addResource:        stmts.Statement("add_resource"),
		addAncestors:       stmts.Statement("add_ancestors"),
		grantState:         stmts.Statement("grant_state").Scan(query.Scanner[grantState]()),
		addGrant:           stmts.Statement("add_grant"),
		removeGrant:        stmts.Statement("remove_grant"),
		membershipState:    stmts.Statement("membership_state").Scan(query.Scanner[membershipState]()),
		addMembership:      stmts.Statement("add_membership"),
		removeMembership:   stmts.Statement("remove_membership"),
		lockNesting:        stmts.Statement("lock_nesting"),
		linkNesting:        stmts.Statement("link_nesting"),
		unlinkNesting:      stmts.Statement("unlink_nesting"),
		relinkNesting:      stmts.Statement("relink_nesting"),
		closesCycle:        stmts.Statement(cycleCheck).Scan(query.Scalar[bool]),
		labelSetState:      stmts.Statement("label_set_state").Scan(query.Scalar[bool]),
		addLabelSet:        stmts.Statement("add_label_set"),
		labelState:         stmts.Statement("label_state").Scan(query.Scanner[labelState]()),
		addLabel:           stmts.Statement("add_label"),
		subjectLabelState:  stmts.Statement("subject_label_state").Scan(query.Scanner[subjectLabelState]()),
		addSubjectLabel:    stmts.Statement("add_subject_label"),
		removeSubjectLabel: stmts.Statement("remove_subject_label"),
		resourceLabelState: stmts.Statement("resource_label_state").Scan(query.Scanner[resourceLabelState]()),
		addResourceLabel:   stmts.Statement("add_resource_label"),
		manages:            stmts.Statement("manages").Scan(query.Scalar[bool]),
		subjectView:        stmts.Statement("subject_view").Project(scanSubject),
		memberView:         stmts.Statement("member_view").Project(scanSubject),
		grantView:          stmts.Statement("grant_view").Project(scanGrant),
		labelSetView:       stmts.Statement("label_set_view").Project(scanLabelSet),
		labelView:          stmts.Statement("label_view").Project(scanLabel),
		subjectLabelView:   stmts.Statement("subject_label_view").Project(scanLabel),
	}
}

// Verify prepares every statement against the schema sess reaches, checks
// each read model's declared fields against its columns, and joins the
// failures, each naming its statement.
func (s *Store) Verify(ctx context.Context, sess sqlate.Session) error {
	return query.Verify(ctx, sess, s.stmts, s.subjectView, s.memberView, s.grantView, s.labelSetView, s.labelView, s.subjectLabelView)
}

// AddSubject adds a subject, and a group's pair with itself in the group
// closure. A kind other than [Human], [Machine], or [Group] is
// [ErrKindRefused], found before any statement, which leaves the
// transaction usable; an ID already in use is [ErrSubjectExists].
func (s *Store) AddSubject(ctx context.Context, tx *sqlate.Tx, subject Subject) error {
	switch subject.Kind {
	case Human, Machine, Group:
	default:
		return ErrKindRefused
	}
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

// AddGrant adds a grant. It validates before it writes: a grant on
// [ServiceResource] is [ErrTargetRefused], found before any statement, and
// then the references: a subject that does not exist is [ErrSubjectMissing], then a role
// that does not exist is [ErrRoleMissing], then a resource that does not
// exist is [ErrResourceMissing], and then a grant the subject already
// holds is [ErrGrantExists]; each refusal writes nothing and leaves the
// transaction usable. A row another transaction changes between the check
// and the write is refused by the database, which aborts the transaction.
func (s *Store) AddGrant(ctx context.Context, tx *sqlate.Tx, grant Grant) error {
	if grant.ResourceID != nil && grant.ResourceID.String() == ServiceResource {
		return ErrTargetRefused
	}
	args := grantArgs(grant)
	state, err := s.grantState.One(ctx, tx, args)
	switch {
	case err != nil:
		return err
	case !state.SubjectKnown:
		return ErrSubjectMissing
	case !state.RoleKnown:
		return ErrRoleMissing
	case !state.ResourceKnown:
		return ErrResourceMissing
	case state.Granted:
		return ErrGrantExists
	}
	_, err = s.addGrant.Exec(ctx, tx, args)
	return classify(err)
}

// RemoveGrant removes a grant: the subject, and every member it holds for
// at any depth, stops holding what the grant gives from the next statement
// that reads it. A grant the subject does not hold, whether or not what it
// names exists, is [ErrGrantMissing], found before any write; the refusal
// leaves the transaction usable.
func (s *Store) RemoveGrant(ctx context.Context, tx *sqlate.Tx, grant Grant) error {
	args := grantArgs(grant)
	state, err := s.grantState.One(ctx, tx, args)
	switch {
	case err != nil:
		return err
	case !state.Granted:
		return ErrGrantMissing
	}
	removed, err := s.removeGrant.Exec(ctx, tx, args)
	if err == nil && removed == 0 {
		return ErrGrantMissing
	}
	return err
}

// AddMembership makes a subject, a person, a machine, or another group, a
// member of a group. It validates before it writes: a group that does not
// exist or is not a [Group] is [ErrGroupRefused], then a member that does
// not exist is [ErrSubjectMissing], then a membership the group already
// has is [ErrMembershipExists], and then a membership that would make a
// group contain itself, directly or through other groups, is
// [ErrCycleRefused]; each refusal writes nothing and leaves the
// transaction usable. The member, and every member it holds for at any
// depth, holds the group's grants from the next statement that reads them.
// The cycle check walks the memberships in the [Recursive] form and reads
// the group closure in the [Closure] form. A new nesting of a group adds
// its pairs to the closure, in a statement after the membership's; a
// person or a machine writes the membership alone.
//
// A change whose member is a group waits for every other such change in
// flight, so two concurrent changes can't together form a cycle; one whose
// member is a person or a machine waits for none, and a membership another
// transaction adds between its check and its write is refused by the
// database, which aborts the transaction. It relies on the transaction's
// isolation level being READ COMMITTED, PostgreSQL's default, so that the
// checks read what the change before it committed.
func (s *Store) AddMembership(ctx context.Context, tx *sqlate.Tx, membership Membership) error {
	nesting, err := s.lock(ctx, tx, membership)
	if err != nil {
		return err
	}
	args := membershipArgs(membership)
	state, err := s.membershipState.One(ctx, tx, args)
	switch {
	case err != nil:
		return err
	case !state.GroupKnown:
		return ErrGroupRefused
	case !state.MemberKnown:
		return ErrSubjectMissing
	case state.Joined:
		return ErrMembershipExists
	}
	cycle, err := s.closesCycle.One(ctx, tx, args)
	if err != nil {
		return err
	}
	if cycle {
		return ErrCycleRefused
	}
	if _, err := s.addMembership.Exec(ctx, tx, args); err != nil || !nesting {
		return classify(err)
	}
	_, err = s.linkNesting.Exec(ctx, tx, args)
	return err
}

// RemoveMembership removes a subject from a group. A membership the group
// does not have, whether or not the group and the member exist, is
// [ErrMembershipMissing], found before any write; the refusal leaves the
// transaction usable. The member, and every member it holds for at any
// depth, stops holding the group's grants from the next statement that
// reads them. A change whose member is a group waits for every other such
// change in flight, as [Store.AddMembership] does, and relies on READ
// COMMITTED as it does. A removed nesting of a group recomputes, in
// statements after the membership's, the closure pairs it may have formed
// from the memberships that remain, so a group another path still reaches
// stays a container; a person or a machine removes the membership alone.
func (s *Store) RemoveMembership(ctx context.Context, tx *sqlate.Tx, membership Membership) error {
	nesting, err := s.lock(ctx, tx, membership)
	if err != nil {
		return err
	}
	args := membershipArgs(membership)
	state, err := s.membershipState.One(ctx, tx, args)
	switch {
	case err != nil:
		return err
	case !state.Joined:
		return ErrMembershipMissing
	}
	removed, err := s.removeMembership.Exec(ctx, tx, args)
	switch {
	case err != nil:
		return err
	case removed == 0:
		return ErrMembershipMissing
	case !nesting:
		return nil
	}
	if _, err := s.unlinkNesting.Exec(ctx, tx, args); err != nil {
		return err
	}
	_, err = s.relinkNesting.Exec(ctx, tx, args)
	return err
}

// AddLabelSet adds a label set. It validates before it writes: a name
// that breaks the rules of [ErrNameRefused] is that error, and then a mode
// other than [All] or [Any] is [ErrModeRefused], both found before any
// statement, and then a name another set already has is
// [ErrLabelSetExists]; each refusal writes nothing and leaves the
// transaction usable. A set another transaction adds between the check
// and the write is refused by the database, which aborts the transaction.
func (s *Store) AddLabelSet(ctx context.Context, tx *sqlate.Tx, set LabelSet) error {
	if !validName(set.Name) {
		return ErrNameRefused
	}
	if set.Mode != All && set.Mode != Any {
		return ErrModeRefused
	}
	taken, err := s.labelSetState.One(ctx, tx, query.Args{"name": set.Name})
	switch {
	case err != nil:
		return err
	case taken:
		return ErrLabelSetExists
	}
	_, err = s.addLabelSet.Exec(ctx, tx, query.Args{"name": set.Name, "mode": string(set.Mode)})
	return classify(err)
}

// AddLabel adds a label to a set. It validates before it writes: a name or
// a set's name that breaks the rules of [ErrNameRefused] is that error,
// found before any statement, and then the reference: a set that does not
// exist is [ErrLabelSetMissing],
// even when a label of the same name exists, and then a name another
// label already has, in any set, is [ErrLabelExists]; either refusal
// writes nothing and leaves the transaction usable. A row another
// transaction changes between the check and the write is refused by the
// database, which aborts the transaction.
func (s *Store) AddLabel(ctx context.Context, tx *sqlate.Tx, label Label) error {
	if !validName(label.Name) || !validName(label.Set) {
		return ErrNameRefused
	}
	args := query.Args{"name": label.Name, "set_name": label.Set}
	state, err := s.labelState.One(ctx, tx, args)
	switch {
	case err != nil:
		return err
	case !state.SetKnown:
		return ErrLabelSetMissing
	case state.Taken:
		return ErrLabelExists
	}
	_, err = s.addLabel.Exec(ctx, tx, args)
	return classify(err)
}

// AddSubjectLabel gives a label to a person, a machine, or a group. The
// subject, and every member it holds for at any depth, holds the label
// from the next statement that reads it. It validates before it writes: a
// label's name that breaks the rules of [ErrNameRefused] is that error,
// found before any statement, and then the references: a subject that
// does not exist is
// [ErrSubjectMissing], then a label that does not exist is
// [ErrLabelMissing], and then a label the subject already holds is
// [ErrSubjectLabelExists]; each refusal writes nothing and leaves the
// transaction usable. A row another transaction changes between the check
// and the write is refused by the database, which aborts the transaction.
func (s *Store) AddSubjectLabel(ctx context.Context, tx *sqlate.Tx, label SubjectLabel) error {
	if !validName(label.Label) {
		return ErrNameRefused
	}
	args := query.Args{"subject_id": label.SubjectID.String(), "label": label.Label}
	state, err := s.subjectLabelState.One(ctx, tx, args)
	switch {
	case err != nil:
		return err
	case !state.SubjectKnown:
		return ErrSubjectMissing
	case !state.LabelKnown:
		return ErrLabelMissing
	case state.Held:
		return ErrSubjectLabelExists
	}
	_, err = s.addSubjectLabel.Exec(ctx, tx, args)
	return classify(err)
}

// RemoveSubjectLabel takes a label from a person, a machine, or a group.
// From the next statement that reads it, the subject stops holding the
// label, and every member it holds for at any depth stops holding it
// through the subject. A label's name that breaks the rules of
// [ErrNameRefused] is that error, found before any statement; then a label
// the subject does not hold, whether or not the subject and the label
// exist, is [ErrSubjectLabelMissing], found before any write. Either
// refusal leaves the transaction usable.
func (s *Store) RemoveSubjectLabel(ctx context.Context, tx *sqlate.Tx, label SubjectLabel) error {
	if !validName(label.Label) {
		return ErrNameRefused
	}
	args := query.Args{"subject_id": label.SubjectID.String(), "label": label.Label}
	state, err := s.subjectLabelState.One(ctx, tx, args)
	switch {
	case err != nil:
		return err
	case !state.Held:
		return ErrSubjectLabelMissing
	}
	removed, err := s.removeSubjectLabel.Exec(ctx, tx, args)
	if err == nil && removed == 0 {
		return ErrSubjectLabelMissing
	}
	return err
}

// AddResourceLabel puts a label on a resource. From the next statement
// that reads it, the scope pattern selects the resource only for a subject
// that passes the label's set, and selects what lies beneath the resource
// as before. It validates before it writes: [ServiceResource] is
// [ErrTargetRefused], found before any statement, and then the references:
// a resource that does not exist is [ErrResourceMissing], then a label that
// does not exist is [ErrLabelMissing], and then a label the resource
// already includes is [ErrResourceLabelExists]; each refusal writes nothing
// and leaves the transaction usable. A row another transaction changes
// between the check and the write is refused by the database, which aborts
// the transaction.
func (s *Store) AddResourceLabel(ctx context.Context, tx *sqlate.Tx, label ResourceLabel) error {
	if label.ResourceID.String() == ServiceResource {
		return ErrTargetRefused
	}
	args := query.Args{"resource_id": label.ResourceID.String(), "label": label.Label}
	state, err := s.resourceLabelState.One(ctx, tx, args)
	switch {
	case err != nil:
		return err
	case !state.ResourceKnown:
		return ErrResourceMissing
	case !state.LabelKnown:
		return ErrLabelMissing
	case state.Included:
		return ErrResourceLabelExists
	}
	_, err = s.addResourceLabel.Exec(ctx, tx, args)
	return classify(err)
}

func (s *Store) lock(ctx context.Context, tx *sqlate.Tx, membership Membership) (bool, error) {
	locked, err := s.lockNesting.Exec(ctx, tx, query.Args{"member_id": membership.MemberID.String()})
	return locked > 0, err
}

func validName(name string) bool {
	return strings.TrimSpace(name) != "" &&
		name != "." && name != ".." &&
		utf8.ValidString(name) &&
		utf8.RuneCountInString(name) <= maxNameLength &&
		!strings.ContainsFunc(name, unicode.IsControl) &&
		!strings.ContainsRune(name, utf8.RuneError)
}

func grantArgs(g Grant) query.Args {
	return query.Args{
		"subject_id":  g.SubjectID.String(),
		"role":        g.Role,
		"resource_id": nullable(g.ResourceID),
	}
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
