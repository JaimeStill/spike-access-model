package accessweb

import "uuid"

// CreateSubject is the subject create's body: the kind of subject, human,
// machine, or group.
type CreateSubject struct {
	Kind string `json:"kind"`
}

// Subject is a subject as the routes present it: the create's answer, each
// item of the list, and the data of the create's event.
type Subject struct {
	ID   uuid.UUID `json:"id"`
	Kind string    `json:"kind"`
}

// LabelSet is a label set as the routes present it: the label set
// create's body and answer, each item of the label set list, and the data
// of the create's event. Mode is all or any.
type LabelSet struct {
	Name string `json:"name"`
	Mode string `json:"mode"`
}

// Label is a label as the routes present it: the label create's body and
// answer, each item of the label list and of a subject's label list, and
// the data of the create's event. Set is the name of the label's set.
type Label struct {
	Name string `json:"name"`
	Set  string `json:"set"`
}

// Grant is a grant as the routes present it, each item of the grant list
// and the data of a grant's add and removal events: the subject that holds
// it, the role, and the resource it is on, null for a service-wide grant.
type Grant struct {
	SubjectID  uuid.UUID  `json:"subject_id"`
	Role       string     `json:"role"`
	ResourceID *uuid.UUID `json:"resource_id"`
}

// Membership is the data of a membership's add and removal events: the
// group and its member.
type Membership struct {
	GroupID  uuid.UUID `json:"group_id"`
	MemberID uuid.UUID `json:"member_id"`
}

// HeldLabel is the data of a held label's give and take events: the
// subject that holds the label, and the label's name.
type HeldLabel struct {
	SubjectID uuid.UUID `json:"subject_id"`
	Label     string    `json:"label"`
}
