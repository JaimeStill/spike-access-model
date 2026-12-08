package app_test

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/standards-lab/go-cli-sdk"
	"github.com/standards-lab/go-core/lifecycle"
	"github.com/standards-lab/go-core/process"

	"github.com/JaimeStill/spike-access-model/tools/warden/internal/app"
	"github.com/JaimeStill/spike-access-model/tools/warden/internal/apptest"
)

var shutdownTimeout = lifecycle.NewEnv("WARDEN").ShutdownTimeout

const unreadableDuration = "not-a-duration"

func newApp(t *testing.T) (a *app.App, stdout, stderr *bytes.Buffer, built *[]string) {
	t.Helper()
	stdout, stderr = new(bytes.Buffer), new(bytes.Buffer)
	a = app.New(cli.Streams{Stdin: strings.NewReader(""), Stdout: stdout, Stderr: stderr})
	return a, stdout, stderr, apptest.Builds(a)
}

func TestRun_RootHelp(t *testing.T) {
	for _, args := range [][]string{nil, {"-h"}, {"--help"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			t.Setenv(shutdownTimeout, unreadableDuration)
			a, stdout, stderr, built := newApp(t)

			code := a.Run(context.Background(), args)

			if code != process.ExitUsage {
				t.Errorf("code = %d, want %d; stderr = %q", code, process.ExitUsage, stderr)
			}
			if !strings.Contains(stdout.String(), "version") {
				t.Errorf("stdout = %q, want the root help listing version", stdout)
			}
			if stderr.Len() != 0 {
				t.Errorf("stderr = %q, want empty", stderr)
			}
			if len(*built) != 0 {
				t.Errorf("nodes built = %q, want none", *built)
			}
		})
	}
}

func TestRun_UnknownCommand(t *testing.T) {
	t.Setenv(shutdownTimeout, unreadableDuration)
	a, stdout, stderr, built := newApp(t)

	code := a.Run(context.Background(), []string{"bogus"})

	if code != process.ExitUsage {
		t.Errorf("code = %d, want %d", code, process.ExitUsage)
	}
	if want := `warden: unknown command "bogus"`; !strings.HasPrefix(stderr.String(), want) {
		t.Errorf("stderr = %q, want it to start with %q", stderr, want)
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if len(*built) != 0 {
		t.Errorf("nodes built = %q, want none", *built)
	}
}

func TestRun_Version(t *testing.T) {
	t.Setenv(shutdownTimeout, unreadableDuration)
	a, stdout, stderr, built := newApp(t)

	code := a.Run(context.Background(), []string{"version"})

	if code != process.ExitOK {
		t.Errorf("code = %d, want %d; stderr = %q", code, process.ExitOK, stderr)
	}
	if stdout.String() != "(devel)\n" {
		t.Errorf("stdout = %q, want %q", stdout, "(devel)\n")
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want empty", stderr)
	}
	if len(*built) != 0 {
		t.Errorf("nodes built = %q, want none", *built)
	}
}

func TestRun_InvalidShutdownTimeoutSendsNothing(t *testing.T) {
	t.Setenv(shutdownTimeout, unreadableDuration)
	s := serve(t, http.StatusOK, "application/json", `{}`)

	r := runAs(t, s, "unit", "list")

	if want := "warden unit list: lifecycle config: WARDEN_SHUTDOWN_TIMEOUT"; r.code != process.ExitFailure || !strings.HasPrefix(r.stderr, want) {
		t.Errorf("result = %+v, want code %d and stderr starting with %q", r, process.ExitFailure, want)
	}
	if len(s.requests) != 0 {
		t.Errorf("sent %+v, want nothing", s.requests)
	}
}
