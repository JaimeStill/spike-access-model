package app_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/standards-lab/go-core/process"
)

const (
	created  = `{"specversion":"1.0","id":"0198c5a0-0000-7000-8000-0000000000a1","source":"spike","type":"spike.unit.created"}`
	reset    = `{"specversion":"1.0","id":"0198c5a0-0000-7000-8000-0000000000a2","source":"spike","type":"spike.database.reset"}`
	renamed  = `{"specversion":"1.0","id":"0198c5a0-0000-7000-8000-0000000000a3","source":"spike","type":"spike.document.renamed"}`
	cursorAt = "1765440000000000000:"
)

type follow struct {
	method, path string
	callers      []string
	lastEventID  []string
	accept       string
	query        url.Values
}

type stream struct {
	url string

	mu      sync.Mutex
	follows []follow
}

func (s *stream) only(t *testing.T) follow {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.follows) != 1 {
		t.Fatalf("the service received %d requests, want 1: %+v", len(s.follows), s.follows)
	}
	return s.follows[0]
}

func serveStream(t *testing.T, frames string, hold bool) *stream {
	t.Helper()
	s := &stream{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.follows = append(s.follows, follow{
			method:      r.Method,
			path:        r.URL.EscapedPath(),
			callers:     r.Header.Values("Dev-Subject"),
			lastEventID: r.Header.Values("Last-Event-ID"),
			accept:      r.Header.Get("Accept"),
			query:       r.URL.Query(),
		})
		s.mu.Unlock()
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, frames)
		w.(http.Flusher).Flush()
		if hold {
			<-r.Context().Done()
		}
	}))
	t.Cleanup(srv.Close)
	s.url = srv.URL
	return s
}

func frame(sequence, data string) string {
	return "id: " + cursorAt + sequence + "\ndata: " + data + "\n\n"
}

func followAs(t *testing.T, s *stream, args ...string) result {
	t.Helper()
	t.Setenv("WARDEN_BASE", s.url)
	t.Setenv("WARDEN_AS", callerID)
	return run(t, args...)
}

func TestEvents_PrintsEachEventOnOneLineAndStopsAtTheLimit(t *testing.T) {
	s := serveStream(t, ": open\n\n"+frame("1", created)+frame("2", reset)+frame("3", renamed), true)

	r := followAs(t, s, "events", "--limit", "2")

	want := cursorAt + "1 " + created + "\n" + cursorAt + "2 " + reset + "\n"
	if r.code != process.ExitOK || r.stdout != want || r.stderr != "" {
		t.Errorf("result = %+v, want code 0 and stdout %q", r, want)
	}
	f := s.only(t)
	if f.method != "GET" || f.path != "/api/access-events" || !slices.Equal(f.callers, []string{callerID}) || f.accept != "text/event-stream" {
		t.Errorf("request = %+v, want GET /api/access-events as the caller, accepting an event stream", f)
	}
	if len(f.lastEventID) != 0 || len(f.query) != 0 {
		t.Errorf("request = %+v, want no cursor and no type", f)
	}
}

func TestEvents_SendsEachTypeAndTheCursorToResumeAfter(t *testing.T) {
	s := serveStream(t, frame("8", renamed), true)

	r := followAs(t, s, "events", "--type", "spike.unit.created", "--type", "spike.document.renamed", "--after", cursorAt+"7", "--limit", "1")

	if want := cursorAt + "8 " + renamed + "\n"; r.code != process.ExitOK || r.stdout != want {
		t.Errorf("result = %+v, want code 0 and stdout %q", r, want)
	}
	f := s.only(t)
	if want := []string{"spike.unit.created", "spike.document.renamed"}; !slices.Equal(f.query["type"], want) || len(f.query) != 1 {
		t.Errorf("query = %v, want type=%q alone", f.query, want)
	}
	if want := []string{cursorAt + "7"}; !slices.Equal(f.lastEventID, want) {
		t.Errorf("Last-Event-ID = %q, want %q", f.lastEventID, want)
	}
}

func TestEvents_FollowsUntilTheServiceClosesTheStream(t *testing.T) {
	s := serveStream(t, frame("1", created)+frame("2", reset), false)

	r := followAs(t, s, "events")

	want := cursorAt + "1 " + created + "\n" + cursorAt + "2 " + reset + "\n"
	if r.code != process.ExitOK || r.stdout != want || r.stderr != "" {
		t.Errorf("result = %+v, want code 0 and stdout %q", r, want)
	}
}

func TestEvents_AnEventOverSeveralDataLinesPrintsOnOne(t *testing.T) {
	s := serveStream(t, "id: "+cursorAt+"4\ndata: {\"type\":\ndata:  \"spike.unit.created\",\ndata: \"data\": {\"name\": \"R&D\"}}\n\n", true)

	r := followAs(t, s, "events", "--limit", "1")

	if want := cursorAt + `4 {"type":"spike.unit.created","data":{"name":"R&D"}}` + "\n"; r.code != process.ExitOK || r.stdout != want {
		t.Errorf("result = %+v, want code 0 and stdout %q", r, want)
	}
}

func TestEvents_AnEventThatIsNotJSONFails(t *testing.T) {
	s := serveStream(t, frame("1", created)+frame("2", "not json"), true)

	r := followAs(t, s, "events", "--limit", "3")

	if want := "warden events: event " + cursorAt + "2: "; r.code != process.ExitFailure || !strings.HasPrefix(r.stderr, want) {
		t.Errorf("result = %+v, want code 1 and stderr starting %q", r, want)
	}
	if want := cursorAt + "1 " + created + "\n"; r.stdout != want {
		t.Errorf("stdout = %q, want the event before it, %q", r.stdout, want)
	}
}

func TestEvents_AReplyThatIsNoEventStreamFails(t *testing.T) {
	for name, tc := range map[string]struct {
		status      int
		contentType string
		reply       string
		want        string
	}{
		"a page":                 {http.StatusOK, "text/html", "<p>hello</p>", `unexpected reply 200 OK: "<p>hello</p>"`},
		"JSON":                   {http.StatusOK, "application/json", `{}`, `unexpected reply 200 OK: "{}"`},
		"another server's error": {http.StatusBadGateway, "text/html", "<p>down</p>", `unexpected reply 502 Bad Gateway: "<p>down</p>"`},
		"a malformed problem":    {http.StatusBadRequest, "application/problem+json", "{", `unexpected reply 400 Bad Request: "{"`},
		"a redirect":             {http.StatusFound, "text/event-stream", "", "unexpected reply 302 Found"},
	} {
		t.Run(name, func(t *testing.T) {
			s := serve(t, tc.status, tc.contentType, tc.reply)
			r := runAs(t, s, "events", "--limit", "1")
			if r.code != process.ExitFailure || !strings.Contains(r.stderr, tc.want) || r.stdout != "" {
				t.Errorf("result = %+v, want code 1 and %q", r, tc.want)
			}
			_ = s.only(t)
		})
	}
}
