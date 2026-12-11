package app

import (
	"net/http"
	"uuid"

	"github.com/standards-lab/go-core/graph"
	"github.com/standards-lab/go-web-sdk"

	"github.com/JaimeStill/spike-access-model/caller"
	"github.com/JaimeStill/spike-access-model/domain/document"
	"github.com/JaimeStill/spike-access-model/domain/unit"
	"github.com/JaimeStill/spike-access-model/events"
	"github.com/JaimeStill/spike-access-model/internal/config"
	"github.com/JaimeStill/spike-access-model/sdk/access"
	"github.com/JaimeStill/spike-access-model/sdk/accessweb"
)

const (
	manageCapability = "spike.access.manage"
	shareCapability  = document.ShareCapability
	managementEvents = config.EventPrefix + ".access"
)

var shareableRoles = []string{"reader", "editor"}

func defineDomain(g *graph.Graph, n *Nodes) {
	n.Unit = g.Define("unit", n.newUnit)
	n.Document = g.Define("document", n.newDocument)
	n.Management = g.Define("management", n.newManagement)
}

func (n *Nodes) newUnit(s *graph.Scope) (*unit.Service, error) {
	return unit.New(s.Use(n.SQL), s.Use(n.Access), s.Use(n.Runtime).Recorder), nil
}

func (n *Nodes) newDocument(s *graph.Scope) (*document.Service, error) {
	return document.New(s.Use(n.SQL), s.Use(n.Access), s.Use(n.Runtime).Recorder, s.Use(n.Management), accessweb.DefineKinds(managementEvents)), nil
}

func (n *Nodes) newManagement(s *graph.Scope) (*access.Manager, error) {
	return access.NewManager(s.Use(n.Access), manageCapability, shareCapability, shareableRoles), nil
}

func callerID(r *http.Request) (uuid.UUID, error) {
	subject, err := caller.From(r.Context())
	return subject.ID, err
}

func mountAPI(s *graph.Scope, n *Nodes) *web.Group {
	logger := s.Use(n.Logger)
	requireCaller := caller.Require(logger)
	api := web.NewGroup("/api")
	api.Use(requireCaller)
	api.SetNotFound(requireCaller(miss(http.StatusNotFound)))
	api.SetMethodNotAllowed(requireCaller(miss(http.StatusMethodNotAllowed)))

	reads := s.Use(n.Config).Reads.Limits()
	reads.Cursor = true
	api.Mount(unit.Routes(s.Use(n.Unit), reads, logger))
	api.Mount(document.Routes(s.Use(n.Document), reads, logger))
	management := accessweb.Routes{
		Manager:  s.Use(n.Management),
		Database: s.Use(n.SQL),
		Caller:   callerID,
		Limits:   reads,
		Logger:   logger,
		Recorder: s.Use(n.Runtime).Recorder,
		Prefix:   managementEvents,
	}
	for _, g := range management.Groups() {
		api.Mount(g)
	}
	cfg := s.Use(n.Config)
	api.Mount(events.Routes{
		Stream:    s.Use(n.Broker),
		Prefix:    cfg.NATS.Prefix,
		Authority: s.Use(n.Management),
		Database:  s.Use(n.SQL),
		Caller:    callerID,
		Events:    cfg.Server.EventStream(web.EventStreamOptions{}),
		Logger:    logger,
	}.Group())
	return api
}

func miss(status int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = web.Problem{Status: status}.WriteFor(w, r)
	})
}
