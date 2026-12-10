package accessweb

import "uuid"

// CreateSubject is the subject create's body: the kind of subject, human,
// machine, or group.
type CreateSubject struct {
	Kind string `json:"kind"`
}

// Subject is a subject as the routes present it: the create's answer and
// each item of the list.
type Subject struct {
	ID   uuid.UUID `json:"id"`
	Kind string    `json:"kind"`
}

// Grant is a grant as the routes present it, each item of the grant list:
// the subject that holds it, the role, and the resource it is on, null for
// a service-wide grant.
type Grant struct {
	SubjectID  uuid.UUID  `json:"subject_id"`
	Role       string     `json:"role"`
	ResourceID *uuid.UUID `json:"resource_id"`
}
