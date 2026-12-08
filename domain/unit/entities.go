package unit

import (
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
	"uuid"
)

const maxNameLength = 200

// Unit is one unit as the read contract presents it. ParentID is nil at a
// root. The json tags are the scan contract: the read model's columns carry
// the same names.
type Unit struct {
	ID        string    `json:"id"`
	ParentID  *string   `json:"parent_id"`
	Name      string    `json:"name"`
	Version   int64     `json:"version"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// CreateUnit is the create command's input: the parent the unit is created
// under, nil for a root, and its name.
type CreateUnit struct {
	ParentID *uuid.UUID `json:"parent_id"`
	Name     string     `json:"name"`
}

// Validate rejects a name that is blank, longer than 200 characters, or
// holds a control character. The parent's existence and the name's
// uniqueness among its siblings are the store's.
func (c CreateUnit) Validate() error {
	switch {
	case strings.TrimSpace(c.Name) == "":
		return fmt.Errorf("%w: name must not be blank", ErrValidation)
	case utf8.RuneCountInString(c.Name) > maxNameLength:
		return fmt.Errorf("%w: name must be at most %d characters", ErrValidation, maxNameLength)
	case strings.ContainsFunc(c.Name, unicode.IsControl):
		return fmt.Errorf("%w: name must hold no control character", ErrValidation)
	}
	return nil
}

// Identity is a command's success envelope: the unit's ID and the version
// the command left it at.
type Identity struct {
	ID      string `json:"id"`
	Version int64  `json:"version"`
}
