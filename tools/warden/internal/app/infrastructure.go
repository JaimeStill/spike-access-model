package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/url"
	"os"
	"uuid"

	"github.com/standards-lab/go-cli-sdk"
	"github.com/standards-lab/go-core/config"
	"github.com/standards-lab/go-core/graph"
	"github.com/standards-lab/go-core/lifecycle"

	"github.com/JaimeStill/spike-access-model/tools/warden/api"
)

const envPrefix = "WARDEN"

const defaultBase = "http://127.0.0.1:8085"

func defineInfrastructure(g *graph.Graph, n *Nodes, flags *rootFlags) {
	n.LifecycleConfig = g.Define("lifecycle config", newLifecycleConfig)
	n.Base = g.Define("base", flags.base.resolve)
	n.As = g.Define("as", flags.as.resolve)
	n.Client = g.Define("client", n.newClient)
}

func newLifecycleConfig(*graph.Scope) (lifecycle.Config, error) {
	var cfg lifecycle.Config
	err := cfg.Finalize(envPrefix)
	return cfg, err
}

func (n *Nodes) newClient(s *graph.Scope) (*api.Client, error) {
	return api.New(s.Use(n.Base), s.Use(n.As)), nil
}

func parseBase(text string) (*url.URL, error) {
	base, err := url.Parse(text)
	if err != nil {
		return nil, err
	}
	if base.Scheme != "http" && base.Scheme != "https" || base.Hostname() == "" || base.RawQuery != "" || base.Fragment != "" {
		return nil, fmt.Errorf("%q is not an http or https address like %s", text, defaultBase)
	}
	return base, nil
}

func parseCaller(text string) (uuid.UUID, error) {
	if text == "" {
		return uuid.UUID{}, errors.New("the service needs a caller; give one UUID")
	}
	id, err := uuid.Parse(text)
	if err != nil {
		return uuid.UUID{}, fmt.Errorf("%q is not a UUID", text)
	}
	return id, nil
}

type rootFlags struct {
	base setting[*url.URL]
	as   setting[uuid.UUID]
}

func bindRootFlags(fs *flag.FlagSet) *rootFlags {
	f := &rootFlags{
		base: setting[*url.URL]{name: "base", fallback: defaultBase, parse: parseBase},
		as:   setting[uuid.UUID]{name: "as", parse: parseCaller},
	}
	f.base.bind(fs, "the service's `address`")
	f.as.bind(fs, "the caller's `uuid`, which every request needs")
	return f
}

func (f *rootFlags) check(_ context.Context, inv *cli.Invocation) error {
	if err := f.base.check(inv); err != nil {
		return err
	}
	return f.as.check(inv)
}

type setting[T any] struct {
	name     string
	fallback string
	parse    func(string) (T, error)
	text     string
	given    *T
}

func (s *setting[T]) variable() string { return config.EnvName(envPrefix, s.name) }

func (s *setting[T]) bind(fs *flag.FlagSet, usage string) {
	fs.StringVar(&s.text, s.name, s.fallback, usage+" (env "+s.variable()+")")
}

func (s *setting[T]) check(inv *cli.Invocation) error {
	s.given = nil
	if !inv.Changed(s.name) {
		return nil
	}
	v, err := s.parse(s.text)
	if err != nil {
		return cli.Usagef("--%s: %w", s.name, err)
	}
	s.given = &v
	return nil
}

func (s *setting[T]) resolve(*graph.Scope) (T, error) {
	if s.given != nil {
		return *s.given, nil
	}
	text := os.Getenv(s.variable())
	if text == "" {
		text = s.fallback
	}
	v, err := s.parse(text)
	if err != nil {
		return v, fmt.Errorf("--%s or %s: %w", s.name, s.variable(), err)
	}
	return v, nil
}
