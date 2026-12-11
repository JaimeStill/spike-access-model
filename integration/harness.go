package integration

import (
	"net"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/standards-lab/go-core/process/processtest"
	"github.com/standards-lab/go-web-sdk/webtest"
	"github.com/standards-lab/sqlate/postgres/pgtest"
)

const (
	// DSNEnv names the environment variable that holds the admin DSN of the
	// PostgreSQL server the suite makes its databases on. The integration
	// task sets it.
	DSNEnv = "ACCESS_INTEGRATION_DSN"

	// DatabasePrefix begins the name of every database the suite makes.
	DatabasePrefix = "access"

	// NATSEnv names the environment variable that holds the URL of the NATS
	// server every service the suite runs connects to. The integration task
	// sets it.
	NATSEnv = "ACCESS_INTEGRATION_NATS"
)

// Main is the suite's TestMain: it builds cmd/server once, with the race
// detector so the service runs under it too, runs the tests, and removes
// the build.
func Main(m *testing.M) {
	processtest.Main(m, "./cmd/server")
}

// Database makes an empty throwaway database on the server [DSNEnv] names,
// dropped when the test ends, for a test that shares one among processes or
// reads beneath the API.
func Database(t testing.TB) *pgtest.Database {
	t.Helper()
	return pgtest.Create(t, DSNEnv, DatabasePrefix)
}

// Options shapes one service process. The zero value runs the service on
// the base configuration file and the harness's own variables alone,
// against a throwaway database of its own.
type Options struct {
	// Database is the database the service connects to; nil makes a new one.
	Database *pgtest.Database
	// Env appends further KEY=VALUE overrides, applied last.
	Env []string
}

// Service is one running service process: its address, its captured
// output, and its exit.
type Service struct {
	*processtest.Process
	url    string
	client *webtest.Client
}

// Start runs the service with opts and returns once it is live: Launch
// then Ready.
func Start(t testing.TB, opts Options) *Service {
	t.Helper()
	return Launch(t, opts).Ready(t)
}

// Launch runs the service with opts on a reserved loopback port and returns
// without waiting, so a test can start several processes at once; Ready
// waits for one.
func Launch(t testing.TB, opts Options) *Service {
	t.Helper()
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(processtest.FreePort(t)))
	base := "http://" + addr
	s := &Service{url: base, client: webtest.NewClient(base)}
	s.Process = processtest.Launch(t, environment(t, opts, addr)...)
	return s
}

// Ready waits until the service's liveness probe answers, failing the test
// with the captured output if the process exits or the failsafe elapses
// first. The server is alone in the top layer of the service's graph, so a
// live probe means every node beneath it started.
func (s *Service) Ready(t testing.TB) *Service {
	t.Helper()
	s.Await(t, "liveness", func() bool { return webtest.Live(s.URL()) })
	return s
}

// Run runs the service once with opts on a reserved loopback port, waits
// for it to exit, and returns its stdout, stderr, and exit code apart: the
// shape of a case whose service is expected to exit on its own.
func Run(t testing.TB, opts Options) processtest.Result {
	t.Helper()
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(processtest.FreePort(t)))
	return processtest.Run(t, processtest.Cmd{Env: environment(t, opts, addr)})
}

func environment(t testing.TB, opts Options, addr string) []string {
	t.Helper()
	db := opts.Database
	if db == nil {
		db = Database(t)
	}
	host, port, _ := net.SplitHostPort(addr)
	nats := os.Getenv(NATSEnv)
	if nats == "" {
		t.Fatalf("%s is not set: run the suite through mise run integration", NATSEnv)
	}
	env := []string{
		"APP_ENV=",
		"APP_ADMIN_SEED=",
		"APP_ACCESS_FORM=",
		"APP_LOG_LEVEL=debug",
		"APP_LOG_FORMAT=text",
		"APP_SERVER_HOST=" + host,
		"APP_SERVER_PORT=" + port,
		"APP_NATS_URL=" + nats,
	}
	return slices.Concat(env, databaseEnvironment(t, db.DSN), opts.Env)
}

func databaseEnvironment(t testing.TB, databaseDSN string) []string {
	t.Helper()
	dsn, err := url.Parse(databaseDSN)
	if err != nil {
		t.Fatalf("parse the database's DSN: %v", err)
	}
	password, _ := dsn.User.Password()
	return []string{
		"APP_DATABASE_HOST=" + dsn.Hostname(),
		"APP_DATABASE_PORT=" + dsn.Port(),
		"APP_DATABASE_NAME=" + strings.TrimPrefix(dsn.Path, "/"),
		"APP_DATABASE_USER=" + dsn.User.Username(),
		"APP_DATABASE_PASSWORD=" + password,
	}
}

// URL is the service's base URL.
func (s *Service) URL() string { return s.url }

// Client returns the client bound to the service, one per process so its
// connection is reused across calls.
func (s *Service) Client() *webtest.Client { return s.client }
