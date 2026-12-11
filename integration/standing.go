package integration

import (
	"bytes"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/standards-lab/go-core/process/processtest"
	"github.com/standards-lab/go-web-sdk/webtest"
	"github.com/standards-lab/sqlate/postgres/pgtest"
)

const (
	// StandingEnv names the environment variable that holds the DSN of the
	// PostgreSQL server whose standing databases the standing suite reads.
	// The standing task sets it.
	StandingEnv = "ACCESS_STANDING_DSN"

	// PageTimeout bounds one request to a [Server], at the service's write
	// timeout and at the client.
	PageTimeout = 10 * time.Minute
)

// Loaded reaches the database called name, which a load left on the server
// [StandingEnv] names. It creates and drops nothing.
func Loaded(t testing.TB, name string) *pgtest.Database {
	t.Helper()
	server := os.Getenv(StandingEnv)
	if server == "" {
		t.Fatalf("%s is not set: run the suite through mise run integration:standing", StandingEnv)
	}
	dsn, err := url.Parse(server)
	if err != nil {
		t.Fatalf("parse %s: %v", StandingEnv, err)
	}
	dsn.Path = "/" + name
	return &pgtest.Database{Pool: openIdle(t, dsn.String()), DSN: dsn.String()}
}

// Server is one service process built without the race detector, whose
// requests may each take [PageTimeout]. They share one connection, as a
// [webtest.Client]'s do.
type Server struct {
	cmd    *exec.Cmd
	output bytes.Buffer
	exited chan struct{}
	url    string
	client *http.Client
}

// Serve starts the server command that PATH finds first, with opts, on a
// reserved loopback port, and returns once it is live. The standing task
// builds the command from the same checkout. When the test ends, the server
// is interrupted, and an exit other than 0 fails the test. A failed test
// logs the server's output.
func Serve(t testing.TB, opts Options) *Server {
	t.Helper()
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(processtest.FreePort(t)))
	s := &Server{
		cmd:    exec.Command("server"),
		exited: make(chan struct{}),
		url:    "http://" + addr,
		client: &http.Client{Timeout: PageTimeout, Transport: oneConnection()},
	}
	s.cmd.Dir = ".."
	s.cmd.Env = append(os.Environ(), environment(t, opts, addr)...)
	s.cmd.Env = append(s.cmd.Env, "APP_SERVER_WRITE_TIMEOUT="+PageTimeout.String())
	s.cmd.Stdout, s.cmd.Stderr = &s.output, &s.output
	if err := s.cmd.Start(); err != nil {
		t.Fatalf("start the server: %v", err)
	}
	go func() {
		defer close(s.exited)
		_ = s.cmd.Wait()
	}()
	t.Cleanup(func() { s.stop(t) })
	processtest.WaitFor(t, "the server to be live or to exit", func() bool { return s.hasExited() || webtest.Live(s.url) })
	if s.hasExited() {
		t.Fatal("the server exited before it was live")
	}
	return s
}

func oneConnection() *http.Transport {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxConnsPerHost = 1
	transport.MaxIdleConnsPerHost = 1
	return transport
}

func (s *Server) hasExited() bool {
	select {
	case <-s.exited:
		return true
	default:
		return false
	}
}

func (s *Server) stop(t testing.TB) {
	t.Helper()
	s.client.CloseIdleConnections()
	_ = s.cmd.Process.Signal(syscall.SIGINT)
	select {
	case <-s.exited:
	case <-time.After(processtest.Failsafe):
		_ = s.cmd.Process.Kill()
		<-s.exited
	}
	if code := s.cmd.ProcessState.ExitCode(); code != 0 {
		t.Errorf("the server exited with %d, want 0", code)
	}
	if t.Failed() {
		t.Logf("the server's output:\n%s", &s.output)
	}
}

// Get is [webtest.Client.Get] under [PageTimeout].
func (s *Server) Get(t testing.TB, path string, headers ...webtest.Header) *webtest.Response {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, s.url+path, nil)
	if err != nil {
		t.Fatalf("build the request: %v", err)
	}
	for _, h := range headers {
		req.Header.Set(h.Name, h.Value)
	}
	res, err := s.client.Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("GET %s: read the body: %v", path, err)
	}
	return &webtest.Response{Status: res.StatusCode, Header: res.Header, Body: body}
}
