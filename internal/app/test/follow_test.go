package app_test

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"testing"
	"time"
	"uuid"

	"github.com/standards-lab/go-core/event"
	"github.com/standards-lab/go-core/sse"
	"github.com/standards-lab/go-messaging/memory"
	"github.com/standards-lab/go-web-sdk"
	"github.com/standards-lab/sqlate/sqltest"

	"github.com/JaimeStill/spike-access-model/caller"
	"github.com/JaimeStill/spike-access-model/internal/app"
	"github.com/JaimeStill/spike-access-model/internal/apptest"
	"github.com/JaimeStill/spike-access-model/internal/config/configtest"
	"github.com/JaimeStill/spike-access-model/sdk/access"
)

func manages(holds bool) sqltest.Response {
	return sqltest.Response{Columns: []string{"exists"}, Rows: [][]driver.Value{{holds}}}
}

func followServer(t *testing.T, responses ...sqltest.Response) (string, *memory.Broker, *sqltest.Recorder) {
	t.Helper()
	a := app.New(configtest.Config(t), io.Discard)
	rec := apptest.ScriptDatabase(t, a, responses...)
	broker := apptest.MemoryBroker(t, a)
	srv := httptest.NewServer(buildAsRun(t, a).Get(a.Nodes().Router))
	t.Cleanup(srv.Close)
	return srv.URL, broker, rec
}

func followRequest(t *testing.T, url, last string) *http.Response {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), failsafe)
	t.Cleanup(cancel)
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, url+"/api/access-events?type=spike.unit.created", nil)
	if err != nil {
		t.Fatalf("build the request: %v", err)
	}
	r.Header.Set(caller.Header, subject)
	if last != "" {
		r.Header.Set("Last-Event-ID", last)
	}
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatalf("GET /api/access-events: %v", err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

func publishUnit(t *testing.T, b *memory.Broker, typ string) event.Event {
	t.Helper()
	id := uuid.NewV7().String()
	e := event.Event{ID: id, Source: "spike", Type: typ, Subject: id, Time: time.Now().UTC(),
		DataContentType: "application/json", Data: []byte(`{"id":"` + id + `"}`)}
	if err := b.Publish(t.Context(), e); err != nil {
		t.Fatalf("publish: %v", err)
	}
	return e
}

func wantManagesChecked(t *testing.T, rec *sqltest.Recorder) {
	t.Helper()
	var checks []sqltest.Call
	for _, c := range rec.Calls() {
		if c.Op == sqltest.OpQuery {
			checks = append(checks, c)
		}
	}
	if len(checks) != 1 {
		t.Fatalf("queries = %+v, want the one management check", checks)
	}
	for _, want := range []any{subject, "spike.access.manage", access.ServiceResource} {
		if !slices.Contains(checks[0].Args, want) {
			t.Errorf("the check's arguments %v, want %v among them", checks[0].Args, want)
		}
	}
}

func TestFollow_RefusesACallerWhoMayNotManageServiceWide(t *testing.T) {
	url, broker, rec := followServer(t, manages(false))
	publishUnit(t, broker, "spike.unit.created")
	resp := followRequest(t, url, "")
	if resp.StatusCode != http.StatusForbidden || resp.Header.Get("Content-Type") != web.ProblemMediaType {
		t.Fatalf("follow = %d %s, want a 403 problem", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	wantManagesChecked(t, rec)
}

func TestFollow_StreamsTheBrokersEventsToAServiceWideManager(t *testing.T) {
	url, broker, rec := followServer(t, manages(true), manages(true))
	first := publishUnit(t, broker, "spike.unit.created")
	publishUnit(t, broker, "spike.document.created")
	resp := followRequest(t, url, "")
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("follow = %d %s, want 200 text/event-stream", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	got, err := sse.NewDecoder(resp.Body).Next()
	if err != nil {
		t.Fatalf("read the first event: %v", err)
	}
	var doc struct {
		ID   string `json:"id"`
		Type string `json:"type"`
	}
	if err := json.Unmarshal(got.Data, &doc); err != nil || doc.ID != first.ID || doc.Type != first.Type {
		t.Errorf("data = %s, want the CloudEvents document of %s", got.Data, first.ID)
	}
	info, err := broker.Info(t.Context())
	if err != nil {
		t.Fatalf("Info: %v", err)
	}
	if want := strconv.FormatInt(info.Created.UnixNano(), 10) + ":1"; got.ID != want {
		t.Errorf("id = %q, want %q", got.ID, want)
	}
	wantManagesChecked(t, rec)

	unknown := followRequest(t, url, strconv.FormatInt(info.Created.UnixNano(), 10)+":3")
	if unknown.StatusCode != http.StatusBadRequest {
		t.Errorf("a cursor past the last sequence = %d, want 400", unknown.StatusCode)
	}
}
