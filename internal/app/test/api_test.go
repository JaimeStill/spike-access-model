package app_test

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/standards-lab/go-web-sdk"
	mw "github.com/standards-lab/go-web-sdk/middleware"
	"github.com/standards-lab/sqlate/sqltest"

	"github.com/JaimeStill/spike-access-model/caller"
	"github.com/JaimeStill/spike-access-model/internal/app"
	"github.com/JaimeStill/spike-access-model/internal/apptest"
	"github.com/JaimeStill/spike-access-model/internal/config/configtest"
)

const subject = "00000000-0000-7000-8000-0000000000aa"

func router(t *testing.T, responses ...sqltest.Response) (http.Handler, *sqltest.Recorder, *syncBuffer) {
	t.Helper()
	log := &syncBuffer{}
	a := app.New(configtest.Config(t), log)
	rec := apptest.ScriptDatabase(t, a, responses...)
	return buildAsRun(t, a).Get(a.Nodes().Router), rec, log
}

func serve(h http.Handler, method, path, subject string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(`{"name":"Acme"}`))
	if subject != "" {
		r.Header.Set(caller.Header, subject)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func TestAPI_EveryRequestNeedsACaller(t *testing.T) {
	h, db, log := router(t)
	for _, request := range []struct{ method, path string }{
		{"GET", "/api/units"},
		{"POST", "/api/units"},
		{"GET", "/api/units/" + subject},
		{"DELETE", "/api/units"},
		{"GET", "/api/documents"},
		{"POST", "/api/documents"},
		{"GET", "/api/documents/" + subject},
		{"PUT", "/api/documents/" + subject},
		{"DELETE", "/api/documents/" + subject},
		{"GET", "/api/documents/" + subject + "/labels"},
		{"PUT", "/api/documents/" + subject + "/labels/hr"},
		{"DELETE", "/api/documents/" + subject + "/labels/hr"},
		{"GET", "/api/subjects"},
		{"POST", "/api/subjects"},
		{"GET", "/api/subjects/" + subject + "/labels"},
		{"PUT", "/api/subjects/" + subject + "/labels/hr"},
		{"DELETE", "/api/subjects/" + subject + "/labels/hr"},
		{"GET", "/api/subjects/" + subject + "/members"},
		{"PUT", "/api/subjects/" + subject + "/members/" + subject},
		{"DELETE", "/api/subjects/" + subject + "/members/" + subject},
		{"GET", "/api/grants"},
		{"PUT", "/api/grants/" + subject + "/reader"},
		{"DELETE", "/api/grants/" + subject + "/reader"},
		{"GET", "/api/label-sets"},
		{"POST", "/api/label-sets"},
		{"GET", "/api/labels"},
		{"POST", "/api/labels"},
		{"GET", "/api/access-events"},
		{"GET", "/api/nothing"},
		{"GET", "/api"},
	} {
		t.Run(request.method+" "+request.path, func(t *testing.T) {
			rec := serve(h, request.method, request.path, "")
			if rec.Code != http.StatusUnauthorized {
				t.Errorf("status = %d, want 401", rec.Code)
			}
			if got := rec.Header().Get("Content-Type"); got != web.ProblemMediaType {
				t.Errorf("Content-Type = %q, want %q", got, web.ProblemMediaType)
			}
		})
	}
	if calls := db.Calls(); len(calls) != 0 {
		t.Errorf("the refused requests reached the database: %+v", calls)
	}
	if strings.Contains(log.String(), "msg=caller") {
		t.Errorf("log = %q, want no caller record", log.String())
	}
}

func TestAPI_MissesStayMissesForACaller(t *testing.T) {
	h, _, _ := router(t)
	if rec := serve(h, "GET", "/api/nothing", subject); rec.Code != http.StatusNotFound {
		t.Errorf("GET /api/nothing = %d, want 404", rec.Code)
	}
	rec := serve(h, "DELETE", "/api/units", subject)
	if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") == "" {
		t.Errorf("DELETE /api/units = %d with Allow %q, want 405 with the allowed methods", rec.Code, rec.Header().Get("Allow"))
	}
}

func TestAPI_CallerIsLoggedWithTheRequestID(t *testing.T) {
	h, _, log := router(t, sqltest.WithTotal(sqltest.Response{
		Columns: []string{"id", "parent_id", "name", "version", "created_at", "updated_at"},
	}, 0))
	rec := serve(h, "GET", "/api/units", subject)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	id := rec.Header().Get(mw.RequestIDHeader)
	if id == "" {
		t.Fatal("the response has no request ID")
	}
	for _, record := range []string{
		`msg=caller subject=` + subject + ` request_id=` + id,
		`msg=request .*url\.path=/api/units .*request_id=` + id,
	} {
		if !regexp.MustCompile(record).MatchString(log.String()) {
			t.Errorf("log = %q, want a record matching %s", log.String(), record)
		}
	}
}

func TestAPI_ListsTakeACursor(t *testing.T) {
	h, db, _ := router(t)
	for _, path := range []string{"/api/units", "/api/documents"} {
		rec := serve(h, "GET", path+"?cursor=forged", subject)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "cursor is malformed") {
			t.Errorf("%s: a forged cursor = %d %s, want a 400 from the read itself", path, rec.Code, rec.Body)
		}
	}
	if calls := db.Calls(); len(calls) != 0 {
		t.Errorf("the forged cursor reached the database: %+v", calls)
	}
}
