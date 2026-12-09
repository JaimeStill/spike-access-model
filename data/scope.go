package data

import (
	"github.com/standards-lab/sqlate/query"

	"github.com/JaimeStill/spike-access-model/caller"
)

// Scope returns the arguments of a statement that includes sdk/access's
// scope pattern, limiting it to the resources on which subject holds capability.
// The capability is the operation's own, never the request's.
func Scope(subject caller.Subject, capability string) query.Args {
	return query.Args{"access_subject": subject.ID.String(), "access_capability": capability}
}
