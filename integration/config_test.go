//go:build integration

package integration_test

import (
	"strings"
	"testing"

	"github.com/JaimeStill/spike-access-model/integration"
)

func TestConfig_InvalidValueExitsNonzero(t *testing.T) {
	r := integration.Run(t, integration.Options{Env: []string{"APP_SHUTDOWN_TIMEOUT=soon"}})
	if r.Code == 0 {
		t.Errorf("exit = 0, want nonzero")
	}
	if !strings.HasPrefix(r.Stderr, "config load failed: ") {
		t.Errorf("stderr = %q, want a \"config load failed\" report", r.Stderr)
	}
	if r.Stdout != "" {
		t.Errorf("stdout = %q, want nothing: no app was built", r.Stdout)
	}
}

func TestConfig_NonLoopbackHostRefusesToStart(t *testing.T) {
	for _, host := range []string{"0.0.0.0", "localhost"} {
		t.Run(host, func(t *testing.T) {
			r := integration.Run(t, integration.Options{Env: []string{"APP_SERVER_HOST=" + host}})
			if r.Code == 0 {
				t.Errorf("exit = 0, want nonzero")
			}
			if !strings.HasPrefix(r.Stderr, "config load failed: ") || !strings.Contains(r.Stderr, "literal loopback IP address") {
				t.Errorf("stderr = %q, want a \"config load failed\" report naming the loopback rule", r.Stderr)
			}
			if r.Stdout != "" {
				t.Errorf("stdout = %q, want nothing: no app was built", r.Stdout)
			}
		})
	}
}

func TestConfig_AnUnknownAccessFormRefusesToStart(t *testing.T) {
	r := integration.Run(t, integration.Options{Env: []string{"APP_ACCESS_FORM=graph"}})
	if r.Code == 0 {
		t.Errorf("exit = 0, want nonzero")
	}
	if want := `access: form must be "recursive" or "closure", got "graph"`; !strings.HasPrefix(r.Stderr, "config load failed: ") || !strings.Contains(r.Stderr, want) {
		t.Errorf("stderr = %q, want a \"config load failed\" report naming %s", r.Stderr, want)
	}
	if r.Stdout != "" {
		t.Errorf("stdout = %q, want nothing: no app was built", r.Stdout)
	}
}
