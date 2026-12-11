package document

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/JaimeStill/spike-access-model/text"
)

const maxTitleLength = 200

// Document is one document as the read contract presents it. Version is
// what a rename names in If-Match. The json tags are the scan contract: the
// read model's columns have the same names.
type Document struct {
	ID        string    `json:"id"`
	UnitID    string    `json:"unit_id"`
	Title     string    `json:"title"`
	Version   int64     `json:"version"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// CreateDocument is the create command's input: the unit the document is
// created in, which is required, and its title.
type CreateDocument struct {
	UnitID *uuid.UUID `json:"unit_id"`
	Title  string     `json:"title"`
}

// Validate rejects an absent unit, and a title [text.Check] refuses, at 200
// characters. The unit's existence is the store's.
func (c CreateDocument) Validate() error {
	if c.UnitID == nil {
		return fmt.Errorf("%w: unit_id is required", ErrValidation)
	}
	return validTitle(c.Title)
}

// RenameDocument is the rename command's input: the title that replaces the
// document's own.
type RenameDocument struct {
	Title string `json:"title"`
}

// Validate rejects the titles [CreateDocument.Validate] rejects.
func (r RenameDocument) Validate() error {
	return validTitle(r.Title)
}

func validTitle(title string) error {
	if err := text.Check("title", title, maxTitleLength); err != nil {
		return fmt.Errorf("%w: %w", ErrValidation, err)
	}
	return nil
}

// Identity is a command's success envelope: the document's ID and the
// version the command left it at.
type Identity struct {
	ID      string `json:"id"`
	Version int64  `json:"version"`
}

// Label is one label on a document: its name, its set, and the set's mode,
// all or any. The json tags are the scan contract.
type Label struct {
	Name string `json:"name"`
	Set  string `json:"set"`
	Mode string `json:"mode"`
}

// DocumentData is the data of [DocumentCreated] and [DocumentRenamed]: the
// document as the command stored it, its stored fields alone, without the
// read model's timestamps. The json tags are the event's contract and the
// scan contract.
type DocumentData struct {
	ID      string `json:"id"`
	UnitID  string `json:"unit_id"`
	Title   string `json:"title"`
	Version int64  `json:"version"`
}

// LabelData is the data of [LabelAdded] and [LabelRemoved]: the row that
// puts a label on a document, the document's ID and the label's name, which
// names it among every set. A removal carries the row it removed.
type LabelData struct {
	DocumentID string `json:"document_id"`
	Label      string `json:"label"`
}

func validLabel(label string) error {
	if !utf8.ValidString(label) || strings.ContainsRune(label, 0) {
		return fmt.Errorf("%w: label must be UTF-8 and hold no NUL character", ErrValidation)
	}
	return nil
}

type seededDocument struct {
	ID     uuid.UUID `json:"id"`
	UnitID uuid.UUID `json:"unit_id"`
	Title  string    `json:"title"`
}

type seededLabel struct {
	DocumentID uuid.UUID `json:"document_id"`
	Label      string    `json:"label"`
}
