package text

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Check reports the first rule value breaks, in words that name field: it
// must not be blank, must be at most limit characters, and must hold no
// control character.
func Check(field, value string, limit int) error {
	switch {
	case strings.TrimSpace(value) == "":
		return errors.New(field + " must not be blank")
	case utf8.RuneCountInString(value) > limit:
		return fmt.Errorf("%s must be at most %d characters", field, limit)
	case strings.ContainsFunc(value, unicode.IsControl):
		return errors.New(field + " must hold no control character")
	}
	return nil
}
