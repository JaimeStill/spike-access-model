package accessweb_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/standards-lab/go-web-sdk"
	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/query"
	"github.com/standards-lab/sqlate/sqltest"

	"github.com/JaimeStill/spike-access-model/sdk/access"
	"github.com/JaimeStill/spike-access-model/sdk/accessweb"
)

var (
	callerID = uuid.MustParse("00000000-0000-7000-8000-0000000000aa")
	created  = access.Subject{ID: uuid.MustParse("00000000-0000-7000-8000-0000000000bb"), Kind: access.Group}
)

type fake struct {
	caller     uuid.UUID
	kind       access.Kind
	read       access.Read
	group      uuid.UUID
	membership access.Membership
	changed    string
	inTx       bool
	err        error
	page       query.Collection[access.Subject]
	grant      access.Grant
	grants     query.Collection[access.Grant]
	labelSet   access.LabelSet
	label      access.Label
	held       access.SubjectLabel
	subject    uuid.UUID
	labelSets  query.Collection[access.LabelSet]
	labels     query.Collection[access.Label]
	calls      int
}

func (f *fake) CreateSubject(_ context.Context, tx *sqlate.Tx, caller uuid.UUID, kind access.Kind) (access.Subject, error) {
	f.calls++
	f.caller, f.kind, f.inTx = caller, kind, tx != nil
	return created, f.err
}

func (f *fake) Subjects(_ context.Context, s sqlate.Session, caller uuid.UUID, read access.Read) (query.Collection[access.Subject], error) {
	f.calls++
	_, f.inTx = s.(*sqlate.Tx)
	f.caller, f.read = caller, read
	return f.page, f.err
}

func (f *fake) AddMembership(_ context.Context, tx *sqlate.Tx, caller uuid.UUID, membership access.Membership) error {
	f.calls++
	f.caller, f.membership, f.changed, f.inTx = caller, membership, "add", tx != nil
	return f.err
}

func (f *fake) RemoveMembership(_ context.Context, tx *sqlate.Tx, caller uuid.UUID, membership access.Membership) error {
	f.calls++
	f.caller, f.membership, f.changed, f.inTx = caller, membership, "remove", tx != nil
	return f.err
}

func (f *fake) Members(_ context.Context, s sqlate.Session, caller, group uuid.UUID, read access.Read) (query.Collection[access.Subject], error) {
	f.calls++
	_, f.inTx = s.(*sqlate.Tx)
	f.caller, f.group, f.read = caller, group, read
	return f.page, f.err
}

func (f *fake) AddGrant(_ context.Context, tx *sqlate.Tx, caller uuid.UUID, grant access.Grant) error {
	f.calls++
	f.caller, f.grant, f.changed, f.inTx = caller, grant, "add", tx != nil
	return f.err
}

func (f *fake) RemoveGrant(_ context.Context, tx *sqlate.Tx, caller uuid.UUID, grant access.Grant) error {
	f.calls++
	f.caller, f.grant, f.changed, f.inTx = caller, grant, "remove", tx != nil
	return f.err
}

func (f *fake) Grants(_ context.Context, s sqlate.Session, caller uuid.UUID, read access.Read) (query.Collection[access.Grant], error) {
	f.calls++
	_, f.inTx = s.(*sqlate.Tx)
	f.caller, f.read = caller, read
	return f.grants, f.err
}

func (f *fake) AddLabelSet(_ context.Context, tx *sqlate.Tx, caller uuid.UUID, set access.LabelSet) error {
	f.calls++
	f.caller, f.labelSet, f.changed, f.inTx = caller, set, "add", tx != nil
	return f.err
}

func (f *fake) AddLabel(_ context.Context, tx *sqlate.Tx, caller uuid.UUID, label access.Label) error {
	f.calls++
	f.caller, f.label, f.changed, f.inTx = caller, label, "add", tx != nil
	return f.err
}

func (f *fake) AddSubjectLabel(_ context.Context, tx *sqlate.Tx, caller uuid.UUID, label access.SubjectLabel) error {
	f.calls++
	f.caller, f.held, f.changed, f.inTx = caller, label, "add", tx != nil
	return f.err
}

func (f *fake) RemoveSubjectLabel(_ context.Context, tx *sqlate.Tx, caller uuid.UUID, label access.SubjectLabel) error {
	f.calls++
	f.caller, f.held, f.changed, f.inTx = caller, label, "remove", tx != nil
	return f.err
}

func (f *fake) LabelSets(_ context.Context, s sqlate.Session, caller uuid.UUID, read access.Read) (query.Collection[access.LabelSet], error) {
	f.calls++
	_, f.inTx = s.(*sqlate.Tx)
	f.caller, f.read = caller, read
	return f.labelSets, f.err
}

func (f *fake) Labels(_ context.Context, s sqlate.Session, caller uuid.UUID, read access.Read) (query.Collection[access.Label], error) {
	f.calls++
	_, f.inTx = s.(*sqlate.Tx)
	f.caller, f.read = caller, read
	return f.labels, f.err
}

func (f *fake) SubjectLabels(_ context.Context, s sqlate.Session, caller, subject uuid.UUID, read access.Read) (query.Collection[access.Label], error) {
	f.calls++
	_, f.inTx = s.(*sqlate.Tx)
	f.caller, f.subject, f.read = caller, subject, read
	return f.labels, f.err
}

func (f *fake) Share(_ context.Context, tx *sqlate.Tx, caller, subject uuid.UUID, role string, resource uuid.UUID) error {
	f.calls++
	f.caller, f.grant, f.changed, f.inTx = caller, access.Grant{SubjectID: subject, Role: role, ResourceID: &resource}, "share", tx != nil
	return f.err
}

func (f *fake) Revoke(_ context.Context, tx *sqlate.Tx, caller, subject uuid.UUID, role string, resource uuid.UUID) error {
	f.calls++
	f.caller, f.grant, f.changed, f.inTx = caller, access.Grant{SubjectID: subject, Role: role, ResourceID: &resource}, "revoke", tx != nil
	return f.err
}

func (f *fake) AuthorizeService(_ context.Context, _ sqlate.Session, caller uuid.UUID) error {
	f.calls++
	f.caller = caller
	return f.err
}

type server struct {
	handler http.Handler
	db      *sqltest.Recorder
}

func serve(t *testing.T, m accessweb.Manager, caller func(*http.Request) (uuid.UUID, error)) server {
	t.Helper()
	return serveEmitting(t, m, caller, nil)
}

func serveEmitting(t *testing.T, m accessweb.Manager, caller func(*http.Request) (uuid.UUID, error), events *accessweb.Recorder) server {
	t.Helper()
	pool, rec := sqltest.Open(t)
	api := web.NewGroup("/api")
	for _, g := range (accessweb.Routes{
		Manager:  m,
		Database: sqlate.Wrap(pool, sqltest.Dialect{}),
		Caller:   caller,
		Limits:   web.Limits{DefaultSize: 20, MaxSize: 100, Cursor: true},
		Logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
		Recorder: events,
		Prefix:   prefix,
	}).Groups() {
		api.Mount(g)
	}
	return server{handler: web.NewModule(api), db: rec}
}

func fromHeader(r *http.Request) (uuid.UUID, error) {
	return uuid.Parse(r.Header.Get("Dev-Subject"))
}

func (s server) do(method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Dev-Subject", callerID.String())
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, r)
	return rec
}

func (s server) ops() []sqltest.Op {
	var out []sqltest.Op
	for _, c := range s.db.Calls() {
		out = append(out, c.Op)
	}
	return out
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}
	return v
}

func TestCreateSubject_AnswersTheSubjectFromTheManagerInACommittedTransaction(t *testing.T) {
	m := &fake{}
	s := serve(t, m, fromHeader)
	rec := s.do("POST", "/api/subjects", `{"kind":"group"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	if got := decode[map[string]string](t, rec); !reflect.DeepEqual(got, map[string]string{"id": created.ID.String(), "kind": "group"}) {
		t.Errorf("body = %v, want the created subject's id and kind", got)
	}
	if m.caller != callerID || m.kind != access.Group || !m.inTx {
		t.Errorf("the manager got caller %s and kind %q in a transaction %t, want %s, group, true", m.caller, m.kind, m.inTx, callerID)
	}
	if got, want := s.ops(), []sqltest.Op{sqltest.OpBegin, sqltest.OpCommit}; !slices.Equal(got, want) {
		t.Errorf("database calls = %v, want %v", got, want)
	}
	if begin := s.db.Calls()[0]; begin.TxOptions.ReadOnly {
		t.Error("the command's transaction is read-only")
	}
}

func TestCreateSubject_MapsEachErrorToItsStatusAndRollsBack(t *testing.T) {
	for _, tc := range []struct {
		err    error
		status int
		detail string
	}{
		{access.ErrRefused, http.StatusForbidden, "the caller may not manage access"},
		{fmt.Errorf("wrapped: %w", access.ErrRefused), http.StatusForbidden, "the caller may not manage access"},
		{access.ErrKindRefused, http.StatusBadRequest, "the subject's kind is neither human, machine, nor group"},
		{access.ErrModeRefused, http.StatusBadRequest, "the label set's mode is neither all nor any"},
		{access.ErrNameRefused, http.StatusBadRequest, access.ErrNameRefused.Error()},
		{fmt.Errorf("%w: wrapped", access.ErrSubjectExists), http.StatusConflict, "a subject with that ID already exists"},
		{access.ErrSubjectMissing, http.StatusConflict, "the subject does not exist"},
		{access.ErrRoleMissing, http.StatusConflict, "the role does not exist"},
		{access.ErrResourceMissing, http.StatusConflict, "the resource does not exist"},
		{access.ErrTargetRefused, http.StatusConflict, "the service resource takes no grant and no label"},
		{access.ErrGroupRefused, http.StatusConflict, "the group does not exist or is not a group"},
		{access.ErrCycleRefused, http.StatusConflict, "the membership would make a group contain itself"},
		{access.ErrLabelSetMissing, http.StatusConflict, "the label set does not exist"},
		{access.ErrLabelMissing, http.StatusConflict, "the label does not exist"},
		{access.ErrLabelSetExists, http.StatusConflict, "a label set with that name already exists"},
		{access.ErrLabelExists, http.StatusConflict, "a label with that name already exists"},
		{access.ErrSubjectLabelExists, http.StatusConflict, "the subject already holds the label"},
		{access.ErrSubjectLabelMissing, http.StatusConflict, "the subject does not hold the label"},
		{access.ErrGrantExists, http.StatusConflict, "the subject already holds the grant"},
		{access.ErrGrantMissing, http.StatusConflict, "the subject does not hold the grant"},
		{access.ErrMembershipExists, http.StatusConflict, "the subject is already a member of the group"},
		{access.ErrMembershipMissing, http.StatusConflict, "the subject is not a member of the group"},
		{fmt.Errorf("%w: down", sqlate.ErrConnectionFailed), http.StatusServiceUnavailable, ""},
		{errors.New("the engine broke"), http.StatusInternalServerError, ""},
	} {
		t.Run(tc.err.Error(), func(t *testing.T) {
			s := serve(t, &fake{err: tc.err}, fromHeader)
			rec := s.do("POST", "/api/subjects", `{"kind":"human"}`)
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tc.status, rec.Body)
			}
			if got := decode[web.Problem](t, rec); got.Detail != tc.detail {
				t.Errorf("detail = %q, want %q", got.Detail, tc.detail)
			}
			if got, want := s.ops(), []sqltest.Op{sqltest.OpBegin, sqltest.OpRollback}; !slices.Equal(got, want) {
				t.Errorf("database calls = %v, want %v", got, want)
			}
		})
	}
}

func TestCreateSubject_ABodyItCantTakeIs400BeforeTheManager(t *testing.T) {
	for _, body := range []string{"", "{", `{"kind":"human","name":"Ivan"}`, `{"kind":7}`, `{"kind":"human"} {}`} {
		t.Run(body, func(t *testing.T) {
			m := &fake{}
			s := serve(t, m, fromHeader)
			if rec := s.do("POST", "/api/subjects", body); rec.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want 400: %s", rec.Code, rec.Body)
			}
			if m.calls != 0 || len(s.db.Calls()) != 0 {
				t.Errorf("the body reached the manager %d times and the database with %v", m.calls, s.ops())
			}
		})
	}
}

func TestRoutes_TheCallerFunctionDecidesTheCaller(t *testing.T) {
	other := uuid.MustParse("00000000-0000-7000-8000-0000000000cc")
	m := &fake{}
	s := serve(t, m, func(*http.Request) (uuid.UUID, error) { return other, nil })
	if rec := s.do("GET", "/api/subjects", ""); rec.Code != http.StatusOK || m.caller != other {
		t.Errorf("status = %d, caller = %s, want 200 and the function's %s", rec.Code, m.caller, other)
	}

	m = &fake{}
	s = serve(t, m, func(*http.Request) (uuid.UUID, error) { return uuid.UUID{}, errors.New("no caller") })
	for _, request := range []struct{ method, body string }{{"GET", ""}, {"POST", `{"kind":"human"}`}} {
		if rec := s.do(request.method, "/api/subjects", request.body); rec.Code != http.StatusInternalServerError {
			t.Errorf("%s: status = %d, want 500", request.method, rec.Code)
		}
	}
	if m.calls != 0 || len(s.db.Calls()) != 0 {
		t.Errorf("a request with no caller reached the manager %d times and the database with %v", m.calls, s.ops())
	}
}

func TestSubjects_TranslatesTheQueryAndAnswersThePage(t *testing.T) {
	m := &fake{page: query.Collection[access.Subject]{Items: []access.Subject{created}, Total: 7, More: true, Next: "next-token"}}
	s := serve(t, m, fromHeader)
	rec := s.do("GET", "/api/subjects?page=2&size=3&sort=-kind,id&kind=group&kind=human&id[like]=0190%25&id[notnull]=", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	want := access.Read{
		Directives: query.Directives{
			Sort: []query.Sort{{Field: "kind", Descending: true}, {Field: "id"}},
			Filters: []query.Filter{
				{Field: "id", Op: query.OpLike, Value: "0190%"},
				{Field: "id", Op: query.OpIsNotNull},
				{Field: "kind", Op: query.OpIn, Value: []any{"group", "human"}},
			},
		},
		Page: query.Page{Number: 2, Size: 3},
	}
	if !reflect.DeepEqual(m.read, want) {
		t.Errorf("read = %+v, want %+v", m.read, want)
	}
	if !m.inTx || m.caller != callerID {
		t.Errorf("the list ran in a transaction %t for %s, want true and %s", m.inTx, m.caller, callerID)
	}
	if begin := s.db.Calls()[0]; begin.Op != sqltest.OpBegin || !begin.TxOptions.ReadOnly {
		t.Errorf("first database call = %+v, want a read-only begin", begin)
	}
	type page struct {
		Items []map[string]string `json:"items"`
		Page  int                 `json:"page"`
		Size  int                 `json:"size"`
		Total int                 `json:"total"`
		More  bool                `json:"more"`
		Next  string              `json:"next"`
	}
	got := decode[page](t, rec)
	wantPage := page{Items: []map[string]string{{"id": created.ID.String(), "kind": "group"}}, Page: 2, Size: 3, Total: 7, More: true, Next: "next-token"}
	if !reflect.DeepEqual(got, wantPage) {
		t.Errorf("page = %+v, want %+v", got, wantPage)
	}
}

func TestSubjects_ACursorReadsPastItAndOneFilterValueIsEquality(t *testing.T) {
	m := &fake{}
	s := serve(t, m, fromHeader)
	if rec := s.do("GET", "/api/subjects?cursor=abc&kind=group", ""); rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	want := access.Read{
		Directives: query.Directives{Filters: []query.Filter{{Field: "kind", Op: query.OpEq, Value: "group"}}},
		Page:       query.Page{Size: 20},
		After:      "abc",
	}
	if !reflect.DeepEqual(m.read, want) {
		t.Errorf("read = %+v, want %+v", m.read, want)
	}
}

func TestSubjects_AnEmptyPageCarriesItsTotal(t *testing.T) {
	s := serve(t, &fake{}, fromHeader)
	rec := s.do("GET", "/api/subjects", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	if got, want := strings.TrimSpace(rec.Body.String()), `{"items":[],"page":1,"size":20,"total":0,"more":false}`; got != want {
		t.Errorf("body = %s, want %s", got, want)
	}
}

func TestSubjects_ARefusedReadIs400(t *testing.T) {
	for name, tc := range map[string]struct {
		path      string
		err       error
		reachesDB bool
	}{
		"a page and a cursor":        {"/api/subjects?page=2&cursor=abc", nil, false},
		"a size over the max":        {"/api/subjects?size=101", nil, false},
		"a read the manager refuses": {"/api/subjects?rank=1", &query.UnknownFieldError{Field: "rank", Use: query.FieldUseFilter}, true},
		"a value that doesn't fit":   {"/api/subjects?id=x", &query.InvalidValueError{Field: "id", Err: sqlate.ErrInvalidValue}, true},
	} {
		t.Run(name, func(t *testing.T) {
			m := &fake{err: tc.err}
			s := serve(t, m, fromHeader)
			rec := s.do("GET", tc.path, "")
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body)
			}
			if reached := len(s.db.Calls()) > 0; reached != tc.reachesDB {
				t.Errorf("reached the database = %t, want %t", reached, tc.reachesDB)
			}
			if tc.err != nil && strings.HasPrefix(decode[web.Problem](t, rec).Detail, "query: ") {
				t.Errorf("detail = %q, want it without the library's prefix", decode[web.Problem](t, rec).Detail)
			}
		})
	}
}

func TestRoutes_GroupsNeedsEveryField(t *testing.T) {
	pool, _ := sqltest.Open(t)
	whole := accessweb.Routes{
		Manager:  &fake{},
		Database: sqlate.Wrap(pool, sqltest.Dialect{}),
		Caller:   fromHeader,
		Limits:   web.Limits{DefaultSize: 1, MaxSize: 1},
		Logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	for field, clear := range map[string]func(*accessweb.Routes){
		"a Manager":  func(r *accessweb.Routes) { r.Manager = nil },
		"a Database": func(r *accessweb.Routes) { r.Database = nil },
		"a Caller":   func(r *accessweb.Routes) { r.Caller = nil },
		"Limits":     func(r *accessweb.Routes) { r.Limits = web.Limits{} },
		"a Logger":   func(r *accessweb.Routes) { r.Logger = nil },
	} {
		t.Run(field, func(t *testing.T) {
			r := whole
			clear(&r)
			defer func() {
				if got, want := fmt.Sprint(recover()), "accessweb: Routes.Groups requires "+field; got != want {
					t.Errorf("panic = %q, want %q", got, want)
				}
			}()
			r.Groups()
		})
	}
}

var (
	groupID  = uuid.MustParse("00000000-0000-7000-8000-0000000000dd")
	memberID = uuid.MustParse("00000000-0000-7000-8000-0000000000ee")
	members  = "/api/subjects/" + groupID.String() + "/members"
	joining  = members + "/" + memberID.String()
)

func TestMemberships_EachChangeAnswers204FromACommittedTransaction(t *testing.T) {
	for method, change := range map[string]string{"PUT": "add", "DELETE": "remove"} {
		t.Run(method, func(t *testing.T) {
			m := &fake{}
			s := serve(t, m, fromHeader)
			rec := s.do(method, joining, "")
			if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
				t.Fatalf("status = %d, body = %q, want 204 and no body", rec.Code, rec.Body)
			}
			want := access.Membership{GroupID: groupID, MemberID: memberID}
			if m.changed != change || m.caller != callerID || m.membership != want || !m.inTx {
				t.Errorf("the manager ran %q for %s with %+v in a transaction %t, want %q for %s with %+v in one", m.changed, m.caller, m.membership, m.inTx, change, callerID, want)
			}
			if got, want := s.ops(), []sqltest.Op{sqltest.OpBegin, sqltest.OpCommit}; !slices.Equal(got, want) {
				t.Errorf("database calls = %v, want %v", got, want)
			}
			if begin := s.db.Calls()[0]; begin.TxOptions.ReadOnly {
				t.Error("the command's transaction is read-only")
			}
		})
	}
}

func TestMemberships_MapEachRefusalToItsStatusAndRollBack(t *testing.T) {
	for _, method := range []string{"PUT", "DELETE"} {
		for _, tc := range []struct {
			err    error
			status int
		}{
			{access.ErrRefused, http.StatusForbidden},
			{access.ErrGroupRefused, http.StatusConflict},
			{access.ErrSubjectMissing, http.StatusConflict},
			{access.ErrMembershipExists, http.StatusConflict},
			{access.ErrMembershipMissing, http.StatusConflict},
			{access.ErrCycleRefused, http.StatusConflict},
		} {
			t.Run(method+" "+tc.err.Error(), func(t *testing.T) {
				s := serve(t, &fake{err: tc.err}, fromHeader)
				rec := s.do(method, joining, "")
				if rec.Code != tc.status {
					t.Fatalf("status = %d, want %d: %s", rec.Code, tc.status, rec.Body)
				}
				if got := decode[web.Problem](t, rec); got.Detail != tc.err.Error() {
					t.Errorf("detail = %q, want %q", got.Detail, tc.err)
				}
				if got, want := s.ops(), []sqltest.Op{sqltest.OpBegin, sqltest.OpRollback}; !slices.Equal(got, want) {
					t.Errorf("database calls = %v, want %v", got, want)
				}
			})
		}
	}
}

func TestMemberships_APathIDThatIsNotAUUIDIs400BeforeTheManager(t *testing.T) {
	for _, request := range []struct{ method, path string }{
		{"PUT", "/api/subjects/x/members/" + memberID.String()},
		{"PUT", members + "/x"},
		{"DELETE", "/api/subjects/x/members/" + memberID.String()},
		{"DELETE", members + "/0000"},
		{"GET", "/api/subjects/x/members"},
	} {
		t.Run(request.method+" "+request.path, func(t *testing.T) {
			m := &fake{}
			s := serve(t, m, fromHeader)
			if rec := s.do(request.method, request.path, ""); rec.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want 400: %s", rec.Code, rec.Body)
			}
			if m.calls != 0 || len(s.db.Calls()) != 0 {
				t.Errorf("the request reached the manager %d times and the database with %v", m.calls, s.ops())
			}
		})
	}
}

func TestMemberships_ARequestWithNoCallerReachesNothing(t *testing.T) {
	m := &fake{}
	s := serve(t, m, func(*http.Request) (uuid.UUID, error) { return uuid.UUID{}, errors.New("no caller") })
	for _, request := range []struct{ method, path string }{{"PUT", joining}, {"DELETE", joining}, {"GET", members}} {
		if rec := s.do(request.method, request.path, ""); rec.Code != http.StatusInternalServerError {
			t.Errorf("%s %s: status = %d, want 500", request.method, request.path, rec.Code)
		}
	}
	if m.calls != 0 || len(s.db.Calls()) != 0 {
		t.Errorf("a request with no caller reached the manager %d times and the database with %v", m.calls, s.ops())
	}
}

func TestMembers_TranslatesTheQueryAndAnswersThePageOfTheGroup(t *testing.T) {
	member := access.Subject{ID: memberID, Kind: access.Human}
	m := &fake{page: query.Collection[access.Subject]{Items: []access.Subject{member}, Total: 4, More: true, Next: "next-token"}}
	s := serve(t, m, fromHeader)
	rec := s.do("GET", members+"?size=1&sort=kind&kind=human", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	want := access.Read{
		Directives: query.Directives{
			Sort:    []query.Sort{{Field: "kind"}},
			Filters: []query.Filter{{Field: "kind", Op: query.OpEq, Value: "human"}},
		},
		Page: query.Page{Number: 1, Size: 1},
	}
	if !reflect.DeepEqual(m.read, want) || m.group != groupID || m.caller != callerID || !m.inTx {
		t.Errorf("the manager read %+v of %s for %s in a transaction %t, want %+v of %s for %s in one", m.read, m.group, m.caller, m.inTx, want, groupID, callerID)
	}
	if begin := s.db.Calls()[0]; begin.Op != sqltest.OpBegin || !begin.TxOptions.ReadOnly {
		t.Errorf("first database call = %+v, want a read-only begin", begin)
	}
	if got, want := strings.TrimSpace(rec.Body.String()), `{"items":[{"id":"`+memberID.String()+`","kind":"human"}],"page":1,"size":1,"total":4,"more":true,"next":"next-token"}`; got != want {
		t.Errorf("body = %s, want %s", got, want)
	}

	m.page = query.Collection[access.Subject]{}
	if got, want := strings.TrimSpace(s.do("GET", members+"?cursor=abc", "").Body.String()), `{"items":[],"size":20,"total":0,"more":false}`; got != want {
		t.Errorf("an empty page = %s, want %s", got, want)
	}
	if m.read.After != "abc" {
		t.Errorf("after = %q, want the cursor", m.read.After)
	}
}

func TestMembers_ARefusedReadIs400(t *testing.T) {
	s := serve(t, &fake{err: &query.UnknownFieldError{Field: "rank", Use: query.FieldUseFilter}}, fromHeader)
	if rec := s.do("GET", members+"?rank=1", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400: %s", rec.Code, rec.Body)
	}
	if rec := s.do("GET", members+"?page=2&cursor=abc", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("a page and a cursor: status = %d, want 400: %s", rec.Code, rec.Body)
	}
}
