package evaluator

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
	"uuid"

	"github.com/JaimeStill/spike-access-model/dataset"
)

// List is every row of one list in order, so its length is the list's
// total. The rows are the dataset's own and must not be changed.
type List[T any] []*T

// Page returns the page the service numbers number, from 1, of size rows.
// The last page may be shorter, and a page past it is empty. Page panics on
// a number or size below 1, which the service refuses.
func (l List[T]) Page(number, size int) List[T] {
	if number < 1 || size < 1 {
		panic(fmt.Sprintf("evaluator: page %d of size %d", number, size))
	}
	start := min((number-1)*size, len(l))
	return l[start:min(start+size, len(l))]
}

// Sort orders a list by one field, under the service's name for it. Several
// sort by each in turn, and rows equal in all of them sort by id: descending
// when every field is, and ascending otherwise. Names and titles compare by
// their bytes, which is the database's order only when they are lowercase
// letters and digits, as [dataset.Generate] makes them.
type Sort struct {
	Field      string
	Descending bool
}

var unitFields = map[string]func(a, b *dataset.Unit) int{
	"id":         func(a, b *dataset.Unit) int { return compareIDs(a.ID, b.ID) },
	"parent_id":  func(a, b *dataset.Unit) int { return compareParents(a.ParentID, b.ParentID) },
	"name":       func(a, b *dataset.Unit) int { return strings.Compare(a.Name, b.Name) },
	"version":    func(_, _ *dataset.Unit) int { return 0 },
	"created_at": func(a, b *dataset.Unit) int { return a.CreatedAt.Compare(b.CreatedAt) },
	"updated_at": func(a, b *dataset.Unit) int { return a.UpdatedAt.Compare(b.UpdatedAt) },
}

var documentFields = map[string]func(a, b *dataset.Document) int{
	"id":         func(a, b *dataset.Document) int { return compareIDs(a.ID, b.ID) },
	"unit_id":    func(a, b *dataset.Document) int { return compareIDs(a.UnitID, b.UnitID) },
	"title":      func(a, b *dataset.Document) int { return strings.Compare(a.Title, b.Title) },
	"version":    func(_, _ *dataset.Document) int { return 0 },
	"created_at": func(a, b *dataset.Document) int { return a.CreatedAt.Compare(b.CreatedAt) },
	"updated_at": func(a, b *dataset.Document) int { return a.UpdatedAt.Compare(b.UpdatedAt) },
}

func compareIDs(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) }

func compareParents(a, b *uuid.UUID) int {
	switch {
	case a == nil && b == nil:
		return 0
	case a == nil:
		return 1
	case b == nil:
		return -1
	}
	return compareIDs(*a, *b)
}

func ordering[T any](fields map[string]func(a, b *T) int, sorts []Sort) (func(a, b *T) int, error) {
	type term struct {
		compare    func(a, b *T) int
		descending bool
	}
	terms := make([]term, 0, len(sorts)+1)
	descending := len(sorts) > 0
	for _, s := range sorts {
		compare, ok := fields[s.Field]
		if !ok {
			return nil, fmt.Errorf("evaluator: no field is named %q", s.Field)
		}
		terms = append(terms, term{compare, s.Descending})
		descending = descending && s.Descending
	}
	terms = append(terms, term{fields["id"], descending})
	return func(a, b *T) int {
		for _, t := range terms {
			if c := t.compare(a, b); c != 0 {
				if t.descending {
					return -c
				}
				return c
			}
		}
		return 0
	}, nil
}

func (o DocumentOptions) filter() (func(*dataset.Document) bool, error) {
	title, err := like(o.TitleLike)
	if err != nil {
		return nil, err
	}
	return func(d *dataset.Document) bool {
		return (o.UnitID == uuid.Nil() || d.UnitID == o.UnitID) &&
			(o.TitleLike == "" || title.MatchString(d.Title))
	}, nil
}

func like(pattern string) (*regexp.Regexp, error) {
	var b strings.Builder
	b.WriteString(`(?s)\A`)
	escaped := false
	for _, r := range pattern {
		switch {
		case escaped:
			b.WriteString(regexp.QuoteMeta(string(r)))
			escaped = false
		case r == '\\':
			escaped = true
		case r == '%':
			b.WriteString(".*")
		case r == '_':
			b.WriteString(".")
		default:
			b.WriteString(regexp.QuoteMeta(string(r)))
		}
	}
	if escaped {
		return nil, fmt.Errorf("evaluator: pattern %q ends in a backslash", pattern)
	}
	b.WriteString(`\z`)
	return regexp.Compile(b.String())
}
