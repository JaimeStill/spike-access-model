package document

import "errors"

var (
	// ErrValidation classifies a command input's rejection; wrapped with the
	// field's reason, it reaches the wire as a 400's detail.
	ErrValidation = errors.New("invalid command")

	// ErrUnitMissing reports a unit that does not exist or in which the
	// caller may not create a document, two cases no response tells apart.
	ErrUnitMissing = errors.New("the unit does not exist")

	// ErrLabelMissing reports a label, put on or taken off a document the
	// caller may label, that does not exist.
	ErrLabelMissing = errors.New("the label does not exist")

	// ErrLabelIncluded reports a label, put on a document the caller may
	// label, that the document already includes.
	ErrLabelIncluded = errors.New("the document already includes the label")

	// ErrLabelNotIncluded reports a label, taken off a document the caller
	// may label, that the document does not include.
	ErrLabelNotIncluded = errors.New("the document does not include the label")
)
