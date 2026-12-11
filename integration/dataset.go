package integration

import (
	"bytes"
	"database/sql"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/standards-lab/go-core/process/processtest"
	"github.com/standards-lab/sqlate/postgres/pgtest"
)

const loadFailsafe = 4 * processtest.Failsafe

// Standing reaches the database called name on the server [DSNEnv] names,
// whether or not it exists yet. Its pool keeps no idle session, so it never
// makes the database look in use between queries. The database, and the one a
// load of it works in, are dropped when the test ends.
func Standing(t testing.TB, name string) *pgtest.Database {
	t.Helper()
	server := serverDSN(t)
	dsn, err := url.Parse(server)
	if err != nil {
		t.Fatalf("parse %s: %v", DSNEnv, err)
	}
	dsn.Path = "/" + name
	db := &pgtest.Database{Pool: openIdle(t, dsn.String()), DSN: dsn.String()}
	admin := openIdle(t, server)
	t.Cleanup(func() {
		for _, name := range []string{name, name + "_loading"} {
			if _, err := admin.Exec("DROP DATABASE IF EXISTS " + name + " WITH (FORCE)"); err != nil {
				t.Errorf("drop %s: %v", name, err)
			}
		}
	})
	return db
}

func openIdle(t testing.TB, dsn string) *sql.DB {
	t.Helper()
	pool, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open %s: %v", dsn, err)
	}
	pool.SetMaxIdleConns(0)
	t.Cleanup(func() { _ = pool.Close() })
	return pool
}

func serverDSN(t testing.TB) string {
	t.Helper()
	dsn := os.Getenv(DSNEnv)
	if dsn == "" {
		t.Fatalf("%s is not set: run the suite through mise run integration", DSNEnv)
	}
	return dsn
}

// DatasetRun is one running dataset command.
type DatasetRun struct {
	cmd            *exec.Cmd
	stdout, stderr bytes.Buffer
	exited         chan struct{}
}

// StartDataset starts the dataset command that PATH finds first, with args,
// on the server [DSNEnv] names and the base configuration file, and returns
// without waiting. env appends KEY=VALUE overrides. The integration task
// builds the command from the same checkout. A run still going when the test
// ends is killed.
func StartDataset(t testing.TB, env []string, args ...string) *DatasetRun {
	t.Helper()
	r := &DatasetRun{cmd: exec.Command("dataset", args...), exited: make(chan struct{})}
	r.cmd.Dir = ".."
	gorace := strings.TrimSpace(os.Getenv("GORACE") + " atexit_sleep_ms=0")
	r.cmd.Env = append(os.Environ(), "GORACE="+gorace, "APP_ENV=")
	r.cmd.Env = append(r.cmd.Env, databaseEnvironment(t, serverDSN(t))...)
	r.cmd.Env = append(r.cmd.Env, env...)
	r.cmd.Stdout, r.cmd.Stderr = &r.stdout, &r.stderr
	if err := r.cmd.Start(); err != nil {
		t.Fatalf("dataset %q: %v", args, err)
	}
	go func() {
		defer close(r.exited)
		_ = r.cmd.Wait()
	}()
	t.Cleanup(r.Kill)
	return r
}

// LoadDataset is [StartDataset], then [DatasetRun.Wait].
func LoadDataset(t testing.TB, env []string, args ...string) processtest.Result {
	t.Helper()
	return StartDataset(t, env, args...).Wait(t)
}

// Kill ends the run as SIGKILL does, with no chance to clean up, and returns
// once it is gone.
func (r *DatasetRun) Kill() {
	_ = r.cmd.Process.Kill()
	<-r.exited
}

// Wait returns the run's output and exit code once it exits. A run that
// takes more than a minute is killed and fails the test.
func (r *DatasetRun) Wait(t testing.TB) processtest.Result {
	t.Helper()
	select {
	case <-r.exited:
	case <-time.After(loadFailsafe):
		r.Kill()
		t.Fatalf("%q did not exit within %s\nstdout: %s\nstderr: %s", r.cmd.Args, loadFailsafe, &r.stdout, &r.stderr)
	}
	res := processtest.Result{Stdout: r.stdout.String(), Stderr: r.stderr.String(), Code: r.cmd.ProcessState.ExitCode()}
	t.Logf("%q: exit %d\nstdout: %s\nstderr: %s", r.cmd.Args, res.Code, res.Stdout, res.Stderr)
	return res
}
