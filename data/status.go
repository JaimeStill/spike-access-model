package data

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"github.com/standards-lab/go-web-sdk"
	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/query"
)

// Status is the web.ProblemMatcher over the errors every domain's store
// returns: 400 for a rejected sort, filter, or cursor, its detail the
// refusal without the engine's own text; 404 for an absent row; 412 for a
// guarded command whose version is not the row's; and 503 for a database
// that can't be reached. A handler composes it after its domain's own
// matcher, which maps the constraint violations the domain names.
func Status(err error) (web.Problem, bool) {
	switch {
	case errors.Is(err, query.ErrDirectives):
		return web.Problem{Status: http.StatusBadRequest, Detail: refusal(err)}, true
	case errors.Is(err, sql.ErrNoRows):
		return web.Problem{Status: http.StatusNotFound}, true
	case errors.Is(err, query.ErrVersionMismatch):
		return web.Problem{Status: http.StatusPreconditionFailed, Detail: "the If-Match version is not the current version"}, true
	case errors.Is(err, sqlate.ErrConnectionFailed):
		return web.Problem{Status: http.StatusServiceUnavailable}, true
	}
	return web.Problem{}, false
}

func refusal(err error) string {
	if errors.Is(err, sqlate.ErrInvalidValue) {
		return "a filter or cursor value does not fit its field's type"
	}
	return strings.TrimPrefix(err.Error(), "query: ")
}
