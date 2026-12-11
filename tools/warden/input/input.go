package input

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
	"uuid"
)

const maxTextLength = 200

// ID parses value as a UUID. Its error names what, the argument or flag
// that held value.
func ID(what, value string) (uuid.UUID, error) {
	id, err := uuid.Parse(value)
	if err != nil {
		return uuid.UUID{}, fmt.Errorf("%s: %q is not a UUID", what, value)
	}
	return id, nil
}

// Text reports the first rule of the service's names and titles that value
// breaks: it must not be blank, must be at most 200 characters, must hold
// no control character, and must be UTF-8 without the replacement character
// U+FFFD. Its error names what, the flag that held value.
func Text(what, value string) error {
	switch {
	case strings.TrimSpace(value) == "":
		return errors.New(what + " must not be blank")
	case utf8.RuneCountInString(value) > maxTextLength:
		return fmt.Errorf("%s must be at most %d characters", what, maxTextLength)
	case strings.ContainsFunc(value, unicode.IsControl):
		return errors.New(what + " must hold no control character")
	case strings.ContainsRune(value, utf8.RuneError):
		return errors.New(what + " must be UTF-8, without the replacement character U+FFFD")
	}
	return nil
}

// Label reports the first rule of the service's label names that value
// breaks, or that keeps it from naming one path segment: it must not be
// empty, "." or "..", and must be UTF-8 holding no NUL character. Its error
// names what, the argument that held value.
func Label(what, value string) error {
	return segment(what, value)
}

// Role reports the first rule that keeps value, a role's name, from naming
// one path segment, the rules of [Label]. Its error names what, the
// argument that held value.
func Role(what, value string) error {
	return segment(what, value)
}

func segment(what, value string) error {
	switch {
	case value == "":
		return errors.New(what + " must not be empty")
	case value == "." || value == "..":
		return fmt.Errorf("%s must not be %q", what, value)
	case !utf8.ValidString(value) || strings.ContainsRune(value, 0):
		return errors.New(what + " must be UTF-8 and hold no NUL character")
	}
	return nil
}
