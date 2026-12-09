package app

import (
	"log/slog"

	"github.com/standards-lab/go-core/graph"
	"github.com/standards-lab/go-core/lifecycle"
	"github.com/standards-lab/go-core/logging"
	"github.com/standards-lab/go-database"
	"github.com/standards-lab/go-database/postgres"
	"github.com/standards-lab/sqlate"
	pgdialect "github.com/standards-lab/sqlate/postgres"
	"github.com/standards-lab/sqlate/query"

	"github.com/JaimeStill/spike-access-model/data"
	"github.com/JaimeStill/spike-access-model/sdk/access"
)

func defineInfrastructure(g *graph.Graph, n *Nodes) {
	n.LifecycleConfig = g.Define("lifecycle config", n.newLifecycleConfig)
	n.Logger = g.Define("logger", n.newLogger)
	n.Database = g.Define("database", n.newDatabase)
	n.SQL = g.Define("sql", n.newSQL)
	n.Access = g.Define("access", n.newAccess)
}

func (n *Nodes) newLifecycleConfig(s *graph.Scope) (lifecycle.Config, error) {
	return s.Use(n.Config).Config, nil
}

func (n *Nodes) newLogger(s *graph.Scope) (*slog.Logger, error) {
	return logging.New(s.Use(n.Writer), s.Use(n.Config).Log), nil
}

func (n *Nodes) newDatabase(s *graph.Scope) (*database.DB, error) {
	return postgres.New(s.Use(n.Config).Database)
}

func (n *Nodes) newSQL(s *graph.Scope) (*data.Database, error) {
	session := sqlate.Wrap(s.Use(n.Database).Conn(), pgdialect.Dialect{})
	form := *s.Use(n.Config).Access.Form
	return data.New(session, query.MustCatalog(query.Patterns(), access.Patterns(form))), nil
}

func (n *Nodes) newAccess(s *graph.Scope) (*access.Store, error) {
	db := s.Use(n.SQL)
	store := access.New(db.Dialect(), *s.Use(n.Config).Access.Form)
	db.Register("access", store)
	return store, nil
}
