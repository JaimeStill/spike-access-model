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
