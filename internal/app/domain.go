package app

import (
	"net/http"

	"github.com/standards-lab/go-core/graph"
	"github.com/standards-lab/go-web-sdk"

	"github.com/JaimeStill/spike-access-model/caller"
	"github.com/JaimeStill/spike-access-model/domain/document"
	"github.com/JaimeStill/spike-access-model/domain/unit"
)

func defineDomain(g *graph.Graph, n *Nodes) {
	n.Unit = g.Define("unit", n.newUnit)
	n.Document = g.Define("document", n.newDocument)
}

func (n *Nodes) newUnit(s *graph.Scope) (*unit.Service, error) {
	return unit.New(s.Use(n.SQL), s.Use(n.Access)), nil
}

func (n *Nodes) newDocument(s *graph.Scope) (*document.Service, error) {
	return document.New(s.Use(n.SQL), s.Use(n.Access)), nil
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
	return api
}

func miss(status int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = web.Problem{Status: status}.WriteFor(w, r)
	})
}
