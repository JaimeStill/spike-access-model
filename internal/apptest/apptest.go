package apptest

import (
	"database/sql/driver"
	"testing"

	"github.com/standards-lab/go-core/graph"
	"github.com/standards-lab/go-database"
	"github.com/standards-lab/sqlate/sqltest"

	"github.com/JaimeStill/spike-access-model/data"
	"github.com/JaimeStill/spike-access-model/internal/app"
)

// ScriptDatabase replaces a's database node with a pool over the scripted
// driver, which answers the service's calls with responses in order, and
// returns the driver's Recorder. Everything above the pool is the service's
// own. It is a Replace, so it panics once a has run a Build.
func ScriptDatabase(t testing.TB, a *app.App, responses ...sqltest.Response) *sqltest.Recorder {
	t.Helper()
	pool, rec := sqltest.Open(t, responses...)
	n := a.Nodes()
	a.Graph().Replace(n.Database, func(s *graph.Scope) (*database.DB, error) {
		return database.New(pool, s.Use(n.Config).Database), nil
	})
	return rec
}

// SchemaCurrent returns the responses the schema node reads when it starts
// on a database that already holds every migration.
func SchemaCurrent() []sqltest.Response {
	history := sqltest.Response{Columns: []string{"version", "name", "dirty"}}
	for _, m := range data.Migrations().Migrations {
		history.Rows = append(history.Rows, []driver.Value{int64(m.Version), m.Name, false})
	}
	historyExists := sqltest.Response{Columns: []string{"count"}, Rows: [][]driver.Value{{int64(1)}}}
	return []sqltest.Response{historyExists, history}
}
