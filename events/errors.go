package events

import "errors"

// ProblemUnknownCursor is the problem type of a follow refused for its
// cursor, the type web-app-sdk's event adapter recognizes.
const ProblemUnknownCursor = "urn:standards-lab:problem:unknown-cursor"

var (
	// ErrValidation classifies a refused follow: a type that breaks the
	// event type rule, or one outside the stream's prefix.
	ErrValidation = errors.New("invalid event follow")

	// ErrUnknownCursor classifies a follow whose cursor the route does not
	// know: one that is not a cursor, one taken in a stream since
	// recreated, or one past the stream's last sequence.
	ErrUnknownCursor = errors.New("the stream does not know the cursor")

	// ErrNotReady reports a follow refused because the stream cannot be
	// described: the broker is not connected, or the stream is missing. It
	// wraps the cause.
	ErrNotReady = errors.New("the event stream is not ready")
)
