package dataset

import (
	"time"
	"uuid"
)

// Dataset is one size of the generated data. Every row names only rows of
// the same dataset, and every unit comes after its parent. Each unit and
// each document is also a resource with the same ID and parent, of which
// the units alone are containers.
type Dataset struct {
	Units          []Unit
	Documents      []Document
	Subjects       []Subject
	Memberships    []Membership
	Grants         []Grant
	LabelSets      []LabelSet
	Labels         []Label
	SubjectLabels  []SubjectLabel
	ResourceLabels []ResourceLabel

	// Readers is every named reader, in the order of the name constants.
	Readers []Reader
	// Nesting is the groups of the largest nesting, level by level from its
	// one top group.
	Nesting []uuid.UUID
	// Chain is five groups, each containing the next, with no other member,
	// grant, or label. It is separate from Nesting, so Nesting's top group
	// can be added to its last group.
	Chain []uuid.UUID
}

// Unit is one unit, at version 1. ParentID is nil at an organization, the
// root of its units.
type Unit struct {
	ID        uuid.UUID
	ParentID  *uuid.UUID
	Name      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Document is one document, at version 1, directly in the unit UnitID
// names.
type Document struct {
	ID        uuid.UUID
	UnitID    uuid.UUID
	Title     string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Kind says what a subject is.
type Kind string

const (
	// Human is a person.
	Human Kind = "human"
	// Machine is a program that acts as itself.
	Machine Kind = "machine"
	// Group holds grants and labels for its members.
	Group Kind = "group"
)

// Subject is a person, a machine, or a group.
type Subject struct {
	ID   uuid.UUID
	Kind Kind
}

// Membership puts one subject, which may be a group, directly in one group.
type Membership struct {
	GroupID  uuid.UUID
	MemberID uuid.UUID
}

// Grant gives one subject one of the service's roles on one unit or
// document, or service-wide when ResourceID is nil.
type Grant struct {
	SubjectID  uuid.UUID
	Role       string
	ResourceID *uuid.UUID
}

// Mode says whether a set asks a reader for all or any of the labels a
// document includes from it.
type Mode string

const (
	// All asks for every one of them.
	All Mode = "all"
	// Any asks for at least one of them.
	Any Mode = "any"
)

// LabelSet is a named set of labels.
type LabelSet struct {
	Name string
	Mode Mode
}

// Label is one label, named uniquely across sets, in the set Set names.
type Label struct {
	Name string
	Set  string
}

// SubjectLabel is one label a subject holds.
type SubjectLabel struct {
	SubjectID uuid.UUID
	Label     string
}

// ResourceLabel is one label on a document.
type ResourceLabel struct {
	ResourceID uuid.UUID
	Label      string
}
