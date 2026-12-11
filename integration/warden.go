package integration

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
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
	cmd := s.warden(ctx, args)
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

// Follow runs warden events with args against the service, as [Service.Warden]
// runs warden, and hands each line it prints to seen, in order, until seen
// returns true; then it interrupts the run and returns every line it read,
// the last the one seen accepted. A run that ends before seen accepts a line,
// or still follows after processtest.Failsafe, fails the test with its
// output and the service's.
func (s *Service) Follow(t testing.TB, seen func(line string) bool, args ...string) []string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), processtest.Failsafe)
	defer cancel()
	args = append([]string{"events"}, args...)
	cmd := s.warden(ctx, args)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("warden %q: %v", args, err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("warden %q: %v", args, err)
	}

	var lines []string
	accepted := false
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(nil, 1<<20)
	for !accepted && scanner.Scan() {
		lines = append(lines, scanner.Text())
		accepted = seen(scanner.Text())
	}
	_ = cmd.Process.Signal(os.Interrupt)
	_, _ = io.Copy(io.Discard, stdout)
	waited := cmd.Wait()
	output := strings.Join(lines, "\n")
	if !accepted {
		t.Fatalf("warden %q ended before the line it waited for: %v\nstdout: %s\nstderr: %s\nservice:\n%s", args, errors.Join(ctx.Err(), scanner.Err(), waited), output, &stderr, s.Output())
	}
	t.Logf("warden %q: read %d lines\nstdout: %s\nstderr: %s", args, len(lines), output, &stderr)
	return lines
}

func (s *Service) warden(ctx context.Context, args []string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "warden", args...)
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = processtest.Failsafe
	inherited := slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, "WARDEN_") })
	gorace := strings.TrimSpace(os.Getenv("GORACE") + " atexit_sleep_ms=0")
	cmd.Env = append(inherited, "GORACE="+gorace, "WARDEN_BASE="+s.URL())
	return cmd
}
