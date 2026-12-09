package access

import "uuid"

// Kind says what a subject is.
type Kind string

const (
	// Human is a person.
	Human Kind = "human"
	// Machine is a program that acts as itself.
	Machine Kind = "machine"
	// Group holds grants for its members.
	Group Kind = "group"
)

// Subject is who holds grants, under an ID the caller chooses.
type Subject struct {
	ID   uuid.UUID
	Kind Kind
}

// Resource is what a grant applies to. Its ID is the caller's, so a
// service's own row can share it. ParentID is the resource that contains
// it, nil at a root, and Container says whether it can contain others.
type Resource struct {
	ID        uuid.UUID
	ParentID  *uuid.UUID
	Container bool
}

// Grant gives one subject one role on one resource and everything beneath
// it. A nil ResourceID makes the grant service-wide: the role applies to
// every resource.
type Grant struct {
	SubjectID  uuid.UUID
	Role       string
	ResourceID *uuid.UUID
}

// Membership makes a subject a member of a group, so the member holds what
// the group's grants give.
type Membership struct {
	GroupID  uuid.UUID
	MemberID uuid.UUID
}
