package access

// CreateSubject is the subject create route's body: the kind of subject,
// human, machine, or group.
type CreateSubject struct {
	Kind string `json:"kind"`
}

// LabelSet is the label set create route's body: the set's name and its
// mode, all or any.
type LabelSet struct {
	Name string `json:"name"`
	Mode string `json:"mode"`
}

// Label is the label create route's body: the label's name and the name
// of its set.
type Label struct {
	Name string `json:"name"`
	Set  string `json:"set"`
}
