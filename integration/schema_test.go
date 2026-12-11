//go:build integration

package integration_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	msgpg "github.com/standards-lab/go-messaging/postgres"
	"github.com/standards-lab/go-web-sdk"
	"github.com/standards-lab/go-web-sdk/webtest"
	"github.com/standards-lab/sqlate/migrate"
	"github.com/standards-lab/sqlate/postgres/pgtest"

	"github.com/JaimeStill/spike-access-model/data"
	"github.com/JaimeStill/spike-access-model/integration"
	"github.com/JaimeStill/spike-access-model/sdk/access"
)

func TestSchema_EmptyDatabaseMigratesBeforeReady(t *testing.T) {
	db := integration.Database(t)
	s := startWithOperator(t, db)

	ready := webtest.Decode[readiness](t, s.Client().Get(t, web.ReadyPath), http.StatusOK)
	want := []check{
		{Name: "lifecycle", Ready: true}, {Name: "database", Ready: true}, {Name: "broker", Ready: true},
		{Name: "schema", Ready: true}, {Name: "relay", Ready: true},
	}
	if !slices.Equal(ready.Checks, want) {
		t.Errorf("readiness checks = %+v, want %+v", ready.Checks, want)
	}
	_ = s.Client().Get(t, "/admin/database", asCaller).Problem(t, http.StatusNotFound)

	wantEveryMigration(t, db)
}

func wantEveryMigration(t *testing.T, db *pgtest.Database) {
	t.Helper()
	messaging, err := msgpg.Migrations()
	if err != nil {
		t.Fatalf("the messaging migrations: %v", err)
	}
	for table, want := range map[string]int{
		msgpg.Table:          len(messaging.Migrations),
		access.Table:         len(access.Migrations().Migrations),
		migrate.DefaultTable: len(data.Migrations().Migrations),
	} {
		var applied int
		if err := db.Pool.QueryRow("SELECT count(*) FROM " + table + " WHERE NOT dirty").Scan(&applied); err != nil {
			t.Fatalf("read the history: %v", err)
		}
		if applied != want {
			t.Errorf("%s: applied migrations = %d, want every one of %d", table, applied, want)
		}
	}
}

func beforeResources(t *testing.T) *pgtest.Database {
	t.Helper()
	const unitAndDocument = 2
	before := data.Migrations()
	before.Migrations = before.Migrations[:unitAndDocument]
	return pgtest.Migrated(t, integration.DSNEnv, integration.DatabasePrefix, before)
}

func TestSchema_EmptyDatabaseFromBeforeResourcesUpgrades(t *testing.T) {
	db := beforeResources(t)
	c := startWithOperator(t, db).Client()
	wantEveryMigration(t, db)
	createDocument(t, c, createUnit(t, c, nil, "Acme"), "Plan")
}

func TestSchema_RowsFromBeforeResourcesStopEveryStart(t *testing.T) {
	const addUnit = "INSERT INTO unit (name) VALUES ('Acme')"
	for name, rows := range map[string][]string{
		"a unit":                {addUnit},
		"a unit and a document": {addUnit, "INSERT INTO document (unit_id, title) SELECT id, 'Plan' FROM unit"},
	} {
		t.Run(name, func(t *testing.T) {
			db := beforeResources(t)
			for _, row := range rows {
				if _, err := db.Pool.Exec(row); err != nil {
					t.Fatalf("%s: %v", row, err)
				}
			}
			for range 2 {
				r := integration.Run(t, integration.Options{Database: db})
				if r.Code != 1 {
					t.Errorf("exit = %d, want 1", r.Code)
				}
				for _, want := range []string{"service failed", "startup: schema: ", "mise run db:reset"} {
					if !strings.Contains(r.Stdout, want) {
						t.Errorf("stdout = %q, want it to name %q", r.Stdout, want)
					}
				}
				if strings.Contains(r.Stdout, "server ready") {
					t.Errorf("stdout = %q, want no ready record", r.Stdout)
				}
			}
		})
	}
}

func TestSchema_DriftedTableStopsTheStart(t *testing.T) {
	for name, tc := range map[string]struct{ drift, domain, statement string }{
		"a unit column gone":              {"ALTER TABLE unit DROP COLUMN name CASCADE", "unit", "create"},
		"a unit column of other type":     {"ALTER TABLE unit ALTER COLUMN version TYPE text", "unit", "unit_view"},
		"a document column gone":          {"ALTER TABLE document DROP COLUMN updated_at", "document", "rename"},
		"a document column of other type": {"ALTER TABLE document ALTER COLUMN version TYPE text", "document", "document_view"},
	} {
		t.Run(name, func(t *testing.T) {
			db := pgtest.Migrated(t, integration.DSNEnv, integration.DatabasePrefix, access.Migrations(), data.Migrations())
			if _, err := db.Pool.Exec(tc.drift); err != nil {
				t.Fatalf("drift the schema: %v", err)
			}
			r := integration.Run(t, integration.Options{Database: db})
			if r.Code != 1 {
				t.Errorf("exit = %d, want 1", r.Code)
			}
			for _, want := range []string{"service failed", "startup: schema: " + tc.domain + ": ", "query: " + tc.statement + ": "} {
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
