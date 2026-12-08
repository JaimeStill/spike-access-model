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
// breaks: it must not be blank, must be at most 200 characters, and must
// hold no control character. It also refuses a value that isn't UTF-8,
// which JSON can't carry unchanged. Its error names what, the flag that
// held value.
func Text(what, value string) error {
	switch {
	case !utf8.ValidString(value):
		return errors.New(what + " must be UTF-8")
	case strings.TrimSpace(value) == "":
		return errors.New(what + " must not be blank")
	case utf8.RuneCountInString(value) > maxTextLength:
		return fmt.Errorf("%s must be at most %d characters", what, maxTextLength)
	case strings.ContainsFunc(value, unicode.IsControl):
		return errors.New(what + " must hold no control character")
	}
	return nil
}
