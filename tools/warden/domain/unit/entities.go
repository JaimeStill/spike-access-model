package unit

import "uuid"

// CreateUnit is the create route's body: the parent the unit is created
// under, nil for a root, and its name.
type CreateUnit struct {
	ParentID *uuid.UUID `json:"parent_id"`
	Name     string     `json:"name"`
}
