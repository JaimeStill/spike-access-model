package document_test

import (
	"database/sql/driver"
	"encoding/json"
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
	"github.com/JaimeStill/spike-access-model/domain/document"
	"github.com/JaimeStill/spike-access-model/internal/domaintest"
	"github.com/JaimeStill/spike-access-model/sdk/access"
	"github.com/JaimeStill/spike-access-model/sdk/accessweb"
)

const (
	documentID = "00000000-0000-7000-8000-000000000001"
	unitID     = "00000000-0000-7000-8000-00000000000a"
	nilID      = "00000000-0000-0000-0000-000000000000"
)

const (
	readCapability   = "spike.document.read"
	createCapability = "spike.document.create"
	renameCapability = "spike.document.rename"
	labelCapability  = "spike.document.label"
)

var created = time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)

func routes(t *testing.T, responses ...sqltest.Response) (http.Handler, *sqltest.Recorder) {
	t.Helper()
	h, db, _ := serve(t, responses...)
	return h, db
}

func serve(t *testing.T, responses ...sqltest.Response) (http.Handler, *sqltest.Recorder, *domaintest.Events) {
	t.Helper()
	return serveSharing(t, &sharer{}, responses...)
}

func serveSharing(t *testing.T, sharer document.Sharer, responses ...sqltest.Response) (http.Handler, *sqltest.Recorder, *domaintest.Events) {
	t.Helper()
	events := &domaintest.Events{}
	h, db := domaintest.Serve(t, func(db *data.Database, limits web.Limits, logger *slog.Logger) *web.Group {
		svc := document.New(db, access.New(db.Dialect(), access.Recursive), events.Recorder(), sharer, accessweb.DefineKinds(managementEvents))
		return document.Routes(svc, limits, logger)
	}, responses...)
	return h, db, events
}

func statements(db *sqltest.Recorder) []sqltest.Call {
	return slices.DeleteFunc(db.Calls(), func(c sqltest.Call) bool { return c.Op != sqltest.OpExec && c.Op != sqltest.OpQuery })
}

func assertOneEvent(t *testing.T, events *domaintest.Events, db *sqltest.Recorder, typ, data string) {
	t.Helper()
	if ops := db.Ops(); ops[0] != sqltest.OpBegin || ops[len(ops)-1] != sqltest.OpCommit {
		t.Errorf("calls = %v, want one transaction, committed", ops)
	}
	written, inTx := events.Written()
	if len(written) != 1 || !inTx {
		t.Fatalf("events = %+v, in a transaction %t, want one in the transaction", written, inTx)
	}
	e := written[0]
	if e.Type != typ || e.Subject != documentID || e.Source != domaintest.Source {
		t.Errorf("event = %+v, want %s about %s", e, typ, documentID)
	}
	if string(e.Data) != data {
		t.Errorf("data = %s, want %s", e.Data, data)
	}
	if !maps.Equal(e.Extensions, map[string]string{caller.Extension: domaintest.Caller}) {
		t.Errorf("extensions = %v, want the caller alone", e.Extensions)
	}
}

func assertNoEvent(t *testing.T, events *domaintest.Events, db *sqltest.Recorder) {
	t.Helper()
	if written, _ := events.Written(); len(written) != 0 {
		t.Errorf("events = %+v, want none", written)
	}
	if slices.Contains(db.Ops(), sqltest.OpCommit) {
		t.Errorf("calls = %v, want no commit", db.Ops())
	}
}

func documents(titles ...string) sqltest.Response {
	r := sqltest.Response{Columns: []string{"id", "unit_id", "title", "version", "created_at", "updated_at"}}
	for i, title := range titles {
		id := fmt.Sprintf("00000000-0000-7000-8000-%012d", i+1)
		r.Rows = append(r.Rows, []driver.Value{id, unitID, title, int64(1), created, created})
	}
	return r
}

func versions(current ...int64) sqltest.Response {
	r := sqltest.Response{Columns: []string{"version"}}
	for _, v := range current {
		r.Rows = append(r.Rows, []driver.Value{v})
	}
	return r
}

func labelState(rows ...[2]bool) sqltest.Response {
	r := sqltest.Response{Columns: []string{"known", "included"}}
	for _, row := range rows {
		r.Rows = append(r.Rows, []driver.Value{row[0], row[1]})
	}
	return r
}

var (
	unknownLabel = labelState([2]bool{false, false})
	labelOff     = labelState([2]bool{true, false})
	labelOn      = labelState([2]bool{true, true})
)

func labels(rows ...[3]string) sqltest.Response {
	r := sqltest.Response{Columns: []string{"name", "set", "mode"}}
	for _, l := range rows {
		r.Rows = append(r.Rows, []driver.Value{l[0], l[1], l[2]})
	}
	return r
}

var (
	added    = sqltest.Response{Affected: 1}
	identity = stored("Plan", 1)
	noRow    = stored("", 0)
)

func stored(title string, version int64) sqltest.Response {
	r := sqltest.Response{Columns: []string{"id", "unit_id", "title", "version"}}
	if version > 0 {
		r.Rows = [][]driver.Value{{documentID, unitID, title, version}}
	}
	return r
}

var (
	planCreated = `{"id":"` + documentID + `","unit_id":"` + unitID + `","title":"Plan","version":1}`
)

func TestCreate_AnswersTheIdentityWithItsLocation(t *testing.T) {
	longest := strings.Repeat("é", 200)
	for name, tc := range map[string]struct {
		body        string
		unit, title string
	}{
		"a document":        {`{"unit_id":"` + unitID + `","title":"The plan"}`, unitID, "The plan"},
		"a unit by a urn":   {`{"unit_id":"urn:uuid:` + unitID + `","title":"Plan"}`, unitID, "Plan"},
		"the nil unit":      {`{"unit_id":"` + nilID + `","title":"Plan"}`, nilID, "Plan"},
		"the longest title": {`{"unit_id":"` + unitID + `","title":"` + longest + `"}`, unitID, longest},
	} {
		t.Run(name, func(t *testing.T) {
			h, db, events := serve(t, added, identity)
			rec := domaintest.Send(h, "POST", "/documents", tc.body)
			if got := domaintest.Decode[document.Identity](t, rec, http.StatusCreated); got != (document.Identity{ID: documentID, Version: 1}) {
				t.Errorf("identity = %+v", got)
			}
			if got := rec.Header().Get("Location"); got != "/documents/"+documentID {
				t.Errorf("Location = %q, want the document's path", got)
			}
			if got, want := db.Ops(), []sqltest.Op{sqltest.OpBegin, sqltest.OpExec, sqltest.OpQuery, sqltest.OpCommit}; !slices.Equal(got, want) {
				t.Fatalf("calls = %v, want the resource and the document in one transaction, %v", got, want)
			}
			resource, created := db.Calls()[1].Args, db.Calls()[2].Args
			id := resource[0]
			if got := fmt.Sprint(id); uuid.MustParse(got)[6]>>4 != 7 {
				t.Errorf("ID = %s, want a version 7 UUID", got)
			}
			if !slices.Equal(resource, []any{id, tc.unit, false}) || !slices.Equal(created, []any{tc.title, id, domaintest.Caller, createCapability}) {
				t.Errorf("resource = %v, document = %v, want one ID, in %s, titled %q, created as the caller with %s", resource, created, tc.unit, tc.title, createCapability)
			}
			assertOneEvent(t, events, db, "spike.document.created", planCreated)
		})
	}
}

func TestCreate_ARefusalRollsTheTransactionBack(t *testing.T) {
	for name, responses := range map[string][]sqltest.Response{
		"the resource refused": {domaintest.ParentRefused()},
		"the document refused": {added, domaintest.Violation(sqlate.ErrCheckViolation)},
		"the caller refused":   {added, noRow},
	} {
		t.Run(name, func(t *testing.T) {
			h, db, events := serve(t, responses...)
			domaintest.Send(h, "POST", "/documents", `{"unit_id":"`+unitID+`","title":"Plan"}`)
			if ops := db.Ops(); ops[len(ops)-1] != sqltest.OpRollback {
				t.Errorf("calls = %v, want a rollback", ops)
			}
			assertNoEvent(t, events, db)
		})
	}
}

func TestRoutes_RefuseInvalidInputBeforeTheDatabase(t *testing.T) {
	long := strings.Repeat("a", 201)
	inUnit := func(title string) string { return `{"unit_id":"` + unitID + `","title":"` + title + `"}` }
	for name, tc := range map[string]struct {
		method, path, body, ifMatch string
		status                      int
		detail                      string
	}{
		"create: no body":                  {"POST", "/documents", "", "", 400, "empty body"},
		"create: an unknown field":         {"POST", "/documents", `{"name":"a"}`, "", 400, "name"},
		"create: no unit":                  {"POST", "/documents", `{"title":"a"}`, "", 400, "unit_id is required"},
		"create: a null unit":              {"POST", "/documents", `{"unit_id":null,"title":"a"}`, "", 400, "unit_id is required"},
		"create: a malformed unit":         {"POST", "/documents", `{"unit_id":"nope","title":"a"}`, "", 400, "body"},
		"create: no title":                 {"POST", "/documents", `{"unit_id":"` + unitID + `"}`, "", 400, "title must not be blank"},
		"create: a blank title":            {"POST", "/documents", inUnit(" "), "", 400, "title must not be blank"},
		"create: a long title":             {"POST", "/documents", inUnit(long), "", 400, "at most 200 characters"},
		"create: a control character":      {"POST", "/documents", inUnit(`a\u0000b`), "", 400, "control character"},
		"create: an invalid byte":          {"POST", "/documents", inUnit("a\xff"), "", 400, "body: invalid UTF-8"},
		"find: a malformed ID":             {"GET", "/documents/nope", "", "", 400, "UUID"},
		"list: an unknown filter field":    {"GET", "/documents?unit=a", "", "", 400, `unknown filter field "unit"`},
		"list: an unknown sort field":      {"GET", "/documents?sort=name", "", "", 400, `unknown sort field "name"`},
		"list: like on a field not text":   {"GET", "/documents?unit_id%5Blike%5D=0", "", "", 400, "like applies to a text field"},
		"list: a size over the limit":      {"GET", "/documents?size=101", "", "", 400, "size"},
		"list: a cursor no page issued":    {"GET", "/documents?cursor=abc", "", "", 400, "cursor is malformed"},
		"rename: a malformed ID":           {"PUT", "/documents/nope", `{"title":"a"}`, `"1"`, 400, "UUID"},
		"rename: no version":               {"PUT", "/documents/" + documentID, `{"title":"a"}`, "", 428, "If-Match"},
		"rename: an unquoted version":      {"PUT", "/documents/" + documentID, `{"title":"a"}`, "1", 400, "If-Match"},
		"rename: a weak version":           {"PUT", "/documents/" + documentID, `{"title":"a"}`, `W/"1"`, 400, "If-Match"},
		"rename: any version":              {"PUT", "/documents/" + documentID, `{"title":"a"}`, "*", 400, "If-Match"},
		"rename: no body":                  {"PUT", "/documents/" + documentID, "", `"1"`, 400, "empty body"},
		"rename: a move to another unit":   {"PUT", "/documents/" + documentID, inUnit("a"), `"1"`, 400, "unit_id"},
		"rename: a blank title":            {"PUT", "/documents/" + documentID, `{"title":""}`, `"1"`, 400, "title must not be blank"},
		"rename: a long title":             {"PUT", "/documents/" + documentID, `{"title":"` + long + `"}`, `"1"`, 400, "at most 200 characters"},
		"rename: a control character":      {"PUT", "/documents/" + documentID, `{"title":"a\nb"}`, `"1"`, 400, "control character"},
		"rename: an invalid byte":          {"PUT", "/documents/" + documentID, "{\"title\":\"a\xff\"}", `"1"`, 400, "body: invalid UTF-8"},
		"rename: no version, nor any body": {"PUT", "/documents/" + documentID, "", "", 428, "If-Match"},
		"labels: a malformed ID":           {"GET", "/documents/nope/labels", "", "", 400, "UUID"},
		"add label: a malformed ID":        {"PUT", "/documents/nope/labels/hr", "", "", 400, "UUID"},
		"add label: an invalid byte":       {"PUT", "/documents/" + documentID + "/labels/h%FFr", "", "", 400, "label must be UTF-8"},
		"add label: a NUL character":       {"PUT", "/documents/" + documentID + "/labels/h%00r", "", "", 400, "no NUL character"},
		"remove label: a malformed ID":     {"DELETE", "/documents/nope/labels/hr", "", "", 400, "UUID"},
		"remove label: an invalid byte":    {"DELETE", "/documents/" + documentID + "/labels/h%FFr", "", "", 400, "label must be UTF-8"},
		"share: a malformed ID":            {"PUT", "/documents/nope/shares/" + granteeID + "/reader", "", "", 400, "UUID"},
		"share: a malformed subject":       {"PUT", "/documents/" + documentID + "/shares/nope/reader", "", "", 400, "UUID"},
		"revoke: a malformed ID":           {"DELETE", "/documents/nope/shares/" + granteeID + "/reader", "", "", 400, "UUID"},
		"revoke: a malformed subject":      {"DELETE", "/documents/" + documentID + "/shares/nope/reader", "", "", 400, "UUID"},
	} {
		t.Run(name, func(t *testing.T) {
			h, db := routes(t)
			var headers []webtest.Header
			if tc.ifMatch != "" {
				headers = append(headers, webtest.Header{Name: "If-Match", Value: tc.ifMatch})
			}
			problem := domaintest.Decode[web.Problem](t, domaintest.Send(h, tc.method, tc.path, tc.body, headers...), tc.status)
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
	const body = `{"unit_id":"` + unitID + `","title":"Plan"}`
	const rename = `{"title":"Plan"}`
	unreachable := sqltest.Response{Err: fmt.Errorf("%w: %s", sqlate.ErrConnectionFailed, domaintest.EngineText)}
	for name, tc := range map[string]struct {
		responses          []sqltest.Response
		method, path, body string
		status             int
		detail             string
	}{
		"create: a missing unit":               {[]sqltest.Response{domaintest.ParentRefused()}, "POST", "/documents", body, http.StatusConflict, "the unit does not exist"},
		"create: a unit out of scope":          {[]sqltest.Response{added, noRow}, "POST", "/documents", body, http.StatusConflict, "the unit does not exist"},
		"create: an ID already in use":         {[]sqltest.Response{domaintest.Violation(sqlate.ErrUniqueViolation)}, "POST", "/documents", body, http.StatusInternalServerError, ""},
		"create: a breached check":             {[]sqltest.Response{added, domaintest.Violation(sqlate.ErrCheckViolation)}, "POST", "/documents", body, http.StatusInternalServerError, ""},
		"find: an unknown ID":                  {[]sqltest.Response{documents()}, "GET", "/documents/" + documentID, "", http.StatusNotFound, ""},
		"list: a value not of its type":        {[]sqltest.Response{{Err: fmt.Errorf("%w: %s", sqlate.ErrInvalidValue, domaintest.EngineText)}}, "GET", "/documents?unit_id=nope", "", http.StatusBadRequest, "a filter or cursor value does not fit its field's type"},
		"list: an unreachable database":        {[]sqltest.Response{unreachable}, "GET", "/documents", "", http.StatusServiceUnavailable, ""},
		"rename: a stale version":              {[]sqltest.Response{{Affected: 0}, versions(4)}, "PUT", "/documents/" + documentID, rename, http.StatusPreconditionFailed, "the If-Match version is not the current version"},
		"rename: an unknown ID":                {[]sqltest.Response{{Affected: 0}, versions()}, "PUT", "/documents/" + documentID, rename, http.StatusNotFound, ""},
		"rename: in scope at the check":        {[]sqltest.Response{{Affected: 0}, versions(3)}, "PUT", "/documents/" + documentID, rename, http.StatusNotFound, ""},
		"rename: an unreachable database":      {[]sqltest.Response{unreachable}, "PUT", "/documents/" + documentID, rename, http.StatusServiceUnavailable, ""},
		"rename: unreachable at the check":     {[]sqltest.Response{{Affected: 0}, unreachable}, "PUT", "/documents/" + documentID, rename, http.StatusServiceUnavailable, ""},
		"add label: refused":                   {[]sqltest.Response{labelState()}, "PUT", "/documents/" + documentID + "/labels/hr", "", http.StatusNotFound, ""},
		"add label: an unknown label":          {[]sqltest.Response{unknownLabel}, "PUT", "/documents/" + documentID + "/labels/hr", "", http.StatusConflict, "the label does not exist"},
		"add label: a label already on":        {[]sqltest.Response{labelOn}, "PUT", "/documents/" + documentID + "/labels/hr", "", http.StatusConflict, "the document already includes the label"},
		"add label: overtaken by another add":  {[]sqltest.Response{labelOff, {Affected: 0}, labelOn}, "PUT", "/documents/" + documentID + "/labels/hr", "", http.StatusConflict, "the document already includes the label"},
		"add label: refused at the write":      {[]sqltest.Response{labelOff, {Affected: 0}, labelState()}, "PUT", "/documents/" + documentID + "/labels/hr", "", http.StatusNotFound, ""},
		"add label: unreachable":               {[]sqltest.Response{unreachable}, "PUT", "/documents/" + documentID + "/labels/hr", "", http.StatusServiceUnavailable, ""},
		"add label: unreachable at the write":  {[]sqltest.Response{labelOff, unreachable}, "PUT", "/documents/" + documentID + "/labels/hr", "", http.StatusServiceUnavailable, ""},
		"remove label: refused":                {[]sqltest.Response{labelState()}, "DELETE", "/documents/" + documentID + "/labels/hr", "", http.StatusNotFound, ""},
		"remove label: an unknown label":       {[]sqltest.Response{unknownLabel}, "DELETE", "/documents/" + documentID + "/labels/hr", "", http.StatusConflict, "the label does not exist"},
		"remove label: a label not on it":      {[]sqltest.Response{labelOff}, "DELETE", "/documents/" + documentID + "/labels/hr", "", http.StatusConflict, "the document does not include the label"},
		"remove label: overtaken by a removal": {[]sqltest.Response{labelOn, {Affected: 0}, labelOff}, "DELETE", "/documents/" + documentID + "/labels/hr", "", http.StatusConflict, "the document does not include the label"},
		"remove label: refused at the write":   {[]sqltest.Response{labelOn, {Affected: 0}, labelState()}, "DELETE", "/documents/" + documentID + "/labels/hr", "", http.StatusNotFound, ""},
		"remove label: unreachable":            {[]sqltest.Response{unreachable}, "DELETE", "/documents/" + documentID + "/labels/hr", "", http.StatusServiceUnavailable, ""},
		"labels: refused":                      {[]sqltest.Response{labels(), documents()}, "GET", "/documents/" + documentID + "/labels", "", http.StatusNotFound, ""},
		"labels: unreachable":                  {[]sqltest.Response{unreachable}, "GET", "/documents/" + documentID + "/labels", "", http.StatusServiceUnavailable, ""},
	} {
		t.Run(name, func(t *testing.T) {
			h, db, events := serve(t, tc.responses...)
			rec := domaintest.Send(h, tc.method, tc.path, tc.body, webtest.IfMatch(3))
			if problem := domaintest.Decode[web.Problem](t, rec, tc.status); problem.Detail != tc.detail {
				t.Errorf("detail = %q, want %q", problem.Detail, tc.detail)
			}
			assertNoEvent(t, events, db)
			for _, leak := range []string{domaintest.EngineText, domaintest.Constraint} {
				if strings.Contains(rec.Body.String(), leak) {
					t.Errorf("body = %s, want nothing of the engine's %q", rec.Body, leak)
				}
			}
		})
	}
}

func TestRename_AnswersTheNextVersion(t *testing.T) {
	h, db, events := serve(t, sqltest.Response{Affected: 1}, stored("Final plan", 4))
	rec := domaintest.Send(h, "PUT", "/documents/"+documentID, `{"title":"Final plan"}`, webtest.IfMatch(3))
	if got := domaintest.Decode[document.Identity](t, rec, http.StatusOK); got != (document.Identity{ID: documentID, Version: 4}) {
		t.Errorf("identity = %+v, want the document at version 4", got)
	}
	calls := statements(db)
	if len(calls) != 2 || !slices.Equal(calls[0].Args, []any{"Final plan", documentID, int64(3), domaintest.Caller, renameCapability}) {
		t.Errorf("calls = %+v, want an update bound to the title, the ID, the version sent, the caller, and %s, then the read of the document", calls, renameCapability)
	}
	assertOneEvent(t, events, db, "spike.document.renamed", `{"id":"`+documentID+`","unit_id":"`+unitID+`","title":"Final plan","version":4}`)
}

func TestRename_ADocumentOutOfScopeAtItsReadRollsTheRenameBack(t *testing.T) {
	h, db, events := serve(t, sqltest.Response{Affected: 1}, noRow)
	rec := domaintest.Send(h, "PUT", "/documents/"+documentID, `{"title":"Final plan"}`, webtest.IfMatch(3))
	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
	if ops := db.Ops(); ops[len(ops)-1] != sqltest.OpRollback {
		t.Errorf("calls = %v, want a rollback", ops)
	}
	assertNoEvent(t, events, db)
}

func TestCommands_BindTheirCallerAndTheirOwnCapability(t *testing.T) {
	const other = "00000000-0000-7000-8000-0000000000bb"
	as := webtest.Header{Name: caller.Header, Value: other}
	for name, tc := range map[string]struct {
		responses          []sqltest.Response
		method, path, body string
		scoped             map[int][]any
	}{
		"create": {
			[]sqltest.Response{added, identity}, "POST", "/documents", `{"unit_id":"` + unitID + `","title":"Plan"}`,
			map[int][]any{2: {other, createCapability}},
		},
		"rename": {
			[]sqltest.Response{{Affected: 1}, identity}, "PUT", "/documents/" + documentID, `{"title":"Plan"}`,
			map[int][]any{1: {other, renameCapability}, 2: {other, renameCapability}},
		},
		"rename refused": {
			[]sqltest.Response{{Affected: 0}, versions(4)}, "PUT", "/documents/" + documentID, `{"title":"Plan"}`,
			map[int][]any{1: {other, renameCapability}, 2: {other, renameCapability}},
		},
		"add label": {
			[]sqltest.Response{labelOff, {Affected: 1}}, "PUT", "/documents/" + documentID + "/labels/hr", "",
			map[int][]any{1: {other, labelCapability}, 2: {other, labelCapability}},
		},
		"remove label": {
			[]sqltest.Response{labelOn, {Affected: 1}}, "DELETE", "/documents/" + documentID + "/labels/hr", "",
			map[int][]any{1: {other, labelCapability}, 2: {other, labelCapability}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			h, db := routes(t, tc.responses...)
			domaintest.Send(h, tc.method, tc.path, tc.body, as, webtest.IfMatch(3))
			for i, want := range tc.scoped {
				if args := db.Calls()[i].Args; !slices.Equal(args[len(args)-2:], want) {
					t.Errorf("call %d: args = %v, want %v last", i, args, want)
				}
			}
		})
	}
}

func TestFind_AnswersTheDocument(t *testing.T) {
	h, db := routes(t, documents("Plan"))
	got := domaintest.Decode[map[string]any](t, domaintest.Send(h, "GET", "/documents/"+documentID, ""), http.StatusOK)
	want := map[string]any{
		"id": documentID, "unit_id": unitID, "title": "Plan", "version": 1.0,
		"created_at": "2026-12-08T12:00:00Z", "updated_at": "2026-12-08T12:00:00Z",
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("document = %v, want %v", got, want)
	}
	if args := db.Calls()[0].Args; !slices.Equal(args, []any{domaintest.Caller, readCapability, documentID}) {
		t.Errorf("args = %v, want the caller, its capability, and the ID", args)
	}
}

func TestList_PagesAUnitByNumberThenByCursor(t *testing.T) {
	firstReadsOnePastThePage := sqltest.WithTotal(documents("a", "b", "c"), 5)
	h, db := routes(t, firstReadsOnePastThePage, sqltest.WithTotal(documents("c", "d"), 5))
	const list = "/documents?size=2&sort=title&unit_id=" + unitID

	first := domaintest.Decode[web.Page[document.Document]](t, domaintest.Send(h, "GET", list, ""), http.StatusOK)
	if len(first.Items) != 2 || first.Page != 1 || *first.Total != 5 || !first.More || first.Next == "" {
		t.Fatalf("first page = %+v", first)
	}
	cursor := "&cursor=" + url.QueryEscape(first.Next)
	second := domaintest.Decode[web.Page[document.Document]](t, domaintest.Send(h, "GET", list+cursor, ""), http.StatusOK)
	if len(second.Items) != 2 || second.Page != 0 || *second.Total != 5 || second.More || second.Next != "" {
		t.Errorf("continued page = %+v", second)
	}
	for _, call := range db.Calls() {
		if !strings.Contains(call.SQL, "q.unit_id = CAST($3 AS uuid)") || call.Args[2] != any(unitID) {
			t.Errorf("call = %q %v, want the unit's documents alone", call.SQL, call.Args)
		}
	}

	rec := domaintest.Send(h, "GET", "/documents?size=2&sort=title"+cursor, "")
	if rec.Code != http.StatusBadRequest {
		t.Errorf("the cursor without its unit = %d, want 400", rec.Code)
	}
}

func TestList_AnEmptyCollectionCountsZero(t *testing.T) {
	h, _ := routes(t, sqltest.WithTotal(documents(), 0))
	rec := domaintest.Send(h, "GET", "/documents", "")
	if got := strings.TrimSpace(rec.Body.String()); got != `{"items":[],"page":1,"size":20,"total":0,"more":false}` {
		t.Errorf("page = %s", got)
	}
}

func TestReads_BindTheirCallerAndTheirOwnCapability(t *testing.T) {
	const other = "00000000-0000-7000-8000-0000000000bb"
	firstReadsOnePastThePage := sqltest.WithTotal(documents("a", "b"), 2)
	h, db := routes(t, firstReadsOnePastThePage, sqltest.WithTotal(documents("b"), 2), documents("a"))
	send := func(id, path string) *httptest.ResponseRecorder {
		return domaintest.Send(h, "GET", path, "", webtest.Header{Name: caller.Header, Value: id})
	}

	first := domaintest.Decode[web.Page[document.Document]](t, send(domaintest.Caller, "/documents?size=1"), http.StatusOK)
	domaintest.Decode[web.Page[document.Document]](t, send(other, "/documents?size=1&cursor="+url.QueryEscape(first.Next)), http.StatusOK)
	domaintest.Decode[document.Document](t, send(other, "/documents/"+documentID), http.StatusOK)
	for i, want := range []string{domaintest.Caller, other, other} {
		if args := db.Calls()[i].Args; !slices.Equal(args[:2], []any{want, readCapability}) {
			t.Errorf("read %d: args = %v, want %s and %s first", i, args, want, readCapability)
		}
	}

	for _, field := range []string{"access_subject", "access_capability"} {
		if rec := send(other, "/documents?"+field+"="+domaintest.Caller); rec.Code != http.StatusBadRequest {
			t.Errorf("a filter on %s = %d, want 400", field, rec.Code)
		}
	}
}

func TestLabelChanges_Answer204WhenTheyChangeTheLabels(t *testing.T) {
	const path = "/documents/" + documentID + "/labels/"
	for name, tc := range map[string]struct {
		method, label, escaped, event string
		responses                     []sqltest.Response
	}{
		"add: a label put on":       {"PUT", "hr", "hr", "spike.document.label.added", []sqltest.Response{labelOff, {Affected: 1}}},
		"add: an escaped label":     {"PUT", "human resources", "human%20resources", "spike.document.label.added", []sqltest.Response{labelOff, {Affected: 1}}},
		"remove: a label taken off": {"DELETE", "hr", "hr", "spike.document.label.removed", []sqltest.Response{labelOn, {Affected: 1}}},
		"remove: an escaped label":  {"DELETE", "human resources", "human%20resources", "spike.document.label.removed", []sqltest.Response{labelOn, {Affected: 1}}},
	} {
		t.Run(name, func(t *testing.T) {
			h, db, events := serve(t, tc.responses...)
			rec := domaintest.Send(h, tc.method, path+tc.escaped, "")
			if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
				t.Errorf("answer = %d %s, want 204 and no body", rec.Code, rec.Body)
			}
			data, _ := json.Marshal(document.LabelData{DocumentID: documentID, Label: tc.label})
			assertOneEvent(t, events, db, tc.event, string(data))
			calls := statements(db)
			if len(calls) != len(tc.responses) {
				t.Fatalf("calls = %+v, want %d", calls, len(tc.responses))
			}
			for _, call := range calls {
				if !slices.Equal(call.Args, []any{tc.label, documentID, domaintest.Caller, labelCapability}) {
					t.Errorf("args = %v, want the label, the ID, the caller, and %s", call.Args, labelCapability)
				}
			}
		})
	}
}

func TestLabels_AnswersTheDocumentsLabels(t *testing.T) {
	for name, tc := range map[string]struct {
		responses []sqltest.Response
		want      string
	}{
		"labels": {
			[]sqltest.Response{labels([3]string{"finance", "compartment", "all"}, [3]string{"emea", "region", "any"})},
			`[{"name":"finance","set":"compartment","mode":"all"},{"name":"emea","set":"region","mode":"any"}]`,
		},
		"none": {[]sqltest.Response{labels(), documents("Plan")}, `[]`},
	} {
		t.Run(name, func(t *testing.T) {
			h, db := routes(t, tc.responses...)
			rec := domaintest.Send(h, "GET", "/documents/"+documentID+"/labels", "")
			if got := strings.TrimSpace(rec.Body.String()); rec.Code != http.StatusOK || got != tc.want {
				t.Errorf("answer = %d %s, want 200 %s", rec.Code, got, tc.want)
			}
			calls := db.Calls()
			if len(calls) != len(tc.responses) {
				t.Fatalf("calls = %+v, want %d", calls, len(tc.responses))
			}
			if args := calls[0].Args; !slices.Equal(args, []any{documentID, domaintest.Caller, readCapability}) {
				t.Errorf("args = %v, want the ID, the caller, and %s", args, readCapability)
			}
		})
	}
}
