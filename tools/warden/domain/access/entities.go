package access

// CreateSubject is the subject create route's body: the kind of subject,
// human, machine, or group.
type CreateSubject struct {
	Kind string `json:"kind"`
}
