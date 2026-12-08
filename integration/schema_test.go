//go:build integration

package integration_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/standards-lab/go-web-sdk"
	"github.com/standards-lab/go-web-sdk/webtest"
	"github.com/standards-lab/sqlate/postgres/pgtest"

	"github.com/JaimeStill/spike-access-model/data"
	"github.com/JaimeStill/spike-access-model/integration"
)

func TestSchema_EmptyDatabaseMigratesBeforeReady(t *testing.T) {
	db := integration.Database(t)
	s := integration.Start(t, integration.Options{Database: db})

	ready := webtest.Decode[readiness](t, s.Client().Get(t, web.ReadyPath), http.StatusOK)
	want := []check{{Name: "lifecycle", Ready: true}, {Name: "database", Ready: true}, {Name: "schema", Ready: true}}
	if !slices.Equal(ready.Checks, want) {
		t.Errorf("readiness checks = %+v, want %+v", ready.Checks, want)
	}
	_ = s.Client().Get(t, "/admin/database", asCaller).Problem(t, http.StatusNotFound)

	var applied int
	if err := db.Pool.QueryRow("SELECT count(*) FROM schema_version WHERE NOT dirty").Scan(&applied); err != nil {
		t.Fatalf("read the history: %v", err)
	}
	if applied != len(data.Migrations().Migrations) {
		t.Errorf("applied migrations = %d, want every one", applied)
	}
}

func TestSchema_DriftedTableStopsTheStart(t *testing.T) {
	for name, tc := range map[string]struct{ drift, names string }{
		"a column gone":          {"ALTER TABLE unit DROP COLUMN name CASCADE", "create"},
		"a column of other type": {"ALTER TABLE unit ALTER COLUMN version TYPE text", "unit_view"},
	} {
		t.Run(name, func(t *testing.T) {
			db := pgtest.Migrated(t, integration.DSNEnv, integration.DatabasePrefix, data.Migrations())
			if _, err := db.Pool.Exec(tc.drift); err != nil {
				t.Fatalf("drift the schema: %v", err)
			}
			r := integration.Run(t, integration.Options{Database: db})
			if r.Code != 1 {
				t.Errorf("exit = %d, want 1", r.Code)
			}
			for _, want := range []string{"service failed", "startup: schema", tc.names} {
				if !strings.Contains(r.Stdout, want) {
					t.Errorf("stdout = %q, want it to name %q", r.Stdout, want)
				}
			}
			if strings.Contains(r.Stdout, "server ready") {
				t.Errorf("stdout = %q, want no ready record", r.Stdout)
			}
		})
	}
}

func TestSchema_UnitTakesAnIDSuppliedAtInsert(t *testing.T) {
	db := pgtest.Migrated(t, integration.DSNEnv, integration.DatabasePrefix, data.Migrations())
	var id string
	if err := db.Pool.QueryRow("INSERT INTO unit (id, name) VALUES ($1, 'Acme') RETURNING id", unknownID).Scan(&id); err != nil {
		t.Fatalf("insert a unit with its ID: %v", err)
	}
	if id != unknownID {
		t.Errorf("id = %s, want the supplied %s", id, unknownID)
	}
}
