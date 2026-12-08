package integration

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/standards-lab/go-core/process/processtest"
)

// Warden runs the warden that PATH finds first, once, with args, against the
// service, and returns its output and exit code. The integration task builds
// that warden from the same checkout. The run inherits no WARDEN_ variable,
// so it has a caller only when args name one. A nonzero code is a result,
// not a failure; a run still going after processtest.Failsafe is
// interrupted, then killed after as long again, and fails the test with its
// output and the service's.
func (s *Service) Warden(t testing.TB, args ...string) processtest.Result {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), processtest.Failsafe)
	defer cancel()
	cmd := exec.CommandContext(ctx, "warden", args...)
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = processtest.Failsafe
	inherited := slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, "WARDEN_") })
	gorace := strings.TrimSpace(os.Getenv("GORACE") + " atexit_sleep_ms=0")
	cmd.Env = append(inherited, "GORACE="+gorace, "WARDEN_BASE="+s.URL())
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr

	err := cmd.Run()
	var exit *exec.ExitError
	if ctx.Err() != nil || err != nil && !errors.As(err, &exit) {
		t.Fatalf("warden %q: %v\nstdout: %s\nstderr: %s\nservice:\n%s", args, errors.Join(ctx.Err(), err), &stdout, &stderr, s.Output())
	}
	res := processtest.Result{Stdout: stdout.String(), Stderr: stderr.String(), Code: cmd.ProcessState.ExitCode()}
	t.Logf("warden %q: exit %d\nstdout: %s\nstderr: %s", args, res.Code, res.Stdout, res.Stderr)
	return res
}
