package app

import (
	"github.com/standards-lab/go-core/graph"
	"github.com/standards-lab/go-database/admin"
	"github.com/standards-lab/sqlate/migrate"

	"github.com/JaimeStill/spike-access-model/data"
	"github.com/JaimeStill/spike-access-model/sdk/access"
)

func defineAdmin(g *graph.Graph, n *Nodes) {
	n.Schema = g.Define("schema", n.newSchema)
}

func (n *Nodes) newSchema(s *graph.Scope) (*admin.Service, error) {
	sql := s.Use(n.SQL)
	logger := s.Use(n.Logger)
	migrator, err := migrate.New(sql.DB, []migrate.Set{access.Migrations(), data.Migrations()}, migrate.Options{Logger: logger})
	if err != nil {
		return nil, err
	}
	return admin.New(s.Use(n.Database), sql.DB, migrator, sql.Catalog, admin.Options{
		Seed:   *s.Use(n.Config).Admin.Seed,
		Seeder: data.NewSeeder(sql, s.Use(n.Access), s.Use(n.Unit).Seed(), s.Use(n.Document).Seed()),
		Logger: logger,
	}), nil
}
