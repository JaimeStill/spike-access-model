package app_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	libconfig "github.com/standards-lab/go-core/config"
	"github.com/standards-lab/go-core/graph"
	"github.com/standards-lab/go-web-sdk"
	mw "github.com/standards-lab/go-web-sdk/middleware"
	"github.com/standards-lab/sqlate/sqltest"

	"github.com/JaimeStill/spike-access-model/caller"
	"github.com/JaimeStill/spike-access-model/internal/app"
	"github.com/JaimeStill/spike-access-model/internal/apptest"
	"github.com/JaimeStill/spike-access-model/internal/config"
	"github.com/JaimeStill/spike-access-model/internal/config/configtest"
)

const failsafe = 5 * time.Second

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

var readyRecord = regexp.MustCompile(`msg="server ready" addr=(\S+)`)

func waitForReady(t *testing.T, buf *syncBuffer) string {
	t.Helper()
	deadline := time.Now().Add(failsafe)
	for time.Now().Before(deadline) {
		if m := readyRecord.FindStringSubmatch(buf.String()); m != nil {
			return m[1]
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for the server to become ready; log: %q", buf.String())
	return ""
}

type running struct {
	log    *syncBuffer
	stderr *syncBuffer
	cancel context.CancelFunc
	done   chan int
}

func start(t *testing.T, cfg *config.Config) *running {
	t.Helper()
	buf := &syncBuffer{}
	cfg.Messaging.RelayPoll = libconfig.Duration(time.Hour)
	a := app.New(cfg, buf)
	apptest.ScriptDatabase(t, a, append(apptest.SchemaCurrent(), apptest.OutboxEmpty())...)
	apptest.MemoryBroker(t, a)
	return run(t, a, buf)
}

func run(t *testing.T, a *app.App, buf *syncBuffer) *running {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	r := &running{log: buf, stderr: &syncBuffer{}, cancel: cancel, done: make(chan int, 1)}
	go func() { r.done <- a.Run(ctx, r.stderr) }()
	t.Cleanup(cancel)
	return r
}

func (r *running) exit(t *testing.T) int {
	t.Helper()
	select {
	case code := <-r.done:
		return code
	case <-time.After(failsafe):
		t.Fatalf("timed out waiting for Run to return; log: %q, stderr: %q", r.log.String(), r.stderr.String())
		return -1
	}
}

var client = &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}

func get(t *testing.T, addr, path string) (int, http.Header, string) {
	t.Helper()
	resp, err := client.Get(fmt.Sprintf("http://%s%s", addr, path))
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read %s body: %v", path, err)
	}
	return resp.StatusCode, resp.Header, string(body)
}

func assertProbeHeaders(t *testing.T, path string, header http.Header) {
	t.Helper()
	if got := header.Get("Content-Type"); got != "application/json" {
		t.Errorf("GET %s Content-Type = %q, want application/json", path, got)
	}
	if got := header.Get("Cache-Control"); got != "no-store" {
		t.Errorf("GET %s Cache-Control = %q, want no-store", path, got)
	}
	if header.Get(mw.RequestIDHeader) == "" {
		t.Errorf("GET %s has no %s response header; RequestID is not wired", path, mw.RequestIDHeader)
	}
}

func TestRun_ServesProbesThenDrains(t *testing.T) {
	r := start(t, configtest.Config(t))
	addr := waitForReady(t, r.log)

	if code, _, _ := get(t, addr, web.HealthPath); code != http.StatusOK {
		t.Errorf("GET %s = %d, want 200", web.HealthPath, code)
	}
	if code, _, _ := get(t, addr, web.ReadyPath); code != http.StatusOK {
		t.Errorf("GET %s = %d, want 200", web.ReadyPath, code)
	}

	r.cancel()
	if code := r.exit(t); code != 0 {
		t.Errorf("Run = %d, want 0; log: %q", code, r.log.String())
	}

	out := r.log.String()
	if !strings.Contains(out, `msg="server stopped"`) {
		t.Error("log has no stop record after the drain")
	}
	if !strings.Contains(out, "url.path="+web.HealthPath) {
		t.Error("log has no probe request record; the middleware stack is not wired")
	}
}

func TestRun_HealthzContract(t *testing.T) {
	r := start(t, configtest.Config(t))
	addr := waitForReady(t, r.log)

	code, header, body := get(t, addr, web.HealthPath)
	if code != http.StatusOK {
		t.Errorf("GET %s = %d, want 200", web.HealthPath, code)
	}
	assertProbeHeaders(t, web.HealthPath, header)
	if got := strings.TrimSpace(body); got != `{"status":"ok"}` {
		t.Errorf("GET %s body = %q, want {\"status\":\"ok\"}", web.HealthPath, got)
	}
}

func TestRun_ReadyzContract(t *testing.T) {
	r := start(t, configtest.Config(t))
	addr := waitForReady(t, r.log)

	code, header, body := get(t, addr, web.ReadyPath)
	if code != http.StatusOK {
		t.Errorf("GET %s = %d, want 200", web.ReadyPath, code)
	}
	assertProbeHeaders(t, web.ReadyPath, header)

	type check struct {
		Name  string `json:"name"`
		Ready bool   `json:"ready"`
	}
	var got struct {
		Status string  `json:"status"`
		Checks []check `json:"checks"`
	}
	dec := json.NewDecoder(strings.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&got); err != nil {
		t.Fatalf("decode %s body %q: %v", web.ReadyPath, body, err)
	}
	if got.Status != "ready" {
		t.Errorf("readiness status = %q, want ready", got.Status)
	}
	want := []check{{Name: "lifecycle", Ready: true}, {Name: "database", Ready: true}, {Name: "schema", Ready: true}, {Name: "relay", Ready: true}}
	if !slices.Equal(got.Checks, want) {
		t.Errorf("readiness checks = %+v, want exactly %+v", got.Checks, want)
	}
}

func TestRouter_MountsNoAdmin(t *testing.T) {
	a := app.New(configtest.Config(t), io.Discard)
	router := buildAsRun(t, a).Get(a.Nodes().Router)
	const unmounted = http.StatusTeapot
	router.SetNotFound(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(unmounted)
	}))

	for _, path := range []string{"/admin", "/admin/database"} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != unmounted {
			t.Errorf("GET %s = %d, want the router's own not-found handler: a module is mounted there", path, rec.Code)
		}
	}
}

func TestRun_ReadyRecordNamesBoundAddr(t *testing.T) {
	r := start(t, configtest.Config(t))
	addr := waitForReady(t, r.log)

	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatalf("ready addr %q: %v", addr, err)
	}
	if host != "127.0.0.1" {
		t.Errorf("ready addr host = %q, want the configured 127.0.0.1", host)
	}
	if p, err := strconv.Atoi(port); err != nil || p == 0 {
		t.Errorf("ready addr port = %q, want the bound nonzero port", port)
	}
	if code, _, _ := get(t, addr, web.ReadyPath); code != http.StatusOK {
		t.Errorf("GET %s at the logged addr = %d, want 200", web.ReadyPath, code)
	}
	if n := len(readyRecord.FindAllString(r.log.String(), -1)); n != 1 {
		t.Errorf("ready records = %d, want 1", n)
	}
}

func wantStartupFailure(t *testing.T, r *running, mentions ...string) {
	t.Helper()
	if code := r.exit(t); code != 1 {
		t.Errorf("Run = %d, want 1", code)
	}
	out := r.log.String()
	for _, mention := range append(mentions, `msg="service failed"`, "startup: ") {
		if !strings.Contains(out, mention) {
			t.Errorf("log = %q, want a startup failure naming %q", out, mention)
		}
	}
	if strings.Contains(out, "server ready") {
		t.Errorf("log = %q, want no ready record", out)
	}
}

func TestRun_UnreachableDatabaseStopsTheStart(t *testing.T) {
	buf := &syncBuffer{}
	a := app.New(configtest.Config(t), buf)
	apptest.MemoryBroker(t, a)
	wantStartupFailure(t, run(t, a, buf), "database")
}

func TestRun_UnreachableBrokerStopsTheStart(t *testing.T) {
	buf := &syncBuffer{}
	a := app.New(configtest.Config(t), buf)
	apptest.ScriptDatabase(t, a, apptest.SchemaCurrent()...)
	wantStartupFailure(t, run(t, a, buf), "broker: nats: connect")
}

func TestRun_ASeedThatFailsStopsTheStart(t *testing.T) {
	for name, tc := range map[string]struct {
		seed     string
		script   []sqltest.Response
		mentions []string
	}{
		"a state whose transaction fails": {
			"demo",
			append(apptest.SchemaCurrent(), sqltest.Response{Err: errors.New("lock unavailable")}),
			[]string{"schema: seed: ", "lock unavailable"},
		},
		"a state that does not exist": {"nope", nil, []string{"schema: unknown state: ", "nope"}},
	} {
		t.Run(name, func(t *testing.T) {
			cfg := configtest.Config(t)
			cfg.Admin.Seed = new(tc.seed)
			buf := &syncBuffer{}
			a := app.New(cfg, buf)
			apptest.ScriptDatabase(t, a, tc.script...)
			apptest.MemoryBroker(t, a)
			wantStartupFailure(t, run(t, a, buf), tc.mentions...)
		})
	}
}

func TestRun_StatementNotMatchingTheSchemaStopsTheStart(t *testing.T) {
	for statement, text := range map[string]string{
		"access: query: add_resource":    "INSERT INTO access_resource (",
		"unit: query: create":            "INSERT INTO unit",
		"unit: query: unit_view":         "FROM unit",
		"seed: query: has_grant":         "FROM access_grant",
		"document: query: create":        "INSERT INTO document",
		"document: query: document_view": "SELECT id, unit_id, title",
		"document: query: rename":        "UPDATE document",
		"document: query: version":       "SELECT version FROM document",
	} {
		t.Run(statement, func(t *testing.T) {
			buf := &syncBuffer{}
			a := app.New(configtest.Config(t), buf)
			rec := apptest.ScriptDatabase(t, a, apptest.SchemaCurrent()...)
			apptest.MemoryBroker(t, a)
			rec.FailPrepare = func(query string) error {
				if strings.Contains(query, text) {
					return errors.New("column does not exist")
				}
				return nil
			}
			wantStartupFailure(t, run(t, a, buf), "schema", statement, "column does not exist")
		})
	}
}

func TestRun_TakenPortFailsStartup(t *testing.T) {
	held, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("hold a port: %v", err)
	}
	defer func() { _ = held.Close() }()

	cfg := configtest.Config(t)
	cfg.Server.Port = new(held.Addr().(*net.TCPAddr).Port)

	r := start(t, cfg)
	if code := r.exit(t); code != 1 {
		t.Errorf("Run = %d, want 1", code)
	}

	out := r.log.String()
	failure := regexp.MustCompile(`msg="service failed" error="[^"]*startup:[^"]*server`)
	if !failure.MatchString(out) {
		t.Errorf("log = %q, want a startup error naming server", out)
	}
	if strings.Contains(out, "server ready") {
		t.Errorf("log = %q, want no ready record", out)
	}
}

func TestRun_ShutdownBoundedByTimeout(t *testing.T) {
	cfg := configtest.Config(t)
	cfg.ShutdownTimeout = libconfig.Duration(200 * time.Millisecond)

	r := start(t, cfg)
	addr := waitForReady(t, r.log)

	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("dial %s: %v", addr, err)
	}
	defer func() { _ = conn.Close() }()
	if err := conn.SetDeadline(time.Now().Add(failsafe)); err != nil {
		t.Fatalf("bound the connection: %v", err)
	}
	bodyWithheld := "POST /api/units HTTP/1.1\r\nHost: stall\r\n" + caller.Header + ": " + subject +
		"\r\nContent-Type: application/json\r\nContent-Length: 2\r\nExpect: 100-continue\r\n\r\n"
	if _, err := io.WriteString(conn, bodyWithheld); err != nil {
		t.Fatalf("write the request: %v", err)
	}
	const handlerIsReading = "HTTP/1.1 100 Continue"
	if line, err := bufio.NewReader(conn).ReadString('\n'); err != nil || strings.TrimSpace(line) != handlerIsReading {
		t.Fatalf("reply = %q, %v, want %q", line, err, handlerIsReading)
	}

	r.cancel()
	if code := r.exit(t); code != 1 {
		t.Errorf("Run = %d, want 1 when the drain outlives the timeout; log: %q", code, r.log.String())
	}
}

func TestRun_TwicePanics(t *testing.T) {
	a := app.New(configtest.Config(t), io.Discard)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if code := a.Run(ctx, io.Discard); code != 0 {
		t.Fatalf("first Run = %d, want 0", code)
	}

	built := 0
	a.Graph().Observe(func(graph.Ref) { built++ })
	defer func() {
		if recover() == nil {
			t.Error("a second Run did not panic")
		}
		if built != 0 {
			t.Errorf("the second Run built %d nodes before panicking, want none", built)
		}
	}()
	_ = a.Run(ctx, io.Discard)
}
