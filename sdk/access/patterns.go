package access

import (
	"embed"

	"github.com/standards-lab/sqlate/query"
)

// Namespace is the namespace [Patterns] publishes under.
const Namespace = "access"

//go:embed patterns/*.sql
var patternFiles embed.FS

// Patterns returns the package's pattern source, which holds scope. A
// service registers it in its catalog beside query.Patterns.
func Patterns() query.Source {
	return query.Publish(Namespace, patternFiles, "patterns")
}
