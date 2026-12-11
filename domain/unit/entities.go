package unit

import (
	"fmt"
	"time"
	"uuid"

	"github.com/JaimeStill/spike-access-model/text"
)

const maxNameLength = 200

// Unit is one unit as the read contract presents it. ParentID is nil at a
// root. The json tags are the scan contract: the read model's columns have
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

// Validate rejects a name [text.Check] refuses, at 200 characters. The
// parent's existence and the name's uniqueness among its siblings are the
// store's.
func (c CreateUnit) Validate() error {
	if err := text.Check("name", c.Name, maxNameLength); err != nil {
		return fmt.Errorf("%w: %w", ErrValidation, err)
	}
	return nil
}

// Identity is a command's success envelope: the unit's ID and the version
// the command left it at.
type Identity struct {
	ID      string `json:"id"`
	Version int64  `json:"version"`
}

// UnitData is the data of [UnitCreated]: the unit as the command stored it,
// its stored fields alone, without the read model's timestamps. ParentID is
// nil at a root. The json tags are the event's contract and the scan
// contract.
type UnitData struct {
	ID       string  `json:"id"`
	ParentID *string `json:"parent_id"`
	Name     string  `json:"name"`
	Version  int64   `json:"version"`
}

type seededUnit struct {
	ID       uuid.UUID  `json:"id"`
	ParentID *uuid.UUID `json:"parent_id"`
	Name     string     `json:"name"`
}
