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

// ServiceResource is the ID of the service resource, the resource the
// package's migrations add to stand for the whole service. Only a
// service-wide grant reaches it, so a subject holds a capability on it
// exactly when it holds the capability service-wide; a [Manager] tests the
// management capability on it for what isn't a resource. It takes no grant
// and no label: [Store.AddGrant] and [Store.AddResourceLabel] refuse it
// with [ErrTargetRefused].
const ServiceResource = "00000000-0000-4000-8000-000000000001"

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

// Mode says what a resource's labels from one set ask of a subject.
type Mode string

const (
	// All asks a subject to hold every label the resource includes from the
	// set.
	All Mode = "all"
	// Any asks a subject to hold at least one label the resource includes
	// from the set.
	Any Mode = "any"
)

// LabelSet names a set of labels and its [Mode].
type LabelSet struct {
	Name string
	Mode Mode
}

// Label is one label, named uniquely across sets, in the set Set names.
type Label struct {
	Name string
	Set  string
}

// SubjectLabel gives one subject one label, which every member it holds
// for at any depth holds too.
type SubjectLabel struct {
	SubjectID uuid.UUID
	Label     string
}

// ResourceLabel puts one label on one resource, and on nothing beneath it.
type ResourceLabel struct {
	ResourceID uuid.UUID
	Label      string
}
