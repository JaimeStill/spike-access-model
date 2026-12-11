package caller_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"uuid"

	"github.com/standards-lab/go-web-sdk"

	"github.com/JaimeStill/spike-access-model/caller"
)

const subject = "00000000-0000-7000-8000-0000000000aa"

func serve(t *testing.T, headers ...string) (rec *httptest.ResponseRecorder, reached *caller.Subject, log map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	h := caller.Require(slog.New(slog.NewJSONHandler(&buf, nil)))(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s, err := caller.From(r.Context())
		if err != nil {
			t.Errorf("From: %v", err)
		}
		reached = &s
		w.WriteHeader(http.StatusNoContent)
	}))
	r := httptest.NewRequest("GET", "/api/units", nil)
	r = r.WithContext(web.WithRequestID(r.Context(), "request-1"))
	for _, v := range headers {
		r.Header.Add(caller.Header, v)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if buf.Len() > 0 {
		if err := json.Unmarshal(buf.Bytes(), &log); err != nil {
			t.Fatalf("decode the log %q: %v", buf.String(), err)
		}
	}
	return rec, reached, log
}

func TestRequire_RefusesAnythingButOneUUID(t *testing.T) {
	for name, headers := range map[string][]string{
		"missing":         nil,
		"empty":           {""},
		"malformed":       {"alice"},
		"truncated":       {subject[:35]},
		"repeated":        {subject, subject},
		"a list in one":   {subject + ", " + subject},
		"trailing text":   {subject + " admin"},
		"one of them bad": {subject, "alice"},
	} {
		t.Run(name, func(t *testing.T) {
			rec, reached, log := serve(t, headers...)
			if rec.Code != http.StatusUnauthorized {
				t.Errorf("status = %d, want 401", rec.Code)
			}
			if got := rec.Header().Get("WWW-Authenticate"); got != "Dev-Subject" {
				t.Errorf("WWW-Authenticate = %q, want the Dev-Subject challenge", got)
			}
			var problem web.Problem
			if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
				t.Fatalf("decode the problem %s: %v", rec.Body, err)
			}
			if problem.Detail != "the request needs one Dev-Subject header holding one UUID" || problem.Extras["request_id"] != "request-1" {
				t.Errorf("problem = %+v, want the header named and the request's ID", problem)
			}
			if reached != nil {
				t.Error("the refused request reached the handler")
			}
			if log != nil {
				t.Errorf("log = %v, want nothing", log)
			}
		})
	}
}

func TestRequire_LogsTheCallerAndPassesItOn(t *testing.T) {
	for name, header := range map[string]string{
		"canonical":  subject,
		"upper case": "00000000-0000-7000-8000-0000000000AA",
	} {
		t.Run(name, func(t *testing.T) {
			rec, reached, log := serve(t, header)
			if rec.Code != http.StatusNoContent {
				t.Fatalf("status = %d, want the handler's 204", rec.Code)
			}
			if want := (caller.Subject{ID: uuid.MustParse(subject)}); *reached != want {
				t.Errorf("the handler's caller = %v, want %v", *reached, want)
			}
			if log["msg"] != "caller" || log["level"] != "INFO" || log["subject"] != subject || log["request_id"] != "request-1" {
				t.Errorf("log = %v, want the caller in canonical form with the request's ID", log)
			}
		})
	}
}

func TestFrom_WithoutRequireIsAnError(t *testing.T) {
	if s, err := caller.From(t.Context()); err == nil {
		t.Errorf("From = %v, want an error", s)
	}
}

func TestRaised_SetsTheCallerExtensionToTheSubjectsID(t *testing.T) {
	opts := caller.Subject{ID: uuid.MustParse(subject)}.Raised()
	if len(opts.Extensions) != 1 || opts.Extensions[caller.Extension] != subject || caller.Extension != "caller" {
		t.Errorf("extensions = %v, want caller set to %s alone", opts.Extensions, subject)
	}
}
