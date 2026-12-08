//go:build integration

package integration_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/standards-lab/go-web-sdk"
	"github.com/standards-lab/go-web-sdk/webtest"

	"github.com/JaimeStill/spike-access-model/integration"
)

type check struct {
	Name  string `json:"name"`
	Ready bool   `json:"ready"`
}

type readiness struct {
	Status string  `json:"status"`
	Checks []check `json:"checks"`
}

func TestLifecycle_BootProbeDrain(t *testing.T) {
	s := integration.Start(t, integration.Options{})
	c := s.Client()

	live := webtest.Decode[map[string]string](t, c.Get(t, web.HealthPath), http.StatusOK)
	if live["status"] != "ok" {
		t.Errorf("healthz = %v", live)
	}

	ready := webtest.Decode[readiness](t, c.Get(t, web.ReadyPath), http.StatusOK)
	if ready.Status != "ready" {
		t.Errorf("readyz status = %q", ready.Status)
	}
	found := false
	for _, ch := range ready.Checks {
		if ch.Name == "lifecycle" {
			found = ch.Ready
		}
	}
	if !found {
		t.Errorf("readyz checks = %+v, want the lifecycle check ready", ready.Checks)
	}

	if code := s.Stop(t); code != 0 {
		t.Fatalf("exit = %d, want 0:\n%s", code, s.Output())
	}
	if !strings.Contains(s.Output(), "server stopped") {
		t.Errorf("drain not logged:\n%s", s.Output())
	}
}

func TestLifecycle_TwoInstancesShareAnEmptyDatabase(t *testing.T) {
	db := integration.Database(t)
	a := integration.Launch(t, integration.Options{Database: db})
	b := integration.Launch(t, integration.Options{Database: db})
	a.Ready(t)
	b.Ready(t)
	if code := a.Stop(t); code != 0 {
		t.Errorf("a exit = %d:\n%s", code, a.Output())
	}
	if code := b.Stop(t); code != 0 {
		t.Errorf("b exit = %d:\n%s", code, b.Output())
	}
}

func TestLifecycle_LocalOverlayLoads(t *testing.T) {
	s := integration.Start(t, integration.Options{Env: []string{"APP_ENV=local"}})
	if code := s.Stop(t); code != 0 {
		t.Fatalf("exit = %d, want 0:\n%s", code, s.Output())
	}
}
