package app_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"regexp"
	"slices"
	"testing"

	"github.com/standards-lab/go-core/graph"
	"github.com/standards-lab/go-core/graph/graphtest"
	"github.com/standards-lab/go-core/lifecycle"

	"github.com/JaimeStill/spike-access-model/internal/app"
	"github.com/JaimeStill/spike-access-model/internal/config/configtest"
)

func TestGraph_NodesNamedByTheirFields(t *testing.T) {
	a := app.New(configtest.Config(t), io.Discard)
	graphtest.CheckNames(t, a.Nodes())
}

func buildAsRun(t *testing.T, a *app.App) *graph.System {
	t.Helper()
	sys, err := a.Graph().Build(append(a.Roots(), a.Nodes().LifecycleConfig)...)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	return sys
}

func observeRun(t *testing.T, a *app.App) []graph.Ref {
	t.Helper()
	var ran []graph.Ref
	a.Graph().Observe(func(r graph.Ref) { ran = append(ran, r) })
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if code := a.Run(ctx, io.Discard); code != 0 {
		t.Fatalf("Run = %d, want 0", code)
	}
	return ran
}

func TestGraph_RootsBuildAsRun(t *testing.T) {
	a := app.New(configtest.Config(t), io.Discard)
	ran := observeRun(t, a)

	sys := buildAsRun(t, a)
	for _, r := range ran {
		if !sys.Has(r) {
			t.Errorf("Run built %s, the root set's Build did not", r.Name())
		}
	}
	for _, d := range sys.Dependencies() {
		if !slices.Contains(ran, d.Ref) {
			t.Errorf("the root set's Build built %s, Run did not", d.Name)
		}
	}
	if t.Failed() {
		t.Logf("layers:\n%s", sys)
	}
}

func TestGraph_ServerAloneInTopLayer(t *testing.T) {
	a := app.New(configtest.Config(t), io.Discard)
	server := a.Nodes().Server
	sys := buildAsRun(t, a)
	for _, d := range sys.Dependencies() {
		if d.Ref != server && sys.LayerOf(d.Ref) >= sys.LayerOf(server) {
			t.Errorf("%s is not below the server\nlayers:\n%s", d.Name, sys)
		}
	}
}

func TestGraph_ReadinessChecks(t *testing.T) {
	cfg := configtest.Config(t)
	sys := buildAsRun(t, app.New(cfg, io.Discard))

	var got []string
	for _, c := range lifecycle.New(sys, cfg.Config).Checks() {
		got = append(got, c.Name)
	}
	if want := []string{"database", "broker", "schema", "relay"}; !slices.Equal(got, want) {
		t.Errorf("checks = %v, want %v", got, want)
	}
}

func TestGraph_RelayAboveTheSchemaAndTheBroker(t *testing.T) {
	a := app.New(configtest.Config(t), io.Discard)
	n := a.Nodes()
	sys := buildAsRun(t, a)
	for _, lower := range []graph.Ref{n.Database, n.Broker, n.Schema} {
		if l, u := sys.LayerOf(lower), sys.LayerOf(n.Relay); l >= u {
			t.Errorf("%s in layer %d, the relay in layer %d; want %s below\nlayers:\n%s", lower.Name(), l, u, lower.Name(), sys)
		}
	}
	if d, b := sys.LayerOf(n.Database), sys.LayerOf(n.Broker); d != b {
		t.Errorf("the database in layer %d, the broker in layer %d; want the same layer\nlayers:\n%s", d, b, sys)
	}
}

func TestRun_BuildFailureExitsOne(t *testing.T) {
	var log, stderr syncBuffer
	a := app.New(configtest.Config(t), &log)
	a.Graph().Replace(a.Nodes().Logger, func(*graph.Scope) (*slog.Logger, error) {
		return nil, errors.New("unavailable")
	})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if code := a.Run(ctx, &stderr); code != 1 {
		t.Errorf("Run = %d, want 1", code)
	}
	failure := regexp.MustCompile(`^service failed: .*\blogger\b.*unavailable`)
	if got := stderr.String(); !failure.MatchString(got) {
		t.Errorf("stderr = %q, want a service failure naming the logger node and its error", got)
	}
	if got := log.String(); got != "" {
		t.Errorf("log = %q, want nothing logged", got)
	}
}
