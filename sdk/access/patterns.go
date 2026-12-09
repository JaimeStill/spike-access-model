package access

import (
	"embed"
	"fmt"

	"github.com/standards-lab/sqlate/query"
)

// Namespace is the namespace [Patterns] publishes under.
const Namespace = "access"

// Form is how groups nested in groups are followed: by walking the
// memberships, or by reading the group closure. A [Store] keeps the closure
// current in either form, so a service can change its form between starts.
type Form string

const (
	// Recursive walks the memberships with a recursive query, in the scope
	// pattern and in the cycle check.
	Recursive Form = "recursive"
	// Closure reads the group closure, which pairs each group with itself
	// and with each group that contains it: the scope pattern joins a
	// subject's direct groups to it, and the cycle check is one lookup.
	Closure Form = "closure"
)

//go:embed patterns/*.sql patterns/closure/*.sql
var patternFiles embed.FS

// Patterns returns the package's pattern source for form, which holds
// scope with the same parameters in either form. A service registers it in
// its catalog beside query.Patterns, and builds its [Store] with the same
// form. A form other than [Recursive] or [Closure] is a wiring defect and
// panics.
func Patterns(form Form) query.Source {
	source := query.Publish(Namespace, patternFiles, "patterns")
	switch form {
	case Recursive:
		return source
	case Closure:
		return source.Overlay(patternFiles, "patterns/closure")
	}
	panic(fmt.Sprintf("access: no form %q", form))
}
