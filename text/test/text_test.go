package text_test

import (
	"testing"

	"github.com/JaimeStill/spike-access-model/text"
)

func TestCheck(t *testing.T) {
	for name, tc := range map[string]struct{ value, want string }{
		"fits":                          {"a b", ""},
		"at the limit, in characters":   {"ééé", ""},
		"empty":                         {"", "title must not be blank"},
		"blank":                         {" \t", "title must not be blank"},
		"over the limit, in characters": {"éééé", "title must be at most 3 characters"},
		"a NUL":                         {"a\x00b", "title must hold no control character"},
		"a line break":                  {"a\nb", "title must hold no control character"},
		"an invalid byte":               {"a\xff", "title must be UTF-8, without the replacement character U+FFFD"},
		"a replacement character":       {"a\ufffd", "title must be UTF-8, without the replacement character U+FFFD"},
	} {
		t.Run(name, func(t *testing.T) {
			got := ""
			if err := text.Check("title", tc.value, 3); err != nil {
				got = err.Error()
			}
			if got != tc.want {
				t.Errorf("Check(%q) = %q, want %q", tc.value, got, tc.want)
			}
		})
	}
}
