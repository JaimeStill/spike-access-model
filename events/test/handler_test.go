package events_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/standards-lab/go-core/event"
	"github.com/standards-lab/go-core/sse"
	"github.com/standards-lab/go-messaging"
	"github.com/standards-lab/go-messaging/memory"
	"github.com/standards-lab/go-web-sdk"
	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/sqltest"

	"github.com/JaimeStill/spike-access-model/events"
	"github.com/JaimeStill/spike-access-model/sdk/access"
)

const failsafe = 10 * time.Second

var (
	manager  = uuid.MustParse("00000000-0000-7000-8000-0000000000aa")
	stranger = uuid.MustParse("00000000-0000-7000-8000-0000000000bb")
)

type authority struct {
	mu      sync.Mutex
	callers []uuid.UUID
	db      sqlate.Session
	session bool
}

func (a *authority) AuthorizeService(_ context.Context, s sqlate.Session, caller uuid.UUID) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.callers = append(a.callers, caller)
	a.session = s == a.db
	if caller != manager {
		return access.ErrRefused
	}
	return nil
}

func (a *authority) checked() []uuid.UUID {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.callers)
}

func fromHeader(r *http.Request) (uuid.UUID, error) {
	return uuid.Parse(r.Header.Get("Dev-Subject"))
}

func eventStream(t *testing.T) web.EventStream {
	t.Helper()
	cfg := web.Config{}
	if err := cfg.Finalize(""); err != nil {
		t.Fatalf("finalize the server config: %v", err)
	}
	return cfg.EventStream(web.EventStreamOptions{})
}

func routes(t *testing.T, stream messaging.History, auth *authority) events.Routes {
	t.Helper()
	pool, _ := sqltest.Open(t)
	db := sqlate.Wrap(pool, sqltest.Dialect{})
	auth.db = db
	return events.Routes{
		Stream:    stream,
		Prefix:    "spike",
		Authority: auth,
		Database:  db,
		Caller:    fromHeader,
		Events:    eventStream(t),
		Logger:    slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
}

type server struct {
	url    string
	broker *memory.Broker
	auth   *authority
}

func serve(t *testing.T) server {
	t.Helper()
	broker := memory.New()
	auth := &authority{}
	return server{url: listen(t, routes(t, broker, auth)), broker: broker, auth: auth}
}

func listen(t *testing.T, r events.Routes) string {
	t.Helper()
	api := web.NewGroup("/api")
	api.Mount(r.Group())
	srv := httptest.NewServer(web.NewModule(api))
	t.Cleanup(srv.Close)
	return srv.URL
}

func publish(t *testing.T, b *memory.Broker, typ string) event.Event {
	t.Helper()
	id := uuid.NewV7().String()
	e := event.Event{
		ID:              id,
		Source:          "spike",
		Type:            typ,
		Subject:         id,
		Time:            time.Now().UTC(),
		DataContentType: "application/json",
		Data:            []byte(`{"id":"` + id + `"}`),
	}
	if err := b.Publish(t.Context(), e); err != nil {
		t.Fatalf("publish %s: %v", typ, err)
	}
	return e
}

type follow struct {
	resp *http.Response
	dec  *sse.Decoder
}

func request(t *testing.T, url string, caller uuid.UUID, last string, types ...string) *http.Response {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), failsafe)
	t.Cleanup(cancel)
	q := make([]string, len(types))
	for i, typ := range types {
		q[i] = "type=" + typ
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, url+"/api/access-events?"+strings.Join(q, "&"), nil)
	if err != nil {
		t.Fatalf("build the request: %v", err)
	}
	r.Header.Set("Accept", "text/event-stream")
	r.Header.Set("Dev-Subject", caller.String())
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

func open(t *testing.T, s server, last string, types ...string) *follow {
	t.Helper()
	resp := request(t, s.url, manager, last, types...)
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "text/event-stream" {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("follow = %d %s: %s, want 200 text/event-stream", resp.StatusCode, resp.Header.Get("Content-Type"), body)
	}
	return &follow{resp: resp, dec: sse.NewDecoder(resp.Body)}
}

func (f *follow) next(t *testing.T) (string, event.Event) {
	t.Helper()
	got, err := f.dec.Next()
	if err != nil {
		t.Fatalf("read the next event: %v", err)
	}
	e, err := event.DecodeJSON(got.Data)
	if err != nil {
		t.Fatalf("decode the event's data %s: %v", got.Data, err)
	}
	return got.ID, e
}

func (f *follow) close() { _ = f.resp.Body.Close() }

func cursor(t *testing.T, b *memory.Broker, seq uint64) string {
	t.Helper()
	info, err := b.Info(t.Context())
	if err != nil {
		t.Fatalf("Info: %v", err)
	}
	return strconv.FormatInt(info.Created.UnixNano(), 10) + ":" + strconv.FormatUint(seq, 10)
}

func wantEvent(t *testing.T, f *follow, b *memory.Broker, seq uint64, want event.Event) {
	t.Helper()
	id, got := f.next(t)
	if wantID := cursor(t, b, seq); id != wantID {
		t.Errorf("id = %q, want %q", id, wantID)
	}
	if got.ID != want.ID || got.Type != want.Type || got.Subject != want.Subject || got.Source != want.Source ||
		!got.Time.Equal(want.Time) || string(got.Data) != string(want.Data) {
		t.Errorf("event at %d = %+v, want %+v", seq, got, want)
	}
}

func problem(t *testing.T, resp *http.Response) web.Problem {
	t.Helper()
	if got := resp.Header.Get("Content-Type"); got != web.ProblemMediaType {
		t.Errorf("Content-Type = %q, want %q", got, web.ProblemMediaType)
	}
	var p web.Problem
	if err := json.NewDecoder(resp.Body).Decode(&p); err != nil {
		t.Fatalf("decode the problem: %v", err)
	}
	return p
}

func TestFollow_RefusesACallerWithoutServiceWideManagement(t *testing.T) {
	s := serve(t)
	publish(t, s.broker, "spike.unit.created")
	resp := request(t, s.url, stranger, "")
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", resp.StatusCode)
	}
	if p := problem(t, resp); p.Detail != access.ErrRefused.Error() {
		t.Errorf("detail = %q, want %q", p.Detail, access.ErrRefused.Error())
	}
	if got := s.auth.checked(); !slices.Equal(got, []uuid.UUID{stranger}) || !s.auth.session {
		t.Errorf("checked %v, on the route's session %t, want the caller once on the route's session", got, s.auth.session)
	}
}

func TestFollow_ChecksAuthorityOnceWhenTheStreamOpens(t *testing.T) {
	s := serve(t)
	first := publish(t, s.broker, "spike.unit.created")
	f := open(t, s, "")
	wantEvent(t, f, s.broker, 1, first)
	second := publish(t, s.broker, "spike.unit.created")
	wantEvent(t, f, s.broker, 2, second)
	if got := s.auth.checked(); !slices.Equal(got, []uuid.UUID{manager}) {
		t.Errorf("checked %v, want the caller once", got)
	}
}

func TestFollow_SendsEachEventFromTheOldestThenEachAsItIsStored(t *testing.T) {
	s := serve(t)
	stored := []event.Event{publish(t, s.broker, "spike.unit.created"), publish(t, s.broker, "spike.document.created")}
	f := open(t, s, "")
	for i, e := range stored {
		wantEvent(t, f, s.broker, uint64(i+1), e)
	}
	live := publish(t, s.broker, "spike.document.renamed")
	wantEvent(t, f, s.broker, 3, live)
}

func TestFollow_NarrowsToTheTypesNamed(t *testing.T) {
	s := serve(t)
	unit := publish(t, s.broker, "spike.unit.created")
	publish(t, s.broker, "spike.document.created")
	renamed := publish(t, s.broker, "spike.document.renamed")
	f := open(t, s, "", "spike.unit.created", "spike.document.renamed")
	wantEvent(t, f, s.broker, 1, unit)
	wantEvent(t, f, s.broker, 3, renamed)
	publish(t, s.broker, "spike.document.created")
	live := publish(t, s.broker, "spike.unit.created")
	wantEvent(t, f, s.broker, 5, live)
}

func TestFollow_ResumesAfterTheCursorWithNoGapOrDuplicate(t *testing.T) {
	s := serve(t)
	var stored []event.Event
	for range 3 {
		stored = append(stored, publish(t, s.broker, "spike.unit.created"))
	}
	f := open(t, s, "")
	wantEvent(t, f, s.broker, 1, stored[0])
	last, _ := f.next(t)
	f.close()
	stored = append(stored, publish(t, s.broker, "spike.unit.created"))

	f = open(t, s, last)
	wantEvent(t, f, s.broker, 3, stored[2])
	wantEvent(t, f, s.broker, 4, stored[3])
}

func TestFollow_ResumesFromTheStartAndFromTheLastSequence(t *testing.T) {
	s := serve(t)
	first := publish(t, s.broker, "spike.unit.created")
	publish(t, s.broker, "spike.unit.created")

	wantEvent(t, open(t, s, cursor(t, s.broker, 0)), s.broker, 1, first)

	f := open(t, s, cursor(t, s.broker, 2))
	third := publish(t, s.broker, "spike.unit.created")
	wantEvent(t, f, s.broker, 3, third)
}

func TestFollow_RefusesAnUnknownCursor(t *testing.T) {
	s := serve(t)
	publish(t, s.broker, "spike.unit.created")
	publish(t, s.broker, "spike.unit.created")
	info, err := s.broker.Info(t.Context())
	if err != nil {
		t.Fatalf("Info: %v", err)
	}
	created := info.Created.UnixNano()
	for name, last := range map[string]string{
		"not a cursor":           "forged",
		"a bare sequence":        "2",
		"a sequence with a sign": fmt.Sprintf("%d:+2", created),
		"a leading zero":         fmt.Sprintf("%d:02", created),
		"no creation time":       "0:2",
		"a third part":           fmt.Sprintf("%d:2:2", created),
		"another incarnation":    fmt.Sprintf("%d:1", created+1),
		"past the last sequence": fmt.Sprintf("%d:3", created),
	} {
		t.Run(name, func(t *testing.T) {
			resp := request(t, s.url, manager, last)
			if resp.StatusCode != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", resp.StatusCode)
			}
			if p := problem(t, resp); p.Type != events.ProblemUnknownCursor {
				t.Errorf("problem type = %q, want %q", p.Type, events.ProblemUnknownCursor)
			}
		})
	}
}

func TestFollow_RefusesACursorFromARecreatedStream(t *testing.T) {
	s := serve(t)
	publish(t, s.broker, "spike.unit.created")
	old := cursor(t, s.broker, 1)
	s.broker.Recreate()
	publish(t, s.broker, "spike.unit.created")

	resp := request(t, s.url, manager, old)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", resp.StatusCode)
	}
	if p := problem(t, resp); p.Type != events.ProblemUnknownCursor {
		t.Errorf("problem type = %q, want %q", p.Type, events.ProblemUnknownCursor)
	}
}

func TestFollow_EndsWhenTheStreamIsRecreatedUnderIt(t *testing.T) {
	s := serve(t)
	first := publish(t, s.broker, "spike.unit.created")
	f := open(t, s, "")
	wantEvent(t, f, s.broker, 1, first)
	s.broker.Recreate()
	if got, err := f.dec.Next(); !errors.Is(err, io.EOF) {
		t.Errorf("after the recreation: %+v, %v, want the stream ended", got, err)
	}
}

func TestFollow_RefusesATypeOutsideTheRuleOrThePrefix(t *testing.T) {
	s := serve(t)
	for name, typ := range map[string]string{
		"an empty type":         "",
		"an empty token":        "spike..created",
		"a wildcard":            "spike.*",
		"a tail wildcard":       "spike.>",
		"whitespace":            "spike.unit%20created",
		"the prefix alone":      "spike",
		"another prefix":        "other.unit.created",
		"a prefix's longer kin": "spikes.unit.created",
	} {
		t.Run(name, func(t *testing.T) {
			resp := request(t, s.url, manager, "", "spike.unit.created", typ)
			if resp.StatusCode != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", resp.StatusCode)
			}
			if p := problem(t, resp); p.Type == events.ProblemUnknownCursor {
				t.Errorf("problem type = %q, want a plain 400", p.Type)
			}
		})
	}
}

type unready struct{ messaging.History }

func (unready) Info(context.Context) (messaging.StreamInfo, error) {
	return messaging.StreamInfo{}, errors.New("nats: not connected")
}

func TestFollow_AnswersServiceUnavailableWhenTheStreamCannotBeDescribed(t *testing.T) {
	url := listen(t, routes(t, unready{memory.New()}, &authority{}))
	resp := request(t, url, manager, "")
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", resp.StatusCode)
	}
	if p := problem(t, resp); p.Detail != events.ErrNotReady.Error() {
		t.Errorf("detail = %q, want %q", p.Detail, events.ErrNotReady.Error())
	}
}

func TestRoutes_GroupNeedsEveryField(t *testing.T) {
	whole := routes(t, memory.New(), &authority{})
	for field, clear := range map[string]func(*events.Routes){
		"a Stream":     func(r *events.Routes) { r.Stream = nil },
		"a Prefix":     func(r *events.Routes) { r.Prefix = "" },
		"an Authority": func(r *events.Routes) { r.Authority = nil },
		"a Database":   func(r *events.Routes) { r.Database = nil },
		"a Caller":     func(r *events.Routes) { r.Caller = nil },
		"Events":       func(r *events.Routes) { r.Events = web.EventStream{} },
		"a Logger":     func(r *events.Routes) { r.Logger = nil },
	} {
		t.Run(field, func(t *testing.T) {
			r := whole
			clear(&r)
			defer func() {
				if got, want := fmt.Sprint(recover()), "events: Routes.Group requires "+field; got != want {
					t.Errorf("panic = %q, want %q", got, want)
				}
			}()
			r.Group()
		})
	}
}
