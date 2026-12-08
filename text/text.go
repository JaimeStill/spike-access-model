package text

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Check reports the first rule value breaks, in words that name field: it
// must not be blank, must be at most limit characters, must hold no control
// character, and must be intact UTF-8. Text that holds U+FFFD is not intact:
// encoding/json decodes each invalid byte to that character.
func Check(field, value string, limit int) error {
	switch {
	case strings.TrimSpace(value) == "":
		return errors.New(field + " must not be blank")
	case utf8.RuneCountInString(value) > limit:
		return fmt.Errorf("%s must be at most %d characters", field, limit)
	case strings.ContainsFunc(value, unicode.IsControl):
		return errors.New(field + " must hold no control character")
	case strings.ContainsRune(value, utf8.RuneError):
		return errors.New(field + " must be UTF-8, without the replacement character U+FFFD")
	}
	return nil
}
