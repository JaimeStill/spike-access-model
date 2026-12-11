package app

import (
	"github.com/standards-lab/go-core/event"
	"github.com/standards-lab/go-core/graph"
	"github.com/standards-lab/go-core/reactor"
	"github.com/standards-lab/go-messaging"
	msgpg "github.com/standards-lab/go-messaging/postgres"
)

func defineReactors(g *graph.Graph, n *Nodes) {
	n.Reactors = g.Group("reactors")
	n.Runtime = g.Define("runtime", n.newRuntime)
	n.Relay = g.Define("relay", n.newRelay, graph.In(n.Reactors), graph.After(n.Schema))
}

func (n *Nodes) newRuntime(s *graph.Scope) (*messaging.Runtime, error) {
	cfg := s.Use(n.Config)
	return messaging.Setup{
		Config: cfg.Messaging, Broker: s.Use(n.Broker), Outbox: msgpg.Outbox(), Inbox: msgpg.Inbox(),
		Shutdown: cfg.ShutdownTimeout.Duration(), Logger: s.Use(n.Logger),
	}.Build()
}

func (n *Nodes) newRelay(s *graph.Scope) (*reactor.Reactor[event.Event], error) {
	return s.Use(n.Runtime).Relay(s.Use(n.SQL).DB), nil
}
