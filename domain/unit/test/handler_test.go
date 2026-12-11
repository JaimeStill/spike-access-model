package unit_test

import (
	"database/sql/driver"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/standards-lab/go-web-sdk"
	"github.com/standards-lab/go-web-sdk/webtest"
	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/sqltest"

	"github.com/JaimeStill/spike-access-model/caller"
	"github.com/JaimeStill/spike-access-model/data"
	"github.com/JaimeStill/spike-access-model/domain/unit"
	"github.com/JaimeStill/spike-access-model/internal/domaintest"
	"github.com/JaimeStill/spike-access-model/sdk/access"
)

const (
	unitID   = "00000000-0000-7000-8000-000000000001"
	parentID = "00000000-0000-7000-8000-000000000002"
)

const (
	readCapability   = "spike.unit.read"
	createCapability = "spike.unit.create"
)

var created = time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)

func routes(t *testing.T, responses ...sqltest.Response) (http.Handler, *sqltest.Recorder) {
	t.Helper()
	h, db, _ := serve(t, responses...)
	return h, db
}

func serve(t *testing.T, responses ...sqltest.Response) (http.Handler, *sqltest.Recorder, *domaintest.Events) {
	t.Helper()
	events := &domaintest.Events{}
	h, db := domaintest.Serve(t, func(db *data.Database, limits web.Limits, logger *slog.Logger) *web.Group {
		return unit.Routes(unit.New(db, access.New(db.Dialect(), access.Recursive), events.Recorder()), limits, logger)
	}, responses...)
	return h, db, events
}

func units(names ...string) sqltest.Response {
	r := sqltest.Response{Columns: []string{"id", "parent_id", "name", "version", "created_at", "updated_at"}}
	for i, name := range names {
		id := fmt.Sprintf("00000000-0000-7000-8000-%012d", i+1)
		r.Rows = append(r.Rows, []driver.Value{id, parentID, name, int64(1), created, created})
	}
	return r
}

var (
	added    = sqltest.Response{Affected: 1}
	identity = sqltest.Response{Columns: []string{"id", "parent_id", "name", "version"}, Rows: [][]driver.Value{{unitID, parentID, "Acme", int64(1)}}}
	noRow    = sqltest.Response{Columns: []string{"id", "parent_id", "name", "version"}}
)

func TestCreate_AnswersTheIdentityWithItsLocation(t *testing.T) {
	for name, tc := range map[string]struct {
		body     string
		parent   any
		unitName string
	}{
		"a root":                {`{"name":"Acme"}`, nil, "Acme"},
		"a root by null":        {`{"parent_id":null,"name":"Acme"}`, nil, "Acme"},
		"a child":               {`{"parent_id":"` + parentID + `","name":"Acme"}`, parentID, "Acme"},
		"a child by a urn":      {`{"parent_id":"urn:uuid:` + parentID + `","name":"Acme"}`, parentID, "Acme"},
		"the longest name":      {`{"name":"` + strings.Repeat("é", 200) + `"}`, nil, strings.Repeat("é", 200)},
		"a name with its space": {`{"name":"Acme West"}`, nil, "Acme West"},
	} {
		t.Run(name, func(t *testing.T) {
			h, db, events := serve(t, added, added, identity)
			rec := domaintest.Send(h, "POST", "/units", tc.body)
			if got := domaintest.Decode[unit.Identity](t, rec, http.StatusCreated); got != (unit.Identity{ID: unitID, Version: 1}) {
				t.Errorf("identity = %+v", got)
			}
			if got := rec.Header().Get("Location"); got != "/units/"+unitID {
				t.Errorf("Location = %q, want the unit's path", got)
			}
			if got, want := db.Ops(), []sqltest.Op{sqltest.OpBegin, sqltest.OpExec, sqltest.OpExec, sqltest.OpQuery, sqltest.OpCommit}; !slices.Equal(got, want) {
				t.Fatalf("calls = %v, want the resource, its ancestors, and the unit in one transaction, %v", got, want)
			}
			resource, created := db.Calls()[1].Args, db.Calls()[3].Args
			id := resource[0]
			if got := fmt.Sprint(id); uuid.MustParse(got)[6]>>4 != 7 {
				t.Errorf("ID = %s, want a version 7 UUID", got)
			}
			if !slices.Equal(resource, []any{id, tc.parent, true}) || !slices.Equal(created, []any{tc.unitName, id, domaintest.Caller, createCapability}) {
				t.Errorf("resource = %v, unit = %v, want one ID, under %v, named %q, created as the caller with %s", resource, created, tc.parent, tc.unitName, createCapability)
			}
			assertCreated(t, events)
		})
	}
}

func TestCreate_ARefusalRollsTheTransactionBack(t *testing.T) {
	for name, responses := range map[string][]sqltest.Response{
		"the resource refused": {domaintest.ParentRefused()},
		"the unit refused":     {added, added, domaintest.Violation(sqlate.ErrUniqueViolation)},
		"the caller refused":   {added, added, noRow},
	} {
		t.Run(name, func(t *testing.T) {
			h, db, events := serve(t, responses...)
			domaintest.Send(h, "POST", "/units", `{"name":"Acme"}`)
			if ops := db.Ops(); ops[len(ops)-1] != sqltest.OpRollback || slices.Contains(ops, sqltest.OpCommit) {
				t.Errorf("calls = %v, want a rollback and no commit", ops)
			}
			if written, _ := events.Written(); len(written) != 0 {
				t.Errorf("events = %+v, want none", written)
			}
		})
	}
}

func assertCreated(t *testing.T, events *domaintest.Events) {
	t.Helper()
	written, inTx := events.Written()
	if len(written) != 1 || !inTx {
		t.Fatalf("events = %+v, in a transaction %t, want one in the transaction", written, inTx)
	}
	e := written[0]
	if e.Type != "spike.unit.created" || e.Type != unit.UnitCreated.Type() || e.Subject != unitID || e.Source != domaintest.Source {
		t.Errorf("event = %+v, want spike.unit.created about %s", e, unitID)
	}
	if want := `{"id":"` + unitID + `","parent_id":"` + parentID + `","name":"Acme","version":1}`; string(e.Data) != want {
		t.Errorf("data = %s, want the stored unit, %s", e.Data, want)
	}
	if !maps.Equal(e.Extensions, map[string]string{caller.Extension: domaintest.Caller}) {
		t.Errorf("extensions = %v, want the caller alone", e.Extensions)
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
		"create: an invalid byte":        {"POST", "/units", "{\"name\":\"a\xff\"}", "body: invalid UTF-8"},
		"create: a lone surrogate":       {"POST", "/units", `{"name":"a\ud800"}`, "body: invalid surrogate"},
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
			problem := domaintest.Decode[web.Problem](t, domaintest.Send(h, tc.method, tc.path, tc.body), http.StatusBadRequest)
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
	const (
		root  = `{"name":"Acme"}`
		child = `{"name":"Acme","parent_id":"` + parentID + `"}`
	)
	for name, tc := range map[string]struct {
		responses          []sqltest.Response
		method, path, body string
		status             int
		detail             string
	}{
		"a duplicate sibling name": {[]sqltest.Response{added, added, domaintest.Violation(sqlate.ErrUniqueViolation)}, "POST", "/units", root, http.StatusConflict, "a unit with that name already exists under the same parent"},
		"a missing parent":         {[]sqltest.Response{domaintest.ParentRefused()}, "POST", "/units", child, http.StatusConflict, "the parent unit does not exist"},
		"a parent out of scope":    {[]sqltest.Response{added, added, noRow}, "POST", "/units", child, http.StatusConflict, "the parent unit does not exist"},
		"a root out of scope":      {[]sqltest.Response{added, added, noRow}, "POST", "/units", root, http.StatusForbidden, "the caller may not create a root unit"},
		"an ID already in use":     {[]sqltest.Response{domaintest.Violation(sqlate.ErrUniqueViolation)}, "POST", "/units", root, http.StatusInternalServerError, ""},
		"a breached check":         {[]sqltest.Response{added, added, domaintest.Violation(sqlate.ErrCheckViolation)}, "POST", "/units", root, http.StatusInternalServerError, ""},
		"an unknown ID":            {[]sqltest.Response{units()}, "GET", "/units/" + unitID, "", http.StatusNotFound, ""},
		"a value not of its type":  {[]sqltest.Response{{Err: fmt.Errorf("%w: %s", sqlate.ErrInvalidValue, domaintest.EngineText)}}, "GET", "/units?parent_id=nope", "", http.StatusBadRequest, "a filter or cursor value does not fit its field's type"},
		"an unreachable database":  {[]sqltest.Response{{Err: fmt.Errorf("%w: %s", sqlate.ErrConnectionFailed, domaintest.EngineText)}}, "GET", "/units", "", http.StatusServiceUnavailable, ""},
	} {
		t.Run(name, func(t *testing.T) {
			h, _ := routes(t, tc.responses...)
			rec := domaintest.Send(h, tc.method, tc.path, tc.body)
			if problem := domaintest.Decode[web.Problem](t, rec, tc.status); problem.Detail != tc.detail {
				t.Errorf("detail = %q, want %q", problem.Detail, tc.detail)
			}
			for _, leak := range []string{domaintest.EngineText, domaintest.Constraint} {
				if strings.Contains(rec.Body.String(), leak) {
					t.Errorf("body = %s, want nothing of the engine's %q", rec.Body, leak)
				}
			}
		})
	}
}

func TestFind_AnswersTheUnit(t *testing.T) {
	h, db := routes(t, units("Acme"))
	got := domaintest.Decode[map[string]any](t, domaintest.Send(h, "GET", "/units/"+unitID, ""), http.StatusOK)
	want := map[string]any{
		"id": unitID, "parent_id": parentID, "name": "Acme", "version": 1.0,
		"created_at": "2026-12-08T12:00:00Z", "updated_at": "2026-12-08T12:00:00Z",
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("unit = %v, want %v", got, want)
	}
	if args := db.Calls()[0].Args; !slices.Equal(args, []any{domaintest.Caller, readCapability, unitID}) {
		t.Errorf("args = %v, want the caller, its capability, and the ID", args)
	}
}

func TestList_PagesByNumberThenByCursor(t *testing.T) {
	firstReadsOnePastThePage := sqltest.WithTotal(units("a", "b", "c"), 5)
	h, db := routes(t, firstReadsOnePastThePage, sqltest.WithTotal(units("c", "d"), 5))

	first := domaintest.Decode[web.Page[unit.Unit]](t, domaintest.Send(h, "GET", "/units?size=2&sort=name", ""), http.StatusOK)
	if len(first.Items) != 2 || first.Page != 1 || first.Size != 2 || *first.Total != 5 || !first.More || first.Next == "" {
		t.Fatalf("first page = %+v", first)
	}

	next := "/units?size=2&sort=name&cursor=" + url.QueryEscape(first.Next)
	second := domaintest.Decode[web.Page[unit.Unit]](t, domaintest.Send(h, "GET", next, ""), http.StatusOK)
	if len(second.Items) != 2 || second.Page != 0 || *second.Total != 5 || second.More || second.Next != "" {
		t.Errorf("continued page = %+v", second)
	}
	if args := db.Calls()[1].Args; !slices.Contains(args, any("b")) {
		t.Errorf("continued args = %v, want the first page's last name", args)
	}

	other := "/units?size=2&sort=created_at&cursor=" + url.QueryEscape(first.Next)
	if rec := domaintest.Send(h, "GET", other, ""); rec.Code != http.StatusBadRequest {
		t.Errorf("the cursor under another sort = %d, want 400", rec.Code)
	}
}

func TestList_AnEmptyCollectionCountsZero(t *testing.T) {
	h, _ := routes(t, sqltest.WithTotal(units(), 0))
	rec := domaintest.Send(h, "GET", "/units", "")
	if got := strings.TrimSpace(rec.Body.String()); got != `{"items":[],"page":1,"size":20,"total":0,"more":false}` {
		t.Errorf("page = %s", got)
	}
}

func TestList_FiltersBindTheRequestsValues(t *testing.T) {
	for name, tc := range map[string]struct {
		query, predicate string
		args             []any
	}{
		"equality":    {"name=a", "q.name = CAST($3 AS text)", []any{"a"}},
		"membership":  {"name=a&name=b", "q.name IN (CAST($3 AS text), CAST($4 AS text))", []any{"a", "b"}},
		"an operator": {"name%5Blike%5D=a%25", "q.name LIKE CAST($3 AS text)", []any{"a%"}},
		"the roots":   {"parent_id%5Bnull%5D=true", "q.parent_id IS NULL", nil},
		"a parent":    {"parent_id=" + parentID, "q.parent_id = CAST($3 AS uuid)", []any{parentID}},
	} {
		t.Run(name, func(t *testing.T) {
			h, db := routes(t, sqltest.WithTotal(units("a"), 1))
			domaintest.Decode[web.Page[unit.Unit]](t, domaintest.Send(h, "GET", "/units?"+tc.query, ""), http.StatusOK)
			call := db.Calls()[0]
			if !strings.Contains(call.SQL, tc.predicate) || !slices.Equal(call.Args[2:2+len(tc.args)], tc.args) {
				t.Errorf("call = %q %v, want %q bound to %v", call.SQL, call.Args, tc.predicate, tc.args)
			}
		})
	}
}

func TestReads_BindTheirCallerAndTheirOwnCapability(t *testing.T) {
	const other = "00000000-0000-7000-8000-0000000000bb"
	firstReadsOnePastThePage := sqltest.WithTotal(units("a", "b"), 2)
	h, db := routes(t, firstReadsOnePastThePage, sqltest.WithTotal(units("b"), 2), units("a"))
	send := func(id, path string) *httptest.ResponseRecorder {
		return domaintest.Send(h, "GET", path, "", webtest.Header{Name: caller.Header, Value: id})
	}

	first := domaintest.Decode[web.Page[unit.Unit]](t, send(domaintest.Caller, "/units?size=1"), http.StatusOK)
	domaintest.Decode[web.Page[unit.Unit]](t, send(other, "/units?size=1&cursor="+url.QueryEscape(first.Next)), http.StatusOK)
	domaintest.Decode[unit.Unit](t, send(other, "/units/"+unitID), http.StatusOK)
	for i, want := range []string{domaintest.Caller, other, other} {
		if args := db.Calls()[i].Args; !slices.Equal(args[:2], []any{want, readCapability}) {
			t.Errorf("read %d: args = %v, want %s and %s first", i, args, want, readCapability)
		}
	}

	for _, field := range []string{"access_subject", "access_capability"} {
		if rec := send(other, "/units?"+field+"="+domaintest.Caller); rec.Code != http.StatusBadRequest {
			t.Errorf("a filter on %s = %d, want 400", field, rec.Code)
		}
	}
}

func TestCreate_BindsItsCallerAndItsOwnCapability(t *testing.T) {
	const other = "00000000-0000-7000-8000-0000000000bb"
	for name, body := range map[string]string{
		"a root":  `{"name":"Acme"}`,
		"a child": `{"name":"Acme","parent_id":"` + parentID + `"}`,
	} {
		t.Run(name, func(t *testing.T) {
			h, db := routes(t, added, added, identity)
			domaintest.Send(h, "POST", "/units", body, webtest.Header{Name: caller.Header, Value: other})
			if args := db.Calls()[3].Args; !slices.Equal(args[len(args)-2:], []any{other, createCapability}) {
				t.Errorf("args = %v, want %s and %s last", args, other, createCapability)
			}
		})
	}
}
