package accessweb_test

import (
	"errors"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/standards-lab/go-web-sdk"
	"github.com/standards-lab/sqlate/query"
	"github.com/standards-lab/sqlate/sqltest"

	"github.com/JaimeStill/spike-access-model/sdk/access"
)

var (
	holderID = uuid.MustParse("00000000-0000-7000-8000-000000000101")
	held     = "/api/subjects/" + holderID.String() + "/labels"
	holding  = held + "/hr"
)

func TestLabelCreates_AnswerWhatTheyCreatedFromACommittedTransaction(t *testing.T) {
	for _, tc := range []struct {
		path, body string
		want       func(*fake) bool
	}{
		{"/api/label-sets", `{"name":"clearance","mode":"all"}`, func(m *fake) bool {
			return m.labelSet == access.LabelSet{Name: "clearance", Mode: access.All}
		}},
		{"/api/labels", `{"name":"hr","set":"clearance"}`, func(m *fake) bool {
			return m.label == access.Label{Name: "hr", Set: "clearance"}
		}},
	} {
		t.Run(tc.path, func(t *testing.T) {
			m := &fake{}
			s := serve(t, m, fromHeader)
			rec := s.do("POST", tc.path, tc.body)
			if rec.Code != http.StatusCreated {
				t.Fatalf("status = %d: %s", rec.Code, rec.Body)
			}
			if got := strings.TrimSpace(rec.Body.String()); got != tc.body {
				t.Errorf("body = %s, want %s", got, tc.body)
			}
			if !tc.want(m) || m.caller != callerID || !m.inTx {
				t.Errorf("the manager got %+v, %+v for %s in a transaction %t, want the body's for %s in one", m.labelSet, m.label, m.caller, m.inTx, callerID)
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

func TestLabelCreates_MapEachRefusalToItsStatusAndRollBack(t *testing.T) {
	for path, body := range map[string]string{"/api/label-sets": `{"name":"clearance","mode":"all"}`, "/api/labels": `{"name":"hr","set":"clearance"}`} {
		for _, tc := range []struct {
			err    error
			status int
		}{
			{access.ErrRefused, http.StatusForbidden},
			{access.ErrNameRefused, http.StatusBadRequest},
			{access.ErrModeRefused, http.StatusBadRequest},
			{access.ErrLabelSetExists, http.StatusConflict},
			{access.ErrLabelSetMissing, http.StatusConflict},
			{access.ErrLabelExists, http.StatusConflict},
		} {
			t.Run(path+" "+tc.err.Error(), func(t *testing.T) {
				s := serve(t, &fake{err: tc.err}, fromHeader)
				rec := s.do("POST", path, body)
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

func TestLabelCreates_ABodyTheyCantTakeIs400BeforeTheManager(t *testing.T) {
	for _, path := range []string{"/api/label-sets", "/api/labels"} {
		for _, body := range []string{"", "{", `{"name":"hr","rank":1}`, `{"name":7}`, `{"name":"hr"} {}`} {
			t.Run(path+" "+body, func(t *testing.T) {
				m := &fake{}
				s := serve(t, m, fromHeader)
				if rec := s.do("POST", path, body); rec.Code != http.StatusBadRequest {
					t.Errorf("status = %d, want 400: %s", rec.Code, rec.Body)
				}
				if m.calls != 0 || len(s.db.Calls()) != 0 {
					t.Errorf("the body reached the manager %d times and the database with %v", m.calls, s.ops())
				}
			})
		}
	}
}

func TestSubjectLabels_EachChangeAnswers204FromACommittedTransaction(t *testing.T) {
	for method, change := range map[string]string{"PUT": "add", "DELETE": "remove"} {
		for path, label := range map[string]string{holding: "hr", held + "/r%26d%2Feast%20%25": "r&d/east %"} {
			t.Run(method+" "+path, func(t *testing.T) {
				m := &fake{}
				s := serve(t, m, fromHeader)
				rec := s.do(method, path, "")
				if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
					t.Fatalf("status = %d, body = %q, want 204 and no body", rec.Code, rec.Body)
				}
				want := access.SubjectLabel{SubjectID: holderID, Label: label}
				if m.changed != change || m.caller != callerID || m.held != want || !m.inTx {
					t.Errorf("the manager ran %q for %s with %+v in a transaction %t, want %q for %s with %+v in one", m.changed, m.caller, m.held, m.inTx, change, callerID, want)
				}
				if got, want := s.ops(), []sqltest.Op{sqltest.OpBegin, sqltest.OpCommit}; !slices.Equal(got, want) {
					t.Errorf("database calls = %v, want %v", got, want)
				}
			})
		}
	}
}

func TestSubjectLabels_MapEachRefusalToItsStatusAndRollBack(t *testing.T) {
	for _, method := range []string{"PUT", "DELETE"} {
		for _, tc := range []struct {
			err    error
			status int
		}{
			{access.ErrRefused, http.StatusForbidden},
			{access.ErrNameRefused, http.StatusBadRequest},
			{access.ErrSubjectMissing, http.StatusConflict},
			{access.ErrLabelMissing, http.StatusConflict},
			{access.ErrSubjectLabelExists, http.StatusConflict},
			{access.ErrSubjectLabelMissing, http.StatusConflict},
		} {
			t.Run(method+" "+tc.err.Error(), func(t *testing.T) {
				s := serve(t, &fake{err: tc.err}, fromHeader)
				rec := s.do(method, holding, "")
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

func TestSubjectLabels_ASubjectIDThatIsNotAUUIDIs400BeforeTheManager(t *testing.T) {
	for _, request := range []struct{ method, path string }{
		{"PUT", "/api/subjects/x/labels/hr"},
		{"DELETE", "/api/subjects/0000/labels/hr"},
		{"GET", "/api/subjects/x/labels"},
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

func TestLabelRoutes_ARequestWithNoCallerReachesNothing(t *testing.T) {
	m := &fake{}
	s := serve(t, m, func(*http.Request) (uuid.UUID, error) { return uuid.UUID{}, errors.New("no caller") })
	for _, request := range []struct{ method, path, body string }{
		{"POST", "/api/label-sets", `{"name":"clearance","mode":"all"}`},
		{"GET", "/api/label-sets", ""},
		{"POST", "/api/labels", `{"name":"hr","set":"clearance"}`},
		{"GET", "/api/labels", ""},
		{"GET", held, ""},
		{"PUT", holding, ""},
		{"DELETE", holding, ""},
	} {
		if rec := s.do(request.method, request.path, request.body); rec.Code != http.StatusInternalServerError {
			t.Errorf("%s %s: status = %d, want 500", request.method, request.path, rec.Code)
		}
	}
	if m.calls != 0 || len(s.db.Calls()) != 0 {
		t.Errorf("a request with no caller reached the manager %d times and the database with %v", m.calls, s.ops())
	}
}

func TestLabelSets_TranslatesTheQueryAndAnswersThePage(t *testing.T) {
	m := &fake{labelSets: query.Collection[access.LabelSet]{Items: []access.LabelSet{{Name: "clearance", Mode: access.All}}, Total: 3, More: true, Next: "next-token"}}
	s := serve(t, m, fromHeader)
	rec := s.do("GET", "/api/label-sets?size=1&sort=-mode&mode=all", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	want := access.Read{
		Directives: query.Directives{
			Sort:    []query.Sort{{Field: "mode", Descending: true}},
			Filters: []query.Filter{{Field: "mode", Op: query.OpEq, Value: "all"}},
		},
		Page: query.Page{Number: 1, Size: 1},
	}
	if !reflect.DeepEqual(m.read, want) || m.caller != callerID || !m.inTx {
		t.Errorf("the manager read %+v for %s in a transaction %t, want %+v for %s in one", m.read, m.caller, m.inTx, want, callerID)
	}
	if begin := s.db.Calls()[0]; begin.Op != sqltest.OpBegin || !begin.TxOptions.ReadOnly {
		t.Errorf("first database call = %+v, want a read-only begin", begin)
	}
	if got, want := strings.TrimSpace(rec.Body.String()), `{"items":[{"name":"clearance","mode":"all"}],"page":1,"size":1,"total":3,"more":true,"next":"next-token"}`; got != want {
		t.Errorf("body = %s, want %s", got, want)
	}
}

func TestLabels_TranslatesTheQueryAndAnswersThePageOfEveryLabelOrASubjects(t *testing.T) {
	for path, subject := range map[string]uuid.UUID{"/api/labels": {}, held: holderID} {
		t.Run(path, func(t *testing.T) {
			m := &fake{labels: query.Collection[access.Label]{Items: []access.Label{{Name: "hr", Set: "clearance"}}, Total: 2, More: true, Next: "next-token"}}
			s := serve(t, m, fromHeader)
			rec := s.do("GET", path+"?size=1&sort=name&set=clearance", "")
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d: %s", rec.Code, rec.Body)
			}
			want := access.Read{
				Directives: query.Directives{
					Sort:    []query.Sort{{Field: "name"}},
					Filters: []query.Filter{{Field: "set", Op: query.OpEq, Value: "clearance"}},
				},
				Page: query.Page{Number: 1, Size: 1},
			}
			if !reflect.DeepEqual(m.read, want) || m.subject != subject || m.caller != callerID || !m.inTx {
				t.Errorf("the manager read %+v of %s for %s in a transaction %t, want %+v of %s for %s in one", m.read, m.subject, m.caller, m.inTx, want, subject, callerID)
			}
			if begin := s.db.Calls()[0]; begin.Op != sqltest.OpBegin || !begin.TxOptions.ReadOnly {
				t.Errorf("first database call = %+v, want a read-only begin", begin)
			}
			if got, want := strings.TrimSpace(rec.Body.String()), `{"items":[{"name":"hr","set":"clearance"}],"page":1,"size":1,"total":2,"more":true,"next":"next-token"}`; got != want {
				t.Errorf("body = %s, want %s", got, want)
			}

			m.labels = query.Collection[access.Label]{}
			if got, want := strings.TrimSpace(s.do("GET", path+"?cursor=abc", "").Body.String()), `{"items":[],"size":20,"total":0,"more":false}`; got != want {
				t.Errorf("an empty page = %s, want %s", got, want)
			}
			if m.read.After != "abc" {
				t.Errorf("after = %q, want the cursor", m.read.After)
			}
		})
	}
}

func TestLabelLists_ARefusedReadIs400(t *testing.T) {
	for _, path := range []string{"/api/label-sets", "/api/labels", held} {
		s := serve(t, &fake{err: &query.UnknownFieldError{Field: "rank", Use: query.FieldUseFilter}}, fromHeader)
		if rec := s.do("GET", path+"?rank=1", ""); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400: %s", path, rec.Code, rec.Body)
		}
		if rec := s.do("GET", path+"?page=2&cursor=abc", ""); rec.Code != http.StatusBadRequest {
			t.Errorf("%s, a page and a cursor: status = %d, want 400: %s", path, rec.Code, rec.Body)
		}
	}
}
