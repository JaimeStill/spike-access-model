package access

import (
	"context"
	"embed"
	"uuid"

	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/query"
)

//go:embed statements/*.sql
var statementFiles embed.FS

// Store adds subjects, resources, and grants, and adds and removes
// memberships. It checks no authority: the
// caller decides who may add what. It holds no session; each method runs in
// the transaction it is given, so its rows commit or roll back with the
// caller's own. A refusal aborts that transaction.
type Store struct {
	stmts        *query.Statements
	addSubject   query.Statement
	addResource  query.Statement
	addAncestors query.Statement
	addGrant     query.Statement
	addMember    query.Statement
	removeMember query.Statement
}

// New compiles the package's statements for dialect. It performs no I/O.
func New(dialect sqlate.Dialect) *Store {
	stmts := query.MustCatalog().MustCompile(statementFiles, "statements", dialect)
	return &Store{
		stmts:        stmts,
		addSubject:   stmts.Statement("add_subject"),
		addResource:  stmts.Statement("add_resource"),
		addAncestors: stmts.Statement("add_ancestors"),
		addGrant:     stmts.Statement("add_grant"),
		addMember:    stmts.Statement("add_membership"),
		removeMember: stmts.Statement("remove_membership"),
	}
}

// Verify prepares every statement against the schema sess reaches and joins
// the failures, each naming its statement.
func (s *Store) Verify(ctx context.Context, sess sqlate.Session) error {
	return s.stmts.Verify(ctx, sess)
}

// AddSubject adds a subject. An ID already in use is [ErrSubjectExists],
// and a kind other than [Human], [Machine], or [Group] is
// sqlate.ErrCheckViolation.
func (s *Store) AddSubject(ctx context.Context, tx *sqlate.Tx, subject Subject) error {
	_, err := s.addSubject.Exec(ctx, tx, query.Args{"id": subject.ID.String(), "kind": string(subject.Kind)})
	return classify(err)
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

// AddMembership makes a subject a member of a group; a membership that
// already exists is left as it is, with no error. A group that does not
// exist or is not a [Group] is [ErrGroupRefused], and a member that does not
// exist is [ErrSubjectMissing]. The member holds the group's grants from the
// next statement that reads them.
func (s *Store) AddMembership(ctx context.Context, tx *sqlate.Tx, membership Membership) error {
	_, err := s.addMember.Exec(ctx, tx, membershipArgs(membership))
	return classify(err)
}

// RemoveMembership removes a subject from a group; a membership that does
// not exist changes nothing, with no error. The member stops holding the
// group's grants from the next statement that reads them.
func (s *Store) RemoveMembership(ctx context.Context, tx *sqlate.Tx, membership Membership) error {
	_, err := s.removeMember.Exec(ctx, tx, membershipArgs(membership))
	return classify(err)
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
