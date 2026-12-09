package unit

import "errors"

var (
	// ErrValidation classifies a command input's rejection; wrapped with the
	// field's reason, it reaches the wire as a 400's detail.
	ErrValidation = errors.New("invalid command")

	// ErrNameTaken reports a name a sibling already has.
	ErrNameTaken = errors.New("a unit with that name already exists under the same parent")

	// ErrParentMissing reports a parent that does not exist or under which
	// the caller may not create a unit, two cases no response tells apart.
	ErrParentMissing = errors.New("the parent unit does not exist")

	// ErrRootRefused reports a root unit the caller may not create.
	ErrRootRefused = errors.New("the caller may not create a root unit")
)
