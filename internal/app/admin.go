package app

import (
	"context"
	"fmt"

	"github.com/standards-lab/go-core/graph"
	"github.com/standards-lab/go-database/admin"
	msgpg "github.com/standards-lab/go-messaging/postgres"
	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/migrate"

	"github.com/JaimeStill/spike-access-model/data"
	"github.com/JaimeStill/spike-access-model/sdk/access"
	"github.com/JaimeStill/spike-access-model/sdk/accessweb"
)

func defineAdmin(g *graph.Graph, n *Nodes) {
	n.Schema = g.Define("schema", n.newSchema)
}

func (n *Nodes) newSchema(s *graph.Scope) (*admin.Service, error) {
	sql := s.Use(n.SQL)
	logger := s.Use(n.Logger)
	messagingSet, err := msgpg.Migrations()
	if err != nil {
		return nil, fmt.Errorf("messaging migrations: %w", err)
	}
	sets := []migrate.Set{messagingSet, access.Migrations(), data.Migrations()}
	migrator, err := migrate.New(sql.DB, sets, migrate.Options{Logger: logger})
	if err != nil {
		return nil, err
	}
	sql.Register("messaging", verifier(msgpg.Verify))
	return admin.New(s.Use(n.Database), sql.DB, migrator, sql.Catalog, admin.Options{
		Seed: *s.Use(n.Config).Admin.Seed,
		Seeder: data.NewSeeder(sql, s.Use(n.Access), s.Use(n.Runtime).Recorder, accessweb.DefineKinds(managementEvents),
			s.Use(n.Unit).Seed(), s.Use(n.Document).Seed(), s.Use(n.Document).LabelSeed()),
		Logger:  logger,
		OnReset: data.OnReset(sql.DB, s.Use(n.Runtime).Recorder),
	}), nil
}

type verifier func(ctx context.Context, sess sqlate.Session) error

func (v verifier) Verify(ctx context.Context, sess sqlate.Session) error { return v(ctx, sess) }
