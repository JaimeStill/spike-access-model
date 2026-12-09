package domaintest

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/standards-lab/go-web-sdk"
	"github.com/standards-lab/go-web-sdk/webtest"
	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/query"
	"github.com/standards-lab/sqlate/sqltest"

	"github.com/JaimeStill/spike-access-model/caller"
	"github.com/JaimeStill/spike-access-model/data"
	"github.com/JaimeStill/spike-access-model/sdk/access"
)

const (
	// Caller is the ID of the caller [Send] names.
	Caller = "00000000-0000-7000-8000-0000000000aa"
	// EngineText is the engine's own message in a [Violation].
	EngineText = "engine text"
	// Constraint is the constraint a [Violation] names.
	Constraint = "uq_secret"
)

// Serve returns the handler of the group routes builds over a database that
// answers with responses in order, and the driver's Recorder. The group's
// list takes cursors and pages of 20 by default and 100 at most, and each
// request needs a caller, as under the service's /api.
func Serve(t testing.TB, routes func(*data.Database, web.Limits, *slog.Logger) *web.Group, responses ...sqltest.Response) (http.Handler, *sqltest.Recorder) {
	t.Helper()
	pool, rec := sqltest.Open(t, responses...)
	db := data.New(sqlate.Wrap(pool, sqltest.Dialect{}), query.MustCatalog(query.Patterns(), access.Patterns()))
	limits := web.Limits{DefaultSize: 20, MaxSize: 100, Cursor: true}
	logger := slog.New(slog.DiscardHandler)
	r := web.NewRouter()
	r.Use(caller.Require(logger))
	r.Mount(web.NewModule(routes(db, limits, logger)))
	return r, rec
}

// Send serves one request with h, from [Caller] unless headers name another,
// and returns its recorded response.
func Send(h http.Handler, method, path, body string, headers ...webtest.Header) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set(caller.Header, Caller)
	for _, header := range headers {
		r.Header.Set(header.Name, header.Value)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

// Decode returns rec's JSON body as a T, and fails the test when rec's
// status is not status.
func Decode[T any](t testing.TB, rec *httptest.ResponseRecorder, status int) T {
	t.Helper()
	var v T
	if rec.Code != status {
		t.Fatalf("status = %d, want %d: %s", rec.Code, status, rec.Body)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}
	return v
}

// ParentRefused returns the response of a resource whose parent does not
// exist or can't contain it, with [EngineText] as the engine's message.
func ParentRefused() sqltest.Response {
	return sqltest.Response{Err: &sqlate.ConstraintError{
		Constraint: "access_fk_resource_parent",
		Class:      sqlate.ErrForeignKeyViolation,
		Err:        errors.New(EngineText),
	}}
}

// Ops returns the kind of each call rec recorded, in order.
func Ops(rec *sqltest.Recorder) []sqltest.Op {
	var ops []sqltest.Op
	for _, call := range rec.Calls() {
		ops = append(ops, call.Op)
	}
	return ops
}

// Violation returns the response of a statement that breached a constraint
// of the given class, such as sqlate.ErrUniqueViolation.
func Violation(class error) sqltest.Response {
	return sqltest.Response{Err: &sqlate.ConstraintError{Constraint: Constraint, Class: class, Err: errors.New(EngineText)}}
}
