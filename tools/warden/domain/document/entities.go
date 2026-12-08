package document

import "uuid"

// CreateDocument is the create route's body: the unit the document is
// created in and its title.
type CreateDocument struct {
	UnitID uuid.UUID `json:"unit_id"`
	Title  string    `json:"title"`
}

// RenameDocument is the rename route's body: the title that replaces the
// document's own.
type RenameDocument struct {
	Title string `json:"title"`
}
