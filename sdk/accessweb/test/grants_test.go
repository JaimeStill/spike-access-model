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
	subjectID  = uuid.MustParse("00000000-0000-7000-8000-0000000000ff")
	resourceID = uuid.MustParse("00000000-0000-7000-8000-000000000100")
	granting   = "/api/grants/" + subjectID.String() + "/reader"
	onResource = granting + "?resource=" + resourceID.String()
)

func TestGrants_EachChangeAnswers204FromACommittedTransaction(t *testing.T) {
	for method, change := range map[string]string{"PUT": "add", "DELETE": "remove"} {
		for path, want := range map[string]access.Grant{
			granting:   {SubjectID: subjectID, Role: "reader"},
			onResource: {SubjectID: subjectID, Role: "reader", ResourceID: &resourceID},
			"/api/grants/" + subjectID.String() + "/r%26d%20lead?resource=" + strings.ToUpper(resourceID.String()): {SubjectID: subjectID, Role: "r&d lead", ResourceID: &resourceID},
		} {
			t.Run(method+" "+path, func(t *testing.T) {
				m := &fake{}
				s := serve(t, m, fromHeader)
				rec := s.do(method, path, "")
				if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
					t.Fatalf("status = %d, body = %q, want 204 and no body", rec.Code, rec.Body)
				}
				if m.changed != change || m.caller != callerID || !reflect.DeepEqual(m.grant, want) || !m.inTx {
					t.Errorf("the manager ran %q for %s with %+v in a transaction %t, want %q for %s with %+v in one", m.changed, m.caller, m.grant, m.inTx, change, callerID, want)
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
}

func TestGrants_ARefusalIs404OnAResourceAnd403ServiceWide(t *testing.T) {
	for _, method := range []string{"PUT", "DELETE"} {
		for path, status := range map[string]int{onResource: http.StatusNotFound, granting: http.StatusForbidden} {
			t.Run(method+" "+path, func(t *testing.T) {
				s := serve(t, &fake{err: access.ErrRefused}, fromHeader)
				rec := s.do(method, path, "")
				if rec.Code != status {
					t.Fatalf("status = %d, want %d: %s", rec.Code, status, rec.Body)
				}
				got := decode[web.Problem](t, rec)
				switch status {
				case http.StatusNotFound:
					if got.Detail != "" || got.Title != http.StatusText(http.StatusNotFound) {
						t.Errorf("problem = %+v, want a 404 with no detail, as for a resource that does not exist", got)
					}
				default:
					if got.Detail != access.ErrRefused.Error() {
						t.Errorf("detail = %q, want %q", got.Detail, access.ErrRefused)
					}
				}
				if got, want := s.ops(), []sqltest.Op{sqltest.OpBegin, sqltest.OpRollback}; !slices.Equal(got, want) {
					t.Errorf("database calls = %v, want %v", got, want)
				}
			})
		}
	}
}

func TestGrants_MapEachConflictTo409AndRollBack(t *testing.T) {
	for _, method := range []string{"PUT", "DELETE"} {
		for _, path := range []string{granting, onResource} {
			for _, err := range []error{
				access.ErrSubjectMissing,
				access.ErrRoleMissing,
				access.ErrResourceMissing,
				access.ErrTargetRefused,
				access.ErrGrantExists,
				access.ErrGrantMissing,
			} {
				t.Run(method+" "+path+" "+err.Error(), func(t *testing.T) {
					s := serve(t, &fake{err: err}, fromHeader)
					rec := s.do(method, path, "")
					if rec.Code != http.StatusConflict {
						t.Fatalf("status = %d, want 409: %s", rec.Code, rec.Body)
					}
					if got := decode[web.Problem](t, rec); got.Detail != err.Error() {
						t.Errorf("detail = %q, want %q", got.Detail, err)
					}
					if got, want := s.ops(), []sqltest.Op{sqltest.OpBegin, sqltest.OpRollback}; !slices.Equal(got, want) {
						t.Errorf("database calls = %v, want %v", got, want)
					}
				})
			}
		}
	}
}

func TestGrants_ASubjectOrResourceThatIsNotOneUUIDIs400BeforeTheManager(t *testing.T) {
	for _, method := range []string{"PUT", "DELETE"} {
		for _, path := range []string{
			"/api/grants/x/reader",
			granting + "?resource=x",
			granting + "?resource=",
			granting + "?resource=" + resourceID.String() + "&resource=" + resourceID.String(),
		} {
			t.Run(method+" "+path, func(t *testing.T) {
				m := &fake{}
				s := serve(t, m, fromHeader)
				if rec := s.do(method, path, ""); rec.Code != http.StatusBadRequest {
					t.Errorf("status = %d, want 400: %s", rec.Code, rec.Body)
				}
				if m.calls != 0 || len(s.db.Calls()) != 0 {
					t.Errorf("the request reached the manager %d times and the database with %v", m.calls, s.ops())
				}
			})
		}
	}
}

func TestGrants_ARequestWithNoCallerReachesNothing(t *testing.T) {
	m := &fake{}
	s := serve(t, m, func(*http.Request) (uuid.UUID, error) { return uuid.UUID{}, errors.New("no caller") })
	for _, request := range []struct{ method, path string }{{"PUT", onResource}, {"DELETE", granting}, {"GET", "/api/grants"}} {
		if rec := s.do(request.method, request.path, ""); rec.Code != http.StatusInternalServerError {
			t.Errorf("%s %s: status = %d, want 500", request.method, request.path, rec.Code)
		}
	}
	if m.calls != 0 || len(s.db.Calls()) != 0 {
		t.Errorf("a request with no caller reached the manager %d times and the database with %v", m.calls, s.ops())
	}
}

func TestGrantList_TranslatesTheQueryAndAnswersThePage(t *testing.T) {
	m := &fake{grants: query.Collection[access.Grant]{
		Items: []access.Grant{{SubjectID: subjectID, Role: "reader", ResourceID: &resourceID}, {SubjectID: subjectID, Role: "administrator"}},
		Total: 5, More: true, Next: "next-token",
	}}
	s := serve(t, m, fromHeader)
	rec := s.do("GET", "/api/grants?size=2&sort=role&subject_id="+subjectID.String()+"&role=reader&role=administrator&resource_id[null]=", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	want := access.Read{
		Directives: query.Directives{
			Sort: []query.Sort{{Field: "role"}},
			Filters: []query.Filter{
				{Field: "resource_id", Op: query.OpIsNull},
				{Field: "role", Op: query.OpIn, Value: []any{"reader", "administrator"}},
				{Field: "subject_id", Op: query.OpEq, Value: subjectID.String()},
			},
		},
		Page: query.Page{Number: 1, Size: 2},
	}
	if !reflect.DeepEqual(m.read, want) || m.caller != callerID || !m.inTx {
		t.Errorf("the manager read %+v for %s in a transaction %t, want %+v for %s in one", m.read, m.caller, m.inTx, want, callerID)
	}
	if begin := s.db.Calls()[0]; begin.Op != sqltest.OpBegin || !begin.TxOptions.ReadOnly {
		t.Errorf("first database call = %+v, want a read-only begin", begin)
	}
	wantBody := `{"items":[{"subject_id":"` + subjectID.String() + `","role":"reader","resource_id":"` + resourceID.String() + `"},` +
		`{"subject_id":"` + subjectID.String() + `","role":"administrator","resource_id":null}],"page":1,"size":2,"total":5,"more":true,"next":"next-token"}`
	if got := strings.TrimSpace(rec.Body.String()); got != wantBody {
		t.Errorf("body = %s, want %s", got, wantBody)
	}

	m.grants = query.Collection[access.Grant]{}
	if got, want := strings.TrimSpace(s.do("GET", "/api/grants?cursor=abc", "").Body.String()), `{"items":[],"size":20,"total":0,"more":false}`; got != want {
		t.Errorf("an empty page = %s, want %s", got, want)
	}
	if m.read.After != "abc" {
		t.Errorf("after = %q, want the cursor", m.read.After)
	}
}

func TestGrantList_ARefusedReadIs400(t *testing.T) {
	s := serve(t, &fake{err: &query.UnknownFieldError{Field: "rank", Use: query.FieldUseFilter}}, fromHeader)
	if rec := s.do("GET", "/api/grants?rank=1", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400: %s", rec.Code, rec.Body)
	}
	if rec := s.do("GET", "/api/grants?page=2&cursor=abc", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("a page and a cursor: status = %d, want 400: %s", rec.Code, rec.Body)
	}
}
