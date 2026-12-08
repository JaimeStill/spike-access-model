package unit_test

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/standards-lab/go-web-sdk"
	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/query"
	"github.com/standards-lab/sqlate/sqltest"

	"github.com/JaimeStill/spike-access-model/data"
	"github.com/JaimeStill/spike-access-model/domain/unit"
)

const (
	unitID   = "00000000-0000-7000-8000-000000000001"
	parentID = "00000000-0000-7000-8000-000000000002"
)

var created = time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)

func routes(t *testing.T, responses ...sqltest.Response) (http.Handler, *sqltest.Recorder) {
	t.Helper()
	pool, rec := sqltest.Open(t, responses...)
	db := data.New(sqlate.Wrap(pool, sqltest.Dialect{}), query.MustCatalog(query.Patterns()))
	r := web.NewRouter()
	limits := web.Limits{DefaultSize: 20, MaxSize: 100, Cursor: true}
	r.Mount(web.NewModule(unit.Routes(unit.New(db), limits, slog.New(slog.DiscardHandler))))
	return r, rec
}

func send(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder, status int) T {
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

func units(names ...string) sqltest.Response {
	r := sqltest.Response{Columns: []string{"id", "parent_id", "name", "version", "created_at", "updated_at"}}
	for i, name := range names {
		id := fmt.Sprintf("00000000-0000-7000-8000-%012d", i+1)
		r.Rows = append(r.Rows, []driver.Value{id, parentID, name, int64(1), created, created})
	}
	return r
}

func TestCreate_AnswersTheIdentityWithItsLocation(t *testing.T) {
	for name, tc := range map[string]struct {
		body string
		args []any
	}{
		"a root":                {`{"name":"Acme"}`, []any{nil, "Acme"}},
		"a root by null":        {`{"parent_id":null,"name":"Acme"}`, []any{nil, "Acme"}},
		"a child":               {`{"parent_id":"` + parentID + `","name":"Acme"}`, []any{parentID, "Acme"}},
		"a child by a urn":      {`{"parent_id":"urn:uuid:` + parentID + `","name":"Acme"}`, []any{parentID, "Acme"}},
		"the longest name":      {`{"name":"` + strings.Repeat("é", 200) + `"}`, []any{nil, strings.Repeat("é", 200)}},
		"a name with its space": {`{"name":"Acme West"}`, []any{nil, "Acme West"}},
	} {
		t.Run(name, func(t *testing.T) {
			h, db := routes(t, sqltest.Response{Columns: []string{"id", "version"}, Rows: [][]driver.Value{{unitID, int64(1)}}})
			rec := send(h, "POST", "/units", tc.body)
			if got := decode[unit.Identity](t, rec, http.StatusCreated); got != (unit.Identity{ID: unitID, Version: 1}) {
				t.Errorf("identity = %+v", got)
			}
			if got := rec.Header().Get("Location"); got != "/units/"+unitID {
				t.Errorf("Location = %q, want the unit's path", got)
			}
			if calls := db.Calls(); len(calls) != 1 || !slices.Equal(calls[0].Args, tc.args) {
				t.Errorf("calls = %+v, want one create bound to %v", calls, tc.args)
			}
		})
	}
}

func TestRoutes_RefuseInvalidInputBeforeTheDatabase(t *testing.T) {
	for name, tc := range map[string]struct {
		method, path, body string
		detail             string
	}{
		"create: no body":                {"POST", "/units", "", "empty body"},
		"create: not JSON":               {"POST", "/units", "{", "body"},
		"create: an unknown field":       {"POST", "/units", `{"name":"a","code":"b"}`, "code"},
		"create: a malformed parent":     {"POST", "/units", `{"name":"a","parent_id":"nope"}`, "body"},
		"create: an empty parent":        {"POST", "/units", `{"name":"a","parent_id":""}`, "body"},
		"create: no name":                {"POST", "/units", `{}`, "name must not be blank"},
		"create: a blank name":           {"POST", "/units", `{"name":" "}`, "name must not be blank"},
		"create: a long name":            {"POST", "/units", `{"name":"` + strings.Repeat("a", 201) + `"}`, "at most 200 characters"},
		"create: a control character":    {"POST", "/units", `{"name":"a\u0000b"}`, "control character"},
		"find: a malformed ID":           {"GET", "/units/nope", "", "UUID"},
		"list: a malformed page":         {"GET", "/units?page=x", "", "page"},
		"list: page zero":                {"GET", "/units?page=0", "", "page"},
		"list: a size over the limit":    {"GET", "/units?size=101", "", "size"},
		"list: a page with a cursor":     {"GET", "/units?page=2&cursor=abc", "", "cursor"},
		"list: a cursor no page issued":  {"GET", "/units?cursor=abc", "", "cursor is malformed"},
		"list: an unknown filter field":  {"GET", "/units?code=a", "", `unknown filter field "code"`},
		"list: an unknown sort field":    {"GET", "/units?sort=code", "", `unknown sort field "code"`},
		"list: an unknown operator":      {"GET", "/units?name%5Bnear%5D=a", "", `unknown filter operator "near"`},
		"list: like on a field not text": {"GET", "/units?version%5Blike%5D=1", "", "like applies to a text field"},
		"list: like on an unknown field": {"GET", "/units?code%5Blike%5D=1", "", `unknown filter field "code"`},
	} {
		t.Run(name, func(t *testing.T) {
			h, db := routes(t)
			problem := decode[web.Problem](t, send(h, tc.method, tc.path, tc.body), http.StatusBadRequest)
			if !strings.Contains(problem.Detail, tc.detail) {
				t.Errorf("detail = %q, want it to name %q", problem.Detail, tc.detail)
			}
			if calls := db.Calls(); len(calls) != 0 {
				t.Errorf("calls = %+v, want none", calls)
			}
		})
	}
}

func TestRoutes_MapTheEnginesRefusals(t *testing.T) {
	violation := func(class error) sqltest.Response {
		return sqltest.Response{Err: &sqlate.ConstraintError{Constraint: "uq_secret", Class: class, Err: errors.New("engine text")}}
	}
	for name, tc := range map[string]struct {
		response     sqltest.Response
		method, path string
		status       int
		detail       string
	}{
		"a duplicate sibling name": {violation(sqlate.ErrUniqueViolation), "POST", "/units", http.StatusConflict, "a unit with that name already exists under the same parent"},
		"a missing parent":         {violation(sqlate.ErrForeignKeyViolation), "POST", "/units", http.StatusConflict, "the parent unit does not exist"},
		"a breached check":         {violation(sqlate.ErrCheckViolation), "POST", "/units", http.StatusInternalServerError, ""},
		"an unknown ID":            {units(), "GET", "/units/" + unitID, http.StatusNotFound, ""},
		"a value not of its type":  {sqltest.Response{Err: fmt.Errorf("%w: engine text", sqlate.ErrInvalidValue)}, "GET", "/units?parent_id=nope", http.StatusBadRequest, "a filter or cursor value does not fit its field's type"},
		"an unreachable database":  {sqltest.Response{Err: fmt.Errorf("%w: engine text", sqlate.ErrConnectionFailed)}, "GET", "/units", http.StatusServiceUnavailable, ""},
	} {
		t.Run(name, func(t *testing.T) {
			h, _ := routes(t, tc.response)
			rec := send(h, tc.method, tc.path, `{"name":"Acme"}`)
			if problem := decode[web.Problem](t, rec, tc.status); problem.Detail != tc.detail {
				t.Errorf("detail = %q, want %q", problem.Detail, tc.detail)
			}
			for _, leak := range []string{"engine text", "uq_secret"} {
				if strings.Contains(rec.Body.String(), leak) {
					t.Errorf("body = %s, want nothing of the engine's %q", rec.Body, leak)
				}
			}
		})
	}
}

func TestFind_AnswersTheUnit(t *testing.T) {
	h, db := routes(t, units("Acme"))
	got := decode[map[string]any](t, send(h, "GET", "/units/"+unitID, ""), http.StatusOK)
	want := map[string]any{
		"id": unitID, "parent_id": parentID, "name": "Acme", "version": 1.0,
		"created_at": "2026-12-08T12:00:00Z", "updated_at": "2026-12-08T12:00:00Z",
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("unit = %v, want %v", got, want)
	}
	if args := db.Calls()[0].Args; !slices.Equal(args, []any{unitID}) {
		t.Errorf("args = %v, want the ID", args)
	}
}

func TestList_PagesByNumberThenByCursor(t *testing.T) {
	firstReadsOnePastThePage := sqltest.WithTotal(units("a", "b", "c"), 5)
	h, db := routes(t, firstReadsOnePastThePage, sqltest.WithTotal(units("c", "d"), 5))

	first := decode[web.Page[unit.Unit]](t, send(h, "GET", "/units?size=2&sort=name", ""), http.StatusOK)
	if len(first.Items) != 2 || first.Page != 1 || first.Size != 2 || *first.Total != 5 || !first.More || first.Next == "" {
		t.Fatalf("first page = %+v", first)
	}

	next := "/units?size=2&sort=name&cursor=" + url.QueryEscape(first.Next)
	second := decode[web.Page[unit.Unit]](t, send(h, "GET", next, ""), http.StatusOK)
	if len(second.Items) != 2 || second.Page != 0 || *second.Total != 5 || second.More || second.Next != "" {
		t.Errorf("continued page = %+v", second)
	}
	if args := db.Calls()[1].Args; !slices.Contains(args, any("b")) {
		t.Errorf("continued args = %v, want the first page's last name", args)
	}

	other := "/units?size=2&sort=created_at&cursor=" + url.QueryEscape(first.Next)
	if rec := send(h, "GET", other, ""); rec.Code != http.StatusBadRequest {
		t.Errorf("the cursor under another sort = %d, want 400", rec.Code)
	}
}

func TestList_AnEmptyCollectionCountsZero(t *testing.T) {
	h, _ := routes(t, sqltest.WithTotal(units(), 0))
	rec := send(h, "GET", "/units", "")
	if got := strings.TrimSpace(rec.Body.String()); got != `{"items":[],"page":1,"size":20,"total":0,"more":false}` {
		t.Errorf("page = %s", got)
	}
}

func TestList_FiltersBindTheRequestsValues(t *testing.T) {
	for name, tc := range map[string]struct {
		query, predicate string
		args             []any
	}{
		"equality":    {"name=a", "q.name = CAST($1 AS text)", []any{"a"}},
		"membership":  {"name=a&name=b", "q.name IN (CAST($1 AS text), CAST($2 AS text))", []any{"a", "b"}},
		"an operator": {"name%5Blike%5D=a%25", "q.name LIKE CAST($1 AS text)", []any{"a%"}},
		"the roots":   {"parent_id%5Bnull%5D=true", "q.parent_id IS NULL", nil},
		"a parent":    {"parent_id=" + parentID, "q.parent_id = CAST($1 AS uuid)", []any{parentID}},
	} {
		t.Run(name, func(t *testing.T) {
			h, db := routes(t, sqltest.WithTotal(units("a"), 1))
			decode[web.Page[unit.Unit]](t, send(h, "GET", "/units?"+tc.query, ""), http.StatusOK)
			call := db.Calls()[0]
			if !strings.Contains(call.SQL, tc.predicate) || !slices.Equal(call.Args[:len(tc.args)], tc.args) {
				t.Errorf("call = %q %v, want %q bound to %v", call.SQL, call.Args, tc.predicate, tc.args)
			}
		})
	}
}
