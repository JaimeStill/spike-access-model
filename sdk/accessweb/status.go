package accessweb

import (
	"errors"
	"net/http"
	"strings"

	"github.com/standards-lab/go-web-sdk"
	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/query"

	"github.com/JaimeStill/spike-access-model/sdk/access"
)

var invalid = []error{access.ErrKindRefused, access.ErrModeRefused, access.ErrNameRefused}

var conflicts = []error{
	access.ErrSubjectExists,
	access.ErrSubjectMissing,
	access.ErrRoleMissing,
	access.ErrResourceMissing,
	access.ErrTargetRefused,
	access.ErrGroupRefused,
	access.ErrCycleRefused,
	access.ErrLabelSetMissing,
	access.ErrLabelMissing,
	access.ErrLabelSetExists,
	access.ErrLabelExists,
	access.ErrSubjectLabelExists,
	access.ErrSubjectLabelMissing,
	access.ErrGrantExists,
	access.ErrGrantMissing,
	access.ErrMembershipExists,
	access.ErrMembershipMissing,
}

func status(err error) (web.Problem, bool) {
	switch {
	case errors.Is(err, access.ErrRefused):
		return web.Problem{Status: http.StatusForbidden, Detail: access.ErrRefused.Error()}, true
	case errors.Is(err, query.ErrDirectives):
		return web.Problem{Status: http.StatusBadRequest, Detail: refusal(err)}, true
	case errors.Is(err, sqlate.ErrConnectionFailed):
		return web.Problem{Status: http.StatusServiceUnavailable}, true
	}
	for _, e := range invalid {
		if errors.Is(err, e) {
			return web.Problem{Status: http.StatusBadRequest, Detail: e.Error()}, true
		}
	}
	for _, e := range conflicts {
		if errors.Is(err, e) {
			return web.Problem{Status: http.StatusConflict, Detail: e.Error()}, true
		}
	}
	return web.Problem{}, false
}

func refusal(err error) string {
	if errors.Is(err, sqlate.ErrInvalidValue) {
		return "a filter or cursor value does not fit its field's type"
	}
	return strings.TrimPrefix(err.Error(), "query: ")
}

func concealed(err error) error {
	if errors.Is(err, access.ErrRefused) {
		return web.Problem{Status: http.StatusNotFound}
	}
	return err
}
